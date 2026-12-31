package handlers

import (
	"bytes"
	"errors"
	"io"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// kmsgStream is the kernel's log on the card image, where no service collects it: the last lines messages it still
// holds, then, with follow, the ones that come. Each read of /dev/kmsg is one message.
func kmsgStream(lines int, follow bool) (io.ReadCloser, error) {
	fd, err := syscall.Open("/dev/kmsg", syscall.O_RDONLY|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	var tail [][]byte
	buf := make([]byte, 8192)
	for {
		n, err := syscall.Read(fd, buf)
		if err == syscall.EPIPE || err == syscall.EINTR { // the oldest was overwritten meanwhile: the next read goes on
			continue
		}
		if err != nil || n <= 0 { // EAGAIN: that was the last one
			break
		}
		if tail = append(tail, bytes.Clone(buf[:n])); len(tail) > lines {
			tail = tail[1:]
		}
	}
	backlog := bytes.NewReader(bytes.Join(tail, nil))
	f := os.NewFile(uintptr(fd), "/dev/kmsg") // not blocking, so Close ends a read that waits
	if !follow {
		f.Close()
		return io.NopCloser(backlog), nil
	}
	return struct {
		io.Reader
		io.Closer
	}{io.MultiReader(backlog, kmsgReader{f}), f}, nil
}

type kmsgReader struct{ *os.File }

func (r kmsgReader) Read(p []byte) (int, error) {
	for {
		n, err := r.File.Read(p)
		if !errors.Is(err, syscall.EPIPE) {
			return n, err
		}
	}
}

// kmsgParser reads "6,339,5140900,-;the message": the priority, a number, and microseconds since boot.
func kmsgParser(boot time.Time) func([]byte) (logLine, bool) {
	return func(b []byte) (logLine, bool) {
		head, msg, ok := strings.Cut(string(b), ";")
		f := strings.Split(head, ",")
		if !ok || len(f) < 3 || strings.HasPrefix(head, " ") { // " SUBSYSTEM=usb" belongs to the message before
			return logLine{}, false
		}
		prio, err1 := strconv.Atoi(f[0])
		us, err2 := strconv.ParseInt(f[2], 10, 64)
		if err1 != nil || err2 != nil {
			return logLine{}, false
		}
		return logLine{
			Timestamp: boot.Add(time.Duration(us) * time.Microsecond).Format("2006-01-02T15:04:05-0700"),
			Priority:  priorityName(strconv.Itoa(prio & 7)),
			Message:   msg,
		}, true
	}
}

// bootTime is when the kernel's clock was zero.
func bootTime() time.Time {
	b, _ := os.ReadFile("/proc/uptime")
	up, _, _ := strings.Cut(string(b), " ")
	s, _ := strconv.ParseFloat(up, 64)
	return time.Now().Add(-time.Duration(s * float64(time.Second)))
}
