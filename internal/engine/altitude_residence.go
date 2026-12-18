package engine

import (
	"context"
	"encoding/json"
	"errors"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// DeclareAltitude starts or confirms today's observed residence. Nothing
// can be backdated: same elevation and native fact preserve the proven
// interval, while a different fact starts it at the actual campaign clock.
func (e *Engine) DeclareAltitude(ctx context.Context, campaign, owner uuid.UUID, d game.AltitudeDeclaration) (*game.AltitudeResidence, error) {
	if owner == uuid.Nil {
		return nil, ErrRulingNotFound
	}
	if err := d.Validate(); err != nil {
		return nil, RulingRefusal{Reason: err.Error()}
	}
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return nil, err
	}
	defer done()
	c, pc, err := game.ReadActionSnapshot(ctx, tx, campaign, d.Actor, owner, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrRulingNotFound
	}
	if err != nil {
		return nil, err
	}
	now, err := game.ReadSpellClock(ctx, tx, campaign)
	if err != nil {
		return nil, err
	}
	encounter, err := game.ReadEncounter(ctx, tx, campaign)
	if err != nil {
		return nil, err
	}
	if c.Status != domain.CampaignStatusActive || pc.CurrentLocationID == nil || *pc.CurrentLocationID != d.Location || game.AltitudeRevision(pc, now, encounter) != d.Revision {
		return nil, conflict("Refresh current altitude scene before ruling.")
	}
	var present bool
	if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM locations WHERE campaign_id=$1 AND id=$2)", campaign, d.Location).Scan(&present); err != nil {
		return nil, err
	}
	if !present {
		return nil, ErrRulingNotFound
	}
	old, err := game.ReadAltitudeResidence(pc.Stats)
	if err != nil {
		return nil, conflict("Altitude residence unreadable.")
	}
	r := &game.AltitudeResidence{ID: uuid.New(), Location: d.Location, Feet: *d.Feet, Native: *d.Native, Since: now}
	if old != nil && old.Location == d.Location && old.Feet == *d.Feet && old.Native == *d.Native && old.Since <= now {
		r = old
	}
	raw, err := json.Marshal(r)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_altitude_residence}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, raw, pc.ID, campaign); err != nil {
		return nil, err
	}
	if err := recordRuling(ctx, tx, campaign, "gm_altitude_residence", struct{}{}, "GM ruling: current elevation and residence recorded."); err != nil {
		return nil, err
	}
	return r, nil
}
