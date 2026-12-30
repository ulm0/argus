package clock

import (
	"context"
	"encoding/binary"
	"net"
	"testing"
	"time"
)

// ntpServer answers one request with now, after edit changed the answer.
func ntpServer(t *testing.T, now time.Time, edit func(resp []byte)) string {
	t.Helper()
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pc.Close() })
	go func() {
		req := make([]byte, 48)
		_, from, err := pc.ReadFrom(req)
		if err != nil {
			return
		}
		resp := make([]byte, 48)
		resp[0], resp[1] = 4<<3|4, 2
		copy(resp[24:32], req[40:48])
		binary.BigEndian.PutUint32(resp[40:], uint32(now.Unix()-ntpEpoch))
		if edit != nil {
			edit(resp)
		}
		_, _ = pc.WriteTo(resp, from)
	}()
	return pc.LocalAddr().String()
}

func TestQueryOffset(t *testing.T) {
	for _, ahead := range []time.Duration{48 * time.Hour, -48 * time.Hour} {
		got, err := query(context.Background(), ntpServer(t, time.Now().Add(ahead), nil))
		if err != nil {
			t.Fatal(err)
		}
		if d := (got - ahead).Abs(); d > 2*time.Second { // the fake server says whole seconds
			t.Errorf("offset = %s, want about %s", got, ahead)
		}
	}
}

func TestQueryRefuses(t *testing.T) {
	for name, edit := range map[string]func([]byte){
		"another request's answer": func(b []byte) { b[24]++ },
		"an unsynchronised server": func(b []byte) { b[0] |= 3 << 6 },
		"a kiss of death":          func(b []byte) { b[1] = 0 },
		"a client's packet":        func(b []byte) { b[0] = 4<<3 | 3 },
	} {
		if _, err := query(context.Background(), ntpServer(t, time.Now(), edit)); err == nil {
			t.Errorf("%s was taken", name)
		}
	}
}

// NTP's 32-bit seconds start over in February 2036.
func TestParseAfter2036(t *testing.T) {
	want := time.Date(2040, 1, 2, 3, 4, 5, 0, time.UTC)
	req, resp := make([]byte, 48), make([]byte, 48)
	resp[0], resp[1] = 4<<3|4, 1
	binary.BigEndian.PutUint32(resp[40:], uint32(want.Unix()-ntpEpoch))
	got, err := parse(req, resp)
	if err != nil || !got.Equal(want) {
		t.Fatalf("got %s, %v, want %s", got.UTC(), err, want)
	}
}
