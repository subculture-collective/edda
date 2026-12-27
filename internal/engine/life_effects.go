package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// ErrLifeEffectActor reports a trusted event for a character outside the
// campaign, or one that is dead.
var ErrLifeEffectActor = errors.New("the effect's character is not a living member of this campaign")

// lockedCharacter locks one character of an SRD 5.2.1 campaign.
func lockedCharacter(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID) (hp, maxHP int, stats []byte, saves srd521.DeathSaves, err error) {
	err = tx.QueryRow(ctx, `SELECT p.hp,p.max_hp,p.stats FROM player_characters p JOIN campaigns c ON c.id=p.campaign_id WHERE p.id=$1 AND p.campaign_id=$2 AND c.rules_version=$3 FOR UPDATE OF p`, actorID, campaignID, string(domain.RulesVersionSRD521)).Scan(&hp, &maxHP, &stats)
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrLifeEffectActor
	}
	if err != nil {
		return
	}
	saves, err = srd521.DecodeDeathSaves(stats)
	return
}

// NegateInstantDeath is the trusted adapter an effect that would kill a
// character without dealing damage calls, in its own transaction, before it
// kills. A live Death Ward negates the effect and ends; the receipt says so.
// nil means nothing negates it and the effect's own resolver continues. source
// is that effect's server-side key; nothing here reads client input, and the
// caller writes the public history entry.
func NegateInstantDeath(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, encounter *combat.Encounter, source string) (*srd521.ZeroHPReceipt, error) {
	if !strings.HasPrefix(source, "srd-5.2.1:") {
		return nil, fmt.Errorf("an instant-death effect needs a trusted source")
	}
	hp, maxHP, stats, saves, err := lockedCharacter(ctx, tx, campaignID, actorID)
	if err != nil {
		return nil, err
	}
	if saves.Dead {
		return nil, ErrLifeEffectActor
	}
	ward, err := srd521.DecodeDeathWard(stats)
	if err != nil {
		return nil, err
	}
	now, err := damageClock(ctx, tx, campaignID, encounter)
	if err != nil || !ward.Live(now) {
		return nil, err
	}
	if err := endDeathWard(ctx, tx, campaignID, actorID); err != nil {
		return nil, err
	}
	receipt := srd521.DeathWardNegation(hp, maxHP, saves)
	receipt.SourceIDs = append(receipt.SourceIDs, source)
	return receipt, nil
}

func endDeathWard(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID) error {
	_, err := tx.Exec(ctx, `UPDATE player_characters SET stats=stats-'`+srd521.DeathWardKey+`',updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, actorID, campaignID)
	return err
}

// ReduceHitPointMaximum is the trusted adapter through which an effect that
// lowers a Hit Point maximum applies its reduction to a character inside the
// caller's transaction. The effect's own resolver rolls the amount; nothing
// here reads client input, and the caller writes the public history entry. A
// character within an Aura of Life keeps its maximum. The reduction's ID is a
// UUID, so Greater Restoration can name it. A maximum that reaches 0 kills the
// character in the same transaction.
func ReduceHitPointMaximum(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, encounter *combat.Encounter, reduction srd521.HPMaxReduction) (*srd521.HPMaxReductionReceipt, error) {
	if _, err := uuid.Parse(reduction.ID); err != nil {
		return nil, fmt.Errorf("a Hit Point maximum reduction needs a UUID")
	}
	_, _, stats, _, err := lockedCharacter(ctx, tx, campaignID, actorID)
	if err != nil {
		return nil, err
	}
	bonus, err := srd521.MaximumBonus(stats)
	if err != nil {
		return nil, err
	}
	now, err := damageClock(ctx, tx, campaignID, encounter)
	if err != nil {
		return nil, err
	}
	return lowerHPMaximum(ctx, tx, campaignID, actorID, encounter, reduction, bonus, now)
}

// lowerHPMaximum is ReduceHitPointMaximum at campaign second now, for a maximum of which
// held ends by itself.
func lowerHPMaximum(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, encounter *combat.Encounter, reduction srd521.HPMaxReduction, held, now int) (*srd521.HPMaxReductionReceipt, error) {
	hp, maxHP, stats, saves, err := lockedCharacter(ctx, tx, campaignID, actorID)
	if err != nil {
		return nil, err
	}
	// The damage that carries a lethal reduction has already killed the
	// character; only that reduction may still lower a dead one's maximum.
	if saves.Dead && reduction.Amount < maxHP {
		return nil, ErrLifeEffectActor
	}
	stored, err := srd521.DecodeHPMaxReductions(stats)
	if err != nil {
		return nil, err
	}
	aura, err := game.ReadAuraOfLife(ctx, tx, campaignID, actorID, now, false)
	if err != nil {
		return nil, err
	}
	cast := ""
	if aura != nil {
		cast = aura.CastID
	}
	receipt, err := srd521.ResolveHPMaxReduction(hp, maxHP, held, stored, reduction, cast)
	if err != nil || receipt.Prevented {
		return receipt, err
	}
	if err := saveHPMaximum(ctx, tx, campaignID, actorID, receipt.HPAfter, receipt.MaxHPAfter, srd521.AddHPMaxReduction(stored, receipt.Reduction)); err != nil {
		return nil, err
	}
	// Without a Hit Point maximum a host's body or an astral form dies, not the character
	// (settleHosts, settleAstral).
	if receipt.MaxHPAfter == 0 && !saves.Dead && !srd521.BodySpared(stats) {
		if err := killAtZeroMaximum(ctx, tx, campaignID, actorID, now); err != nil {
			return nil, err
		}
	}
	if encounter != nil && encounter.Status == "active" {
		for i := range encounter.Actors {
			if encounter.Actors[i].ID == actorID {
				encounter.Actors[i].MaxHP = receipt.MaxHPAfter
			}
		}
		encounter.SetHP(actorID, receipt.HPAfter)
		if receipt.MaxHPAfter == 0 {
			encounter.Status = "completed"
		}
	}
	return receipt, nil
}

// killAtZeroMaximum kills a character whose maximum a reduction without damage
// took to 0.
func killAtZeroMaximum(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, now int) error {
	if _, err := ApplyConcentrationEvents(ctx, tx, campaignID, actorID, 0, []srd521.ConcentrationEvent{{Kind: srd521.ConcentrationDead}}, nil); err != nil {
		return err
	}
	if err := endWardingBondAtZero(ctx, tx, campaignID, actorID); err != nil {
		return err
	}
	if _, err := endMist(ctx, tx, campaignID, actorID, now, nil); err != nil {
		return err
	}
	if err := saveDeathSaves(ctx, tx, campaignID, actorID, srd521.DeathSaves{Dead: true}); err != nil {
		return err
	}
	return recordDeath(ctx, tx, campaignID, actorID, now, srd521.DeathByHPMaximum)
}

// saveHPMaximum saves a character's vitals with its remaining reductions.
func saveHPMaximum(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, hp, maxHP int, reductions []srd521.HPMaxReduction) error {
	encoded, err := json.Marshal(reductions)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE player_characters SET hp=$1,max_hp=$2,stats=CASE WHEN $3::jsonb='[]'::jsonb OR $3::jsonb='null'::jsonb THEN stats-'`+srd521.HPMaxReductionsKey+`' ELSE jsonb_set(stats,'{`+srd521.HPMaxReductionsKey+`}',$3::jsonb) END,updated_at=clock_timestamp() WHERE id=$4 AND campaign_id=$5`, hp, maxHP, encoded, actorID, campaignID)
	return err
}

// restoreHPMaximum ends exactly one reduction. The maximum rises by its amount
// and current Hit Points do not change.
func restoreHPMaximum(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, reductionID string) (before, after int, err error) {
	hp, maxHP, stats, saves, err := lockedCharacter(ctx, tx, campaignID, actorID)
	if err != nil {
		return 0, 0, err
	}
	stored, err := srd521.DecodeHPMaxReductions(stats)
	if err != nil {
		return 0, 0, err
	}
	i := slices.IndexFunc(stored, func(r srd521.HPMaxReduction) bool { return r.ID == reductionID })
	if i < 0 || saves.Dead {
		return 0, 0, ErrActionRefresh
	}
	after = maxHP + stored[i].Amount
	return maxHP, after, saveHPMaximum(ctx, tx, campaignID, actorID, hp, after, slices.Delete(stored, i, i+1))
}

// recordDeath saves when and how a character died, for revival rules.
func recordDeath(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, diedAt int, cause string) error {
	encoded, err := json.Marshal(srd521.NewDeathRecord(diedAt, cause))
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{`+srd521.DeathRecordKey+`}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, encoded, actorID, campaignID); err != nil {
		return err
	}
	if _, err := endWhenIncapacitated(ctx, tx, campaignID, actorID); err != nil {
		return err
	}
	// A Warlock's pact weapon and Book of Shadows disappear when it dies.
	if err := endPactBondAtDeath(ctx, tx, campaignID, actorID); err != nil {
		return err
	}
	return endBookAtDeath(ctx, tx, campaignID, actorID)
}

// consumeMaterial uses up one of the prepared costly component.
func consumeMaterial(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, m *game.CohortMaterial) error {
	if m == nil {
		return ErrActionRefresh
	}
	if m.Waived {
		return nil
	}
	tag, err := tx.Exec(ctx, `UPDATE items SET quantity=quantity-1,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity=$4 AND quantity>0`, m.ID, campaignID, actorID, m.Quantity)
	if err == nil && tag.RowsAffected() != 1 {
		return ErrActionRefresh
	}
	return err
}
