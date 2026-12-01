package game

import (
	"encoding/json"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

const rageSource = "srd-5.2.1:content/barbarian/rage"

// prepareRage previews entering or extending the isolated Barbarian's Rage
// with a Bonus Action on the player's encounter turn. It rolls nothing.
func prepareRage(pc domain.PlayerCharacter, intent ActionIntent, encounter *combat.Encounter, p *ActionPreview) {
	unavailable := func(reason string) { p.Available, p.Reason = false, reason }
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	var envelope struct {
		Build *srd521.Build `json:"srd521"`
	}
	if err != nil || json.Unmarshal(pc.Stats, &envelope) != nil || !srd521.HasFeature(sheet, srd521.FeatureRage) || intent.EntryID != "" || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 {
		unavailable("Rage requires the isolated class feature Barbarian.")
		return
	}
	if encounter == nil || encounter.Status != "active" || !encounter.Active().Player {
		unavailable("Rage requires your active encounter turn.")
		return
	}
	if !encounter.Budget.BonusAction {
		unavailable("Your Bonus Action is already spent this turn.")
		return
	}
	p.Modifier = nil
	p.Costs = []ActionCost{{ResourceID: "bonus-action", Amount: 1}}
	p.SourceIDs = []string{rageSource}
	p.CostStatus = "fixture-only"
	if r := encounter.PlayerRage(); r != nil {
		if reason := r.ExtendReason(encounter.Round); reason != "" {
			unavailable(reason)
			return
		}
		p.Options = []string{fmt.Sprintf("Extend your Rage with a Bonus Action. It then lasts until the end of your next turn (round %d). No Rage use is spent.", encounter.Round+1)}
		return
	}
	if reason := srd521.RageEntryReason(envelope.Build, sheet); reason != "" {
		unavailable(reason)
		return
	}
	current, _ := srd521.RageUses(sheet)
	p.Costs = append(p.Costs, ActionCost{ResourceID: srd521.FeatureRage, Amount: 1})
	p.Options = []string{
		fmt.Sprintf("Enter a Rage with a Bonus Action and spend 1 of %d Rage uses. It lasts until the end of your next turn (round %d).", current, encounter.Round+1),
		"On your next turn, extend it by taking a Bonus Action; otherwise it ends when that turn ends. It ends early if you have the Incapacitated condition, and it lasts at most 10 minutes.",
		"Edda does not apply Rage's damage resistance, Rage Damage or Strength Advantage yet, and no rest recovers a use.",
	}
}
