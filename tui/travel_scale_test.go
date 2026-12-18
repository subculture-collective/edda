package tui

import (
	"github.com/google/uuid"
	"testing"
)

func TestTUITravelScaledSeparateIntent(t *testing.T) {
	m := &explorationMock{wood: uuid.New(), peak: uuid.New(), declared: " · exact day scale; 480 min"}
	u := newExplorationTUI(t, m)
	u.send("/travel scaled:fast")
	u.shows("exact day scale")
	u.send("/travel scaled:fast 1")
	if u.a.travelRequest == nil || u.a.travelRequest.Intent.EntryID != "scaled:fast" {
		t.Fatalf("request %+v", u.a.travelRequest)
	}
	u.send("/cancel-travel")
	if len(m.requests) != 0 {
		t.Fatal("cancel wrote")
	}
	u.send("/travel scaled:fast 1")
	u.send("/confirm-travel")
	if len(m.requests) != 1 || m.requests[0].Intent.EntryID != "scaled:fast" || m.requests[0].TargetID != m.wood {
		t.Fatalf("requests %+v", m.requests)
	}
}
