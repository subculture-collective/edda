package game

import (
	"encoding/json"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

const innateSorcerySource = "srd-5.2.1:content/sorcerer/innate-sorcery"

// prepareInnateSorcery previews activating the isolated Sorcerer's Innate
// Sorcery as a Bonus Action on the player's encounter turn. It rolls nothing
// and starts no concentration.
func prepareInnateSorcery(pc domain.PlayerCharacter, intent ActionIntent, encounter *combat.Encounter, now int, p *ActionPreview) {
	unavailable := func(reason string) { p.Available, p.Reason = false, reason }
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	var envelope struct {
		Build *srd521.Build `json:"srd521"`
	}
	if err != nil || json.Unmarshal(pc.Stats, &envelope) != nil || intent.EntryID != "" || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 {
		unavailable("Innate Sorcery requires the isolated class feature Sorcerer.")
		return
	}
	if reason := srd521.InnateSorceryReason(envelope.Build, sheet, now); reason != "" {
		unavailable(reason)
		return
	}
	if encounter == nil || encounter.Status != "active" || !encounter.Active().Player {
		unavailable("Innate Sorcery requires your active encounter turn.")
		return
	}
	if !encounter.Budget.BonusAction {
		unavailable("Your Bonus Action is already spent this turn.")
		return
	}
	current, maximum := resourceOf(sheet, srd521.FeatureInnateSorcery)
	p.Modifier = nil
	p.Targets = []ActionTarget{}
	p.Costs = []ActionCost{{ResourceID: "bonus-action", Amount: 1}, {ResourceID: srd521.FeatureInnateSorcery, Amount: 1}}
	p.CostStatus = "fixture-only"
	p.SourceIDs = []string{innateSorcerySource}
	p.Options = []string{
		fmt.Sprintf("Innate Sorcery: with a Bonus Action, spend 1 of %d uses (%d of %d remain) and unleash your arcane power for 1 minute, until campaign second %d.", current, current, maximum, now+srd521.InnateSorcerySeconds),
		"It needs no concentration. The Sorcerer spell save DC bonus and Advantage on Sorcerer spell attacks it gives apply to a casting, which is not playable yet. A Long Rest regains both uses.",
	}
}
