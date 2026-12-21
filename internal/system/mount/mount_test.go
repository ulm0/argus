package mount

import "testing"

func TestMountPath(t *testing.T) {
	if got := MountPath("/mnt/gadget", "part1", false); got != "/mnt/gadget/part1" {
		t.Fatalf("rw = %q", got)
	}
	if got := MountPath("/mnt/gadget", "part1", true); got != "/mnt/gadget/part1-ro" {
		t.Fatalf("ro = %q", got)
	}
}
