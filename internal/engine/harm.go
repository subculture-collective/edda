package engine

import (
	"context"
	"encoding/json"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// reduceCreatureHitPointMaximum lowers a creature's Hit Point maximum by
// amount, as a failed Harm save does, and never below 1. It mirrors the
// character adapter (ReduceHitPointMaximum): the reduction is a saved
// srd521.HPMaxReduction owned by its spell, the creature's current Hit Points
// are capped at the new maximum, and a creature in the encounter has the new
// maximum there too. The creature's maximum is its ruled maximum less its
// earlier reductions, or the encounter's own figure. The note words what
// happened without any Hit Point figure.
func reduceCreatureHitPointMaximum(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, t game.CohortTarget, encounter *combat.Encounter, castID string, amount int) (string, error) {
	var hp int
	var properties []byte
	if err := tx.QueryRow(ctx, `SELECT COALESCE(hp,0),properties FROM npcs WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, t.ID, campaignID).Scan(&hp, &properties); err != nil {
		return "", err
	}
	stored, err := srd521.DecodeHPMaxReductions(properties)
	if err != nil {
		return "", err
	}
	maxHP := t.MaxHP
	if actor := encounterActor(encounter, t.ID); actor != nil && actor.MaxHP > 0 {
		maxHP = actor.MaxHP
	}
	// A creature's maximum can't fall below 1.
	amount = min(amount, maxHP-1)
	if amount < 1 {
		return "; its Hit Point maximum is already as low as it goes", nil
	}
	reduction := srd521.HPMaxReduction{ID: castID, Source: srd521.HarmSource, Amount: amount}
	receipt, err := srd521.ResolveHPMaxReduction(hp, maxHP, 0, stored, reduction, "")
	if err != nil {
		return "", err
	}
	encoded, err := json.Marshal(append(stored, reduction))
	if err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `UPDATE npcs SET hp=$1,properties=jsonb_set(COALESCE(properties,'{}'::jsonb),'{`+srd521.HPMaxReductionsKey+`}',$2::jsonb),updated_at=clock_timestamp() WHERE id=$3 AND campaign_id=$4`, receipt.HPAfter, encoded, t.ID, campaignID); err != nil {
		return "", err
	}
	if actor := encounterActor(encounter, t.ID); actor != nil {
		actor.MaxHP = receipt.MaxHPAfter
		encounter.SetHP(t.ID, receipt.HPAfter)
	}
	return fmt.Sprintf("; its Hit Point maximum is reduced by %d, the Necrotic damage it took, until it finishes a Long Rest", amount), nil
}
