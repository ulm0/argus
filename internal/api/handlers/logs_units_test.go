package handlers

import (
	"slices"
	"testing"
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
