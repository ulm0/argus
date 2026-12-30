// Package clock keeps the system clock right on the LinuxKit image. The Zero 2 W has no battery-backed clock and the
// image has no time daemon: without this it starts in 1970 at every boot, and TLS (Telegram, webhooks, updates) and the
// schedules need the time.
package clock

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"os"
	"time"

	"github.com/ulm0/argus/internal/logger"
)

var servers = []string{"pool.ntp.org:123", "time.cloudflare.com:123", "time.google.com:123"}

const (
	retryEvery = 15 * time.Second // until the first answer: Wi-Fi comes up some time after Argus
	saveEvery  = 10 * time.Minute
	syncEvery  = time.Hour
	maxDrift   = 500 * time.Millisecond // a smaller offset is not worth a step
)

// Start sets the clock to the last time saved in file (its mtime), if that is later than now, and then keeps it on NTP
// time until ctx ends. A boot with no network goes on from the saved time: behind, but not in 1970.
func Start(ctx context.Context, file string) {
	if fi, err := os.Stat(file); err == nil && fi.ModTime().After(time.Now()) {
		if err := set(fi.ModTime()); err != nil {
			logger.L.WithError(err).Warn("clock: saved time not restored")
		}
	}
	go run(ctx, file)
}

func run(ctx context.Context, file string) {
	var synced, saved time.Duration // since start, on the monotonic clock: the wall clock is what changes here
	start, ok := time.Now(), false
	for {
		up := time.Since(start)
		if !ok || up-synced >= syncEvery {
			if err := sync(ctx); err == nil {
				ok, synced = true, up
				saved = 0
			} else if !ok {
				logger.L.WithError(err).Debug("clock: no NTP answer yet")
			}
		}
		if saved == 0 || up-saved >= saveEvery {
			if err := save(file); err != nil {
				logger.L.WithError(err).Warn("clock: time not saved")
			}
			saved = max(up, 1)
		}
		wait := time.Minute
		if !ok {
			wait = retryEvery
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

func save(file string) error {
	if err := os.WriteFile(file, nil, 0644); err != nil {
		return err
	}
	now := time.Now()
	return os.Chtimes(file, now, now)
}

func sync(ctx context.Context) error {
	var errs []error
	for _, s := range servers {
		offset, err := query(ctx, s)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", s, err))
			continue
		}
		if offset.Abs() < maxDrift {
			return nil
		}
		if err := set(time.Now().Add(offset)); err != nil {
			return fmt.Errorf("set the clock: %w", err)
		}
		logger.L.WithField("server", s).WithField("offset", offset.Round(time.Millisecond)).Info("clock set")
		return nil
	}
	return errors.Join(errs...)
}

// ntpEpoch is 1900-01-01 in Unix seconds, NTP's era 0. Era 1 starts in 2036.
const ntpEpoch = -2208988800

// query asks one server for the time (SNTP, RFC 4330) and returns how far this clock is behind it.
func query(ctx context.Context, addr string) (time.Duration, error) {
	d := net.Dialer{Timeout: 5 * time.Second}
	conn, err := d.DialContext(ctx, "udp", addr)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))

	sent := time.Now()
	req := make([]byte, 48)
	req[0] = 4<<3 | 3 // version 4, client
	// the server echoes this: an answer to something else is not taken
	binary.BigEndian.PutUint64(req[40:], uint64(sent.UnixNano()))
	if _, err := conn.Write(req); err != nil {
		return 0, err
	}
	resp := make([]byte, 48)
	if n, err := conn.Read(resp); err != nil {
		return 0, err
	} else if n < 48 {
		return 0, errors.New("short answer")
	}
	rtt := time.Since(sent)
	server, err := parse(req, resp)
	if err != nil {
		return 0, err
	}
	return server.Add(rtt / 2).Sub(sent.Add(rtt).Round(0)), nil
}

func parse(req, resp []byte) (time.Time, error) {
	switch {
	case resp[0]&7 != 4:
		return time.Time{}, errors.New("not a server's answer")
	case string(resp[24:32]) != string(req[40:48]):
		return time.Time{}, errors.New("not an answer to this request")
	case resp[0]>>6 == 3 || resp[1] == 0 || resp[1] > 15:
		return time.Time{}, errors.New("the server has no time")
	}
	sec, frac := int64(binary.BigEndian.Uint32(resp[40:])), int64(binary.BigEndian.Uint32(resp[44:]))
	if sec < 1<<31 {
		sec += 1 << 32 // era 1
	}
	return time.Unix(sec+ntpEpoch, frac*1e9>>32), nil
}
