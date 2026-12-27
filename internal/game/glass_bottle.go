package game

import (
	"context"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// GlassBottleProfile is the profile that the owner agrees to for a Glass Bottle: AC 13
// and 2 Hit Points.
const GlassBottleProfile = "tiny-fragile-glass-bottle-13-2-v1"

// GlassBottleDeclaration is the owner's ruling that a known object is a Glass Bottle.
type GlassBottleDeclaration struct {
	Actor    uuid.UUID `json:"actor_id"`
	Object   uuid.UUID `json:"object_id"`
	Location uuid.UUID `json:"location_id"`
	Profile  string    `json:"profile"`
}

// Valid reports a complete ruling with that profile.
func (d GlassBottleDeclaration) Valid() bool {
	return d.Actor != uuid.Nil && d.Object != uuid.Nil && d.Location != uuid.Nil && d.Profile == GlassBottleProfile
}

// GlassBottleBody is the object that the profile describes.
func GlassBottleBody() (srd521.ObjectBody, error) {
	b, err := srd521.NewObjectBody("glass", "tiny", true, nil)
	b.Holds = "bottle-glass"
	return b, err
}

// ReadGlassBottleCandidate reads the object when it can be such a bottle, or nil.
func ReadGlassBottleCandidate(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, object uuid.UUID) (*CohortTarget, error) {
	targets, err := readCohortObjects(ctx, db, c, pc, []uuid.UUID{object}, cohortNeeds{anywhere: true}, true)
	if err != nil || len(targets) != 1 {
		return nil, err
	}
	target := targets[0]
	f := target.Object
	if target.Body != nil || f.ArmorClass != srd521.ObjectArmorClass("glass") || f.Magical == nil || *f.Magical || *f.Attended || *f.Flammable || !*f.Sight || f.Cover == "total" {
		return nil, nil
	}
	return &target, nil
}
