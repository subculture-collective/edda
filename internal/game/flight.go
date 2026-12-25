package game

import (
	"context"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// FlyingSource is the Flying rule's content ID.
const FlyingSource = "srd-5.2.1:content/rules-glossary/flying"

// ReadFlight reads the actor's trusted flight. A live Fly spell, Potion of
// Flying, Gaseous Form or Wind Walk lets its creature hover; a flying item does not.
func ReadFlight(ctx context.Context, database statedb.DBTX, campaignID, actorID uuid.UUID, stats []byte) (*srd521.Flight, error) {
	flight, err := srd521.DecodeFlight(stats)
	if err != nil || flight == nil || flight.Hover {
		return flight, err
	}
	now, err := ReadSpellClock(ctx, database, campaignID)
	if err != nil {
		return nil, err
	}
	if srd521.WindWalkOn(stats, now).IsCloud(now) {
		flight.Hover = true
		return flight, nil
	}
	fly, err := ReadCohortEffects(ctx, database, campaignID, actorID, srd521.FlySpell, now)
	if err != nil {
		return nil, err
	}
	if flight.Hover = slices.ContainsFunc(fly, func(e CohortEffect) bool { return e.Item == nil }); flight.Hover {
		return flight, nil
	}
	mist, err := GaseousFormOn(ctx, database, campaignID, actorID, now)
	flight.Hover = mist != nil
	return flight, err
}
