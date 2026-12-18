package game

import "testing"

func TestTravelMountRestBoundary(t *testing.T) {
	if !MountRestBoundary(8*3600) || MountRestBoundary(23*3600) || MountRestBoundary(5*3600) {
		t.Fatal("actual rest boundary")
	}
}
