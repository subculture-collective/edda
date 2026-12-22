package game

import (
	"context"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// FlyingSource is the Flying rule's content ID.
const FlyingSource = "srd-5.2.1:content/rules-glossary/flying"

// ReadFlight reads the actor's trusted flight. A live Fly spell lets its
// creature hover.
func ReadFlight(ctx context.Context, database statedb.DBTX, campaignID, actorID uuid.UUID, stats []byte) (*srd521.Flight, error) {
	flight, err := srd521.DecodeFlight(stats)
	if err != nil || flight == nil || flight.Hover {
		return flight, err
	}
	now, err := ReadSpellClock(ctx, database, campaignID)
	if err != nil {
		return nil, err
	}
	fly, err := ReadCohortEffects(ctx, database, campaignID, actorID, srd521.FlySpell, now)
	if err != nil {
		return nil, err
	}
	flight.Hover = len(fly) > 0
	return flight, nil
}
