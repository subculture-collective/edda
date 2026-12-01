package engine

import (
	"context"
	"errors"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// ErrConditionActor reports a condition change for an actor outside the
// campaign or the given encounter, or in a campaign without SRD 5.2.1 rules.
var ErrConditionActor = errors.New("condition actor is not in this campaign")

// ApplyConditionChange is the trusted adapter that applies or ends Incapacitated
// or Unconscious on a player character inside the caller's transaction. Callers
// build change from a result they already resolved (for example dropping to 0
// HP); nothing here reads client input, and the caller writes the public
// history entry with the returned receipt.
//
// It locks the actor row. While encounter is active the player actor's
// conditions live on it and the caller persists the encounter; otherwise they
// are saved in stats.srd521_conditions. Becoming Incapacitated ends
// Concentration through ApplyConcentrationEvents. Becoming Unconscious also
// drops held objects: equipped weapons and a Shield. The build's Shield, which
// the sheet's AC comes from, goes even when no item record holds it. Any other
// equipped item that is not armor stays equipped and is listed in the receipt
// for adjudication. Unknown condition state and a foreign actor fail closed
// with no change.
func ApplyConditionChange(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, encounter *combat.Encounter, change srd521.ConditionChange, dice srd521.Dice) (*srd521.ConditionReceipt, error) {
	var hp int
	var stats []byte
	err := tx.QueryRow(ctx, `SELECT p.hp,p.stats FROM player_characters p JOIN campaigns c ON c.id=p.campaign_id WHERE p.id=$1 AND p.campaign_id=$2 AND c.rules_version=$3 FOR UPDATE OF p`, actorID, campaignID, string(domain.RulesVersionSRD521)).Scan(&hp, &stats)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrConditionActor
	}
	if err != nil {
		return nil, err
	}
	var actor *combat.EncounterActor
	if encounter != nil && encounter.Status == "active" {
		for i := range encounter.Actors {
			if encounter.Actors[i].Player && encounter.Actors[i].ID == actorID {
				actor = &encounter.Actors[i]
			}
		}
		if actor == nil {
			return nil, ErrConditionActor
		}
	}
	var before srd521.Conditions
	if actor != nil {
		before = actor.Conditions
	} else if before, err = srd521.DecodeConditions(stats); err != nil {
		return nil, err
	}
	receipt, events, err := srd521.ResolveConditionChange(before, change)
	if err != nil {
		return nil, err
	}
	if !receipt.Changed {
		return receipt, nil
	}
	if receipt.After.Unconscious && !before.Unconscious {
		if err = dropHeldObjects(ctx, tx, campaignID, actorID, receipt); err != nil {
			return nil, err
		}
	}
	if len(events) > 0 {
		if receipt.Concentration, err = ApplyConcentrationEvents(ctx, tx, campaignID, actorID, hp, events, dice); err != nil {
			return nil, err
		}
	}
	if actor != nil {
		actor.Conditions = receipt.After
		// Incapacitated ends a Rage at once.
		encounter.CheckRage()
		return receipt, nil
	}
	return receipt, saveConditions(ctx, tx, campaignID, actorID, receipt.After)
}

// dropHeldObjects unequips the actor's held weapons and Shields, takes a
// Shield out of the build and records both in receipt. Equipped items that may
// be held or worn stay equipped; receipt names them for adjudication rather
// than failing the change, so damage that drops the character still applies.
func dropHeldObjects(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, receipt *srd521.ConditionReceipt) error {
	held, err := game.ReadHeldObjects(ctx, tx, campaignID, actorID, true)
	if err != nil {
		return err
	}
	for _, item := range held.Drop {
		receipt.Dropped = append(receipt.Dropped, item.ID.String())
	}
	for _, item := range held.Unclassified {
		receipt.Unclassified = append(receipt.Unclassified, item.ID.String())
	}
	receipt.Note = held.Note()
	// The sheet derives the Shield's AC from the build, so a build Shield goes
	// with or without an item record. Other build state stays.
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,shield}','false'::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND stats#>'{srd521,shield}'='true'::jsonb`, actorID, campaignID); err != nil {
		return err
	}
	if len(receipt.Dropped) == 0 {
		return nil
	}
	_, err = tx.Exec(ctx, `UPDATE items SET equipped=false,updated_at=clock_timestamp() WHERE campaign_id=$1 AND player_character_id=$2 AND id::text=ANY($3)`, campaignID, actorID, receipt.Dropped)
	return err
}

// EndConditionsByEffect is the trusted adapter through which an effect that
// explicitly ends named conditions, such as Power Word Heal, removes their
// instances from a player character inside the caller's transaction. The
// effect's own resolver builds event after it resolves; nothing here reads
// client input, and the caller writes the public history entry with the
// returned receipt. Conditions from other sources stay, including an
// Incapacitated flag. Storage follows ApplyConditionChange: the active
// encounter's player actor, otherwise stats.srd521_conditions.
func EndConditionsByEffect(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, encounter *combat.Encounter, event srd521.ConditionEndEvent) (*srd521.ConditionEndReceipt, error) {
	var stats []byte
	err := tx.QueryRow(ctx, `SELECT p.stats FROM player_characters p JOIN campaigns c ON c.id=p.campaign_id WHERE p.id=$1 AND p.campaign_id=$2 AND c.rules_version=$3 FOR UPDATE OF p`, actorID, campaignID, string(domain.RulesVersionSRD521)).Scan(&stats)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrConditionActor
	}
	if err != nil {
		return nil, err
	}
	var actor *combat.EncounterActor
	if encounter != nil && encounter.Status == "active" {
		for i := range encounter.Actors {
			if encounter.Actors[i].Player && encounter.Actors[i].ID == actorID {
				actor = &encounter.Actors[i]
			}
		}
		if actor == nil {
			return nil, ErrConditionActor
		}
	}
	var before srd521.Conditions
	if actor != nil {
		before = actor.Conditions.Clone()
	} else if before, err = srd521.DecodeConditions(stats); err != nil {
		return nil, err
	}
	receipt, err := srd521.ResolveConditionEnd(before, event)
	if err != nil || len(receipt.Ended) == 0 {
		return receipt, err
	}
	if actor != nil {
		actor.Conditions = receipt.After
		return receipt, nil
	}
	return receipt, saveConditions(ctx, tx, campaignID, actorID, receipt.After)
}
