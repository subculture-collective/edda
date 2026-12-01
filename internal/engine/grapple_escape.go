package engine

import (
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// EscapeReceipt records one Escape action against a grapple (SRD 5.2.1 Rules
// Glossary p. 182). The escape DC comes from the grappler's record and is not
// shown; the check's outcome is.
type EscapeReceipt struct {
	RulesVersion string              `json:"rules_version"`
	Grapple      string              `json:"grapple"`
	Check        srd521.CheckReceipt `json:"check"`
	Escaped      bool                `json:"escaped"`
	SourceIDs    []string            `json:"source_ids"`
}

// escapeSkills maps the two checks an escape allows to their abilities.
var escapeSkills = map[string]string{"athletics": "strength", "acrobatics": "dexterity"}

// resolveEscape rolls the active player's Strength (Athletics) or Dexterity
// (Acrobatics) check against its first grapple's escape DC and ends that
// grapple on a success. The caller has already spent the action.
func resolveEscape(encounter *combat.Encounter, sheet *srd521.CharacterSheet, skill string, dice srd521.Dice) (*EscapeReceipt, error) {
	grapple := encounter.Escapable()
	ability, ok := escapeSkills[skill]
	if grapple == nil || !ok {
		return nil, ErrActionRefresh
	}
	actor := encounter.Active()
	conditions := actor.Conditions.Clone()
	resolution, err := srd521.ResolveCheck(sheet, srd521.Check{Kind: srd521.AbilityCheck, Ability: ability, Skill: skill, Conditions: &conditions, Roller: actor.ID.String(), Sees: encounter.Sees, Raging: encounter.RageOf(actor.ID) != nil}, srd521.Difficulty{Value: grapple.EscapeDC, OutcomeKnown: true}, dice)
	if err != nil {
		return nil, ErrActionRefresh
	}
	r := &EscapeReceipt{RulesVersion: "srd-5.2.1", Grapple: grapple.ID, Check: resolution.PlayerReceipt(), Escaped: resolution.Success(), SourceIDs: []string{"srd-5.2.1:content/rules-glossary/grappled", grapple.Source}}
	if r.Escaped {
		encounter.Escape(grapple.ID)
	}
	return r, nil
}
