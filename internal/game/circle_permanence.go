package game

import (
	"context"
	"errors"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type CircleProgress struct {
	LastCast uuid.UUID
	Day      int
	Streak   int
}

// CircleClock requires a persisted campaign date, never the legacy preview default.
func CircleClock(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, lock bool) (int, bool, error) {
	q := "SELECT (day-1)*86400+hour*3600+minute*60+second FROM campaign_time WHERE campaign_id=$1"
	if lock {
		q += " FOR UPDATE"
	}
	var now int
	err := db.QueryRow(ctx, q, campaign).Scan(&now)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	return now, err == nil, err
}

// ReadCircleFloor only resolves durable identities in the acting campaign.
func ReadCircleFloor(ctx context.Context, db statedb.DBTX, campaign, id uuid.UUID, lock bool) (*srd521.CircleFloor, error) {
	q := "SELECT id,scene_id,plane,east,north,elevation,recorded_at,coalesce(sigil,''),coalesce(provenance,'') FROM srd521_circle_floors WHERE campaign_id=$1 AND id=$2"
	if lock {
		q += " FOR UPDATE"
	}
	var f srd521.CircleFloor
	err := db.QueryRow(ctx, q, campaign, id).Scan(&f.ID, &f.Scene, &f.Plane, &f.Center[0], &f.Center[1], &f.Center[2], &f.RecordedAt, &f.Sigil, &f.Provenance)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &f, nil
}

func ReadCircleProgress(ctx context.Context, db statedb.DBTX, campaign, floor, caster uuid.UUID) (CircleProgress, error) {
	var p CircleProgress
	err := db.QueryRow(ctx, "SELECT cast_id, completed_day, streak FROM srd521_circle_paid_days WHERE campaign_id=$1 AND floor_id=$2 AND caster_id=$3 ORDER BY completed_day DESC LIMIT 1", campaign, floor, caster).Scan(&p.LastCast, &p.Day, &p.Streak)
	if errors.Is(err, pgx.ErrNoRows) {
		return CircleProgress{}, nil
	}
	return p, err
}

// CircleFloorView reveals a current scene's floor identity to its own GM
// author without exposing any unknown sigil in the authoring picker.
type CircleFloorView struct {
	ID        uuid.UUID `json:"id"`
	Plane     string    `json:"plane"`
	Center    [3]int    `json:"center_feet"`
	Permanent bool      `json:"permanent"`
}

type CircleAuthoringView struct {
	Actor         uuid.UUID         `json:"actor_id"`
	Scene         uuid.UUID         `json:"scene_id"`
	Revision      time.Time         `json:"actor_revision"`
	CalendarKnown bool              `json:"campaign_calendar_known"`
	Floors        []CircleFloorView `json:"floors"`
}

func CircleAuthoringFloors(ctx context.Context, db statedb.DBTX, campaign, scene uuid.UUID) ([]CircleFloorView, error) {
	rows, err := db.Query(ctx, `SELECT id,plane,east,north,elevation,sigil IS NOT NULL FROM srd521_circle_floors
 WHERE campaign_id=$1 AND scene_id=$2 ORDER BY plane,east,north,elevation,id`, campaign, scene)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	floors := []CircleFloorView{}
	for rows.Next() {
		var f CircleFloorView
		if err := rows.Scan(&f.ID, &f.Plane, &f.Center[0], &f.Center[1], &f.Center[2], &f.Permanent); err != nil {
			return nil, err
		}
		floors = append(floors, f)
	}
	return floors, rows.Err()
}
