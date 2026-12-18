package tui

import (
	"github.com/google/uuid"
	"testing"
)

func TestTUITravelExtendedSeparateIntent(t *testing.T) {
	m := &explorationMock{wood: uuid.New(), peak: uuid.New(), declared: " · your completed travel hour 9 Constitution save DC 11"}
	u := newExplorationTUI(t, m)
	u.send("/travel extended:normal")
	u.shows("hour 9 Constitution save DC 11")
	u.send("/travel extended:normal 1")
	if u.a.travelRequest == nil || u.a.travelRequest.Intent.EntryID != "extended:normal" {
		t.Fatalf("request %+v", u.a.travelRequest)
	}
	u.send("/cancel-travel")
	if len(m.requests) != 0 {
		t.Fatal("cancel wrote")
	}
	u.send("/travel extended:normal 1")
	u.send("/confirm-travel")
	if len(m.requests) != 1 || m.requests[0].Intent.EntryID != "extended:normal" {
		t.Fatalf("requests %+v", m.requests)
	}
}
