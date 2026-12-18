package srd521

import (
	"github.com/google/uuid"
	"testing"
)

func TestDisguiseSelfSource(t *testing.T) {
	actor := uuid.New()
	obs := uuid.New()
	g := uuid.New()
	d := DisguiseRuling{Scene: uuid.New(), Actual: DisguiseBody{HeightInches: 66, Arrangement: "two-arms-two-legs"}, Apparent: DisguiseBody{HeightInches: 78, Arrangement: "two-arms-two-legs"}, Appearance: "A merchant", Build: "heavier", Gear: []DisguiseGear{{Item: g, Appearance: "Cane"}}, Observers: []uuid.UUID{obs}, TouchObservers: []uuid.UUID{obs}}
	if !d.Valid() {
		t.Fatal("one foot")
	}
	d.Apparent.HeightInches = 79
	if d.Valid() {
		t.Fatal("13 inches")
	}
	d.Apparent.HeightInches = 54
	if !d.Valid() {
		t.Fatal("one foot shorter")
	}
	d.Apparent.HeightInches = 53
	if d.Valid() {
		t.Fatal("13 inches shorter")
	}
	d.Apparent.HeightInches = 54
	d.Apparent.Arrangement = "quadruped"
	if d.Valid() {
		t.Fatal("limbs")
	}
	d.Apparent.Arrangement = d.Actual.Arrangement
	m := DisguiseMark{Cast: uuid.New(), Caster: actor, Start: 5, DC: 15, Slot: 1, Ruling: d}
	if !m.Live(3604) || m.Live(3605) || m.Live(4) {
		t.Fatal("one hour")
	}
	a := m.InitialAudience()
	if !a.Valid() {
		t.Fatal("audience")
	}
	a.Observers = nil
	if a.Valid() {
		t.Fatal("touch without observation")
	}
	a.TouchObservers = nil
	if !a.Valid() {
		t.Fatal("revoke all")
	}
}
