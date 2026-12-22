package srd521

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// HumanChoice is a server-supplied, isolated SRD 5.2.1 Human choice
// (PDF p. 86). Legacy species labels never activate these traits.
// Size lives only in SizeKey, and Versatile uses the existing feat owner.
type HumanChoice struct {
	Version string         `json:"version"`
	Skill   *CreationGrant `json:"skill,omitempty"`
}

const humanSource = subclassCatalogue + "origin/human"

func skillful(skill string) CreationGrant {
	return CreationGrant{"skill", skill, SkillFromSpecies, subclassCatalogue + "choice/human/skillful"}
}

func (f *FeatSelectionFixture) humanValid(level int, size string) bool {
	h := f.HumanChoice
	if h == nil {
		return true
	}
	if h.Version != "5.2.1" {
		return false
	}
	if h.Skill == nil {
		return level == 1 && f.Species == "" && size == "" && !slices.ContainsFunc(f.Feats, func(g SelectedFeat) bool { return g.Grant != "background" })
	}
	_, ok := skillAbilities[h.Skill.ID]
	return f.Species == "human" && (size == "small" || size == "medium") && ok && *h.Skill == skillful(h.Skill.ID)
}

func humanChoices() []CreationChoice {
	var out []CreationChoice
	for _, size := range []string{"small", "medium"} {
		for _, skill := range slices.Sorted(maps.Keys(skillAbilities)) {
			out = append(out, CreationChoice{Kind: ChooseOrigin, EntryID: "human/" + size + "/" + skill, Label: humanSummary(size, skill)})
		}
	}
	return out
}

func humanSummary(size, skill string) string {
	return fmt.Sprintf("%s Human (Humanoid), Speed 30 feet. Skillful: %s. Choose one Origin feat with Versatile.", proficiencyName(size), proficiencyName(skill))
}

// SelectHuman records only the fixed skill source and opens Versatile.
// The caller persists the returned size in the same transaction.
func (f *FeatSelectionFixture) SelectHuman(entry string) (string, error) {
	parts := strings.Split(entry, "/")
	if f == nil || !f.Entitled || f.Profile != FeatSelectionFixtureProfile || f.HumanChoice == nil || !f.humanValid(1, "") || len(parts) != 3 || parts[0] != "human" || (parts[1] != "small" && parts[1] != "medium") || !isSkilledSkill(parts[2]) || (f.BackgroundChoice != nil && f.BackgroundChoice.Entry == "") {
		return "", fmt.Errorf("unavailable Human choice")
	}
	g := skillful(parts[2])
	f.HumanChoice.Skill = &g
	f.Species = "human"
	return parts[1], nil
}

func (f *FeatSelectionFixture) Resourceful() bool {
	return f != nil && f.Profile == FeatSelectionFixtureProfile && f.Entitled && f.Species == "human" && f.HumanChoice != nil && f.HumanChoice.Version == "5.2.1" && f.HumanChoice.Skill != nil
}

// HasResourceful reports a Human whose finished Long Rest grants Heroic
// Inspiration: a character guided creation made, or the isolated Human record.
func HasResourceful(stats []byte) bool {
	var saved struct {
		Build Build `json:"srd521"`
	}
	if json.Unmarshal(stats, &saved) != nil {
		return false
	}
	return saved.Build.FeatSelection.Resourceful() || SpeciesNamed(stats) == speciesHuman
}

// These menu entries are ordinary Long Rests. The second requests that
// only the overflow gain go to the server-declared party member.
const (
	ResourcefulRest   = "resourceful-rest"
	ResourcefulShare  = "resourceful-share"
	ResourcefulSource = "srd-5.2.1:mechanic/species/human/resourceful"
)
