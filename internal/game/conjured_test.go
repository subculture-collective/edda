package game

import (
	"testing"

	"github.com/google/uuid"
)

func TestPackMoveRuling(t *testing.T) {
	yes, no := true, false
	cast, seen := uuid.New(), uuid.New()
	feet := func(n int) *int { return &n }
	move := func(change func(*PackRuling)) PackRuling {
		r := PackRuling{Actor: uuid.New(), Scene: uuid.New(), Revision: "r", Cast: &cast, Travel: feet(30), Distance: feet(20), Unoccupied: &yes, Visible: &yes, Clear: &yes, Creatures: []uuid.UUID{seen}}
		change(&r)
		return r
	}
	if !move(func(*PackRuling) {}).Valid() || !move(func(r *PackRuling) { r.Creatures = []uuid.UUID{} }).Valid() {
		t.Fatal("a ruled 30-foot move is valid, with or without creatures near")
	}
	for name, change := range map[string]func(*PackRuling){
		"31 feet":            func(r *PackRuling) { r.Travel = feet(31) },
		"no travel":          func(r *PackRuling) { r.Travel = feet(0) },
		"occupied":           func(r *PackRuling) { r.Unoccupied = &no },
		"unseen":             func(r *PackRuling) { r.Visible = &no },
		"no clear path":      func(r *PackRuling) { r.Clear = nil },
		"unstated creatures": func(r *PackRuling) { r.Creatures = nil },
		"repeated creature":  func(r *PackRuling) { r.Creatures = []uuid.UUID{seen, seen} },
		"no cast":            func(r *PackRuling) { r.Cast = nil },
		"new form":           func(r *PackRuling) { r.Form = "wolves" },
	} {
		if move(change).Valid() {
			t.Errorf("%s accepted", name)
		}
	}
}
