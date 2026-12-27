package srd521

import (
	"slices"
	"testing"
)

func rosterBlock(t *testing.T, slug string) FoeStatBlock {
	t.Helper()
	_, version, err := FoeRecord(slug)
	if err != nil {
		t.Fatal(err)
	}
	return FoeStatBlock{Slug: slug, Version: version}
}

func TestFamiliarInvisibilityIsTheSpellOnItselfOnly(t *testing.T) {
	for _, slug := range []string{FoeImp, FoeQuasit, FoeSprite} {
		c, err := FoeInvisibility(rosterBlock(t, slug), "cast", "foe", "foe", 100)
		if err != nil {
			t.Fatalf("%s: %v", slug, err)
		}
		if c.Spell != InvisibilitySpell || c.ExpiresAt != 100+3600 || len(c.RecipientIDs) != 1 || c.RecipientIDs[0] != "foe" {
			t.Fatalf("%s: %+v", slug, c)
		}
		if _, err := FoeInvisibility(rosterBlock(t, slug), "cast", "foe", "other", 100); err == nil {
			t.Fatalf("%s cast it on another creature", slug)
		}
	}
	for _, slug := range []string{FoePseudodragon, FoeGhoul} {
		if _, err := FoeInvisibility(rosterBlock(t, slug), "cast", "foe", "foe", 100); err == nil {
			t.Fatalf("%s cast Invisibility", slug)
		}
	}
	if DamageConcentrationDC(1) != 10 || DamageConcentrationDC(31) != 15 || DamageConcentrationDC(90) != 30 {
		t.Fatal("concentration DC")
	}
}

func TestPseudodragonStingOutcomeDamageAndWaking(t *testing.T) {
	for _, tc := range []struct {
		total                 int
		poisoned, unconscious bool
	}{{7, true, true}, {8, true, false}, {11, true, false}, {12, false, false}} {
		p, u := StingOutcome(SaveRoll{DC: StingDC, Total: tc.total, Success: tc.total >= StingDC})
		if p != tc.poisoned || u != tc.unconscious {
			t.Fatalf("total %d: poisoned %t unconscious %t", tc.total, p, u)
		}
	}
	amount, dice, err := StingDamage(rosterBlock(t, FoePseudodragon), &attackDice{values: []int{2, 3}})
	if err != nil || amount != 7 || len(dice) != 2 {
		t.Fatalf("damage %d %v %v", amount, dice, err)
	}
	if _, _, err := StingDamage(rosterBlock(t, FoeImp), &attackDice{}); err == nil {
		t.Fatal("an Imp stung with the Pseudodragon's Sting")
	}
	poison, sleep := StingInstances("one", 3600)
	c := Conditions{Prone: true}
	for _, i := range []ConditionInstance{poison, sleep} {
		if c, err = c.WithInstance(i); err != nil {
			t.Fatal(err)
		}
	}
	if !StungUnconscious(c) || poison.Until != 3600 || sleep.Until != 3600 {
		t.Fatalf("stung %+v", c)
	}
	woken, ok := WakeStung(c)
	if !ok || woken.Has(ConditionUnconscious) || !woken.Has(ConditionPoisoned) {
		t.Fatalf("waking must end Unconscious and keep Poisoned: %+v", woken)
	}
	if _, ok := WakeStung(woken); ok {
		t.Fatal("woke twice")
	}
}

func TestSpriteEnchantingBowRanges(t *testing.T) {
	sprite := rosterBlock(t, FoeSprite)
	a, err := ResolveFoeAttack(sprite, SpriteEnchantingBow, 10, 40, IncomingAttack{}, &attackDice{values: []int{14}})
	if err != nil || a.Damage != 1 || a.DamageType != "piercing" || a.Modifier.Value != 6 || a.SaveRider != nil || len(a.Disadvantage) != 0 {
		t.Fatalf("bow %+v %v", a, err)
	}
	long, err := ResolveFoeAttack(sprite, SpriteEnchantingBow, 10, 160, IncomingAttack{}, &attackDice{values: []int{14, 12}})
	if err != nil || len(long.Disadvantage) != 1 || long.Die != 13 {
		t.Fatalf("long range %+v %v", long, err)
	}
	for _, feet := range []int{5, 161} {
		if _, err := ResolveFoeAttack(sprite, SpriteEnchantingBow, 10, feet, IncomingAttack{}, &attackDice{}); err == nil {
			t.Fatalf("bow at %d feet", feet)
		}
	}
}

func TestQuasitScareReturnsOnlyWithTheCreaturesLongRest(t *testing.T) {
	spent := []byte(`{"spent_at":1000}`)
	const hours8 = 8 * 3600
	for name, tc := range map[string]struct {
		rest  string
		now   int
		spent bool
	}{
		"same day":                {"", 2000, true},
		"a new dawn":              {"", 1000 + 3*86400, true},
		"rest before the use":     {`{"completed_at":900}`, 100000, true},
		"rest too short to count": {`{"completed_at":2000}`, 100000, true},
		"rest not yet finished":   {`{"completed_at":99999}`, 50000, true},
		"completed Long Rest":     {`{"completed_at":29800}`, 1000 + hours8, false},
		"unreadable rest":         {`7`, 100000, true},
	} {
		var rest []byte
		if tc.rest != "" {
			rest = []byte(tc.rest)
		}
		if got := CreatureUseSpent(spent, rest, tc.now); got != tc.spent {
			t.Errorf("%s: spent %t", name, got)
		}
	}
	if CreatureUseSpent(nil, nil, 1) {
		t.Fatal("an unused Scare is spent")
	}
}

func TestSpriteHeartSight(t *testing.T) {
	for _, kind := range []string{"celestial", "fiend", "undead"} {
		roll, err := HeartSightSave(AreaSave{DC: HeartSightDC, Modifier: 20}, kind).Roll(&attackDice{})
		if err != nil || roll.Success || !roll.Auto {
			t.Fatalf("%s: %+v %v", kind, roll, err)
		}
	}
	roll, err := HeartSightSave(AreaSave{DC: HeartSightDC}, "humanoid").Roll(&attackDice{values: []int{9}})
	if err != nil || !roll.Success || roll.Auto {
		t.Fatalf("a Humanoid rolls: %+v %v", roll, err)
	}
	if got := KnownAlignment([]byte(`{"srd521":{"creation_choices":{"origin":{"alignment":"Chaotic Good"}}}}`)); got != "Chaotic Good" {
		t.Fatalf("recorded alignment %q", got)
	}
	for _, stats := range []string{`{}`, `{"srd521":{"class":"paladin"}}`, `not json`} {
		if got := KnownAlignment([]byte(stats)); got != AlignmentUnknown {
			t.Fatalf("guessed %q from %s", got, stats)
		}
	}
}

func TestQuasitShapeShiftKeepsItsStatistics(t *testing.T) {
	quasit := rosterBlock(t, FoeQuasit)
	bat, speed, err := quasit.ShapeShift("bat")
	if err != nil || speed != 10 || bat.Form != "bat" {
		t.Fatalf("bat %+v %d %v", bat, speed, err)
	}
	m, err := bat.Record()
	if err != nil || m.HP.Average != 25 || len(bat.Attacks()) != 1 || bat.Attacks()[0] != QuasitRend {
		t.Fatalf("shape changed its statistics: %+v %v", m.HP, err)
	}
	back, speed, err := bat.ShapeShift(FoeTrueForm)
	if err != nil || speed != 40 || back.Form != "" {
		t.Fatalf("true form %+v %d %v", back, speed, err)
	}
	for _, form := range []string{"wolf", ""} {
		if _, _, err := quasit.ShapeShift(form); err == nil {
			t.Fatalf("shifted to %q", form)
		}
	}
	if _, _, err := rosterBlock(t, FoeImp).ShapeShift("bat"); err == nil {
		t.Fatal("an Imp has no bat form")
	}
	bad := rosterBlock(t, FoeImp)
	bad.Form = "bat"
	if _, err := bad.Record(); err == nil {
		t.Fatal("a form on another creature was accepted")
	}
	if !FoeTacticPlays(FoeQuasit, FoeShapeShiftPrefix+"toad") || FoeTacticPlays(FoeQuasit, FoeShapeShiftPrefix+"wolf") || FoeTacticPlays(FoeImp, FoeTacticScare) || FoeTacticPlays(FoeQuasit, FoeTacticHeartSight) {
		t.Fatal("tactic support")
	}
}

// Imp Shape-Shift (#1675): only the Speed changes; the Imp keeps its Hit
// Points and its Sting, and a beast's own statistics never apply.
func TestImpShapeShift(t *testing.T) {
	imp := rosterBlock(t, FoeImp)
	for form, printed := range map[string]string{"rat": "Speed 20 feet", "raven": "Fly 60 feet", "spider": "Climb 20 feet"} {
		shifted, speed, err := imp.ShapeShift(form)
		if _, other, _ := ShiftFormSpeed(FoeImp, form); err != nil || speed != 20 || shifted.Form != form || other != printed {
			t.Fatalf("%s: %+v %d %q %v", form, shifted, speed, other, err)
		}
		m, err := shifted.Record()
		if err != nil || m.HP.Average != 21 || m.AC != 13 || !slices.Equal(shifted.Attacks(), []string{"sting"}) {
			t.Fatalf("%s changed its statistics: %+v %v", form, m.HP, err)
		}
		if back, speed, err := shifted.ShapeShift(FoeTrueForm); err != nil || speed != 20 || back.Form != "" {
			t.Fatalf("true form %+v %d %v", back, speed, err)
		}
		if !FoeTacticPlays(FoeImp, FoeShapeShiftPrefix+form) || FoeTacticPlays(FoeQuasit, FoeShapeShiftPrefix+form) {
			t.Fatalf("%s: tactic support", form)
		}
	}
	for _, form := range []string{"wolf", "", "Rat", "toad"} {
		if _, _, err := imp.ShapeShift(form); err == nil {
			t.Errorf("shifted into %q", form)
		}
	}
}
