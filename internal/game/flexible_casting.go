package game

import (
	"context"
	"encoding/json"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

const fontOfMagicSourceID = "srd-5.2.1:character/feature/sorcerer/font-of-magic"

// prepareFlexibleCasting previews one Font of Magic conversion of the isolated
// Sorcerer, named by the intent's slot level. Expending a slot for points
// takes no action, so no encounter budget is read. Creating a slot takes the
// Sorcerer's Bonus Action on its own turn in an active encounter. Neither is a
// cast. It rolls and writes nothing.
func prepareFlexibleCasting(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent) (*StoredAction, error) {
	p, err := PrepareCharacterAction(ctx, campaign, pc, ActionIntent{ActorID: intent.ActorID, Kind: srd521.AbilityCheck, Ability: "wisdom"})
	if err != nil {
		return nil, err
	}
	result := &StoredAction{Preview: p}
	p.Intent = intent
	if !p.Available {
		return result, nil
	}
	p.Available, p.Modifier, p.Targets = false, nil, []ActionTarget{}
	p.Reason = "Flexible Casting requires the isolated class feature Sorcerer."
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	var envelope struct {
		Build *srd521.Build `json:"srd521"`
	}
	if err != nil || json.Unmarshal(pc.Stats, &envelope) != nil || pc.UserID == uuid.Nil || pc.UserID != campaign.CreatedBy || intent.Ability != "" || intent.Skill != "" || intent.EntryID != "" || envelope.Build == nil {
		return result, nil
	}
	if reason := srd521.FlexibleCastingReason(envelope.Build, sheet, intent.Kind, intent.SlotLevel); reason != "" {
		p.Reason = reason
		return result, nil
	}
	points, maximum := resourceOf(sheet, srd521.ResourceSorceryPoints)
	slots := srd521.CastSlotsLeft(sheet, intent.SlotLevel)
	p.CostStatus = "fixture-only"
	p.SourceIDs = []string{fontOfMagicSourceID}
	if intent.Kind == srd521.FlexibleToPoints {
		gain := min(intent.SlotLevel, maximum-points)
		p.Costs = []ActionCost{{ResourceID: fmt.Sprintf("spell-slot-%d", intent.SlotLevel), Amount: 1}}
		p.Options = []string{fmt.Sprintf("Expend 1 level %d spell slot (%d remain) with no action: gain %d Sorcery Points (%d of %d now), never above the maximum. This is not casting, so it does not use your one slot cast per turn.", intent.SlotLevel, slots, gain, points, maximum)}
		p.Available, p.Reason = true, ""
		return result, nil
	}
	encounter, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return nil, err
	}
	if encounter != nil && encounter.Status == "active" {
		switch {
		case encounter.Reaction != nil && encounter.Reaction.Pending != nil:
			p.Reason = "Choose or decline the pending reaction before continuing."
			return result, nil
		case !encounter.Active().Player || encounter.Active().ID != pc.ID:
			p.Reason = "Creating a spell slot needs your own encounter turn."
			return result, nil
		case !encounter.Budget.BonusAction:
			p.Reason = "Your Bonus Action is already spent this turn."
			return result, nil
		}
		result.Encounter = encounter
	}
	cost, _ := srd521.CreatedSlotCost(intent.SlotLevel)
	p.Costs = []ActionCost{{ResourceID: "bonus-action", Amount: 1}, {ResourceID: srd521.ResourceSorceryPoints, Amount: cost}}
	p.Options = []string{fmt.Sprintf("With a Bonus Action, spend %d of your %d Sorcery Points to create one level %d spell slot (%d of that level now). A created slot vanishes when you finish a Long Rest.", cost, points, intent.SlotLevel, slots)}
	p.Available, p.Reason = true, ""
	return result, nil
}
