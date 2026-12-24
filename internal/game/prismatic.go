package game

import (
	"context"
	"encoding/json"

	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// The GM chooses an actual location in this campaign. The private plane
// identifiers on both locations determine whether it is a different plane.
const VioletDestinationKey = "srd521_prismatic_destination"

// PrismaticKey holds what Prismatic Spray or Prismatic Wall left on a creature until it
// next enters a fight.
const PrismaticKey = "srd521_prismatic_indigo"

func VioletDestination(ctx context.Context, db statedb.DBTX, campaign, origin, dest uuid.UUID, lock bool) (bool, error) {
	if origin == uuid.Nil || dest == uuid.Nil || dest == origin {
		return false, nil
	}
	query := `SELECT EXISTS(SELECT 1 FROM locations a JOIN locations b ON a.campaign_id=b.campaign_id
	WHERE a.campaign_id=$1 AND a.id=$2 AND b.id=$3
	AND jsonb_typeof(a.properties->'srd521_plane')='string' AND jsonb_typeof(b.properties->'srd521_plane')='string'
	AND lower(trim(a.properties->>'srd521_plane'))<>lower(trim(b.properties->>'srd521_plane'))
	AND trim(a.properties->>'srd521_plane')<>'' AND trim(b.properties->>'srd521_plane')<>''`
	if lock {
		query += " FOR SHARE OF a,b"
	}
	var ok bool
	err := db.QueryRow(ctx, query+")", campaign, origin, dest).Scan(&ok)
	return ok, err
}

func preparePrismatic(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, stats []byte, area *CohortArea, lock bool) (string, error) {
	e, err := ReadEncounter(ctx, db, campaign)
	if err != nil {
		return "", err
	}
	if e == nil || e.Status != "active" {
		return "Prismatic Spray needs an active encounter for the saves on later turns.", nil
	}
	var raw map[string]json.RawMessage
	if json.Unmarshal(stats, &raw) == nil {
		_ = json.Unmarshal(raw[VioletDestinationKey], &area.Violet)
	}
	ok, err := VioletDestination(ctx, db, campaign, area.Ruling.Location, area.Violet, lock)
	if !ok || err != nil {
		return "Prismatic Spray needs a GM destination on another plane for Violet.", err
	}
	return "", nil
}
