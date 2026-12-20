package world

import (
	"fmt"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// RulesChoices selects a fixed catalogue build; it cannot grant custom mechanics.
type RulesChoices struct {
	Origin     string `json:"origin"`
	Class      string `json:"class"`
	Background string `json:"background"`
	// Equipment is the Human Cleric's class starting equipment package, "a" or
	// "b"; empty takes package b.
	Equipment string                         `json:"equipment,omitempty"`
	Warlock   *srd521.WarlockStartingChoices `json:"warlock,omitempty"`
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
