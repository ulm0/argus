package handlers

import (
	"slices"
	"testing"
	"time"
)

func TestSystemdUnits(t *testing.T) {
	got := systemdUnits("NetworkManager.service enabled enabled\nhostapd.service masked enabled\nssh.service enabled enabled\nsshd.service alias -\ncron.service enabled enabled\n")
	if want := []string{"argus", "NetworkManager", "ssh", "kernel"}; !slices.Equal(got, want) {
		t.Fatalf("%v, want %v", got, want)
	}
	if got := systemdUnits(""); !slices.Equal(got, []string{"argus", "kernel"}) {
		t.Fatal(got)
	}
}

// Argus logs to stdout, which memlogd names argus.out: the Logs page showed only its helpers' stderr.
func TestMemlogdStdoutAndStderr(t *testing.T) {
	parse := memlogdParser("argus")
	for src, want := range map[string]bool{"argus": true, "argus.out": true, "sshd": false, "argus.other": false} {
		if _, ok := parse([]byte(`{"time":"2026-12-31T05:10:22Z","source":"` + src + `","msg":"x"}`)); ok != want {
			t.Errorf("%s: %v", src, ok)
		}
	}
}

func TestKmsgParser(t *testing.T) {
	parse := kmsgParser(time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC))
	l, ok := parse([]byte("4,339,61000000,-;usb 1-1: not responding; again"))
	if want := (logLine{"2026-12-31T00:01:01+0000", "warn", "usb 1-1: not responding; again"}); !ok || l != want {
		t.Fatalf("%+v", l)
	}
	for _, s := range []string{" SUBSYSTEM=usb", "", "x,1,2,-;y"} {
		if _, ok := parse([]byte(s)); ok {
			t.Errorf("%q was taken", s)
		}
	}
}
