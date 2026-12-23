package srd521

import (
	"encoding/json"
	"testing"
)

// faces shows its faces in order.
type goliathDice []int

func (d *goliathDice) Intn(int) int {
	face := (*d)[0]
	*d = (*d)[1:]
	return face - 1
}

// goliath is a confirmed level 1 Goliath Fighter's sheet and build.
func goliath(t *testing.T, ancestry string) (*CharacterSheet, *Build) {
	t.Helper()
	supported, stats := speciesCharacter(t, "goliath", ancestry, "fighter")
	hp := supported.StartingHP()
	sheet, err := Project(stats, 1, hp, hp, 0)
	if err != nil {
		t.Fatal(err)
	}
	var env struct {
		Build *Build `json:"srd521"`
	}
	if err := json.Unmarshal(stats, &env); err != nil {
		t.Fatal(err)
	}
	return sheet, env.Build
}

func TestGiantAncestryBenefits(t *testing.T) {
	for ancestry, want := range map[string]struct {
		id, damageType string
		sides          int
	}{"fire": {TraitFiresBurn, "fire", 10}, "frost": {TraitFrostsChill, "cold", 6}, "hill": {id: TraitHillsTumble}, "cloud": {}, "stone": {}, "storm": {}} {
		sheet, build := goliath(t, ancestry)
		id, name := GiantHitBoon(sheet)
		if id != want.id {
			t.Fatalf("%s: %q", ancestry, id)
		}
		if id == "" {
			continue
		}
		dice, sides, damageType := GiantBoonDamage(id, false)
		critical, _, _ := GiantBoonDamage(id, true)
		if sides != want.sides || damageType != want.damageType || critical != dice*2 {
			t.Fatalf("%s: %d%s %s, critical %d", ancestry, dice, "d", damageType, critical)
		}
		// Proficiency Bonus 2 gives two uses, and no third.
		if SpeciesUsesLeft(sheet, id) != 2 {
			t.Fatalf("%s: %d uses", ancestry, SpeciesUsesLeft(sheet, id))
		}
		if r, err := UseGiantBoon(build, sheet, id, name); err != nil || r.UsesBefore != 2 || r.UsesAfter != 1 || build.Species.Used[id] != 1 {
			t.Fatalf("%s: %+v %v", ancestry, r, err)
		}
		if err := SpendSpecies(build, 1, id); err != nil {
			t.Fatal(err)
		}
		if SpendSpecies(build, 1, id) == nil {
			t.Fatalf("%s: a third use", ancestry)
		}
	}
	// A benefit the Goliath didn't choose has no uses.
	sheet, build := goliath(t, "fire")
	if _, err := UseGiantBoon(build, sheet, TraitFrostsChill, "Frost's Chill"); err == nil {
		t.Fatal("used another ancestry's benefit")
	}
}

func TestStonesEnduranceLowersTheHit(t *testing.T) {
	for _, tc := range []struct{ die, damage, extra, after int }{{7, 9, 0, 0}, {7, 12, 0, 3}, {1, 2, 5, 4}, {12, 3, 4, 0}} {
		sheet, build := goliath(t, "stone")
		con := sheet.Abilities["constitution"]
		con.Modifier.Value = 2
		sheet.Abilities["constitution"] = con
		attack := &AttackReceipt{Outcome: "hit", Damage: tc.damage}
		if tc.extra > 0 {
			attack.FoeExtra = append(attack.FoeExtra, FoeDamage{Damage: tc.extra})
		}
		r, err := ApplyStonesEndurance(build, sheet, attack, &goliathDice{tc.die})
		if err != nil || r.Reduction != tc.die+2 || r.DamageBefore != tc.damage+tc.extra || r.DamageAfter != tc.after || attackDamage(attack) != tc.after {
			t.Errorf("%+v: %+v %v", tc, r, err)
		}
	}
	// The worst roll and modifier heal nothing and add no damage.
	sheet, build := goliath(t, "stone")
	con := sheet.Abilities["constitution"]
	con.Modifier.Value = -3
	sheet.Abilities["constitution"] = con
	if r, err := ApplyStonesEndurance(build, sheet, &AttackReceipt{Outcome: "hit", Damage: 5}, &goliathDice{1}); err != nil || r.Reduction != 0 || r.DamageAfter != 5 {
		t.Errorf("low: %+v %v", r, err)
	}
}

func TestLargeFormOnTheRecord(t *testing.T) {
	sheet, build := goliath(t, "fire")
	if _, err := StartLargeForm(build, sheet, 0); err == nil {
		t.Fatal("Large Form at level 1")
	}
	build.Species.LargeUntil = new(int)
	if build.Species.validate(1) == nil || build.Species.validate(5) != nil {
		t.Fatal("Large Form needs level 5")
	}
	end := 700
	build.Species.LargeUntil = &end
	raw, err := json.Marshal(map[string]any{"srd521": build})
	if err != nil {
		t.Fatal(err)
	}
	if large, until := LargeFormChecks(raw, 699); !large || until != 700 || CurrentSize(raw, 699) != "large" || CurrentSize(raw, 700) == "large" {
		t.Fatalf("large %v until %d", large, until)
	}
	if r, err := EndLargeForm(build, 650); err != nil || build.Species.LargeUntil != nil || r.StartedAt != 100 {
		t.Fatalf("end: %+v %v", r, err)
	}
	if _, err := EndLargeForm(build, 650); err == nil {
		t.Fatal("ended twice")
	}
}
