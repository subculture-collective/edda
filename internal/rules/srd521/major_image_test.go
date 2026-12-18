package srd521

import (
	"github.com/google/uuid"
	"testing"
)

func TestMajorImageInitialExactSource(t *testing.T) {
	s, ok := CohortSpellByID(MajorImageSpell)
	if !ok || s.Level != 3 || s.RangeFeet != 120 || s.Concentration != 600 || !s.Somatic || s.NoVerbal || s.MaterialText == "" || s.Casting != CastingAction {
		t.Fatalf("spell %+v", s)
	}
	n := 120
	yes := true
	observer := uuid.New()
	d := MajorImageRuling{Scene: uuid.New(), Point: "Arch", Distance: &n, ClearPath: &yes, Visible: &yes, Kind: "phenomenon", Dimensions: []int{20, 20, 20}, Appearance: "A flame", Sound: "Popping fire", Smell: "Wood smoke", Temperature: "warm", Observers: []uuid.UUID{observer}}
	m := MajorImageMark{Cast: uuid.New(), Caster: uuid.New(), Start: 100, DC: 17, Ruling: d}
	c := &Concentration{ID: m.Cast.String(), Spell: MajorImageSpell, StartedAt: 100, ExpiresAt: 700}
	if !m.Live(c, 699) || m.Live(c, 700) || m.Live(nil, 100) || !m.PerceivedBy(observer) || m.PerceivedBy(uuid.New()) {
		t.Fatal("source live or observer")
	}
	d.Dimensions[1] = 21
	if d.Valid() {
		t.Fatal("oversize")
	}
	d.Dimensions[1] = 20
	n = 121
	if d.Valid() {
		t.Fatal("range")
	}
	n = 120
	yes = false
	if d.Valid() {
		t.Fatal("unseen")
	}
}

func TestMajorImageMoveRangeAndSource(t *testing.T) {
	n := 120
	yes := true
	no := false
	actor := uuid.New()
	d := MajorImageRuling{Scene: uuid.New(), Point: "Old", Distance: &n, ClearPath: &yes, Visible: &yes, Kind: "creature", Dimensions: []int{6, 4, 3}, Appearance: "A figure", Sound: "Greeting", Smell: "Cedar", Temperature: "neutral", Observers: []uuid.UUID{actor}}
	m := MajorImageMark{Cast: uuid.New(), Caster: uuid.New(), Start: 100, DC: 17, Ruling: d}
	dest := d
	dest.Point = "New"
	dest.Visible = &no
	dest.ClearPath = &no
	move := MajorImageMoveRuling{Cast: m.Cast, FromAction: m.Cast, PriorPoint: d.Point, CurrentDistance: &n, Destination: dest}
	if !move.ValidFor(m) || dest.Valid() || !dest.ValidMove() {
		t.Fatal("movement incorrectly requires cast visibility")
	}
	n = 121
	if move.ValidFor(m) {
		t.Fatal("range")
	}
}
