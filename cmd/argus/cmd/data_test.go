package cmd

import (
	"encoding/binary"
	"testing"
)

func TestGrowMBREntry(t *testing.T) {
	mbr := make([]byte, 512)
	mbr[510], mbr[511] = 0x55, 0xAA
	e3 := mbr[446+32:]
	binary.LittleEndian.PutUint32(e3[8:], 1056768)
	binary.LittleEndian.PutUint32(e3[12:], 524288)

	if err := growMBREntry(mbr, 3, 1056768, 3137536); err != nil {
		t.Fatal(err)
	}
	if got := binary.LittleEndian.Uint32(e3[12:]); got != 3137536 {
		t.Errorf("size = %d, want 3137536", got)
	}
	if err := growMBREntry(mbr, 3, 2048, 1); err == nil {
		t.Error("a start the kernel does not report was accepted")
	}
	mbr[511] = 0
	if err := growMBREntry(mbr, 3, 1056768, 1); err == nil {
		t.Error("a sector without the MBR signature was accepted")
	}
}

func TestSwapHeader(t *testing.T) {
	h := swapHeader(4096, 1<<30)
	if string(h[4086:]) != "SWAPSPACE2" {
		t.Errorf("magic = %q", h[4086:])
	}
	if v := binary.LittleEndian.Uint32(h[1024:]); v != 1 {
		t.Errorf("version = %d", v)
	}
	if last := binary.LittleEndian.Uint32(h[1028:]); last != 262143 {
		t.Errorf("last_page = %d, want 262143", last)
	}
}
