package mdns

import (
	"bytes"
	"net"
	"testing"
)

func query(class byte, names ...string) []byte {
	q := []byte{0xab, 0xcd, 0, 0, 0, byte(len(names)), 0, 0, 0, 0, 0, 0}
	for _, n := range names {
		for _, l := range bytes.Split([]byte(n), []byte(".")) {
			q = append(append(q, byte(len(l))), l...)
		}
		q = append(q, 0, 0, 1, class, 1)
	}
	return q
}

func TestAnswer(t *testing.T) {
	ip := net.IPv4(192, 168, 1, 7)
	resp, unicast := answer(query(0, "printer.local", "Argus.local"), "argus", ip, false)
	if resp == nil || unicast || !bytes.HasSuffix(resp, []byte{0, 4, 192, 168, 1, 7}) || resp[7] != 1 || resp[5] != 0 {
		t.Fatalf("resp = %v, unicast %v", resp, unicast)
	}
	if _, unicast := answer(query(0x80, "argus.local"), "argus", ip, false); !unicast {
		t.Error("a question that wants a unicast answer did not get one")
	}
	if resp, unicast := answer(query(0, "argus.local"), "argus", ip, true); !unicast || resp[0] != 0xab || resp[5] != 1 || len(resp) != 12+13+4+13+14 {
		t.Errorf("a plain DNS client got %v", resp)
	}
	for name, q := range map[string][]byte{
		"another name": query(0, "other.local"),
		"a response":   append([]byte{0, 0, 0x84}, query(0, "argus.local")[3:]...),
		"cut short":    query(0, "argus.local")[:20],
		"a name loop":  {0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0xc0, 12, 0, 1, 0, 1},
		"nothing":      {},
	} {
		if resp, _ := answer(q, "argus", ip, false); resp != nil {
			t.Errorf("%s was answered", name)
		}
	}
}
