package srd521

import (
	"encoding/json"
	"fmt"
	"strings"
)

// ToolTasks accepts exact variants and the creation owner's compact IDs.
func ToolTasks(id string) []string {
	l := toolListing(id)
	if l.tool == nil {
		return nil
	}
	var labels []string
	for _, u := range l.tool.Utilize {
		labels = append(labels, fmt.Sprintf("%s (%s DC %d)", strings.ReplaceAll(u.Task, "-", " "), l.tool.Ability, u.DC))
	}
	return labels
}

const toolPrefix = "srd-5.2.1:content/items/"

func toolListing(id string) EquipmentListing {
	if !strings.HasPrefix(id, toolPrefix) {
		switch {
		case strings.Contains(id, "/variant/"):
			id = toolPrefix + id
		case strings.Contains(id, "/"):
			return EquipmentListing{}
		default:
			if l, err := EquipmentListingFor(EquipmentIdentityForSlug(id)); err == nil {
				return l
			}
			id = toolPrefix + "musical-instrument/variant/" + id
		}
	}
	l, _ := EquipmentListingFor(id)
	return l
}

type ToolRoll struct {
	Identity, Name, Task string
	DC                   int
	Check                Check
}

// PrepareToolRoll runs after Project validated the saved build. Grants are
// membership facts, so overlapping sources never add proficiency twice.
// Existing Expertise selections are restricted to skills.
func PrepareToolRoll(id string, n int, stats []byte, sheet *CharacterSheet) *ToolRoll {
	l := toolListing(id)
	if l.tool == nil || n < 1 || n > len(l.tool.Utilize) || sheet == nil {
		return nil
	}
	if readBuild(stats) == nil {
		return nil
	}
	key := strings.TrimSuffix(strings.TrimPrefix(l.Identity, toolPrefix), "/variant/standard")
	conditions, err := DecodeConditions(stats)
	if err != nil {
		return nil
	}
	u := l.tool.Utilize[n-1]
	return &ToolRoll{l.Identity, l.Name, u.Task, u.DC, Check{Kind: AbilityCheck, Tool: key, trainedTool: toolProficient(l, stats), Ability: l.tool.Ability, Conditions: &conditions}}
}

// toolProficient reports a character proficient with a listed tool.
func toolProficient(l EquipmentListing, stats []byte) bool {
	var state struct {
		Build    *Build `json:"srd521"`
		Creation struct {
			Tool string `json:"tool"`
		} `json:"srd521_creation"`
	}
	if json.Unmarshal(stats, &state) != nil || state.Build == nil {
		return false
	}
	b := state.Build
	key := strings.TrimSuffix(strings.TrimPrefix(l.Identity, toolPrefix), "/variant/standard")
	matches := func(x string) bool { return x != "" && toolListing(x).Identity == l.Identity }
	trained := matches(state.Creation.Tool) || toolNameKey(state.Creation.Tool) == toolNameKey(l.Name)
	// The original Soldier handoff calls the dice variant "Dice Set".
	if state.Creation.Tool == "Dice Set" && key == "gaming-set/variant/dice" {
		trained = true
	}
	for _, tool := range b.traits().tools {
		trained = trained || matches(tool)
	}
	for _, s := range b.Classes {
		for _, tool := range s.Gained {
			trained = trained || matches(tool)
		}
	}
	if m := b.Multiclass; m != nil && m.Enter.Class == "bard" && len(m.Classes) > 1 && m.Classes[1].Class == "bard" {
		trained = trained || matches(m.Enter.Instrument)
	}
	grants := func(gs []CreationGrant) {
		for _, g := range gs {
			if g.Kind == "tool" && matches(g.ID) {
				trained = true
			}
		}
	}
	if c := b.CreationChoices; c != nil {
		trained = trained || matches(c.Tool)
		grants(c.Grants)
	}
	if f := b.FeatSelection; f != nil {
		if c := f.BackgroundChoice; c != nil {
			grants(c.Grants)
		} else if bg, ok := originBackgrounds[f.Background]; ok {
			trained = trained || matches(bg.tool)
		}
	}
	// A family-only Skilled record does not identify an instrument
	// or gaming set. Do not promote it to every variant.
	for _, feat := range savedFeats(b) {
		for _, p := range feat.Proficiencies {
			trained = trained || matches(p)
		}
	}
	return trained
}
