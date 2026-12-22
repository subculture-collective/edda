package world

import (
	"fmt"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// RulesChoices selects a catalogue build; it cannot grant custom mechanics.
// Choices makes a level 1 character of any class. Without it, the fixed Human
// Soldier Fighter and Human Acolyte Cleric are the only builds.
type RulesChoices struct {
	Origin     string `json:"origin"`
	Class      string `json:"class"`
	Background string `json:"background"`
	// Equipment is the Human Cleric's class starting equipment package, "a" or
	// "b"; empty takes package b.
	Equipment string                         `json:"equipment,omitempty"`
	Warlock   *srd521.WarlockStartingChoices `json:"warlock,omitempty"`
	Choices   *srd521.StartingChoices        `json:"choices,omitempty"`
}

// ValidateRulesCharacter is shared by guided creation, interview and persistence.
// Existing guided clients can identify the fixed build through concept/background.
func ValidateRulesCharacter(p *CharacterProfile) (*srd521.SupportedBuild, error) {
	if p == nil {
		return nil, domain.ErrCharacterNameRequired
	}
	if err := domain.ValidateCharacterName(p.Name); err != nil {
		return nil, err
	}
	if c := p.RulesChoices; c != nil && c.Choices != nil {
		choices := *c.Choices
		if choices.Species == "" {
			choices.Species = srd521.SpeciesID(c.Origin)
		}
		if c.Origin == "" || choices.Species != srd521.SpeciesID(c.Origin) || c.Equipment != "" || c.Warlock != nil {
			return nil, fmt.Errorf("choose one species and one set of class choices, then confirm equipment on the sheet")
		}
		if !strings.EqualFold(p.Concept, c.Origin+" "+c.Class) || p.Background != c.Background {
			return nil, fmt.Errorf("structured rules choices must match the displayed concept and background")
		}
		return srd521.SupportedBuildForChoices(c.Class, c.Background, choices)
	}
	if c := p.RulesChoices; c != nil && c.Warlock != nil {
		if c.Origin != "Human" || c.Class != "Warlock" || c.Background != "Soldier" || c.Equipment != "" {
			return nil, fmt.Errorf("choose native Human Soldier Warlock options, then confirm equipment on the sheet")
		}
		return srd521.SupportedWarlockBuildForChoices(p.Concept, p.Background, *c.Warlock)
	}
	build, err := srd521.SupportedBuildForConcept(p.Concept, p.Background)
	if err != nil {
		return nil, err
	}
	if c := p.RulesChoices; c != nil {
		selected, err := srd521.SupportedBuildForConcept(c.Origin+" "+c.Class, c.Background)
		if err != nil {
			return nil, err
		}
		if selected.Class != build.Class {
			return nil, fmt.Errorf("structured rules choices must match the displayed concept and background")
		}
		if err := build.ChooseEquipment(c.Equipment); err != nil {
			return nil, err
		}
	}
	return build, nil
}
