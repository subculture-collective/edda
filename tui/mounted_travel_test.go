package tui

import (
	"github.com/google/uuid"
	"testing"
)

func TestTUITravelMountedSeparateIntent(t *testing.T) {
	m := &explorationMock{wood: uuid.New(), peak: uuid.New(), declared: " · exact doubled mounted distance; 6 mph"}
	u := newExplorationTUI(t, m)
	u.send("/travel mounted:normal")
	u.shows("exact doubled mounted distance")
	u.send("/travel mounted:normal 1")
	if u.a.travelRequest == nil || u.a.travelRequest.Intent.EntryID != "mounted:normal" {
		t.Fatal("mounted preview")
	}
	u.send("/cancel-travel")
	if len(m.requests) != 0 {
		t.Fatal("cancel wrote")
	}
	u.send("/travel mounted:normal 1")
	u.send("/confirm-travel")
	if len(m.requests) != 1 || m.requests[0].Intent.EntryID != "mounted:normal" {
		t.Fatalf("requests %+v", m.requests)
	}
}
