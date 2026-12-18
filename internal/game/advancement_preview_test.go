package game

import (
	"encoding/json"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

func TestClericAdvancementPreview(t *testing.T) {
	campaign, pc := previewFixture(t)
	pc.MaxHP, pc.Experience = 10, 300
	build := srd521.Build{
		Class: "cleric", Armor: "none", HitDice: 1, Skills: []string{"history", "insight"},
		Abilities: map[string]int{"strength": 10, "dexterity": 12, "constitution": 14, "intelligence": 10, "wisdom": 16, "charisma": 12},
		Features:  &srd521.FeatureFixture{Profile: srd521.FeatureFixtureProfile, Entitled: true, ArmorClass: 14, DivineOrder: srd521.DivineOrderProtector},
		Casting:   &srd521.CastingBuild{SpellCohort: &srd521.SpellCohortFixture{Profile: srd521.ClericCastProfile, Entitled: true, Spells: []string{"guidance", "mending", "sacred-flame", "bane", "command", "detect-magic", "guiding-bolt"}}},
	}
	stats, err := json.Marshal(map[string]any{"srd521": build})
	if err != nil {
		t.Fatal(err)
	}
	pc.Stats = stats
	intent := ActionIntent{ActorID: pc.ID, Kind: srd521.AdvanceLevel, EntryID: "fixed+learn-spell/healing-word"}
	preview := func(i ActionIntent) *ActionPreview {
		t.Helper()
		action, err := prepareAdvancement(t.Context(), campaign, pc, i)
		if err != nil {
			t.Fatal(err)
		}
		return action.Preview
	}
	if p := preview(intent); !p.Available || len(p.Options) != 2 || !strings.Contains(p.Options[0], "Cleric 1 to 2") || !strings.Contains(p.Options[1], "5 + Constitution") {
		t.Fatalf("bad level 2 preview %v", p)
	}
	for name, change := range map[string]func(*ActionIntent){
		"quantity":      func(i *ActionIntent) { i.Quantity = 1 },
		"tender":        func(i *ActionIntent) { i.Coins = &srd521.CoinTender{} },
		"load":          func(i *ActionIntent) { i.Load = &LoadSelection{} },
		"craft":         func(i *ActionIntent) { i.Craft = &CraftSelection{} },
		"missing spell": func(i *ActionIntent) { i.EntryID = "fixed" },
		"foreign actor": func(i *ActionIntent) { i.ActorID = campaign.ID },
	} {
		t.Run(name, func(t *testing.T) {
			invalid := intent
			change(&invalid)
			if p := preview(invalid); p.Available || p.Reason == "" || len(p.Options) > 0 || len(p.SourceIDs) > 0 {
				t.Fatalf("invalid advancement returned options or sources: %+v", p)
			}
		})
	}
}
