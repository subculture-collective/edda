package engine

import (
	"context"
	"encoding/json"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// resolveLayOnHands touches the Paladin itself in the active encounter, whose
// Bonus Action the caller already spent. The spent pool points, the new Hit
// Points and the ended Poisoned instances save together.
func resolveLayOnHands(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, encounter *combat.Encounter, entry string) (*srd521.LayOnHandsReceipt, error) {
	if encounter == nil || encounter.Status != "active" {
		return nil, ErrActionRefresh
	}
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
		return nil, err
	}
	target, ok := game.LayOnHandsTargetOf(pc, sheet, encounter)
	if !ok {
		return nil, ErrActionRefresh
	}
	healing, poison, err := srd521.LayOnHandsEntryPlan(sheet, target, entry)
	if err != nil {
		return nil, ErrActionRefresh
	}
	r, err := srd521.ResolveLayOnHands(&envelope.Build, sheet, target, healing, poison)
	if err != nil {
		return nil, ErrActionRefresh
	}
	r.Target = pc.Name
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET hp=$1,stats=jsonb_set(stats,'{srd521,features,lay_on_hands_spent}',to_jsonb($2::int)),updated_at=clock_timestamp() WHERE id=$3 AND campaign_id=$4`, r.HPAfter, envelope.Build.Features.LayOnHandsSpent, db.ToPgUUID(pc.ID), db.ToPgUUID(campaignID)); err != nil {
		return nil, err
	}
	encounter.SetHP(pc.ID, r.HPAfter)
	for i := range encounter.Actors {
		if encounter.Actors[i].Player && encounter.Actors[i].ID == pc.ID {
			encounter.Actors[i].Conditions = r.ConditionsPost
		}
	}
	return r, nil
}
