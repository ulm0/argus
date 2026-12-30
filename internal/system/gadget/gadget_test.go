package gadget

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// fakeGadget lays out the configfs files the LUN code reads, under a temp dir.
func fakeGadget(t *testing.T, luns map[string][2]string) *Manager {
	t.Helper()
	dir := t.TempDir()
	for name, fileRO := range luns {
		lun := filepath.Join(dir, "functions", "mass_storage.usb0", name)
		if err := os.MkdirAll(lun, 0755); err != nil {
			t.Fatal(err)
		}
		_ = os.WriteFile(filepath.Join(lun, "file"), []byte(fileRO[0]+"\n"), 0644)
		_ = os.WriteFile(filepath.Join(lun, "ro"), []byte(fileRO[1]+"\n"), 0644)
	}
	return &Manager{gadgetDir: dir}
}

func TestGetLUNStates(t *testing.T) {
	m := fakeGadget(t, map[string][2]string{
		"lun.0": {"/data/usb_cam.img", "0"},
		"lun.1": {"", "1"},
	})
	// Entries that are not LUN directories are ignored.
	_ = os.WriteFile(filepath.Join(m.gadgetDir, "functions", "mass_storage.usb0", "stall"), []byte("1"), 0644)

	got, err := m.GetLUNStates()
	if err != nil {
		t.Fatal(err)
	}
	want := []LUNState{
		{Number: 0, File: "/data/usb_cam.img", HasFile: true},
		{Number: 1, ReadOnly: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestSetGetRestoreLUN(t *testing.T) {
	m := fakeGadget(t, map[string][2]string{"lun.2": {"", "0"}})

	if err := m.RestoreLUN(2, "/data/usb_music.img", 3); err != nil {
		t.Fatal(err)
	}
	if f, _ := m.GetLUNFile(2); f != "/data/usb_music.img" {
		t.Fatalf("file = %q", f)
	}
	if err := m.ClearLUN(2); err != nil {
		t.Fatal(err)
	}
	if f, _ := m.GetLUNFile(2); f != "" {
		t.Fatalf("file after clear = %q", f)
	}
	if err := m.SetLUNFile(7, "/x"); err == nil {
		t.Fatal("a LUN that does not exist must fail")
	}
}

// configfs fails a zero-length write with EFAULT: clearing must write something.
func TestClearingWritesANewline(t *testing.T) {
	m := fakeGadget(t, map[string][2]string{"lun.0": {"/data/usb_cam.img", "0"}})
	udc := filepath.Join(m.gadgetDir, "UDC")
	_ = os.WriteFile(udc, []byte("3f980000.usb\n"), 0644)

	if err := m.Unbind(); err != nil {
		t.Fatal(err)
	}
	if err := m.ClearLUN(0); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{udc, filepath.Join(m.gadgetDir, "functions", "mass_storage.usb0", "lun.0", "file")} {
		if b, _ := os.ReadFile(p); string(b) != "\n" {
			t.Errorf("%s = %q, want a newline", p, b)
		}
	}
	if m.IsPresent() {
		t.Error("still bound after Unbind")
	}
}

func TestLoadOrCreateSerial(t *testing.T) {
	dir := t.TempDir()
	s1, err := LoadOrCreateSerial(dir)
	if err != nil || len(s1) != 15 {
		t.Fatalf("serial = %q, %v", s1, err)
	}
	// The car sees the same drive across restarts.
	if s2, _ := LoadOrCreateSerial(dir); s2 != s1 {
		t.Fatalf("serial changed: %q then %q", s1, s2)
	}
	// A corrupt file is replaced.
	_ = os.WriteFile(filepath.Join(dir, serialFileName), []byte("x\n"), 0644)
	if s3, _ := LoadOrCreateSerial(dir); s3 == "x" || len(s3) != 15 {
		t.Fatalf("corrupt serial kept: %q", s3)
	}
}
