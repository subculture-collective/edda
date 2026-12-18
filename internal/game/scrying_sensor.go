package game

import (
	"context"
	"encoding/json"
	"errors"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"time"
)

// LiveScryingSensor follows the actual target row rather than retaining a
// stale location. RelativeDistance is the original authorized point relative
// to that creature; no coordinate or path is fabricated. Crossing scenes
// requires renewed same-plane facts for perception, not a new sensor.
type LiveScryingSensor struct {
	Sensor         srd521.ScryingSensor
	CasterLocation uuid.UUID
	TargetLocation uuid.UUID
	TargetRevision time.Time
	PlaneKnown     bool
	Blocked        bool
}

func ReadLiveScryingSensor(ctx context.Context, db statedb.DBTX, campaign, caster uuid.UUID, now int, lock bool) (*LiveScryingSensor, error) {
	suffix := ""
	if lock {
		suffix = " FOR UPDATE"
	}
	var raw []byte
	var casterLoc uuid.UUID
	err := db.QueryRow(ctx, `SELECT stats,current_location_id FROM player_characters WHERE id=$1 AND campaign_id=$2 AND hp>0 AND status='active' AND current_location_id IS NOT NULL`+suffix, caster, campaign).Scan(&raw, &casterLoc)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if json.Unmarshal(raw, &envelope) != nil || envelope.Build.Casting == nil {
		return nil, nil
	}
	conditions, err := srd521.DecodeConditions(raw)
	if err != nil || conditions.IsIncapacitated() {
		return nil, nil
	}
	sensor, err := srd521.DecodeScryingSensor(raw, caster, envelope.Build.Casting.Concentration, now)
	if err != nil || sensor == nil {
		return nil, nil
	}
	var committed bool
	if err := db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM turn_attempts WHERE campaign_id=$1 AND id=$2 AND status='completed')`, campaign, sensor.Cast).Scan(&committed); err != nil {
		return nil, err
	}
	if !committed {
		return nil, nil
	}
	var targetLoc uuid.UUID
	var targetRevision time.Time
	err = db.QueryRow(ctx, `SELECT n.location_id,n.updated_at FROM npcs n WHERE n.id=$1 AND n.campaign_id=$2 AND n.alive AND n.hp>0 AND n.location_id IS NOT NULL AND EXISTS(SELECT 1 FROM session_logs l WHERE l.campaign_id=n.campaign_id AND n.id=ANY(l.npcs_involved))`+suffix, sensor.Target, campaign).Scan(&targetLoc, &targetRevision)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	p := &LiveScryingSensor{Sensor: *sensor, CasterLocation: casterLoc, TargetLocation: targetLoc, TargetRevision: targetRevision}
	p.PlaneKnown = casterLoc == sensor.InitialCasterLocation && targetLoc == sensor.InitialTargetLocation
	var view srd521.ScryingView
	if readContact(raw, srd521.ScryingViewKey, &view) && view.Valid() && view.Cast == sensor.Cast && view.CasterLocation == casterLoc && view.TargetLocation == targetLoc {
		p.PlaneKnown = true
	}
	p.Blocked, err = clairvoyanceWardUnknown(ctx, db, campaign, targetLoc, now, lock)
	if err != nil {
		return nil, err
	}
	return p, nil
}
func prepareScryingObservation(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, now int, lock bool) (string, error) {
	const reason = "No current authorized observation through a live Scrying sensor."
	p, err := ReadLiveScryingSensor(ctx, db, campaign.ID, pc.ID, now, lock)
	if err != nil {
		return "", err
	}
	if p == nil || !p.PlaneKnown || p.Blocked {
		return reason, nil
	}
	var view srd521.ScryingView
	if !readContact(pc.Stats, srd521.ScryingViewKey, &view) || !view.Valid() || view.At != now || view.Cast != p.Sensor.Cast || view.CasterLocation != p.CasterLocation || view.TargetLocation != p.TargetLocation || !view.TargetRevision.Equal(p.TargetRevision) {
		return reason, nil
	}
	plan.Scrying = &ScryingPlan{Sensor: p, View: &view}
	return "", nil
}
func ProjectScryingOrb(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, observer domain.PlayerCharacter, sheet *srd521.CharacterSheet, now int) error {
	if observer.CurrentLocationID == nil || observer.Status != "active" || observer.HP <= 0 {
		return nil
	}
	var access srd521.ScryingOrbAccess
	if !readContact(observer.Stats, srd521.ScryingOrbKey, &access) || !access.Valid(*observer.CurrentLocationID) || access.At != now || !*access.ClearPath || access.Obscurement == "heavy" {
		return nil
	}
	canSee, err := qualifiedOrbSight(ctx, db, campaign, observer, access.ClairvoyanceOrbAccess, now)
	if err != nil || !canSee {
		return err
	}
	sensor, err := ReadLiveScryingSensor(ctx, db, campaign, access.Caster, now, false)
	if err != nil {
		return err
	}
	if sensor == nil || !sensor.PlaneKnown || sensor.Blocked || sensor.Sensor.Cast != access.Cast || sensor.TargetLocation != access.Location || !access.TargetRevision.Equal(sensor.TargetRevision) {
		return nil
	}
	sheet.Capabilities = append(sheet.Capabilities, srd521.Capability{ID: "scrying-visible-orb", Label: "You see a luminous orb about the size of the caster's fist.", SourceID: srd521.SourceID(srd521.ScryingSpell), Playable: false})
	return nil
}
