package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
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
	casts, err := game.CanCast(ctx, tx, pc, srd521.ConjureAnimalsSpell)
	if err != nil {
		return err
	}
	if c.Status != domain.CampaignStatusActive || !casts || pc.CurrentLocationID == nil || r.Scene != *pc.CurrentLocationID || r.Revision != game.PackPose(pc, enc) {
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
		if r.Travel != nil {
			key, value = game.PackMoveKey, game.PackPlacement{Ruling: r, Revision: pose}
		}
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
		!p.Pack.Ruling.Valid() || r.SlotLevel < 3 || r.After == nil || r.After.ID != req.ActionID.String() ||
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
	r.Results = append(r.Results, srd521.CohortResult{Target: "Spectral pack", Outcome: "One Large intangible pack appears for up to ten minutes of Concentration. The caster has Advantage on Strength saves with a current measured distance of five feet or less. Rule who is within 10 feet of it before the next action: a creature named later counts as entering."})
	return nil
}

// confirmConjured commits a follow-up of a live conjured area.
func confirmConjured(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, enc *combat.Encounter, p *game.CohortPlan, target game.CohortTarget, r *srd521.CohortCastReceipt) error {
	if !activeEncounter(enc) || enc.Zone == nil || enc.Zone.Spell != p.Spell.ID {
		return ErrActionRefresh
	}
	zone := enc.Zone
	result := func(outcome string) {
		r.Results = append(r.Results, srd521.CohortResult{TargetID: target.ID.String(), Target: target.Name, Outcome: outcome})
	}
	switch p.Choice {
	case srd521.ConjuredSpare:
		zone.Spared = append(zone.Spared, target.ID)
		result("is spared: " + p.Spell.Label + " forces no save from it until you force saves again")
	case srd521.ConjuredForce:
		zone.Spared = slices.DeleteFunc(slices.Clone(zone.Spared), func(id uuid.UUID) bool { return id == target.ID })
		result("can be forced to save against " + p.Spell.Label + " again")
	case srd521.ConjurePackMove:
		if p.Pack == nil || p.Pack.Ruling.Travel == nil || p.Pack.Ruling.Cast == nil || p.Pack.Ruling.Cast.String() != zone.CastID {
			return ErrActionRefresh
		}
		ruling, err := json.Marshal(game.PackProximity(p.Pack.Ruling))
		if err != nil {
			return err
		}
		// The old measured range belongs to the old position.
		if err := guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(stats-$3::text-$4::text,'{srd521_spell_areas}',
			COALESCE(stats->'srd521_spell_areas','{}')||jsonb_build_object($5::text,$6::jsonb)),updated_at=clock_timestamp()
			WHERE campaign_id=$1 AND id=$2`, campaign, pc.ID, game.PackMoveKey, game.PackRangeKey, srd521.ConjureAnimalsSpell, ruling); err != nil {
			return err
		}
		zone.PackMoved = enc.TurnKey()
		r.ConjureAnimals = &srd521.ConjureAnimalsReceipt{Cast: zone.CastID, Travel: *p.Pack.Ruling.Travel, Distance: *p.Pack.Ruling.Distance}
		r.Results = append(r.Results, srd521.CohortResult{Target: "Spectral pack", Outcome: fmt.Sprintf("moves %d feet to the ruled unoccupied space, %d feet from you", *p.Pack.Ruling.Travel, *p.Pack.Ruling.Distance)})
	default:
		return ErrActionRefresh
	}
	return nil
}
