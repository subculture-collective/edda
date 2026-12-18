package tui

import (
	"github.com/google/uuid"
	"testing"
)

func TestTUITravelSpecialSeparateIntent(t *testing.T) {
	m := &explorationMock{wood: uuid.New(), peak: uuid.New(), declared: " · sustained Speed 60 feet; 6.0 mph"}
	u := newExplorationTUI(t, m)
	u.send("/travel special:fast")
	u.shows("sustained Speed 60 feet")
	u.send("/travel special:fast 1")
	if u.a.travelRequest == nil || u.a.travelRequest.Intent.EntryID != "special:fast" {
		t.Fatal("special preview")
	}
	u.send("/cancel-travel")
	if len(m.requests) != 0 {
		t.Fatal("cancel wrote")
	}
	u.send("/travel special:fast 1")
	u.send("/confirm-travel")
	if len(m.requests) != 1 || m.requests[0].Intent.EntryID != "special:fast" {
		t.Fatalf("requests %+v", m.requests)
	}
}
