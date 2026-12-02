package engine

import (
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// HideReceipt records one Hide action (SRD 5.2.1 Rules Glossary p. 183). The
// DC to find the creature is its check total, so it is shown only when the
// check succeeded.
type HideReceipt struct {
	RulesVersion string              `json:"rules_version"`
	Kind         string              `json:"kind"`
	Check        srd521.CheckReceipt `json:"check"`
	Hidden       bool                `json:"hidden"`
	DiscoveryDC  int                 `json:"discovery_dc,omitempty"`
	// RollChoice is the feature the player chose on the failed check.
	RollChoice *srd521.RollChoiceReceipt `json:"roll_choice,omitempty"`
	SourceIDs  []string                  `json:"source_ids"`
}

// resolveHide rolls the active player's DC 15 Dexterity (Stealth) check. On
// 15 or more the player has the Invisible condition from Hide and its check
// total is the DC to find it; on 14 or less nothing changes. The scene is
// checked again here, so a stale preview is refused. The caller has already
// spent the action.
func resolveHide(encounter *combat.Encounter, sheet *srd521.CharacterSheet, dice srd521.Dice) (*HideReceipt, error) {
	if encounter == nil || encounter.Status != "active" || encounter.HideReason() != "" {
		return nil, ErrActionRefresh
	}
	actor := encounter.Active()
	conditions := actor.Conditions.Clone()
	check := srd521.Check{Kind: srd521.AbilityCheck, Ability: "dexterity", Skill: "stealth", Conditions: &conditions, Roller: actor.ID.String(), Sees: encounter.Sees, Raging: encounter.RageOf(actor.ID) != nil}
	resolution, err := srd521.ResolveCheck(sheet, check, srd521.Difficulty{Value: srd521.HideDC, PlayerKnown: true, OutcomeKnown: true}, dice)
	if err != nil {
		return nil, ErrActionRefresh
	}
	rolled := resolution.PlayerReceipt()
	receipt := &HideReceipt{RulesVersion: "srd-5.2.1", Kind: "hide", Check: rolled, SourceIDs: []string{srd521.HideSource}}
	if resolution.Success() && srd521.HideSucceeds(rolled.Total) {
		if !encounter.StartHide(rolled.Total) {
			return nil, ErrActionRefresh
		}
		receipt.Hidden, receipt.DiscoveryDC = true, rolled.Total
	}
	return receipt, nil
}

func (r *HideReceipt) narrative() string {
	if r.Hidden {
		return fmt.Sprintf("Hide: Dexterity (Stealth) %d against DC %d succeeds. You have the Invisible condition; finding you takes a check of %d or more. It ends if you make a sound louder than a whisper, an enemy finds you, you make an attack roll or you cast a spell with a Verbal component.", r.Check.Total, srd521.HideDC, r.DiscoveryDC)
	}
	return fmt.Sprintf("Hide: Dexterity (Stealth) %d against DC %d fails. You are not hidden.", r.Check.Total, srd521.HideDC)
}
