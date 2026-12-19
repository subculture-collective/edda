package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (e *Engine) DeclareTinderboxFire(ctx context.Context, campaign, owner uuid.UUID, r game.TinderboxFireRuling) error {
	if owner == uuid.Nil {
		return ErrRulingNotFound
	}
	if r.RulingID != uuid.Nil {
		return RulingRefusal{Reason: "Tinderbox fire ruling ID is server owned."}
	}
	if err := r.Validate(); err != nil {
		return RulingRefusal{Reason: err.Error()}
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
	objects, err := game.TinderboxFireObjects(ctx, tx, c, pc, true)
	if err != nil {
		return err
	}
	clock, err := game.ReadSpellClock(ctx, tx, campaign)
	if err != nil {
		return err
	}
	weather, err := game.ReadScenePrecipitation(ctx, tx, campaign, pc.CurrentLocationID)
	if err != nil {
		return err
	}
	pose := game.TinderboxFirePose(pc, enc, objects, clock, weather)
	if c.Status != domain.CampaignStatusActive || c.RulesVersion != domain.RulesVersionSRD521 || pose == "" || r.Revision != game.TinderboxFireRevision(pc, pose) || pc.CurrentLocationID == nil || r.Location != *pc.CurrentLocationID {
		return RulingRefusal{Reason: "Refresh the current known fire scene.", Conflict: true}
	}
	found := false
	for _, o := range objects {
		if o.ID == r.Target {
			found = true
		}
	}
	if !found {
		return RulingRefusal{Reason: "Choose only an already known, nearby, ordinary flammable unattended object with actual ready fuel."}
	}
	r.Revision = pose
	r.RulingID = uuid.New()
	raw, err := json.Marshal(r)
	if err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_tinderbox_fire}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, raw, pc.ID, campaign)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrRulingNotFound
	}
	return recordRuling(ctx, tx, campaign, "gm_tinderbox_fire", map[string]any{"receipt_id": r.RulingID, "fingerprint": game.TinderboxFireFingerprint(&r)}, "GM confirmed actual ready fuel at a known fire.")
}

func confirmTinderboxFire(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, a *game.StoredAction, request PreparedAction, dice srd521.Dice) (*srd521.ItemReceipt, error) {
	p := a.Item.TinderboxFire
	if p == nil || p.Object.Object == nil {
		return nil, ErrActionRefresh
	}
	now := a.Clock
	elapsed := 0
	action := "bonus"
	if !p.Exposed {
		elapsed = 60
		action = "one-minute"
	}
	r := &srd521.ItemReceipt{RulesVersion: "srd-5.2.1", Kind: srd521.ItemUse, ItemID: p.Item.String(), Item: "Tinderbox", Action: action, TimeBefore: now, TimeAfter: now + elapsed, SourceIDs: []string{srd521.EquipmentIdentityForSlug("tinderbox")}, TinderboxFire: &srd521.TinderboxFireReceipt{TargetID: p.Object.ID.String(), Target: p.Object.Name, Fuel: p.Ruling.Fuel, Seconds: elapsed, Ignited: true}}
	if elapsed > 0 {
		if err := saveSpellClock(ctx, tx, campaign, r.TimeAfter); err != nil {
			return nil, err
		}
		recharges, err := rechargeAtDawn(ctx, tx, campaign, r.TimeBefore, r.TimeAfter, dice)
		if err != nil {
			return nil, err
		}
		r.Recharges = recharges
	}
	tag, err := tx.Exec(ctx, `UPDATE npcs SET properties=jsonb_set(properties,'{srd521_burning}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 AND location_id=$4 AND NOT properties ? 'srd521_burning'`, fmt.Sprintf("{\"cast_id\":%q}", request.ActionID), p.Object.ID, campaign, p.Ruling.Location)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() != 1 {
		return nil, ErrActionRefresh
	}
	// Existing weather and Burning contact readers consume this target-specific
	// committed item ignition. No creature is damaged by lighting a fire.
	if p.Exposed {
		r.Reason = fmt.Sprintf("The Tinderbox lights the actual exposed fuel at %s as a Bonus Action.", p.Object.Name)
	} else {
		r.Reason = fmt.Sprintf("After one uninterrupted minute with the Tinderbox, %s starts burning.", p.Object.Name)
	}
	return r, nil
}

func (e *Engine) PreviewTinderboxFire(ctx context.Context, campaign, item uuid.UUID) (*game.ActionPreview, error) {
	a, err := e.previewActorAction(ctx, campaign, game.ActionIntent{Kind: srd521.ItemUse, EntryID: item.String() + game.TinderboxFireSuffix})
	if err != nil {
		return nil, err
	}
	if a == nil {
		return nil, ErrActionRefresh
	}
	return a.Preview, nil
}
