package srd521

import (
	"strings"
	"testing"
)

// #926: Prayer of Healing's Short Rest benefit recovers one expended Channel
// Divinity use, not all of them, and moves no clock and no last rest.
func TestPrayerRestBenefitRecoversOneChannelUse(t *testing.T) {
	f := resourceBuild(t, "paladin", 11, 16)
	f.build.Features.ChannelDivinitySpent = 3
	f.build.Features.LayOnHandsSpent = 5
	sheet := f.sheet()
	last := f.build.Features.LastLongRest
	benefit, ok := ApplyPrayerRestBenefit(&f.build, sheet, "cast-1", 1000)
	if !ok || f.build.Features.ChannelDivinitySpent != 2 {
		t.Fatalf("benefit: %+v %v spent %d", benefit, ok, f.build.Features.ChannelDivinitySpent)
	}
	if len(benefit.Recovered) != 1 || benefit.Recovered[0].ID != FeatureChannelDivinity || benefit.Recovered[0].Before != 0 || benefit.Recovered[0].After != 1 || !strings.Contains(benefit.Text, "Short Rest") {
		t.Fatalf("recovered: %+v", benefit)
	}
	// A Short Rest does not refill Lay On Hands, and no rest was finished.
	if f.build.Features.LayOnHandsSpent != 5 || (last == nil) != (f.build.Features.LastLongRest == nil) {
		t.Fatalf("other state moved: %+v", f.build.Features)
	}
	// Used again it recovers the next one, never all of them at once.
	if _, ok := ApplyPrayerRestBenefit(&f.build, sheet, "cast-2", 2000); !ok || f.build.Features.ChannelDivinitySpent != 1 {
		t.Fatalf("second: %d", f.build.Features.ChannelDivinitySpent)
	}
}

func TestPrayerRestBenefitNeedsAnExpendedUseAndAQualifiedOwner(t *testing.T) {
	f := resourceBuild(t, "paladin", 11, 16)
	sheet := f.sheet()
	if _, ok := ApplyPrayerRestBenefit(&f.build, sheet, "cast", 10); ok {
		t.Error("benefit with nothing spent")
	}
	f.build.Features.ChannelDivinitySpent = 2
	for name, call := range map[string]func() bool{
		"no cast identity": func() bool { _, ok := ApplyPrayerRestBenefit(&f.build, sheet, "", 10); return ok },
		"negative clock":   func() bool { _, ok := ApplyPrayerRestBenefit(&f.build, sheet, "cast", -1); return ok },
		"no build":         func() bool { _, ok := ApplyPrayerRestBenefit(nil, sheet, "cast", 10); return ok },
		"no sheet":         func() bool { _, ok := ApplyPrayerRestBenefit(&f.build, nil, "cast", 10); return ok },
		"not a fixture":    func() bool { _, ok := ApplyPrayerRestBenefit(&f.build, &CharacterSheet{}, "cast", 10); return ok },
		"no features":      func() bool { _, ok := ApplyPrayerRestBenefit(&Build{}, sheet, "cast", 10); return ok },
	} {
		if call() {
			t.Errorf("%s: gave a benefit", name)
		}
	}
	if f.build.Features.ChannelDivinitySpent != 2 {
		t.Fatalf("a refused call recovered a use: %d", f.build.Features.ChannelDivinitySpent)
	}
}
