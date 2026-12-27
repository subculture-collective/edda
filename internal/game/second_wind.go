package game

import (
	"encoding/json"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

const secondWindSource = "srd-5.2.1:content/fighter/second-wind"

// prepareSecondWind previews a Fighter's Second Wind as a Bonus
// Action on the player's encounter turn. It rolls nothing.
func prepareSecondWind(pc domain.PlayerCharacter, intent ActionIntent, encounter *combat.Encounter, p *ActionPreview) {
	unavailable := func(reason string) { p.Available, p.Reason = false, reason }
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	var envelope struct {
		Build *srd521.Build `json:"srd521"`
	}
	if err != nil || json.Unmarshal(pc.Stats, &envelope) != nil || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 {
		unavailable("Second Wind requires a Fighter.")
		return
	}
	direction, shift, ok := srd521.ParseTacticalShiftEntry(intent.EntryID)
	if !ok || (shift > 0 && !srd521.HasFeature(sheet, srd521.FeatureTacticalShift)) {
		unavailable("Tactical Shift requires a Fighter of level 5 or higher.")
		return
	}
	if reason := srd521.SecondWindReason(envelope.Build, sheet); reason != "" {
		unavailable(reason)
		return
	}
	if reason := sheet.NoHealing(); reason != "" && shift == 0 {
		unavailable(reason)
		return
	}
	if encounter == nil || encounter.Status != "active" || !encounter.Active().Player {
		unavailable("Second Wind requires your active encounter turn.")
		return
	}
	if !encounter.Budget.BonusAction {
		unavailable("Your Bonus Action is already spent this turn.")
		return
	}
	current, maximum := srd521.SecondWindUsesLeft(sheet)
	level := srd521.LevelIn(sheet, "fighter")
	p.Modifier = nil
	p.Costs = []ActionCost{{ResourceID: "bonus-action", Amount: 1}, {ResourceID: srd521.FeatureSecondWind, Amount: 1}}
	p.SourceIDs = []string{secondWindSource}
	p.CostStatus = "fixture-only"
	p.Options = []string{
		fmt.Sprintf("Spend your Bonus Action and 1 of %d Second Wind uses (%d of %d remain): regain 1d10 + %d Hit Points, up to your maximum of %d.", current, current, maximum, level, sheet.MaxHP.Value),
		"A Short Rest regains one use; a Long Rest regains all of them.",
	}
	if reason := sheet.NoHealing(); reason != "" {
		p.Options[0] = fmt.Sprintf("Spend your Bonus Action and 1 of %d Second Wind uses (%d of %d remain) for the Tactical Shift alone. %s", current, current, maximum, reason)
	}
	if encounter.Gathered() && shift > 0 {
		unavailable("Tactical Shift moves you only in a fight.")
		return
	}
	if shift > 0 {
		turn := *encounter
		turn.Actors = append([]combat.EncounterActor(nil), encounter.Actors...)
		if err := turn.FreeMove(shiftKinds[direction], shift, "Tactical Shift"); err != nil {
			unavailable(err.Error())
			return
		}
		p.Options = append(p.Options, fmt.Sprintf("Tactical Shift: move %d feet %s your foe (the distance becomes %d feet) without provoking Opportunity Attacks. It spends none of your movement.", shift, direction, *turn.Space.DistanceFeet))
		p.SourceIDs = append(p.SourceIDs, srd521.TacticalShiftSource)
	} else if srd521.HasFeature(sheet, srd521.FeatureTacticalShift) && !encounter.Gathered() {
		p.Options = append(p.Options, "Tactical Shift is declined: you don't move. Choose a Tactical Shift entry to move up to half your Speed with this Second Wind.")
	}
}

// shiftKinds maps a Tactical Shift direction to its encounter move.
var shiftKinds = map[string]string{srd521.TacticalShiftToward: combat.EncounterApproach, srd521.TacticalShiftAway: combat.EncounterRetreat}
