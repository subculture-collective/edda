package engine

import (
	"cmp"
	"context"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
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

// soundsOff ends Hide for a player who has just made a sound louder than a whisper,
// and says so.
func soundsOff(encounter *combat.Encounter) string {
	if encounter == nil || !encounter.EndHide(srd521.HideEndNoise) {
		return ""
	}
	return " The sound gives you away: you are no longer hidden."
}

// seeksHidden has the foe whose turn it is deal with a hidden player. One that
// nothing hides the player from any more finds them at once and then acts as usual.
// Any other takes the Search action, a Wisdom (Perception) check against the
// player's Stealth total, and comes closer when it finds them. It reports whether
// the foe's action went on the search.
func (r *emanationRun) seeksHidden(ctx context.Context, encounter *combat.Encounter) (bool, error) {
	found, seeks := encounter.SeeksPlayer()
	if !found && !seeks {
		return false, nil
	}
	foe, player := encounter.Active(), encounterPlayer(encounter)
	if found {
		encounter.EndHide(srd521.HideEndFound)
		r.areaNotes = append(r.areaNotes, fmt.Sprintf("%s sees %s, who is no longer hidden.", foe.Name, player.Name))
		return false, nil
	}
	check, ok := game.FoeCheck(encounter, foe.ID, "perception", "wis")
	if !ok {
		return false, nil
	}
	check.Disadvantage = player.Worn.Unnoticed != ""
	rolled, err := foeChecks(ctx, r.tx, r.campaignID, encounter, "wisdom", check, player.Hidden.DiscoveryDC, r.dice)
	if err != nil {
		return false, err
	}
	harder := ""
	if check.Disadvantage {
		harder = fmt.Sprintf(" with Disadvantage (%s)", player.Worn.Unnoticed)
	}
	note := fmt.Sprintf("%s searches for %s with its action: Wisdom (Perception) %d%s against DC %d.", foe.Name, player.Name, rolled.Total, harder, rolled.DC)
	if !rolled.Success {
		r.areaNotes = append(r.areaNotes, note+fmt.Sprintf(" It doesn't find %s.", player.Name))
		return true, nil
	}
	encounter.EndHide(srd521.HideEndFound)
	r.areaNotes = append(r.areaNotes, note+fmt.Sprintf(" It finds %s, who is no longer hidden.", player.Name))
	if encounter.Budget.Dazed || encounter.HandStops() || encounter.Space.Behind != nil {
		return true, nil
	}
	r.noteSpeed(encounter)
	var stepErr error
	encounter.OnApproachStep(func() error {
		stepErr = r.stepped(ctx, encounter, srd521.TriggerCreatureEnters)
		return stepErr
	})
	defer encounter.OnApproachStep(nil)
	if _, _, err := encounter.Approach(5); err != nil {
		return false, cmp.Or(stepErr, ErrActionRefresh)
	}
	return true, nil
}
