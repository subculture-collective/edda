package srd521

import (
	"encoding/json"
	"testing"
)

func TestHumanSkillfulSources(t *testing.T) {
	b := featBuild(t, "fighter", nil)
	// Previously saved Human fixtures do not acquire any new trait.
	if b.FeatSelection.Resourceful() || mustFeatSheet(t, b, 1).Speed != nil {
		t.Fatal("legacy trait")
	}
	b.FeatSelection.Species = ""
	b.FeatSelection.HumanChoice = &HumanChoice{Version: "5.2.1"}
	choices := mustFeatSheet(t, b, 1).CreationChoices
	if len(choices) != 36 {
		t.Fatal(len(choices))
	}
	seen := map[string]bool{}
	for _, choice := range choices {
		f := *b.FeatSelection
		f.HumanChoice = &HumanChoice{Version: "5.2.1"}
		size, err := f.SelectHuman(choice.EntryID)
		if err != nil || seen[choice.EntryID] || !f.Resourceful() {
			t.Fatal(choice.EntryID, err)
		}
		seen[choice.EntryID] = true
		copy := *b
		copy.FeatSelection = &f
		stats, err := json.Marshal(map[string]any{"srd521": copy, SizeKey: size})
		if err != nil {
			t.Fatal(err)
		}
		sheet, err := Project(stats, 1, 12, 12, 0)
		if err != nil || sheet.Size != size || sheet.Speed == nil || sheet.Speed.Value != 30 {
			t.Fatal(choice.EntryID, err)
		}
		grant := f.HumanChoice.Skill
		if grant.Source != SkillFromSpecies || grant.SourceID != "srd-5.2.1:character/choice/human/skillful" || sheet.Skills[grant.ID].Value != sheet.Abilities[skillAbilities[grant.ID]].Modifier.Value+2 {
			t.Fatal(grant)
		}
		if _, err = f.SelectHuman(choice.EntryID); err == nil {
			t.Fatal("reopened size")
		}
		if _, err = featSheet(t, &copy, 1); err == nil {
			t.Fatal("missing size")
		}
		grant.SourceID = "forged"
		if f.humanValid(1, size) {
			t.Fatal("forged provenance")
		}
	}
}
