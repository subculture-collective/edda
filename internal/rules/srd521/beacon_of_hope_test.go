package srd521

import (
	"slices"
	"testing"
)

func TestBeaconOfHope(t *testing.T) {
	spell, ok := CohortSpellByID(BeaconOfHopeSpell)
	if !ok || spell.Level != 3 || spell.Casting != CastingAction || spell.Concentration != 60 || spell.RangeFeet != 30 || !spell.Somatic || spell.MaterialText != "" {
		t.Fatalf("contract: %+v", spell)
	}

	for name, tc := range map[string]struct {
		live  bool
		check Check
		want  bool
	}{
		"Wisdom save":      {true, Check{Kind: SavingThrow, Ability: "wisdom"}, true},
		"Dexterity save":   {true, Check{Kind: SavingThrow, Ability: "dexterity"}, false},
		"Wisdom check":     {true, Check{Kind: AbilityCheck, Ability: "wisdom", Skill: "perception"}, false},
		"attack roll":      {true, Check{Kind: MartialAttack, Ability: "wisdom"}, false},
		"not under Beacon": {false, Check{Kind: SavingThrow, Ability: "wisdom"}, false},
	} {
		if got := BeaconOfHopeAppliesTo(tc.live, tc.check); got != tc.want {
			t.Errorf("%s: %v", name, got)
		}
	}

	// 2d8 + 3 from a level 1 Cure Wounds is 19; a low roll stays low without
	// the spell, and the modifier is the healer's own.
	if _, total, err := CureWoundsRoll(1, 3, BeaconDice(true, &faceDice{})); err != nil || total != 19 {
		t.Fatalf("maximum: %d %v", total, err)
	}
	if _, total, err := CureWoundsRoll(1, 3, BeaconDice(false, &faceDice{faces: []int{1, 2}})); err != nil || total != 6 {
		t.Fatalf("rolled: %d %v", total, err)
	}
	if _, total, err := CureWoundsRoll(1, 1, BeaconDice(true, &faceDice{})); err != nil || total != 17 {
		t.Fatalf("healer's modifier: %d %v", total, err)
	}

	// A Ranger's Tireless grants Temporary Hit Points, which are not healing.
	f := rangerBuild(t, 10)
	f.build.Abilities["wisdom"] = 16
	sheet := f.sheet()
	sheet.BeaconOfHope = true
	if pool, _, _, err := UseTireless(&f.build, sheet, nil, 50, &faceDice{faces: []int{2}}); err != nil || pool.Amount != 5 {
		t.Fatalf("Temporary Hit Points: %+v %v", pool, err)
	}
}

func TestBeaconOfHopeSecondWindAndDeathSaves(t *testing.T) {
	f, sheet := fighterSheet(t, 4, 10, nil)
	sheet.BeaconOfHope = true
	dice := &zeroFaces{}
	r, err := UseSecondWind(&f.build, sheet, dice)
	if err != nil || r.Die != 10 || r.Healing != 14 {
		t.Fatalf("Second Wind: %+v %v", r, err)
	}

	save, err := ResolveChampionDeathSave(&CharacterSheet{BeaconOfHope: true}, DeathSaves{}, 20, "", "", &faceDice{faces: []int{3, 14}})
	if err != nil || save.Die != 14 || save.DeathSaveMode != "advantage" || !slices.Equal(save.AdvantageFrom, []string{BeaconOfHopeAdvantage}) ||
		save.Outcome != "success" || !slices.Contains(save.SourceIDs, SourceID(BeaconOfHopeSpell)) {
		t.Fatalf("death save: %+v %v", save, err)
	}
	// Without the spell one die is rolled.
	plain := &faceDice{faces: []int{3, 14}}
	save, err = ResolveChampionDeathSave(&CharacterSheet{}, DeathSaves{}, 20, "", "", plain)
	if err != nil || save.Die != 3 || save.DeathSaveMode != "" || len(plain.faces) != 1 {
		t.Fatalf("plain death save: %+v %v", save, err)
	}
}

func TestBeaconOfHopeConcentration(t *testing.T) {
	c := &Concentration{ID: "cast", Spell: BeaconOfHopeSpell, StartedAt: 10, ExpiresAt: 70, RecipientIDs: []string{"a", "b"}}
	if !validCohortConcentration(c) {
		t.Fatal("two recipients refused")
	}
	for name, mutate := range map[string]func(*Concentration){
		"no recipient": func(c *Concentration) { c.RecipientIDs = nil },
		"a choice":     func(c *Concentration) { c.Choice = "hope" },
		"two minutes":  func(c *Concentration) { c.ExpiresAt = 130 },
	} {
		bad := *c
		mutate(&bad)
		if validCohortConcentration(&bad) {
			t.Errorf("%s accepted", name)
		}
	}
}
