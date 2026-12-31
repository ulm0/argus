// Package mdns answers for <hostname>.local on the LinuxKit image, which has no avahi: the owner opens the web UI by
// name. It answers A questions only (RFC 6762); the image has no IPv6.
package mdns

import (
	"context"
	"encoding/binary"
	"net"
	"os"
	"strings"
	"time"

	"github.com/ulm0/argus/internal/logger"
)

var group = &net.UDPAddr{IP: net.IPv4(224, 0, 0, 251), Port: 5353}

const ttl = 120

// Start answers on every interface that can multicast, until ctx ends. Interfaces come and go (Wi-Fi, the access
// point), so it looks for them again.
func Start(ctx context.Context) {
	go func() {
		open := map[string]net.IP{} // interface: the address announced on it
		for {
			ifs, _ := net.Interfaces()
			seen := map[string]bool{}
			for _, ifi := range ifs {
				ip := ipv4(&ifi)
				if ifi.Flags&(net.FlagUp|net.FlagMulticast) != net.FlagUp|net.FlagMulticast || ifi.Flags&net.FlagLoopback != 0 || ip == nil {
					continue
				}
				seen[ifi.Name] = true
				if open[ifi.Name].Equal(ip) {
					continue
				}
				conn, err := net.ListenMulticastUDP("udp4", &ifi, group)
				if err != nil {
					logger.L.WithError(err).WithField("interface", ifi.Name).Debug("mdns: not listening")
					continue
				}
				open[ifi.Name] = ip
				go serve(ctx, conn, ifi)
				logger.L.WithField("interface", ifi.Name).WithField("name", name()+".local").Info("mdns: answering")
			}
			for n := range open {
				if !seen[n] {
					delete(open, n)
				}
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(10 * time.Second):
			}
		}
	}()
}

// serve answers until the interface loses the address it had.
func serve(ctx context.Context, conn *net.UDPConn, ifi net.Interface) {
	defer conn.Close()
	had := ipv4(&ifi)
	buf := make([]byte, 9000)
	for ctx.Err() == nil {
		_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		n, from, err := conn.ReadFromUDP(buf)
		ip := ipv4(&ifi)
		if !ip.Equal(had) {
			return
		}
		if err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				continue
			}
			return
		}
		resp, unicast := answer(buf[:n], name(), ip, from.Port != group.Port)
		if resp == nil {
			continue
		}
		to := group
		if unicast {
			to = from
		}
		_, _ = conn.WriteToUDP(resp, to)
	}
}

func name() string {
	h, _ := os.Hostname()
	return strings.ToLower(h)
}

func ipv4(ifi *net.Interface) net.IP {
	addrs, _ := ifi.Addrs()
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil {
			return n.IP.To4()
		}
	}
	return nil
}

// answer is the reply to a query that asks for host.local's address, or nil. legacy is a plain DNS client asking from
// its own port: it gets its question and id back.
func answer(q []byte, host string, ip net.IP, legacy bool) (resp []byte, unicast bool) {
	if len(q) < 12 || q[2]&0x80 != 0 || host == "" || ip == nil {
		return nil, false
	}
	off, found := 12, false
	for range int(binary.BigEndian.Uint16(q[4:])) {
		n, next := readName(q, off)
		if next < 0 || next+4 > len(q) {
			return nil, false
		}
		typ, class := binary.BigEndian.Uint16(q[next:]), binary.BigEndian.Uint16(q[next+2:])
		off = next + 4
		if strings.EqualFold(n, host+".local") && (typ == 1 || typ == 255) && class&0x7fff == 1 {
			found = true
			unicast = unicast || class&0x8000 != 0
		}
	}
	if !found {
		return nil, false
	}
	var rr []byte
	for _, label := range []string{host, "local"} {
		rr = append(append(rr, byte(len(label))), label...)
	}
	rr = append(rr, 0)
	qname := rr
	class := uint16(0x8001) // cache flush: this name is only ours
	resp = make([]byte, 12)
	resp[2] = 0x84 // an authoritative response
	if legacy {
		copy(resp, q[:2])
		resp[5] = 1
		resp = append(append(resp, qname...), 0, 1, 0, 1)
		class = 1
	}
	resp[7] = 1
	resp = append(append(resp, qname...), 0, 1)
	resp = binary.BigEndian.AppendUint16(resp, class)
	resp = binary.BigEndian.AppendUint32(resp, ttl)
	resp = append(append(resp, 0, 4), ip.To4()...)
	return resp, unicast || legacy
}

// readName reads the name at off and returns where it ends; -1 if it is malformed.
func readName(b []byte, off int) (string, int) {
	var labels []string
	end := -1
	for range 64 { // a pointer loop ends here
		if off >= len(b) {
			return "", -1
		}
		n := int(b[off])
		switch {
		case n == 0:
			if end < 0 {
				end = off + 1
			}
			return strings.Join(labels, "."), end
		case n&0xc0 == 0xc0:
			if off+1 >= len(b) {
				return "", -1
			}
			if end < 0 {
				end = off + 2
			}
			off = (n&0x3f)<<8 | int(b[off+1])
		case n > 63 || off+1+n > len(b):
			return "", -1
		default:
			labels = append(labels, string(b[off+1:off+1+n]))
			off += 1 + n
		}
	}
	return "", -1
}
