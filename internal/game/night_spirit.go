package game

import (
	"context"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
)

// prepareNightSpirit previews Merge with Shadows, the Boon of the Night
// Spirit's Bonus Action. It reads the trusted light at the player's own space
// and writes nothing. A refusal names the rule, never the light that was or
// wasn't ruled.
func prepareNightSpirit(ctx context.Context, database statedb.DBTX, pc domain.PlayerCharacter, intent ActionIntent, encounter *combat.Encounter, now int, p *ActionPreview) error {
	unavailable := func(reason string) error { p.Available, p.Reason = false, reason; return nil }
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || intent.EntryID != "" || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 {
		return unavailable("Merge with Shadows requires the Boon of the Night Spirit.")
	}
	if encounter == nil || encounter.Status != "active" || !encounter.Active().Player {
		return unavailable("Merge with Shadows requires your active encounter turn.")
	}
	light, ruled, err := PlayerLight(ctx, database, pc.CampaignID, pc.ID, pc.Stats, pc.CurrentLocationID, now)
	if err != nil {
		return err
	}
	if reason := srd521.MergeWithShadowsReason(sheet, light, ruled, encounter.MergedWithShadows()); reason != "" {
		return unavailable(reason)
	}
	if !encounter.Budget.BonusAction {
		return unavailable("Your Bonus Action is already spent this turn.")
	}
	p.Modifier, p.Targets, p.CostStatus = nil, []ActionTarget{}, "fixture-only"
	p.Costs = []ActionCost{{ResourceID: "bonus-action", Amount: 1}}
	p.SourceIDs = []string{"srd-5.2.1:content/feats/boon-of-the-night-spirit"}
	p.Options = []string{fmt.Sprintf("Merge with Shadows: with a Bonus Action in Dim Light or Darkness, you have the Invisible condition. It ends immediately after you take another action, Bonus Action or Reaction; moving doesn't end it. Shadowy Form also gives you Resistance to every damage type except Psychic and Radiant while your space is in Dim Light or Darkness.")}
	return nil
}
