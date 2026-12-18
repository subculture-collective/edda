package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// prepareCountercharm exposes only a bounded, server-declared failed-save
// trigger. The declaration is intentionally fixture-only: arbitrary clients
// cannot name an effect, target, DC, modifier or distance.
func prepareCountercharm(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent) (*StoredAction, error) {
	p, err := PrepareCharacterAction(ctx, campaign, pc, ActionIntent{ActorID: intent.ActorID, Kind: srd521.AbilityCheck, Ability: "charisma"})
	if err != nil {
		return nil, err
	}
	result := &StoredAction{Preview: p}
	p.Intent, p.Available, p.Modifier, p.Targets = intent, false, nil, []ActionTarget{}
	p.Reason = "No Countercharm trigger waits for your Reaction."
	if pc.UserID == uuid.Nil || pc.UserID != campaign.CreatedBy || intent.EntryID != "" || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 {
		return result, nil
	}
	pending, err := srd521.DecodePendingCountercharm(pc.Stats)
	if err != nil || pending == nil {
		if err != nil {
			p.Reason = err.Error()
		}
		return result, nil
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || !slices.ContainsFunc(sheet.Capabilities, func(c srd521.Capability) bool { return c.ID == srd521.FeatureCountercharm && c.Playable }) {
		return result, nil
	}
	encounter, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return nil, err
	}
	trigger, _, ok := CountercharmSave(encounter, pc.ID, pending)
	if !ok {
		return result, nil
	}
	encoded, err := json.Marshal([]any{p.ExpectedRevision, pending, encounter})
	if err != nil {
		return nil, err
	}
	p.ExpectedRevision = fmt.Sprintf("countercharm-v1:%x", sha256.Sum256(encoded))
	p.Options = []string{fmt.Sprintf("%s failed a %s saving throw against an effect that applies %s. Spend your Reaction to reroll it with Advantage (two fresh d20s; keep the higher).", trigger.Creature, pending.Ability, pending.Condition)}
	p.SourceIDs = []string{"srd-5.2.1:content/bard/countercharm", "srd-5.2.1:content/d20-tests/advantage-disadvantage", "srd-5.2.1:content/rules-glossary/" + pending.Condition}
	p.Costs, p.CostStatus, p.Available, p.Reason = []ActionCost{{ResourceID: "reaction", Amount: 1}}, "once", true, ""
	result.Encounter = encounter
	return result, nil
}

// CountercharmSave binds a failed save to the current encounter. Preparation
// and confirmation use the same actor, range and Reaction checks. The source
// and its creator stay private even when the replacement save fails.
func CountercharmSave(encounter *combat.Encounter, bard uuid.UUID, pending *srd521.PendingCountercharm) (srd521.CountercharmTrigger, uuid.UUID, bool) {
	var trigger srd521.CountercharmTrigger
	if pending == nil || encounter == nil || encounter.Status != "active" || encounter.ID.String() != pending.EncounterID || encounter.Reaction == nil || !encounter.Reaction.Available || encounter.Reaction.Pending != nil || encounter.Active().ID != bard || encounter.Active().IsIncapacitated() {
		return trigger, uuid.Nil, false
	}
	creator, err := uuid.Parse(pending.Creator)
	if err != nil || creator == uuid.Nil {
		return trigger, uuid.Nil, false
	}
	id, err := uuid.Parse(pending.TargetID)
	if err != nil || id == uuid.Nil {
		return trigger, uuid.Nil, false
	}
	i := slices.IndexFunc(encounter.Actors, func(a combat.EncounterActor) bool { return a.ID == id })
	if i < 0 {
		return trigger, uuid.Nil, false
	}
	target := encounter.Actors[i]
	distance := 0
	if id != bard {
		distance = encounter.DistanceTo(id)
		if target.Hidden != nil || distance < 0 || distance > srd521.CountercharmRangeFeet {
			return trigger, uuid.Nil, false
		}
	}
	trigger = srd521.CountercharmTrigger{Creature: target.Name, DistanceFeet: distance, Condition: pending.Condition,
		Failed: pending.Die+pending.Modifier < pending.DC, Modifier: pending.Modifier, DC: pending.DC, ReactionAvailable: true}
	return trigger, id, true
}
