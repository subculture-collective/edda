package engine

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (e *Engine) DeclareSpectralPack(ctx context.Context, campaign, owner uuid.UUID, r game.PackRuling) error {
	if owner == uuid.Nil {
		return ErrRulingNotFound
	}
	if !r.Valid() {
		return RulingRefusal{Reason: "Choose a visible unoccupied placement, or a measured range to the current spectral pack."}
	}
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return err
	}
	defer done()
	c, pc, err := game.ReadActionSnapshot(ctx, tx, campaign, r.Actor, owner, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrRulingNotFound
	}
	if err != nil {
		return err
	}
	enc, err := game.ReadEncounter(ctx, tx, campaign)
	if err != nil {
		return err
	}
	if c.Status != domain.CampaignStatusActive || !game.PackAuthor(pc) || pc.CurrentLocationID == nil || r.Scene != *pc.CurrentLocationID || r.Revision != game.PackPose(pc, enc) {
		return RulingRefusal{Reason: "Refresh the actor's actual position before ruling.", Conflict: true}
	}
	now, err := game.ReadSpellClock(ctx, tx, campaign)
	if err != nil {
		return err
	}
	var stamp time.Time
	if err = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&stamp); err != nil {
		return err
	}
	pose := game.ProposedPackPose(pc, enc, stamp)
	var key string
	var value any
	if r.Cast == nil {
		key, value = game.PackPlacementKey, game.PackPlacement{Ruling: r, Revision: pose}
	} else {
		m := game.ReadLivePack(ctx, tx, campaign, pc, now)
		if m == nil || m.Cast != *r.Cast {
			return RulingRefusal{Reason: "No current spectral pack is known at this position."}
		}
		key, value = game.PackRangeKey, game.PackRange{Cast: m.Cast, Distance: *r.Distance, Revision: pose}
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if err = guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=$5 WHERE campaign_id=$1 AND id=$2`, campaign, pc.ID, key, raw, stamp); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func confirmConjureAnimals(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, enc *combat.Encounter, p *game.CohortPlan, req PreparedAction, r *srd521.CohortCastReceipt) error {
	if p.Pack == nil || req.TargetID != pc.ID || pc.CurrentLocationID == nil || p.Pack.Ruling.Scene != *pc.CurrentLocationID ||
		!p.Pack.Ruling.Valid() || r.SlotLevel != 3 || r.After == nil || r.After.ID != req.ActionID.String() ||
		r.After.Spell != srd521.ConjureAnimalsSpell || r.After.ExpiresAt-r.After.StartedAt != srd521.ConjureAnimalsSeconds {
		return ErrActionRefresh
	}
	m := game.PackMark{Actor: pc.ID, Cast: req.ActionID, Scene: *pc.CurrentLocationID, Form: p.Pack.Ruling.Form, Start: r.After.StartedAt, End: r.After.ExpiresAt}
	var stamp time.Time
	if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&stamp); err != nil {
		return err
	}
	proof := game.PackRange{Cast: m.Cast, Distance: *p.Pack.Ruling.Distance, Revision: game.ProposedPackPose(pc, enc, stamp)}
	raw, err := json.Marshal(map[string]any{game.PackMarkKey: m, game.PackRangeKey: proof})
	if err != nil {
		return err
	}
	if err = guarded(ctx, tx, `UPDATE player_characters SET stats=(stats-$3::text)||$4::jsonb,updated_at=$5 WHERE campaign_id=$1 AND id=$2`, campaign, pc.ID, game.PackPlacementKey, raw, stamp); err != nil {
		return err
	}
	r.ConjureAnimals = &srd521.ConjureAnimalsReceipt{Digest: m.Digest(), Cast: m.Cast.String(), End: m.End, Form: m.Form}
	r.Results = append(r.Results, srd521.CohortResult{Target: "Spectral pack", Outcome: "One Large intangible pack appears for up to ten minutes of Concentration. The caster has Advantage on Strength saves with a current measured distance of five feet or less. The pack does not attack or move in this fixture."})
	return nil
}
