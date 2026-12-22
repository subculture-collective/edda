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

// FirstAidTarget returns only a knocked-out creature that this preparation
// offered within reach.
func (s *StoredAction) FirstAidTarget(id uuid.UUID) *MartialTarget {
	if s.Preview.Intent.Kind != srd521.FirstAid || !slices.ContainsFunc(s.Preview.Targets, func(t ActionTarget) bool { return t.ID == id && t.UnavailableReason == "" }) {
		return nil
	}
	for i := range s.Targets {
		if s.Targets[i].ID == id {
			return &s.Targets[i]
		}
	}
	return nil
}

// prepareFirstAid previews one action spent on a creature that Knocking Out a
// Creature left Unconscious: a DC 10 Wisdom (Medicine) check that wakes it. It
// rolls and writes nothing. In an active encounter it needs the player's own
// turn and action; outside one it takes 6 seconds.
func prepareFirstAid(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, lock bool) (*StoredAction, error) {
	p, err := PrepareCharacterAction(ctx, campaign, pc, ActionIntent{ActorID: pc.ID, Kind: srd521.AbilityCheck, Ability: "wisdom", Skill: "medicine"})
	if err != nil {
		return nil, err
	}
	p.Intent = intent
	result := &StoredAction{Preview: p}
	if !p.Available {
		return result, nil
	}
	p.Available, p.Targets = false, []ActionTarget{}
	refuse := func(reason string) (*StoredAction, error) { p.Reason = reason; return result, nil }
	if intent != (ActionIntent{ActorID: pc.ID, Kind: srd521.FirstAid}) {
		return refuse("First aid takes no other choice.")
	}
	encounter, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return nil, err
	}
	active := encounter != nil && encounter.Status == "active"
	if active {
		if encounter.Reaction != nil && encounter.Reaction.Pending != nil || encounter.AlertSwap {
			return refuse("Resolve the pending encounter choice first.")
		}
		if encounter.Active().ID != pc.ID {
			return refuse("First aid needs your own encounter turn.")
		}
		// A detached trial asks the real action budget.
		raw, err := json.Marshal(encounter)
		if err != nil {
			return nil, err
		}
		var trial combat.Encounter
		if err := json.Unmarshal(raw, &trial); err != nil {
			return nil, err
		}
		if err := trial.Spend(pc.ID, srd521.FirstAid); err != nil {
			return refuse(err.Error())
		}
		result.Encounter = encounter
	}
	if result.Clock, err = ReadSpellClock(ctx, database, campaign.ID); err != nil {
		return nil, err
	}
	targets, err := readMartialTargets(ctx, database, campaign, pc, lock)
	if err != nil {
		return nil, err
	}
	for _, target := range targets {
		// An active encounter holds its creatures' conditions and distances.
		if active {
			if encounter.Away(target.ID) || !slices.ContainsFunc(encounter.Actors, func(a combat.EncounterActor) bool { return !a.Player && a.ID == target.ID && a.KnockedOut() }) {
				continue
			}
			target.Space = *encounter.SpaceOf(target.ID)
		} else if !target.KnockOut.Live() {
			continue
		}
		option := ActionTarget{ID: target.ID, Label: target.Name, DistanceFeet: target.Space.DistanceFeet, ReachFeet: srd521.FirstAidFeet}
		switch {
		case active && encounter.Unseen(target.ID):
			option.UnavailableReason = "You can't see this creature."
		case target.Space.DistanceFeet == nil:
			option.UnavailableReason = "Clarify how far away this creature is."
		case *target.Space.DistanceFeet > srd521.FirstAidFeet:
			option.UnavailableReason = fmt.Sprintf("First aid needs you within %d feet of the creature.", srd521.FirstAidFeet)
		}
		p.Targets = append(p.Targets, option)
		result.Targets = append(result.Targets, target)
	}
	if len(result.Targets) == 0 {
		return refuse("No creature here is Unconscious from being knocked out.")
	}
	encoded, err := json.Marshal([]any{p.ExpectedRevision, result.Clock, result.Targets, encounter})
	if err != nil {
		return nil, err
	}
	p.ExpectedRevision = fmt.Sprintf("first-aid-v1:%x", sha256.Sum256(encoded))
	p.Costs = []ActionCost{{ResourceID: "action", Amount: 1}}
	p.CostStatus = "encounter"
	p.SourceIDs = append([]string{srd521.KnockOutSource}, p.SourceIDs...)
	p.Options = []string{fmt.Sprintf("First aid: spend your action on a DC %d Wisdom (Medicine) check. On a success the creature is no longer Unconscious; it stays Prone at its current Hit Points. On a failure nothing changes, and the action is spent.", srd521.FirstAidDC)}
	if !active {
		p.CostStatus = "fixture-only"
		p.Options = append(p.Options, "Outside an encounter this takes 6 seconds.")
	}
	if !slices.ContainsFunc(p.Targets, func(t ActionTarget) bool { return t.UnavailableReason == "" }) {
		return refuse(p.Targets[0].UnavailableReason)
	}
	p.Available, p.Reason = true, ""
	return result, nil
}
