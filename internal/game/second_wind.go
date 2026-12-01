package game

import (
	"encoding/json"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

const secondWindSource = "srd-5.2.1:content/fighter/second-wind"

// prepareSecondWind previews the isolated Fighter's Second Wind as a Bonus
// Action on the player's encounter turn. It rolls nothing.
func prepareSecondWind(pc domain.PlayerCharacter, intent ActionIntent, encounter *combat.Encounter, p *ActionPreview) {
	unavailable := func(reason string) { p.Available, p.Reason = false, reason }
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	var envelope struct {
		Build *srd521.Build `json:"srd521"`
	}
	if err != nil || json.Unmarshal(pc.Stats, &envelope) != nil || intent.EntryID != "" || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 {
		unavailable("Second Wind requires the isolated class feature Fighter.")
		return
	}
	if reason := srd521.SecondWindReason(envelope.Build, sheet); reason != "" {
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
	_, level := resourceOf(sheet, "hit-dice")
	p.Modifier = nil
	p.Costs = []ActionCost{{ResourceID: "bonus-action", Amount: 1}, {ResourceID: srd521.FeatureSecondWind, Amount: 1}}
	p.SourceIDs = []string{secondWindSource}
	p.CostStatus = "fixture-only"
	p.Options = []string{
		fmt.Sprintf("Spend your Bonus Action and 1 of %d Second Wind uses (%d of %d remain): regain 1d10 + %d Hit Points, up to your maximum of %d.", current, current, maximum, level, sheet.MaxHP.Value),
		"A Short Rest regains one use; a Long Rest regains all of them.",
	}
}
