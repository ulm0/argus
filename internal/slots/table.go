// Package slots updates the LinuxKit image in place (A/B). The card has two system slots, each with its own kernel and
// root (deploy/zero2w/scripts/mkimg.sh). An update is written to the slot that is not running and booted once with
// `reboot 3`; if it is healthy, its partition entry is swapped with the other's and every boot runs it. Until then any
// reset (a hang, a panic, a power cut) boots the old slot. The design is umbral's.
package slots

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
)

const (
	sectorSize = 512
	bootEntry  = 2 // autoboot.txt: what every boot runs
	tryEntry   = 3 // what the one boot after `reboot 3` runs
)

// Span is a partition's place on the card, in bytes. Slots are compared by it, never by their entry number: a commit
// swaps the numbers.
type Span struct {
	Start int64 `json:"start"`
	Size  int64 `json:"size"`
}

// Disk is the whole card.
type Disk interface {
	io.ReaderAt
	io.WriterAt
	Sync() error
	// DropCache forgets the cached pages of a range, so that reading it reads the card.
	DropCache(off, n int64) error
	// WriteSector0 writes the partition table as one write to the card, past the page cache.
	WriteSector0(t *table) error
}

// table is sector 0, the MBR.
type table [sectorSize]byte

func readTable(d Disk) (table, error) {
	var t table
	if _, err := d.ReadAt(t[:], 0); err != nil {
		return t, fmt.Errorf("read the partition table: %w", err)
	}
	if t[510] != 0x55 || t[511] != 0xaa {
		return t, errors.New("no partition table on the card")
	}
	return t, nil
}

func (t *table) raw(n int) []byte { return t[446+16*(n-1) : 446+16*n] }

func (t *table) entry(n int) Span {
	e := t.raw(n)
	return Span{int64(binary.LittleEndian.Uint32(e[8:])) * sectorSize, int64(binary.LittleEndian.Uint32(e[12:])) * sectorSize}
}

// slots are the slot every boot runs and the other one. A card with the layout of v0.9.0 and before has none.
func (t *table) slots() (boot, try Span, err error) {
	boot, try = t.entry(bootEntry), t.entry(tryEntry)
	for _, n := range []int{bootEntry, tryEntry} {
		if t.raw(n)[4] != 0x0c {
			return boot, try, errors.New("this card has one system slot: flash the current image once to get updates")
		}
	}
	if boot.Size == 0 || boot.Size != try.Size || (boot.Start < try.Start+try.Size && try.Start < boot.Start+boot.Size) {
		return boot, try, errors.New("the card's two slots are not two equal, separate partitions")
	}
	return boot, try, nil
}

// swapped is the table with the two slots' entries exchanged.
func (t table) swapped() table {
	var e [16]byte
	copy(e[:], t.raw(bootEntry))
	copy(t.raw(bootEntry), t.raw(tryEntry))
	copy(t.raw(tryEntry), e[:])
	return t
}

func writeTable(d Disk, t table) error {
	if err := d.WriteSector0(&t); err != nil {
		return fmt.Errorf("write the partition table: %w", err)
	}
	if err := d.DropCache(0, sectorSize); err != nil {
		return err
	}
	back, err := readTable(d)
	if err != nil {
		return err
	}
	if back != t {
		return errors.New("the partition table reads back different")
	}
	return nil
}

// writeSlot unpacks the gzip into slot and reads it back from the card. Nothing outside slot is written. After a failure
// the slot does not boot, and nothing points at it.
func writeSlot(d Disk, slot Span, gz io.Reader, img Image, progress func(done int64)) error {
	if img.RawSize > slot.Size {
		return fmt.Errorf("the image (%d bytes) does not fit the slot (%d)", img.RawSize, slot.Size)
	}
	zr, err := gzip.NewReader(gz)
	if err != nil {
		return fmt.Errorf("unpack: %w", err)
	}
	// what is on the card, not what an earlier try left in memory
	if err := d.DropCache(slot.Start, img.RawSize); err != nil {
		return err
	}
	h, buf, off := sha256.New(), make([]byte, 1<<20), int64(0)
	there := make([]byte, 64<<10)
	for {
		n, rerr := io.ReadFull(zr, buf)
		if off+int64(n) > img.RawSize {
			return errors.New("the image is longer than its manifest says")
		}
		if n > 0 {
			// only what differs is written: most of a slot is empty, and writing wears the card
			for i := 0; i < n; i += len(there) {
				part := buf[i:min(i+len(there), n)]
				at := slot.Start + off + int64(i)
				if m, err := d.ReadAt(there[:len(part)], at); err == nil && m == len(part) && bytes.Equal(there[:m], part) {
					continue
				}
				if _, err := d.WriteAt(part, at); err != nil {
					return fmt.Errorf("write the slot: %w", err)
				}
			}
			h.Write(buf[:n])
			off += int64(n)
			progress(off)
		}
		if rerr == io.EOF || rerr == io.ErrUnexpectedEOF {
			// ReadFull says both at the end of the stream; a gzip cut short is caught by the size and the hash
			break
		}
		if rerr != nil {
			return fmt.Errorf("unpack: %w", rerr)
		}
	}
	if off != img.RawSize || hex.EncodeToString(h.Sum(nil)) != img.RawSha256 {
		return errors.New("the unpacked image is not the manifest's")
	}
	if err := d.Sync(); err != nil {
		return fmt.Errorf("sync the card: %w", err)
	}
	if err := d.DropCache(slot.Start, img.RawSize); err != nil {
		return err
	}
	h.Reset()
	if _, err := io.CopyBuffer(h, io.NewSectionReader(d, slot.Start, img.RawSize), buf); err != nil {
		return fmt.Errorf("read the slot back: %w", err)
	}
	if want, _ := hex.DecodeString(img.RawSha256); !bytes.Equal(h.Sum(nil), want) {
		return errors.New("the card did not keep what was written: it may be failing")
	}
	return nil
}
