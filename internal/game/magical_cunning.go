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

// prepareMagicalCunning previews Magical Cunning on the entitled isolated
// Warlock of the campaign owner: a 1-minute rite that ends by restoring
// expended Pact Magic slots, up to half the maximum rounded up, once per Long
// Rest. An active encounter counts its turns in 6 seconds, so the rite is
// refused there. It rolls and writes nothing.
func prepareMagicalCunning(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent) (*StoredAction, error) {
	p, err := PrepareCharacterAction(ctx, campaign, pc, ActionIntent{ActorID: intent.ActorID, Kind: srd521.AbilityCheck, Ability: "charisma"})
	if err != nil {
		return nil, err
	}
	result := &StoredAction{Preview: p}
	p.Intent = intent
	if !p.Available {
		return result, nil
	}
	p.Available, p.Modifier, p.Targets = false, nil, []ActionTarget{}
	p.Reason = "Magical Cunning needs the isolated Warlock."
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	var envelope struct {
		Build *srd521.Build `json:"srd521"`
	}
	if err != nil || json.Unmarshal(pc.Stats, &envelope) != nil || pc.UserID == uuid.Nil || pc.UserID != campaign.CreatedBy || intent.Ability != "" || intent.Skill != "" || intent.EntryID != "" || intent.SlotLevel != 0 || envelope.Build == nil || envelope.Build.Class != "warlock" || envelope.Build.Features == nil {
		return result, nil
	}
	if reason := srd521.MagicalCunningReason(envelope.Build, sheet); reason != "" {
		p.Reason = reason
		return result, nil
	}
	encounter, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return nil, err
	}
	if encounter != nil && encounter.Status == "active" {
		p.Reason = "Magical Cunning's rite takes 1 minute; finish the encounter first."
		return result, nil
	}
	level := srd521.WarlockLevel(sheet)
	maximum := srd521.PactSlots(level)
	slot := fmt.Sprintf("spell-slot-%d", srd521.PactSlotLevel(level))
	left, _ := resourceOf(sheet, slot)
	master := srd521.HasFeature(sheet, srd521.FeatureEldritchMaster)
	regain := srd521.MagicalCunningRegain(maximum, maximum-left, master)
	limit := "at most half your maximum, rounded up"
	p.CostStatus = "fixture-only"
	p.Costs = []ActionCost{{ResourceID: srd521.FeatureMagicalCunning, Amount: 1}}
	p.SourceIDs = []string{"srd-5.2.1:content/warlock/magical-cunning"}
	if master {
		limit = "Eldritch Master restores every expended slot"
		p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/warlock/eldritch-master")
	}
	p.Options = []string{fmt.Sprintf("Perform a 1-minute esoteric rite: at its end regain %d expended level %d Pact Magic %s (%d of %d remain now; %s). You can't do so again until you finish a Long Rest.", regain, srd521.PactSlotLevel(level), map[bool]string{true: "slot", false: "slots"}[regain == 1], left, maximum, limit)}
	p.Available, p.Reason = true, ""
	return result, nil
}
