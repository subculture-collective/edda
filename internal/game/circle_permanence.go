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

// circleStands reads the registered floor of a known circle, and reports whether the
// circle is still what the character learned. One without a floor is.
func circleStands(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, c srd521.CircleSigil, lock bool) (*srd521.CircleFloor, bool, error) {
	if c.WorldID == uuid.Nil {
		return nil, true, nil
	}
	f, err := ReadCircleFloor(ctx, db, campaign, c.WorldID, lock)
	return f, f != nil && f.Provenance != "" && f.Sigil == c.Sequence && f.Scene == c.Location && f.Plane == c.Plane, err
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

// CircleDestinationView exposes a known spell address without its sigil.
type CircleDestinationView struct {
	ID    uuid.UUID `json:"id"`
	Label string    `json:"label"`
}

type CircleAuthoringView struct {
	Actor         uuid.UUID               `json:"actor_id"`
	Scene         uuid.UUID               `json:"scene_id"`
	Revision      time.Time               `json:"actor_revision"`
	CalendarKnown bool                    `json:"campaign_calendar_known"`
	Floors        []CircleFloorView       `json:"floors"`
	Destinations  []CircleDestinationView `json:"destinations"`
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

// CircleAuthoringDestinations returns only permanent addresses already in
// this specific actor's native known set. A stale registry entry is not offered.
func CircleAuthoringDestinations(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, stats []byte) ([]CircleDestinationView, error) {
	out := []CircleDestinationView{}
	state, ok := ReadCircleState(stats)
	if !ok {
		return out, nil
	}
	for _, known := range state.Known {
		if _, stands, err := circleStands(ctx, db, campaign, known, false); err != nil {
			return nil, err
		} else if !stands {
			continue
		}
		label, _, err := CircleLocation(ctx, db, campaign, known.Location, false)
		if err != nil {
			return nil, err
		}
		if label != "" {
			out = append(out, CircleDestinationView{ID: known.Address(), Label: label})
		}
	}
	return out, nil
}
