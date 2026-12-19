package srd521

import (
	"github.com/google/uuid"
	"testing"
)

func TestTeleportCircleSource(t *testing.T) {
	s, ok := CohortSpellByID(TeleportCircleSpell)
	timing, err := s.CastTiming("", 5)
	c := s.ComponentNeed()
	if !ok || s.Level != 5 || s.RangeFeet != 10 || err != nil || timing.MagicActionTurns != 10 || !c.Verbal || c.Somatic || !c.Costly || !c.Consumed || s.NeedsComponents(TeleportCircleStudy) {
		t.Fatalf("source: %+v %+v %+v", s, timing, c)
	}
	a, b := CircleSigil{Location: uuid.New(), Sequence: "a", Permanent: true, Plane: "material"}, CircleSigil{Location: uuid.New(), Sequence: "b", Permanent: true, Plane: "material"}
	state := CircleState{Profile: "teleport-circle-v1", Known: []CircleSigil{a, b}}
	if !state.Valid() || state.Find(a.Location) == nil || state.Find(uuid.New()) != nil {
		t.Fatal("known")
	}
	state.Known[1].Sequence = "a"
	if state.Valid() {
		t.Fatal("duplicate")
	}
	state.Known[1] = b
	state.Known[1].Permanent = false
	if state.Valid() {
		t.Fatal("temporary circle")
	}
}
