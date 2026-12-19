package srd521

import (
	"slices"
	"testing"

	"github.com/google/uuid"
)

func TestSummonDragonChoiceBindsTwoIndependentTypes(t *testing.T) {
	choices := SummonDragonChoices()
	if len(choices) != 25 {
		t.Fatalf("choices = %d, want 25", len(choices))
	}
	seen := map[string]bool{}
	for _, choice := range choices {
		resistance, breath, ok := SummonDragonChoice(choice.ID)
		if !ok || resistance == "" || breath == "" || seen[choice.ID] {
			t.Fatalf("choice = %q, %q, %q, %t", choice.ID, resistance, breath, ok)
		}
		seen[choice.ID] = true
	}
	for _, invalid := range []string{"cold", "cold-thunder", "thunder-cold", "cold-cold-cold"} {
		if _, _, ok := SummonDragonChoice(invalid); ok {
			t.Fatalf("accepted %q", invalid)
		}
	}
	if !(CohortSpell{ID: SummonDragonSpell}).ChoiceRequired() {
		t.Fatal("Summon Dragon must require a resistance and breath choice")
	}
}

func TestDraconicManifestHasItsStatBlockDefenses(t *testing.T) {
	trueValue := true
	manifest := DraconicManifest{
		Cast:        uuid.New(),
		Caster:      uuid.New(),
		Placement:   DragonPlacement{SanctumCube: SanctumCube{Location: uuid.New(), Point: uuid.New(), Corner: []int{0, 0, 0}, Side: 10}, Distance: dragonInt(60), Visible: &trueValue, ClearPath: &trueValue, Unoccupied: &trueValue},
		Slot:        5,
		StartedAt:   100,
		ExpiresAt:   100 + SummonDragonSeconds,
		PB:          4,
		Resistance:  "cold",
		Breath:      "fire",
		AttackBonus: 7,
		SaveDC:      15,
	}
	stat, err := manifest.Record()
	if err != nil || !slices.Equal(stat.Resistances, DraconicSpiritDamageTypes) || len(stat.ConditionImmunities) != 3 || stat.Senses.Special["blindsight"] != 30 || stat.Senses.Special["darkvision"] != 60 || stat.Senses.PassivePerception != 12 || len(stat.Languages) != 2 {
		t.Fatalf("record = %+v, %v", stat, err)
	}
	concentration := &Concentration{ID: manifest.Cast.String(), Spell: SummonDragonSpell, StartedAt: manifest.StartedAt, ExpiresAt: manifest.ExpiresAt}
	if source := manifest.CasterResistance(concentration, 101); source == nil || source.DamageType != "cold" || source.Origin != SourceID(SummonDragonSpell) {
		t.Fatalf("caster resistance = %+v", source)
	}
	for _, changed := range []func(*Concentration){
		func(c *Concentration) { c.Spell = "fly" },
		func(c *Concentration) { c.ID = uuid.NewString() },
		func(c *Concentration) { c.ExpiresAt-- },
	} {
		c := *concentration
		changed(&c)
		if manifest.CasterResistance(&c, 101) != nil {
			t.Fatal("stale concentration granted resistance")
		}
	}
	if manifest.CasterResistance(concentration, manifest.ExpiresAt) != nil {
		t.Fatal("expired concentration granted resistance")
	}
	legacy := manifest
	legacy.Resistance, legacy.Breath, legacy.AttackBonus, legacy.SaveDC = "", "", 0, 0
	if stat, err := legacy.Record(); err != nil || len(stat.Resistances) != 0 || len(stat.ConditionImmunities) != 0 {
		t.Fatalf("legacy record = %+v, %v", stat, err)
	}
}

func TestBriefDraconicManifestDoesNotNeedConcentration(t *testing.T) {
	trueValue := true
	manifest := DraconicManifest{
		Cast: uuid.New(), Caster: uuid.New(),
		Placement: DragonPlacement{SanctumCube: SanctumCube{Location: uuid.New(), Point: uuid.New(), Corner: []int{0, 0, 0}, Side: 10}, Distance: dragonInt(30), Visible: &trueValue, ClearPath: &trueValue, Unoccupied: &trueValue},
		Slot:      5, StartedAt: 100, ExpiresAt: 100 + DragonCompanionSeconds, PB: 4,
		Resistance: "cold", Breath: "fire", AttackBonus: 7, SaveDC: 15, NonConcentrating: true,
	}
	if _, err := manifest.Record(); err != nil {
		t.Fatalf("brief manifestation: %v", err)
	}
	if source := manifest.CasterResistance(nil, 101); source == nil || source.DamageType != "cold" {
		t.Fatalf("brief resistance = %+v", source)
	}
	if manifest.CasterResistance(nil, manifest.ExpiresAt) != nil {
		t.Fatal("expired brief manifestation granted resistance")
	}
	manifest.ExpiresAt++
	if _, err := manifest.Record(); err == nil {
		t.Fatal("brief manifestation accepted a duration other than one minute")
	}
}

func TestDraconicSpiritSensesAndLanguages(t *testing.T) {
	if !DraconicSpiritUnderstands("Elvish", []string{"Common", "Elvish"}) || DraconicSpiritSpeaks("Elvish") {
		t.Fatal("spirit should understand, but not speak, the caster's Elvish")
	}
	if !DraconicSpiritUnderstands("Draconic", nil) || !DraconicSpiritSpeaks("Draconic") || DraconicSpiritUnderstands("Infernal", []string{"Elvish"}) {
		t.Fatal("language boundaries are wrong")
	}
}

func dragonInt(n int) *int { return &n }
