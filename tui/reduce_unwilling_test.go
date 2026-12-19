package tui

import (
	"context"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/tui/narrative"
	"github.com/google/uuid"
	"reflect"
	"testing"
)

func TestTUIReduceUnwillingSelection(t *testing.T) {
	self, other := uuid.New(), uuid.New()
	m := &spellMock{max: 1, targets: []game.ActionTarget{{ID: self, Label: "Self"}, {ID: other, Label: "Known unwilling character"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	send := func(input string) {
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	send("/spell enlarge-reduce:reduce slot=2 2")
	send("/cancel-spell")
	if len(m.requests) != 0 {
		t.Fatal("cancel")
	}
	send("/spell enlarge-reduce:reduce slot=2 2")
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || m.requests[0].Intent.EntryID != "enlarge-reduce:reduce" || m.requests[0].Intent.SlotLevel != 2 {
		t.Fatal(m.requests)
	}
	r := m.requests[0]
	if r.TargetID != other && !(len(r.TargetIDs) == 1 && r.TargetIDs[0] == other) {
		t.Fatal(r)
	}
}
