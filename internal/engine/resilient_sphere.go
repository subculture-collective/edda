package engine

import (
	"context"
	"encoding/json"
	"errors"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func sphereAdmission(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, target game.CohortTarget, encounter *combat.Encounter, sheet *srd521.CharacterSheet, dice srd521.Dice) (bool, error) {
	if target.SphereWilling {
		return true, nil
	}
	dc := 8 + sheet.Proficiency.Value + sheet.Spellcasting.Modifier.Value
	saver, err := saverFor(ctx, tx, campaign, pc.ID, pc.CurrentLocationID, target.ID, "dexterity", target.Cover, dc, encounter)
	if err != nil {
		return false, err
	}
	// The receipt announces the outcome, not the target's private save operands.
	roll, err := saver.Save.Roll(dice)
	return !roll.Success, err
}

// SetSphereObjectSize records only an authorized size fact about a witnessed
// object in the caster’s current scene. It never creates an object or cast.
func (e *Engine) SetSphereObjectSize(ctx context.Context, campaign, owner, actor, target uuid.UUID, size string) error {
	if !srd521.ValidSize(size) || target == uuid.Nil || actor == uuid.Nil {
		return RulingRefusal{Reason: "Invalid object size ruling."}
	}
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return err
	}
	defer done()
	c, pc, err := game.ReadActionSnapshot(ctx, tx, campaign, actor, owner, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrRulingNotFound
	}
	if err != nil {
		return err
	}
	if pc.CurrentLocationID == nil || pc.Status != "active" {
		return ErrRulingNotFound
	}
	known, err := game.KnownSphereObject(ctx, tx, c, pc, target)
	if err != nil {
		return err
	}
	if !known {
		return ErrRulingNotFound
	}
	raw, err := json.Marshal(game.SphereObjectSize{Scene: *pc.CurrentLocationID, Size: size})
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE npcs SET properties=jsonb_set(properties,'{`+game.SphereObjectSizeKey+`}', $1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, raw, target, campaign)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}
