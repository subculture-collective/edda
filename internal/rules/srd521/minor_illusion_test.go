package srd521

import (
	"github.com/google/uuid"
	"testing"
)

func TestMinorIllusionExactSoundSchedule(t *testing.T) {
	s, ok := CohortSpellByID(MinorIllusionSpell)
	if !ok || s.Level != 0 || s.Casting != CastingAction || s.Concentration != 0 || s.RangeFeet != 30 || !s.Somatic || !s.NoVerbal || s.MaterialText == "" || !s.ChoiceRequired() {
		t.Fatalf("source %+v", s)
	}
	n := 30
	yes := true
	actor := uuid.New()
	m := MinorIllusionMark{Cast: uuid.New(), Caster: uuid.New(), Start: 100, DC: 17, Ruling: MinorIllusionRuling{Scene: uuid.New(), Point: "Bell", Sound: "Ring", Volume: "loud", Distance: &n, ClearPath: &yes, Pattern: "discrete", Offsets: []int{0, 30, 59}, Observers: []uuid.UUID{actor}}}
	for _, v := range []int{100, 130, 159} {
		if !m.Audible(actor, v) {
			t.Fatalf("missing event %d", v)
		}
	}
	for _, v := range []int{99, 101, 131, 160} {
		if m.Audible(actor, v) {
			t.Fatalf("invented event %d", v)
		}
	}
	if m.Audible(uuid.New(), 130) {
		t.Fatal("foreign sound")
	}
	m.Ruling.Pattern = "continuous"
	m.Ruling.Offsets = nil
	for i := 100; i < 160; i++ {
		if !m.Audible(actor, i) {
			t.Fatal("continuous gap")
		}
	}
	n = 31
	if m.Ruling.Valid() {
		t.Fatal("range31")
	}
	n = 30
	yes = false
	if m.Ruling.Valid() {
		t.Fatal("no clear path")
	}
}

func TestMinorIllusionImageScope(t *testing.T) {
	n := 30
	yes := true
	a, b := uuid.New(), uuid.New()
	d := MinorIllusionRuling{Scene: uuid.New(), Point: "Doorway", Distance: &n, ClearPath: &yes, Observers: []uuid.UUID{a, b}, Image: &MinorIllusionImageRuling{Object: "chest", Dimensions: []int{5, 5, 5}, TouchObservers: []uuid.UUID{a}}}
	m := MinorIllusionMark{Cast: uuid.New(), Caster: uuid.New(), Start: 100, DC: 17, Ruling: d}
	if !m.Visible(a, 159) || !m.Touchable(a, 100) || m.Touchable(b, 100) || m.Audible(a, 100) || m.Visible(a, 160) {
		t.Fatal("visual source boundaries")
	}
	d.Image.Dimensions[0] = 6
	if d.Valid() {
		t.Fatal("six feet")
	}
	d.Image.Dimensions[0] = 5
	d.Sound = "bell"
	if d.Valid() {
		t.Fatal("mixed sound and image")
	}
	d.Sound = ""
	d.Image.Object = "wolf"
	if d.Valid() {
		t.Fatal("creature image")
	}
}
