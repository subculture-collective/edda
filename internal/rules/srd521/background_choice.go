package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// BackgroundChoice exists only on explicitly entitled feat fixtures. A blank
// entry opens the first-level choice. A recorded entry never opens again.
type BackgroundChoice struct {
	Campaign *CampaignBackground `json:"campaign,omitempty"`
	Version  string              `json:"version"`
	Entry    string              `json:"entry,omitempty"`
	Grants   []CreationGrant     `json:"grants,omitempty"`
}

func backgroundEntry(entry string) (BackgroundPackage, bool) {
	parts := strings.Split(entry, "/")
	if len(parts) < 3 || len(parts) > 4 || parts[0] != "background" || (len(parts) == 4 && parts[3] == "") {
		return BackgroundPackage{}, false
	}
	set := ""
	if len(parts) == 4 {
		set = parts[3]
	}
	return ResolveBackgroundPackage(parts[1], parts[2], set)
}

func (p BackgroundPackage) summary() string {
	tool := p.Proficiencies[2].ID
	switch tool {
	case "calligraphers-supplies":
		tool = "Calligrapher's Supplies"
	case "thieves-tools":
		tool = "Thieves' Tools"
	default:
		tool = "Gaming Set (" + proficiencyName(strings.TrimPrefix(tool, "gaming-set/variant/")) + ")"
	}
	featID, list, _ := strings.Cut(p.Feat, "/")
	feat := proficiencyName(featID)
	if list != "" {
		feat += " (" + proficiencyName(list) + ")"
	}
	return fmt.Sprintf("%s %s: %s. Proficiencies: %s, %s, %s. Feat: %s.", proficiencyName(p.Background), strings.ToUpper(p.Equipment.ID), p.Equipment.Summary(), proficiencyName(p.Proficiencies[0].ID), proficiencyName(p.Proficiencies[1].ID), tool, feat)
}

func backgroundChoices() []CreationChoice {
	var choices []CreationChoice
	for _, name := range []string{"acolyte", "criminal", "sage", "soldier"} {
		sets := []string{""}
		if name == "soldier" {
			sets = []string{"/dice", "/dragonchess", "/playing-cards", "/three-dragon-ante"}
		}
		for _, set := range sets {
			for _, option := range []string{"a", "b"} {
				entry := "background/" + name + "/" + option + set
				if pack, ok := backgroundEntry(entry); ok {
					choices = append(choices, CreationChoice{Kind: ChooseOrigin, EntryID: entry, Label: pack.summary()})
				}
			}
		}
	}
	return choices
}

func (f *FeatSelectionFixture) backgroundValid(level int) bool {
	c := f.BackgroundChoice
	if c == nil {
		return true
	}
	if c.Version != "5.2.1" {
		return false
	}
	if a := c.Campaign; a != nil {
		if a.Assignment.Background != "" || len(a.Assignment.Increases) != 0 {
			return false
		}
		if c.Entry == "" {
			if a.Version != "" || a.Definition != nil {
				return false
			}
		} else {
			p, _, _, err := a.resolve(c.Entry)
			if err != nil || f.Background != "campaign" || !slices.Equal(c.Grants, p.Proficiencies) {
				return false
			}
			if len(f.Feats) == 0 {
				return p.Feat == "magic-initiate" || p.Feat == "skilled"
			}
			return f.Feats[0].Grant == "background" && f.Feats[0].Feat == p.Feat
		}
	}
	if c.Entry == "" {
		return level == 1 && f.Background == "" && len(c.Grants) == 0 && len(f.Feats) == 0
	}
	p, ok := backgroundEntry(c.Entry)
	if !ok || f.Background != p.Background || !slices.Equal(c.Grants, p.Proficiencies) {
		return false
	}
	id, list, _ := strings.Cut(p.Feat, "/")
	if len(f.Feats) == 0 {
		return list != ""
	}
	first := f.Feats[0]
	return first.Grant == "background" && first.Feat == id && (list == "" || first.Spells != nil && first.Spells.List == list)
}

// SelectBackground binds the source and the inventory to the same decision.
// Magic Initiate remains an open fixed grant until its nested choices are made.
func (f *FeatSelectionFixture) SelectBackground(entry string) (EquipmentPackage, error) {
	p, ok := backgroundEntry(entry)
	if !ok || f == nil || !f.Entitled || f.Profile != FeatSelectionFixtureProfile || f.BackgroundChoice == nil || f.BackgroundChoice.Campaign != nil || f.BackgroundChoice.Entry != "" || !f.backgroundValid(1) {
		return EquipmentPackage{}, fmt.Errorf("background unavailable")
	}
	f.Background = p.Background
	f.BackgroundChoice.Entry = entry
	f.BackgroundChoice.Grants = p.Proficiencies
	if !strings.Contains(p.Feat, "/") {
		f.Feats = []SelectedFeat{{Grant: "background", Feat: p.Feat}}
	}
	return p.Equipment, nil
}
