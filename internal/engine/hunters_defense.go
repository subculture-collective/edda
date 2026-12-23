package engine

import (
	"context"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// confirmHuntersDefense spends the Hunter's Reaction on Superior Hunter's
// Defense against the foe's hit that damaged it. The hit is already applied: the
// Hunter gains Resistance to its damage type until the end of the turn, in the
// encounter, and takes back the part of the hit the Resistance would have
// halved. It returns the receipt and the index the foe's action resumes from.
func confirmHuntersDefense(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, encounter *combat.Encounter) (*srd521.HuntersDefenseReceipt, int, error) {
	if !activeEncounter(encounter) || !encounter.DamagedPending() || sheet == nil || !encounter.Reaction.Pending.Damaged.Defense {
		return nil, 0, ErrActionRefresh
	}
	pending := encounter.Reaction.Pending.Damaged
	if encounter.SpendDefense() != nil {
		return nil, 0, ErrActionRefresh
	}
	var hp, maxHP int
	if err := tx.QueryRow(ctx, `SELECT hp,max_hp FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, pc.ID, campaignID).Scan(&hp, &maxHP); err != nil {
		return nil, 0, err
	}
	sheet.HP.Value = hp
	state, r, err := srd521.ApplyHuntersDefense(sheet, pending.Attack, pending.Taken, pending.HPLost, pending.Absorbed, encounter.Round, encounter.Turn)
	if err != nil || hp <= 0 {
		return nil, 0, ErrActionRefresh
	}
	after := min(maxHP, hp+r.Restored)
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET hp=$1,updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, after, pc.ID, campaignID); err != nil {
		return nil, 0, err
	}
	encounter.SetHP(pc.ID, after)
	encounter.StartDefense(state.DamageType)
	next := pending.Index
	encounter.Reaction.Pending = nil
	return r, next, nil
}
