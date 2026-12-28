package engine

import (
	"strings"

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
	// RollChoice is the feature the player chose on the failed check.
	RollChoice *srd521.RollChoiceReceipt `json:"roll_choice,omitempty"`
	SourceIDs  []string                  `json:"source_ids"`
}

// escapeSkills maps the two checks an escape allows to their abilities.
var escapeSkills = map[string]string{"athletics": "strength", "acrobatics": "dexterity"}

// resolveEscape rolls the active player's Strength (Athletics) or Dexterity
// (Acrobatics) check against its first grapple's escape DC and ends that
// grapple on a success. A web's or Entangle's Restrained condition takes Athletics only,
// against the caster's spell save DC, and that of rubble or ice against the DC they
// have. Freedom of Movement escapes a nonmagical restraint with no check. The caller has
// already spent the action, or the 5 feet of movement.
// A raging Barbarian with Primal Knowledge may name Strength for the
// Acrobatics check.
func resolveEscape(encounter *combat.Encounter, sheet *srd521.CharacterSheet, skill, chosen string, freed *srd521.ConditionInstance, dice srd521.Dice) (*EscapeReceipt, error) {
	if skill == srd521.FreeEscapeSkill {
		if freed == nil {
			return nil, ErrActionRefresh
		}
		return &EscapeReceipt{RulesVersion: "srd-5.2.1", Grapple: freed.ID, Escaped: true, SourceIDs: []string{"srd-5.2.1:content/spells/freedom-of-movement", freed.Source}}, nil
	}
	grapple, dc, glossary, ok := escapeDifficulty(encounter, skill)
	ability := escapeSkills[skill]
	if !ok {
		return nil, ErrActionRefresh
	}
	actor := encounter.Active()
	conditions := actor.Conditions.Clone()
	check := srd521.Check{Kind: srd521.AbilityCheck, Ability: ability, Skill: skill, Conditions: &conditions, Roller: actor.ID.String(), Sees: encounter.Sees, Raging: encounter.RageOf(actor.ID) != nil, EndsGrapple: glossary == "grappled"}
	if chosen != "" {
		if check.Ability = chosen; !srd521.PrimalKnowledgeApplies(sheet, check) {
			return nil, ErrActionRefresh
		}
	}
	resolution, err := srd521.ResolveCheck(sheet, check, srd521.Difficulty{Value: dc, OutcomeKnown: true}, dice)
	if err != nil {
		return nil, ErrActionRefresh
	}
	r := &EscapeReceipt{RulesVersion: "srd-5.2.1", Grapple: grapple.ID, Check: resolution.PlayerReceipt(), Escaped: resolution.Success(), SourceIDs: []string{"srd-5.2.1:content/rules-glossary/" + glossary, grapple.Source}}
	if r.Escaped {
		encounter.Escape(grapple.ID)
	}
	return r, nil
}

// escapeNarrative tells how the check against what holds the player went.
func escapeNarrative(held string, escaped bool) string {
	for _, spell := range []string{srd521.WebSpell, srd521.EntangleSpell, srd521.BlackTentaclesSpell} {
		if what := srd521.ZoneHoldName(spell); strings.HasPrefix(held, srd521.ZoneHold(spell, "").ID) {
			if escaped {
				return "Escape attempt: you break free of the " + what + "."
			}
			return "Escape attempt: you are still Restrained by the " + what + "."
		}
	}
	switch {
	case srd521.IsGearHold(held) && escaped:
		return "Escape attempt: you get free."
	case srd521.IsGearHold(held):
		return "Escape attempt: you are still held."
	case strings.HasPrefix(held, srd521.EscapableInstancePrefix(srd521.RubbleSource)):
		if escaped {
			return "Escape attempt: you dig yourself out of the rubble."
		}
		return "Escape attempt: you are still buried in the rubble."
	case strings.HasPrefix(held, srd521.EscapableInstancePrefix(srd521.IceSource)):
		if escaped {
			return "Escape attempt: you break out of the ice."
		}
		return "Escape attempt: you are still trapped in the ice."
	case escaped:
		return "Escape attempt: you escape the grapple."
	}
	return "Escape attempt: you are still Grappled."
}

// escapeDifficulty is the player's first escapable grapple, its escape DC for
// the named skill and its glossary entry. ok is false when the skill can't
// escape it.
func escapeDifficulty(encounter *combat.Encounter, skill string) (grapple *srd521.ConditionInstance, dc int, glossary string, ok bool) {
	grapple = encounter.Escapable()
	if _, known := escapeSkills[skill]; grapple == nil || !known {
		return nil, 0, "", false
	}
	if srd521.HeldGear(*grapple) != "" {
		way, ok := srd521.EscapeWith(*grapple, skill)
		return grapple, way.DC, "restrained", ok
	}
	dc, glossary = grapple.EscapeDC, "grappled"
	if dc := srd521.TrappedDC(*grapple); dc > 0 {
		return grapple, dc, "restrained", skill == "athletics"
	}
	if srd521.EscapableSpellSource(grapple.Source) {
		z := encounter.Zone
		if skill != "athletics" || z == nil || grapple.ID != srd521.EscapableInstancePrefix(grapple.Source)+z.CastID || z.DC < 1 {
			return nil, 0, "", false
		}
		dc, glossary = z.DC, "restrained"
	}
	return grapple, dc, glossary, true
}
