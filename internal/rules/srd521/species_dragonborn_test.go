package srd521

import (
	"encoding/json"
	"slices"
	"testing"
)

// speciesAt is a created character's build and what its species puts on a sheet
// at a level, with Constitution 14 and Speed 30.
func speciesAt(t *testing.T, species, lineage, class string, level int) (*Build, *CharacterSheet) {
	t.Helper()
	_, stats := speciesCharacter(t, species, lineage, class)
	var envelope struct {
		Build Build `json:"srd521"`
	}
	if err := json.Unmarshal(stats, &envelope); err != nil {
		t.Fatal(err)
	}
	return &envelope.Build, speciesSheet(t, &envelope.Build, level)
}

func speciesSheet(t *testing.T, b *Build, level int) *CharacterSheet {
	t.Helper()
	stats, err := json.Marshal(map[string]any{"srd521": b})
	if err != nil {
		t.Fatal(err)
	}
	var constitution Ability
	constitution.Modifier.Value = 2
	sheet := &CharacterSheet{Speed: &Value{Value: 30}, Abilities: map[string]Ability{"constitution": constitution}, Resources: []Resource{{ID: "hit-dice", Current: level, Maximum: level}}}
	sheet.Proficiency.Value = 2 + (level-1)/4
	if err := applySpecies(sheet, stats, level); err != nil {
		t.Fatal(err)
	}
	return sheet
}

func TestBreathWeaponNumbers(t *testing.T) {
	for level, want := range map[int]struct{ dice, dc, uses int }{1: {1, 12, 2}, 4: {1, 12, 2}, 5: {2, 13, 3}, 10: {2, 14, 4}, 11: {3, 14, 4}, 16: {3, 15, 5}, 17: {4, 16, 6}, 20: {4, 16, 6}} {
		_, sheet := speciesAt(t, "dragonborn", "red", "fighter", level)
		if dice, dc, uses := BreathWeaponDice(level), BreathWeaponDC(sheet), SpeciesUsesLeft(sheet, TraitDragonbornBreath); dice != want.dice || dc != want.dc || uses != want.uses {
			t.Errorf("level %d: %dd10, DC %d, %d uses, want %+v", level, dice, dc, uses, want)
		}
	}
	for lineage, want := range map[string]string{"black": "acid", "blue": "lightning", "brass": "fire", "bronze": "lightning", "copper": "acid", "gold": "fire", "green": "poison", "red": "fire", "silver": "cold", "white": "cold"} {
		if _, sheet := speciesAt(t, "dragonborn", lineage, "fighter", 1); BreathWeaponType(sheet) != want {
			t.Errorf("%s breathes %q, want %s", lineage, BreathWeaponType(sheet), want)
		}
	}
	for shape, feet := range map[string]int{BreathWeaponCone: 15, BreathWeaponLine: 30} {
		if _, area, ok := BreathArea(shape); !ok || area.SizeFeet != feet || area.Shape != shape || !area.FromCaster || !area.HalfOnSave || area.Ability != "dexterity" {
			t.Errorf("%s: %+v", shape, area)
		}
	}
	if _, _, ok := BreathArea("sphere"); ok {
		t.Error("exhaled a sphere")
	}
}

func TestBreathWeaponUses(t *testing.T) {
	b, sheet := speciesAt(t, "dragonborn", "red", "fighter", 1)
	for range 2 {
		if reason := BreathWeaponReason(b, sheet, 0); reason != "" {
			t.Fatal(reason)
		}
		if err := SpendSpecies(b, 1, TraitDragonbornBreath); err != nil {
			t.Fatal(err)
		}
		sheet = speciesSheet(t, b, 1)
	}
	if BreathWeaponReason(b, sheet, 0) == "" || SpendSpecies(b, 1, TraitDragonbornBreath) == nil {
		t.Fatal("exhaled a third time")
	}
	speciesRecovery(b, sheet, false, true)
	if b.Species.Used[TraitDragonbornBreath] != 2 {
		t.Fatal("a Short Rest restored the breath")
	}
	speciesRecovery(b, sheet, true, true)
	if b.Species.Used[TraitDragonbornBreath] != 0 {
		t.Fatal("a Long Rest did not restore the breath")
	}
	if b, sheet := speciesAt(t, "orc", "", "fighter", 5); BreathWeaponReason(b, sheet, 0) == "" || BreathWeaponType(sheet) != "" || DraconicFlightReason(b, sheet, 0) == "" {
		t.Fatal("an Orc breathes or flies")
	}
}

func TestDraconicFlight(t *testing.T) {
	b, sheet := speciesAt(t, "dragonborn", "gold", "fighter", 4)
	if DraconicFlightReason(b, sheet, 0) == "" {
		t.Fatal("flew at level 4")
	}
	b, sheet = speciesAt(t, "dragonborn", "gold", "fighter", 5)
	r, err := StartDraconicFlight(b, sheet, 5, 1000)
	if err != nil || r.EndsAt != 1600 || r.FlySpeedFeet != 30 {
		t.Fatalf("%+v %v", r, err)
	}
	if err := b.Species.validate(5); err != nil {
		t.Fatal(err)
	}
	if WingsFlyAt(b, sheet, 1599) != 30 || WingsFlyAt(b, sheet, 1600) != 0 {
		t.Fatal("the wings don't last exactly 10 minutes")
	}
	flying := *sheet
	ApplyDraconicFlight(b, &flying, 1599)
	if flying.FlySpeed != 30 || !slices.ContainsFunc(flying.Capabilities, func(c Capability) bool { return c.ID == CapabilityDraconicFlight && !c.Playable }) {
		t.Fatalf("sheet %+v", flying)
	}
	if _, err := StartDraconicFlight(b, sheet, 5, 1100); err == nil {
		t.Fatal("sprouted wings that are out")
	}
	if r, err := EndDraconicFlight(b, 1100); err != nil || r.EndsAt != 0 || r.StartedAt != 1000 || b.Species.FlightUntil != nil {
		t.Fatalf("%+v %v", r, err)
	}
	if _, err := EndDraconicFlight(b, 1100); err == nil {
		t.Fatal("retracted no wings")
	}
	speciesRecovery(b, sheet, false, true)
	if b.Species.Used[TraitDraconicFlight] != 1 {
		t.Fatal("the flight came back without a Long Rest")
	}
	bad := -1
	if (&SpeciesRecord{ID: "dragonborn", Lineage: "gold", FlightUntil: &bad}).validate(5) == nil {
		t.Fatal("accepted wings with a negative end")
	}
	if end := 5; (&SpeciesRecord{ID: "orc", FlightUntil: &end}).validate(5) == nil {
		t.Fatal("accepted an Orc with wings")
	}
}
