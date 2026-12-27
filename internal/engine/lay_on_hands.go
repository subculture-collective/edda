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

// resolveLayOnHands touches the Paladin itself or an ally within 5 feet, in a fight whose
// Bonus Action the caller already spent or outside one. The spent pool points, the new Hit
// Points and the ended condition instances save together. An ally's Hit Points stay private:
// its receipt records the healing, not its Hit Points.
func resolveLayOnHands(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, prepared *game.StoredAction, encounter *combat.Encounter, entry string, touched uuid.UUID, dice srd521.Dice) (*srd521.LayOnHandsReceipt, error) {
	if encounter == nil || encounter.Status != "active" {
		return nil, ErrActionRefresh
	}
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
		return nil, err
	}
	target, ok := game.LayOnHandsTargetOf(pc, sheet, encounter, touched)
	if !ok {
		return nil, ErrActionRefresh
	}
	if e, parsed := srd521.ParseLayOnHandsRestoring(entry); !target.Self && (!parsed || e.HealMax) {
		return nil, ErrActionRefresh
	}
	plan, err := srd521.LayOnHandsPlanOf(sheet, target, entry)
	if err != nil {
		return nil, ErrActionRefresh
	}
	r, err := srd521.ResolveLayOnHandsPlan(&envelope.Build, sheet, target, plan)
	if err != nil {
		return nil, ErrActionRefresh
	}
	id, _ := uuid.Parse(target.ID)
	r.Target = pc.Name
	pcHP := pc.HP
	if target.Self {
		pcHP = r.HPAfter
		encounter.SetHP(id, pcHP)
	}
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET hp=$1,stats=jsonb_set(stats,'{srd521,features,lay_on_hands_spent}',to_jsonb($2::int)),updated_at=clock_timestamp() WHERE id=$3 AND campaign_id=$4`, pcHP, envelope.Build.Features.LayOnHandsSpent, db.ToPgUUID(pc.ID), db.ToPgUUID(campaignID)); err != nil {
		return nil, err
	}
	// The conditions end first: the healing may wake a dying character.
	if r.RemovedPoison || len(r.RestoringEnded) > 0 {
		if err := saveTouched(ctx, tx, campaignID, pc.ID, prepared, encounter, id, r.ConditionsPost); err != nil {
			return nil, err
		}
	}
	if !target.Self {
		r.Target = encounterActor(encounter, id).Name
		if r.Healing > 0 {
			if r.Outcome, err = mendAlly(ctx, tx, campaignID, prepared, encounter, id, r.Healing, dice); err != nil {
				return nil, err
			}
		}
		r.HPBefore, r.HPAfter = 0, 0
	}
	return r, nil
}
