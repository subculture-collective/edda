package srd521

import (
	"slices"
	"testing"
)

// TestWizardPrintedCantripsAreAnExecutableCompleteRoster keeps the finite
// decision #332 level-zero roster attached to its printed Wizard list record.
// It deliberately proves only the isolated spell resolvers below. It does not
// make Wizard creation, general play, or the catalogue itself available.
func TestWizardPrintedCantripsAreAnExecutableCompleteRoster(t *testing.T) {
	t.Parallel()
	want := map[string]struct {
		name, school, casting string
		concentration         bool
	}{
		"acid-splash":      {"Acid Splash", "evocation", "action", false},
		"chill-touch":      {"Chill Touch", "necromancy", "action", false},
		"dancing-lights":   {"Dancing Lights", "illusion", "action", true},
		"elementalism":     {"Elementalism", "transmutation", "action", false},
		"fire-bolt":        {"Fire Bolt", "evocation", "action", false},
		"light":            {"Light", "evocation", "action", false},
		"mage-hand":        {"Mage Hand", "conjuration", "action", false},
		"mending":          {"Mending", "transmutation", "1-minute", false},
		"message":          {"Message", "transmutation", "action", false},
		"minor-illusion":   {"Minor Illusion", "illusion", "action", false},
		"poison-spray":     {"Poison Spray", "necromancy", "action", false},
		"prestidigitation": {"Prestidigitation", "transmutation", "action", false},
		"ray-of-frost":     {"Ray of Frost", "evocation", "action", false},
		"shocking-grasp":   {"Shocking Grasp", "evocation", "action", false},
		"true-strike":      {"True Strike", "divination", "action", false},
	}
	gotIDs := map[string]bool{}
	for _, listed := range WizardSpellList() {
		if listed.Level == 0 {
			gotIDs[listed.ID] = true
		}
	}
	if len(gotIDs) != len(want) {
		t.Fatalf("level-zero Wizard roster has %d entries, want %d: %v", len(gotIDs), len(want), gotIDs)
	}
	for id := range want {
		if !gotIDs[id] {
			t.Fatalf("missing level-zero Wizard spell %q", id)
		}
	}
	for id, expected := range want {
		t.Run(id, func(t *testing.T) {
			listed, ok := WizardListSpell(id)
			if !ok || listed.Name != expected.name || listed.Level != 0 || listed.School != expected.school || listed.CastingTime != expected.casting || listed.Ritual || listed.Concentration != expected.concentration || listed.Material || listed.Page != 79 {
				t.Fatalf("printed Wizard cantrip = %+v", listed)
			}
			// Light has a dedicated carried-object action outside the cohort.
			if id == LightSpell {
				build, sheet := casterBuild(t)
				result, err := CastLight(build, sheet, "object", "Torch", "blue", "cast", 100)
				if err != nil || result.After == nil || !result.After.Active(3699) || result.After.Active(3700) || result.After.BrightFeet != 20 || result.After.DimFeet != 20 {
					t.Fatalf("carried Light = %+v, %v", result, err)
				}
				return
			}
			spell, executable := CohortSpellByID(id)
			if !executable || spell.ID != id || spell.Level != 0 {
				t.Fatalf("%s has no isolated executable cohort resolver: %+v", id, spell)
			}
		})
	}
}

// TestWizardCantripSplitResolversHaveConcreteChoices prevents the aggregate
// qualification from treating one generic cast path as proof for a source's
// separately listed output. Each slice must keep its own typed resolver.
func TestWizardCantripSplitResolversHaveConcreteChoices(t *testing.T) {
	t.Parallel()
	has := func(choices []SpellChoice, ids ...string) bool {
		for _, id := range ids {
			if !slices.ContainsFunc(choices, func(choice SpellChoice) bool { return choice.ID == id }) {
				return false
			}
		}
		return true
	}
	for _, id := range []string{ElementalismAir, ElementalismEarth, ElementalismFire, ElementalismWater} {
		if outcome, ok := ElementalismOutcome(id); !ok || outcome == "" {
			t.Fatalf("Elementalism output %q = %q, %t", id, outcome, ok)
		}
	}
	if got := wave2Choices(ElementalismSpell); !has(got, ElementalismAir, ElementalismEarth, ElementalismFire, ElementalismWater) {
		t.Fatalf("Elementalism choices = %+v", got)
	}
	if got := arcaneWave3Choices(DancingLightsSpell); !has(got, "lights", "form", DancingLightsMove) {
		t.Fatalf("Dancing Lights choices = %+v", got)
	}
	if got := arcaneWave3Choices(MageHandSpell); !has(got, MageHandManifest, MageHandUse, MageHandControl) {
		t.Fatalf("Mage Hand choices = %+v", got)
	}
	if got := arcaneWave3Choices(MinorIllusionSpell); !has(got, MinorIllusionSound, MinorIllusionImage) {
		t.Fatalf("Minor Illusion choices = %+v", got)
	}
	prestidigitation := map[string]struct {
		lasting bool
		seconds int
	}{
		PrestiSensory:  {seconds: 0},
		PrestiLight:    {seconds: 0},
		PrestiSnuff:    {seconds: 0},
		PrestiClean:    {seconds: 0},
		PrestiSoil:     {seconds: 0},
		PrestiChill:    {lasting: true, seconds: PrestidigitationHour},
		PrestiWarm:     {lasting: true, seconds: PrestidigitationHour},
		PrestiFlavor:   {lasting: true, seconds: PrestidigitationHour},
		PrestiMarkSign: {lasting: true, seconds: PrestidigitationHour},
		PrestiTrinket:  {lasting: true, seconds: PrestidigitationTurn},
		PrestiImage:    {lasting: true, seconds: PrestidigitationTurn},
	}
	for id, expected := range prestidigitation {
		if outcome, lasting, seconds, ok := PrestidigitationOutcome(id); !ok || outcome == "" || lasting != expected.lasting || seconds != expected.seconds {
			t.Fatalf("Prestidigitation %q = %q, %t, %d, %t", id, outcome, lasting, seconds, ok)
		}
	}
	if got := arcaneWave3Choices(PrestidigitationSpell); !has(got, PrestiSensory, PrestiLight, PrestiSnuff, PrestiClean, PrestiSoil, PrestiChill, PrestiWarm, PrestiFlavor, PrestiMarkSign, PrestiTrinket, PrestiImage) {
		t.Fatalf("Prestidigitation choices = %+v", got)
	}
	if TrueStrikeRadiantDice(4) != 0 || TrueStrikeRadiantDice(5) != 1 || TrueStrikeRadiantDice(11) != 2 || TrueStrikeRadiantDice(17) != 3 {
		t.Fatal("True Strike lacks its source-bound weapon resolver")
	}
}
