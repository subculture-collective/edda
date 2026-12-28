package game

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

func TestFocusMaterialBoundary(t *testing.T) {
	b := &srd521.Build{Class: "warlock", Features: &srd521.FeatureFixture{}, Casting: &srd521.CastingBuild{}}
	spell, _, _ := srd521.ParseCohortEntry("hex:strength")
	if !materialReplaced(b, spell, "strength") || !focusServes(b, spell, "strength") {
		t.Fatal("Hex Material should accept the class focus")
	}
	// Keep the same entitled spell identity to isolate each material guard.
	for _, need := range []struct {
		text string
		cost bool
	}{
		{text: "a priced but reusable pearl", cost: true},
		{text: "incense, consumed"},
		{},
	} {
		s := spell
		s.MaterialText, s.Costly = need.text, need.cost
		if materialReplaced(b, s, "strength") {
			t.Fatalf("Orb admitted unsupported component: %+v", need)
		}
	}
}

func TestMaterialReason(t *testing.T) {
	hex, _, _ := srd521.ParseCohortEntry("hex:strength")
	for class, want := range map[string]string{
		"bard": "carry a Musical Instrument or a Component Pouch first.", "paladin": "carry a Holy Symbol or a Component Pouch first.",
		"druid": "hold your Druidic Focus or carry a Component Pouch first.", "fighter": "its Material component: carry a Component Pouch first.",
	} {
		b := &srd521.Build{Class: class, Features: &srd521.FeatureFixture{}, Casting: &srd521.CastingBuild{}}
		if got := materialReason(b, hex, "strength"); !strings.HasSuffix(got, want) {
			t.Errorf("%s: %q", class, got)
		}
	}
}

func TestOwnsGear(t *testing.T) {
	for stats, want := range map[string]bool{
		`{"srd521_creation":{"pending_class":"bard"}}`: true, `{"srd521_creation":{"equipment_package":"b"}}`: true,
		`{"srd521_creation":{"origin":"Human"}}`: false, `{}`: false, `[`: false,
	} {
		if ownsGear([]byte(stats)) != want {
			t.Errorf("%s: not %t", stats, want)
		}
	}
}
