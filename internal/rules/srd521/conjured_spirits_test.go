package srd521

import (
	"slices"
	"testing"
)

const testCaster, testCast = "11111111-1111-4111-8111-111111111111", "22222222-2222-4222-8222-222222222222"

func TestConjuredSpiritContracts(t *testing.T) {
	for id, want := range map[string]CohortSpell{
		ConjureCelestialSpell: {Level: 7, RangeFeet: 90, Concentration: 600, Casting: CastingAction},
		ConjureFeySpell:       {Level: 6, RangeFeet: 60, Concentration: 600, Casting: CastingAction},
		GiantInsectSpell:      {Level: 4, RangeFeet: 60, Concentration: 600, Casting: CastingAction},
	} {
		s, ok := CohortSpellByID(id)
		if !ok || s.Level != want.Level || s.RangeFeet != want.RangeFeet || s.Concentration != want.Concentration || s.Casting != want.Casting || !s.Somatic || s.MaterialText != "" {
			t.Errorf("%s: %+v", id, s)
		}
	}
	if move, ok := AreaMoveOf(ConjureCelestialSpell); !ok || !move.Catches || move.CostName() != "no action" || !MovesArea(PillarMove) {
		t.Errorf("%+v", move)
	}
	fey, _ := CohortSpellByID(ConjureFeySpell)
	if fey.CastingFor(CohortRepeat) != CastingBonusAction || !IsRepeatSpell(ConjureFeySpell) || !UsedLater(ConjureFeySpell) || !UsedLater(HeatMetalSpell) || UsedLater(SpiritualWeaponSpell) {
		t.Errorf("the spirit's later attack takes %q", fey.CastingFor(CohortRepeat))
	}
	sword, _ := CohortSpellByID(ArcaneSwordSpell)
	if sword.CastingFor(CohortRepeat) != CastingBonusAction || !IsRepeatSpell(ArcaneSwordSpell) || !UsedLater(ArcaneSwordSpell) || sword.RangeFeet != 90 || sword.Concentration != 60 {
		t.Errorf("%+v", sword)
	}
	for id, want := range map[string]ConjuredStriker{SpiritualWeaponSpell: {"weapon", "moves", 20}, ConjureFeySpell: {"spirit", "teleports", 30}, ArcaneSwordSpell: {"sword", "moves", 30}} {
		if got, ok := StrikerOf(id); !ok || got != want {
			t.Errorf("%s: %+v", id, got)
		}
	}
	if _, ok := StrikerOf(HeatMetalSpell); ok {
		t.Error("Heat Metal strikes by itself")
	}
}

// Healing Light restores 4d12 and the modifier, with 1d12 more for each slot level above 7.
func TestHealingLight(t *testing.T) {
	for slot, count := range map[int]int{7: 4, 8: 5, 9: 6} {
		dice := sidesDice{}
		rolls, total, err := HealingLight(slot, 5, &dice)
		if err != nil || len(rolls) != count || total != count+5 || !slices.Equal(dice, slices.Repeat([]int{12}, count)) {
			t.Errorf("level %d: %v makes %d (%v)", slot, rolls, total, err)
		}
	}
	if _, total, _ := HealingLight(7, -9, &sidesDice{}); total != 0 {
		t.Errorf("a poor caster heals %d", total)
	}
}

func TestGiantInsectRecord(t *testing.T) {
	for _, x := range []struct {
		form                         string
		slot, ac, hp, fly, multiples int
	}{{InsectSpider, 4, 15, 30, 0, 2}, {InsectCentipede, 5, 16, 40, 0, 2}, {InsectWasp, 6, 17, 50, 40, 3}, {InsectWasp, 9, 20, 80, 40, 4}} {
		s, m, err := NewGiantInsect(x.form, testCaster, testCast, x.slot, 9, 17, 100)
		if err != nil {
			t.Fatal(err)
		}
		if m.AC != x.ac || m.HP.Average != x.hp || m.Speeds["walk"] != 40 || m.Speeds["climb"] != 40 || m.Speeds["fly"] != x.fly || !slices.Equal(m.Sizes, []string{"large"}) || m.Type != "beast" {
			t.Errorf("a %s of level %d: %+v", x.form, x.slot, m)
		}
		if got := s.InsectAttacks(InsectJab); len(got) != x.multiples {
			t.Errorf("level %d attacks %d times", x.slot, len(got))
		}
		if s.ControlledUntil != 700 || !s.Insect() || !s.Fleeting() || !s.Commanded() || !s.SharesInitiative() || !SpokenOrder(s.Source) || CommandFeet(s.Source) != InsectCommandFeet {
			t.Errorf("%+v", s)
		}
	}
	for _, x := range []struct {
		form string
		slot int
	}{{"beetle", 4}, {InsectWasp, 3}, {InsectWasp, 10}} {
		if s, _, err := NewGiantInsect(x.form, testCaster, testCast, x.slot, 9, 17, 0); err == nil {
			t.Errorf("%+v", s)
		}
	}
}

// Poison Jab does 1d6 + 3 plus the spell's level, and 1d4 Poison damage. A Web Bolt does
// 1d10 and the same, and holds its target.
func TestGiantInsectAttacks(t *testing.T) {
	spider, _, err := NewGiantInsect(InsectSpider, testCaster, testCast, 5, 9, 17, 0)
	if err != nil {
		t.Fatal(err)
	}
	dice := sidesDice{}
	r, err := ResolveInsectAttack(spider, InsectJab, 15, IncomingAttack{}, &dice)
	if err != nil || r.Outcome != "hit" || r.Total != 19 || r.Damage != 1+3+5 || r.DamageType != "piercing" || r.Condition != "" || len(r.FoeExtra) != 1 || r.FoeExtra[0].DamageType != "poison" || !slices.Equal(dice, []int{20, 6, 4}) {
		t.Fatalf("%+v with %v: %v", r, dice, err)
	}
	dice = sidesDice{}
	r, err = ResolveInsectAttack(spider, InsectWeb, 15, IncomingAttack{}, &dice)
	if err != nil || r.Damage != 1+3+5 || r.DamageType != "bludgeoning" || r.Condition != InsectWebbed || len(r.FoeExtra) != 0 || !slices.Equal(dice, []int{20, 10}) {
		t.Fatalf("%+v with %v: %v", r, dice, err)
	}
	r, err = ResolveInsectAttack(spider, InsectWeb, 25, IncomingAttack{}, &sidesDice{})
	if err != nil || r.Outcome != "miss" || r.Condition != "" || r.Damage != 0 {
		t.Fatalf("%+v: %v", r, err)
	}
	wasp, _, _ := NewGiantInsect(InsectWasp, testCaster, testCast, 5, 9, 17, 0)
	if r, err := ResolveInsectAttack(wasp, InsectWeb, 15, IncomingAttack{}, &sidesDice{}); err == nil {
		t.Errorf("a wasp's web: %+v", r)
	}
}

// Planar Ally brings a Celestial, an Elemental or a Fiend that serves only until the time
// they agree on.
func TestPlanarAlly(t *testing.T) {
	s, ok := StorySpellByID(PlanarAllySpell)
	if !ok || s.Level != 6 || s.Casting != CastingTenMinutes || s.RangeFeet != 60 || !s.Serves || !s.Lasts() || s.Once || s.Dispelled || s.Span("", 9, false) != 0 || len(spellComponentNeeds[s.ID]) != 0 || ContingencyHolds(s.ID) {
		t.Fatalf("%+v", s)
	}
	var uses []string
	for _, c := range s.Uses(false) {
		uses = append(uses, c.ID)
	}
	if !slices.Equal(uses, []string{StoryBargain, StoryEnd}) || !StoryUse(StoryBargain) || !s.StoryAsks(StoryBargain) || s.StoryAsks(StoryEnd) {
		t.Errorf("offers %v", uses)
	}
	names := AllyNames()
	for name, comes := range map[string]bool{"Couatl": true, "Imp": true, "Fire Elemental": true, "Sprite": false, "Brown Bear": false, "Swarm of Rats": false, "Nobody": false} {
		slug, m, ok := AllyNamed(name)
		if ok != comes || slices.Contains(names, name) != comes || ok && (m.Name != name || slug == "") {
			t.Errorf("%s comes: %v", name, ok)
		}
	}
	for name, kind := range map[string]string{"Couatl": "a Celestial", "Imp": "a Fiend", "Fire Elemental": "an Elemental"} {
		if _, m, _ := AllyNamed(name); AllyKind(m) != kind {
			t.Errorf("%s is %s", name, AllyKind(m))
		}
	}
	bond, err := NewHiredAlly("couatl", testCaster, testCast, 100)
	if err != nil || !bond.Hired() || !bond.Serves() || bond.Bound() || bond.Copied() || bond.SharesInitiative() || !bond.Controls(testCaster, 99) || bond.Controls(testCaster, 100) || !SpokenOrder(bond.Source) || CommandFeet(bond.Source) != ServantCommandFeet {
		t.Errorf("%+v: %v", bond, err)
	}
	if bond, err := NewHiredAlly("couatl", testCaster, testCast, 0); err == nil {
		t.Errorf("an ally for no time: %+v", bond)
	}
	for _, u := range AllyUnits {
		if u.Seconds*u.Most > AllyMaxDays*24*60*60 {
			t.Errorf("%+v", u)
		}
	}
}
