package game

import (
	"context"
	"encoding/json"

	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// ReadConfirmedTravelVisit reports only arrivals committed by the authenticated
// character's SRD travel confirmation. It does not read the shared discovery
// flag, infer a visit from current location, or claim other movement paths.
func ReadConfirmedTravelVisit(ctx context.Context, db statedb.DBTX, campaign, actor, owner, destination uuid.UUID) (bool, error) {
	if owner == uuid.Nil || destination == uuid.Nil {
		return false, nil
	}
	_, pc, err := ReadActionSnapshot(ctx, db, campaign, actor, owner, false)
	if err != nil {
		return false, err
	}
	var state struct {
		Visits map[uuid.UUID]bool `json:"srd521_travel_visits"`
	}
	if err := json.Unmarshal(pc.Stats, &state); err != nil {
		return false, err
	}
	return state.Visits[destination], nil
}
