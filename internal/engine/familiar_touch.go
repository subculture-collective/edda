package engine

import (
	"context"
	"encoding/json"
	"errors"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// SetFamiliarTouch records the GM's current physical relation for an actual
// pre-existing familiar ally and a known, same-owner character. It cannot
// create a familiar or change encounter initiative.
func (e *Engine) SetFamiliarTouch(ctx context.Context, campaign, owner, actor uuid.UUID, r srd521.FamiliarTouchRuling) error {
	if actor == uuid.Nil || owner == uuid.Nil {
		return ErrRulingNotFound
	}
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return err
	}
	defer done()
	_, pc, err := game.ReadActionSnapshot(ctx, tx, campaign, actor, owner, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrRulingNotFound
	}
	if err != nil {
		return err
	}
	if !r.Valid() || pc.CurrentLocationID == nil || r.Scene != *pc.CurrentLocationID {
		return RulingRefusal{Reason: "Invalid familiar touch ruling."}
	}
	enc, err := game.ReadEncounter(ctx, tx, campaign)
	if err != nil {
		return err
	}
	now, err := game.ReadSpellClock(ctx, tx, campaign)
	if err != nil {
		return err
	}
	if enc == nil || enc.Status != "active" || r.Encounter != enc.ID || enc.Active().ID != actor || r.At != now {
		return RulingRefusal{Reason: "Familiar touch ruling needs the current caster's encounter turn."}
	}
	f, err := game.ReadFamiliar(ctx, tx, campaign, pc, true)
	if err != nil || f == nil || !f.Present || f.Target.ID != r.Familiar {
		return ErrRulingNotFound
	}
	ally := false
	for _, a := range enc.Actors {
		if a.ID == r.Familiar && a.Ally && a.Foe != nil && a.Foe.Summon != nil && a.Foe.Summon.Familiar() && a.Foe.Summon.CasterID == actor.String() && a.Foe.Summon.CastID == f.Summon.CastID && a.HP > 0 {
			ally = true
		}
	}
	if !ally {
		return ErrRulingNotFound
	}
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM player_characters WHERE campaign_id=$1 AND id=$2 AND id<>$3 AND user_id=$4 AND current_location_id=$5 AND status='active' AND hp>0)`, campaign, r.Target, actor, owner, r.Scene).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return ErrRulingNotFound
	}
	raw, err := json.Marshal(r)
	if err != nil {
		return err
	}
	// Update the existing familiar's caster-relative spatial ruling. This is
	// only a GM fact for the present scene, not movement or positioning in combat.
	if _, err := tx.Exec(ctx, `UPDATE npcs SET properties=jsonb_set(properties,'{srd521_target,distance_feet}',to_jsonb($3::int)),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2`, campaign, r.Familiar, *r.Distance); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2`, campaign, actor, srd521.FamiliarTouchKey, raw); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
