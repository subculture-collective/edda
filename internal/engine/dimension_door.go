package engine

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (e *Engine) DeclareDimensionDoor(ctx context.Context, campaign, owner uuid.UUID, r srd521.DimensionDoorRuling) (uuid.UUID, error) {
	refused := RulingRefusal{Reason: game.ErrDoorMap.Error(), Conflict: true}
	if owner == uuid.Nil || !r.Valid() {
		return uuid.Nil, refused
	}
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return uuid.Nil, err
	}
	defer done()
	c, pc, err := game.ReadActionSnapshot(ctx, tx, campaign, r.Actor, owner, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrRulingNotFound
	}
	if err != nil {
		return uuid.Nil, err
	}
	casts, err := game.CanCast(ctx, tx, pc, srd521.DimensionDoorSpell)
	if err != nil {
		return uuid.Nil, err
	}
	if pc.CurrentLocationID == nil || *pc.CurrentLocationID != r.Origin || r.Revision != game.DoorPose(pc) || !casts || c.Status != domain.CampaignStatusActive {
		return uuid.Nil, refused
	}
	enc, err := game.ReadEncounter(ctx, tx, campaign)
	if err != nil {
		return uuid.Nil, err
	}
	if activeEncounter(enc) {
		return uuid.Nil, refused
	}
	clock, err := game.ReadSpellClock(ctx, tx, campaign)
	if err != nil {
		return uuid.Nil, err
	}
	scenes, err := game.DoorSceneProof(ctx, tx, campaign, r, true)
	if err != nil {
		return uuid.Nil, err
	}
	if scenes == "" {
		return uuid.Nil, refused
	}
	o := game.DimensionDoorOffer{ID: uuid.New(), Ruling: r, Clock: clock, Scenes: scenes}
	if b := r.Companion; b != nil {
		_, companion, err := game.ReadActionSnapshot(ctx, tx, campaign, b.Actor, owner, true)
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, refused
		}
		if err != nil {
			return uuid.Nil, err
		}
		if companion.CurrentLocationID == nil || *companion.CurrentLocationID != r.Origin || game.DoorPose(companion) == "" {
			return uuid.Nil, refused
		}
		o.CompanionPose = game.DoorPose(companion)
	}
	var stamp time.Time
	if err = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&stamp); err != nil {
		return uuid.Nil, err
	}
	pc.UpdatedAt = stamp
	o.ActorPose = game.DoorPose(pc)
	raw, err := json.Marshal(o)
	if err != nil {
		return uuid.Nil, err
	}
	if err = guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=$5 WHERE id=$1 AND campaign_id=$2`, pc.ID, campaign, srd521.DimensionDoorOfferKey, raw, stamp); err != nil {
		return uuid.Nil, err
	}
	if err = tx.Commit(ctx); err != nil {
		return uuid.Nil, err
	}
	return o.ID, nil
}

func (e *Engine) ConsentDimensionDoor(ctx context.Context, campaign, owner, actor, caster, offer uuid.UUID, willing bool) error {
	if owner == uuid.Nil || actor == caster {
		return ErrRulingNotFound
	}
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return err
	}
	defer done()
	c, pc, err := game.ReadActionSnapshot(ctx, tx, campaign, caster, owner, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrRulingNotFound
	}
	if err != nil {
		return err
	}
	o, ok := game.ReadDoorOffer(pc)
	if !ok || o.ID != offer || o.Ruling.Companion == nil || o.Ruling.Companion.Actor != actor {
		return ErrRulingNotFound
	}
	clock, err := game.ReadSpellClock(ctx, tx, campaign)
	if err != nil {
		return err
	}
	companion, err := game.ValidateDoorOffer(ctx, tx, c, pc, o, clock, true)
	if errors.Is(err, game.ErrDoorMap) {
		return RulingRefusal{Reason: game.ErrDoorMap.Error(), Conflict: true}
	}
	if err != nil {
		return err
	}
	if companion == nil {
		return ErrRulingNotFound
	}
	x := game.DimensionDoorConsent{ID: uuid.New(), Offer: o.ID, Actor: actor, Pose: game.DoorPose(*companion), Willing: willing}
	raw, err := json.Marshal(x)
	if err != nil {
		return err
	}
	// Changing the decision must invalidate prepared casts (by consent ID) but
	// does not change the measured position of the responding actor.
	if err = guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb) WHERE id=$1 AND campaign_id=$2`, actor, campaign, srd521.DimensionDoorConsentKey, raw); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func confirmDimensionDoor(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, p *game.CohortPlan, req PreparedAction, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	x := p.DimensionDoor
	if x == nil || !x.Offer.Ruling.Valid() || r.SlotLevel < 4 || r.TimeAfter != r.TimeBefore || req.TargetID != pc.ID {
		return ErrActionRefresh
	}
	d := x.Offer.Ruling
	if b := d.Companion; b != nil && (x.Consent == nil || x.Consent.Offer != x.Offer.ID || x.Consent.Actor != b.Actor || !x.Consent.Willing) {
		return ErrActionRefresh
	}
	r.DimensionDoor = &srd521.DimensionDoorReceipt{Offer: x.Offer.ID, Origin: d.Origin, Arrival: d.Arrival, Mode: d.Mode, Offset: *d.Offset}
	if b := d.Companion; b != nil {
		r.DimensionDoor.Companion = &b.Actor
		r.DimensionDoor.CompanionArrival = &b.Arrival
	}
	stays, err := cagedTraveller(ctx, tx, campaign, pc.ID, nil, r.TimeAfter, dice)
	if err != nil {
		return err
	}
	if stays != "" {
		r.DimensionDoor.Failed = true
		r.Results = append(r.Results, srd521.CohortResult{Target: "Dimension Door", Outcome: stays})
		return guarded(ctx, tx, `UPDATE player_characters SET stats=stats-$3::text,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, pc.ID, campaign, srd521.DimensionDoorOfferKey)
	}
	if d.Fill != nil {
		blocked, err := game.DoorCollision(ctx, tx, campaign, d)
		if err != nil {
			return err
		}
		if blocked {
			return confirmDoorCollision(ctx, tx, campaign, pc, x, req, r, dice)
		}
	}
	const move = `UPDATE player_characters SET current_location_id=$1, stats=stats - ARRAY[$5::text,'srd521_story_here','srd521_mage_hand','srd521_mage_hand_ruling','srd521_dancing_lights','srd521_dancing_lights_offset','srd521_dancing_lights_ruling'], updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 AND current_location_id=$4`
	if err := guarded(ctx, tx, move, d.Arrival, pc.ID, campaign, d.Origin, srd521.DimensionDoorOfferKey); err != nil {
		return err
	}
	if b := d.Companion; b != nil {
		if err := guarded(ctx, tx, move, b.Arrival, b.Actor, campaign, d.Origin, srd521.DimensionDoorConsentKey); err != nil {
			return err
		}
	}
	r.Results = append(r.Results, srd521.CohortResult{Target: "Dimension Door", Outcome: x.Text + " Arrived instantly."})
	gone := []uuid.UUID{pc.ID}
	if d.Companion != nil {
		gone = append(gone, d.Companion.Actor)
	}
	return game.LeaveWalls(ctx, tx, campaign, gone...)
}
