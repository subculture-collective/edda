package srd521

import (
	"slices"
	"testing"
)

func TestFighterChoicesRequireExactSavedStyles(t *testing.T) {
	for name, choices := range map[string]*FighterChoices{
		"nil": nil, "no style": {}, "general feat": {Style: "alert"},
		"forged champion":      {Style: "defense", Champion: true},
		"early additional":     {Style: "defense", Champion: true, AdditionalStyle: "archery"},
		"duplicate additional": {Style: "defense", Champion: true, AdditionalStyle: "defense"},
	} {
		t.Run(name, func(t *testing.T) {
			if err := ValidateFighterChoices(choices, 6, ""); err == nil {
				t.Fatal("accepted invalid saved Fighter choices")
			}
		})
	}
	choices := &FighterChoices{Style: "defense", AdditionalStyle: "archery"}
	if err := ValidateFighterChoices(choices, 7, "champion"); err != nil {
		t.Fatal(err)
	}
	if got := FighterStyles(choices, 7, "champion"); !slices.Equal(got, []string{"defense", "archery"}) {
		t.Fatalf("styles: %v", got)
	}
	caps := FighterStyleCapabilities(choices, 7, "champion")
	if len(caps) != 2 || caps[0].ID != featCapabilityID("defense") || caps[1].Label != "Additional Fighting Style: Archery" {
		t.Fatalf("capabilities: %+v", caps)
	}
	if err := ValidateFighterChoices(&FighterChoices{Style: "defense", Replacement: "archery"}, 4, ""); err != nil {
		t.Fatalf("staged replacement: %v", err)
	}
	if err := ValidateFighterChoices(&FighterChoices{Style: "defense", Replacement: "archery"}, 20, ""); err == nil {
		t.Fatal("accepted a Fighter level 20 replacement")
	}
}

func TestFighterStyleAdvanceReplacesOrAddsAtTheCorrectLevel(t *testing.T) {
	for name, tc := range map[string]struct {
		choices *FighterChoices
		from    int
		sub     string
		ok      bool
	}{
		"replace":          {&FighterChoices{Style: "defense", Replacement: "archery"}, 2, "", true},
		"same replacement": {&FighterChoices{Style: "defense", Replacement: "defense"}, 2, "", false},
		"early additional": {&FighterChoices{Style: "defense", Champion: true, AdditionalStyle: "archery"}, 5, "champion", false},
		"additional":       {&FighterChoices{Style: "defense", AdditionalStyle: "archery"}, 6, "champion", true},
		"not Champion":     {&FighterChoices{Style: "defense", AdditionalStyle: "archery"}, 6, "", false},
		"stage Champion":   {&FighterChoices{Style: "defense", Champion: true}, 2, "", true},
	} {
		t.Run(name, func(t *testing.T) {
			err := ValidateFighterStyleAdvance(tc.choices, tc.from, tc.sub)
			if (err == nil) != tc.ok {
				t.Fatalf("error %v, want valid %v", err, tc.ok)
			}
		})
	}
	choices := &FighterChoices{Style: "defense", Replacement: "archery"}
	if err := ApplyFighterStyleAdvance(choices, 4, ""); err != nil {
		t.Fatal(err)
	}
	if choices.Style != "archery" || choices.Replacement != "" {
		t.Fatalf("saved choices: %+v", choices)
	}
}

func TestFighterStyleCapabilitiesGrantOnlyFighterStyleEffects(t *testing.T) {
	choices := &FighterChoices{Style: "archery"}
	fighter := &CharacterSheet{Scope: "fighter-1-features-isolated-fixture", Capabilities: FighterStyleCapabilities(choices, 1, "")}
	if !HasFeat(fighter, "archery") {
		t.Fatal("Fighter Archery style was not recognized")
	}
	forged := &CharacterSheet{Scope: "bard-1-features-isolated-fixture", Capabilities: FighterStyleCapabilities(choices, 1, "")}
	if HasFeat(forged, "archery") {
		t.Fatal("a non-Fighter fixture gained a Fighting Style effect")
	}
}
