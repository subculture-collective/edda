package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// GainExhaustion is the trusted adapter through which a source gives a
// character one Exhaustion level inside the caller's transaction. The source's
// own resolver builds gain; nothing here reads client input, and the caller
// writes the public history entry. A dead character gets no level, and a gain
// whose ID the ledger holds is a replay that changes nothing. Level 6 kills the
// character in the same transaction: 0 Hit Points, dead, and a death record
// that Revivify reads. No production source calls it yet.
func GainExhaustion(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, encounter *combat.Encounter, gain srd521.ExhaustionLevel, now int) (*srd521.ExhaustionReceipt, error) {
	if !strings.HasPrefix(gain.Source, "srd-5.2.1:") || gain.ID == "" {
		return nil, fmt.Errorf("an Exhaustion level needs a trusted source")
	}
	_, _, stats, saves, err := lockedCharacter(ctx, tx, campaignID, actorID)
	if err != nil {
		return nil, err
	}
	if saves.Dead {
		return nil, fmt.Errorf("a dead character gains no Exhaustion")
	}
	before, err := srd521.DecodeExhaustion(stats)
	if err != nil {
		return nil, err
	}
	// No supported character record is immune to Exhaustion.
	after, receipt, err := srd521.GainExhaustion(before, gain, false)
	if err != nil || receipt.Replay {
		return receipt, err
	}
	if err := saveExhaustion(ctx, tx, campaignID, actorID, encounter, after); err != nil {
		return nil, err
	}
	if receipt.Died {
		if _, err := tx.Exec(ctx, `UPDATE player_characters SET hp=0,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, actorID, campaignID); err != nil {
			return nil, err
		}
		// A host's body or an astral form dies of it, not the character (settleHosts,
		// settleAstral).
		if !srd521.BodySpared(stats) {
			if err := saveDeathSaves(ctx, tx, campaignID, actorID, srd521.DeathSaves{Dead: true}); err != nil {
				return nil, err
			}
			if err := recordDeath(ctx, tx, campaignID, actorID, now, srd521.DeathByExhaustion); err != nil {
				return nil, err
			}
		}
		if activeEncounter(encounter) {
			encounter.SetHP(actorID, 0)
		}
		return receipt, nil
	}
	// A lower Fly Speed can ground a flying character.
	var held *combat.Encounter
	if activeEncounter(encounter) {
		held = encounter
	}
	if _, err := startFlyingFall(ctx, tx, campaignID, actorID, held); err != nil {
		return nil, err
	}
	return receipt, nil
}

// ReduceExhaustion removes one removable Exhaustion level from a living
// character for the trusted trigger source (a completed Long Rest, Tireless,
// Greater Restoration or Revivify's return). removed is false when no level
// could go; nothing changes then.
func ReduceExhaustion(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, encounter *combat.Encounter, source string) (receipt *srd521.ExhaustionReceipt, removed bool, err error) {
	_, _, stats, _, err := lockedCharacter(ctx, tx, campaignID, actorID)
	if err != nil {
		return nil, false, err
	}
	before, err := srd521.DecodeExhaustion(stats)
	if err != nil {
		return nil, false, err
	}
	after, receipt, removed := srd521.ReduceExhaustion(before, source)
	if !removed {
		return receipt, false, nil
	}
	return receipt, true, saveExhaustion(ctx, tx, campaignID, actorID, encounter, after)
}

// saveExhaustion saves the ledger, dropping it at level 0, and copies the level
// to the character's actor in an active encounter so its Speed follows.
func saveExhaustion(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, encounter *combat.Encounter, e srd521.Exhaustion) error {
	if actor := encounterActor(encounter, actorID); actor != nil {
		actor.Exhaustion = e.Level()
	}
	if e.Level() == 0 {
		_, err := tx.Exec(ctx, `UPDATE player_characters SET stats=stats-'`+srd521.ExhaustionKey+`',updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, actorID, campaignID)
		return err
	}
	encoded, err := json.Marshal(e)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{`+srd521.ExhaustionKey+`}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, encoded, actorID, campaignID)
	return err
}

// recoverExhaustionOnRest removes one Exhaustion level when a rest completes:
// a completed Long Rest does, and a completed Short Rest does for a Ranger with
// Tireless. A stopped Long Rest counts as a Short Rest. The older Cleric
// fixture's rests publish no recharge event; their kind says which rest
// completed. It returns the change, or nil when nothing was removed.
func recoverExhaustionOnRest(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, sheet *srd521.CharacterSheet, effect *srd521.EffectReceipt) (*srd521.ExhaustionReceipt, error) {
	if effect == nil || sheet == nil || sheet.Exhaustion == 0 {
		return nil, nil
	}
	long, short := effect.Kind == srd521.LongRest, effect.Kind == srd521.ShortRest
	if effect.Recharge != nil {
		long, short = effect.Recharge.Event == srd521.LongRestCompleted, effect.Recharge.Event == srd521.RestCompleted
	}
	source := srd521.LongRestExhaustionSource
	switch {
	case long:
	case short && srd521.HasFeature(sheet, srd521.FeatureTireless):
		source = srd521.TirelessExhaustionSource
	default:
		return nil, nil
	}
	receipt, removed, err := ReduceExhaustion(ctx, tx, campaignID, actorID, nil, source)
	if err != nil || !removed {
		return nil, err
	}
	return receipt, nil
}

// recoverRaiseDeadPenaltyOnRest ends a Prayer of Healing lockout and the strain of a
// Resurrection and of a Wish, and takes one point from a revived character's Raise Dead penalty when
// its own Long Rest completes, and removes it at 0. A Short Rest, a stopped rest and
// another creature's rest change nothing.
func recoverRaiseDeadPenaltyOnRest(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, effect *srd521.EffectReceipt) (*srd521.RaiseDeadChange, error) {
	if effect == nil {
		return nil, nil
	}
	long := effect.Kind == srd521.LongRest
	if effect.Recharge != nil {
		long = effect.Recharge.Event == srd521.LongRestCompleted
	}
	if !long {
		return nil, nil
	}
	// The character's own completed Long Rest also opens Prayer of Healing again.
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=stats-'`+srd521.PrayerLockKey+`'-'`+srd521.ResurrectionStrainKey+`',updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND stats ?| ARRAY['`+srd521.PrayerLockKey+`','`+srd521.ResurrectionStrainKey+`']`, actorID, campaignID); err != nil {
		return nil, err
	}
	var stats []byte
	if err := tx.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, actorID, campaignID).Scan(&stats); err != nil {
		return nil, err
	}
	if err := recoverWishStress(ctx, tx, campaignID, actorID, stats); err != nil {
		return nil, err
	}
	penalty, err := srd521.DecodeRaiseDeadPenalty(stats)
	if err != nil {
		return nil, ErrActionRefresh
	}
	if penalty == nil {
		return nil, nil
	}
	after := penalty.AfterLongRest()
	if after == nil {
		_, err = tx.Exec(ctx, `UPDATE player_characters SET stats=stats-'`+srd521.RaiseDeadPenaltyKey+`',updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, actorID, campaignID)
		return &srd521.RaiseDeadChange{Before: penalty.Penalty}, err
	}
	encoded, err := json.Marshal(after)
	if err != nil {
		return nil, err
	}
	_, err = tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{`+srd521.RaiseDeadPenaltyKey+`}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, encoded, actorID, campaignID)
	return &srd521.RaiseDeadChange{Before: penalty.Penalty, After: after.Penalty}, err
}
