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

// IsWildResurgence reports one of the Druid's no-action conversions between
// Wild Shape uses and spell slots (wild_resurgence.go in the rules).
func IsWildResurgence(kind string) bool {
	return kind == srd521.WildResurgenceUse || kind == srd521.WildResurgenceSlot || kind == srd521.NatureMagicianUse
}

// prepareWildResurgence previews Wild Resurgence or Nature Magician on the
// entitled isolated Druid of the campaign owner. The conversion takes no
// action and is not a cast. Expending a slot for a use is limited to once on
// each of the Druid's own turns, so in an active encounter it needs that turn
// and its marker. It rolls and writes nothing.
func prepareWildResurgence(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent) (*StoredAction, error) {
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
	p.Reason = "Wild Resurgence and Nature Magician need the isolated Druid."
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	var envelope struct {
		Build *srd521.Build `json:"srd521"`
	}
	if err != nil || json.Unmarshal(pc.Stats, &envelope) != nil || pc.UserID == uuid.Nil || pc.UserID != campaign.CreatedBy || intent.Ability != "" || intent.Skill != "" || intent.EntryID != "" || envelope.Build == nil || envelope.Build.Class != "druid" || envelope.Build.Features == nil {
		return result, nil
	}
	build := envelope.Build
	uses, _ := resourceOf(sheet, srd521.FeatureWildShape)
	p.CostStatus = "fixture-only"
	switch intent.Kind {
	case srd521.WildResurgenceUse:
		if reason := srd521.WildResurgenceUseReason(build, sheet, intent.SlotLevel); reason != "" {
			p.Reason = reason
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
				p.Reason = "Wild Resurgence works on your own encounter turn."
				return result, nil
			case encounter.Budget.ResurgenceUsed:
				p.Reason = "You already used Wild Resurgence this turn."
				return result, nil
			}
			result.Encounter = encounter
		}
		slots, slotMaximum := resourceOf(sheet, fmt.Sprintf("spell-slot-%d", intent.SlotLevel))
		p.Costs = []ActionCost{{ResourceID: fmt.Sprintf("spell-slot-%d", intent.SlotLevel), Amount: 1}}
		p.SourceIDs = []string{"srd-5.2.1:content/druid/wild-resurgence"}
		p.Options = []string{fmt.Sprintf("With no Wild Shape use left, expend 1 level %d spell slot (%d of %d remain; a created slot goes first) with no action: regain 1 Wild Shape use. Once on each of your turns; this is not casting, so it does not use your one slot cast per turn.", intent.SlotLevel, slots, slotMaximum)}
	case srd521.WildResurgenceSlot:
		if reason := srd521.WildResurgenceSlotReason(build, sheet, intent.SlotLevel); reason != "" {
			p.Reason = reason
			return result, nil
		}
		p.Costs = []ActionCost{{ResourceID: srd521.FeatureWildShape, Amount: 1}}
		p.SourceIDs = []string{"srd-5.2.1:content/druid/wild-resurgence"}
		p.Options = []string{fmt.Sprintf("Expend 1 Wild Shape use (%d remain) with no action: gain one level 1 spell slot. You can't do so again until you finish a Long Rest, which also takes the slot away if you have not spent it.", uses)}
	case srd521.NatureMagicianUse:
		if reason := srd521.NatureMagicianReason(build, sheet, intent.SlotLevel); reason != "" {
			p.Reason = reason
			return result, nil
		}
		n := intent.SlotLevel / srd521.SpellLevelsPerUse
		p.Costs = []ActionCost{{ResourceID: srd521.FeatureWildShape, Amount: n}}
		p.SourceIDs = []string{"srd-5.2.1:content/druid/archdruid"}
		p.Options = []string{fmt.Sprintf("Convert %d of your %d unexpended Wild Shape uses (2 spell levels each) with no action into one level %d spell slot. You can't do so again until you finish a Long Rest, which also takes the slot away if you have not spent it.", n, uses, intent.SlotLevel)}
	default:
		return result, nil
	}
	p.Available, p.Reason = true, ""
	return result, nil
}
