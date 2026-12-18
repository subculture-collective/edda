package game

import (
	"context"
	"encoding/json"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

const GlassBottleKey = "srd521_agreed_glass_bottle"
const GlassBottleProfile = "tiny-fragile-glass-bottle-13-2-v1"

type GlassBottle struct {
	Profile string `json:"profile"`
	HP      int    `json:"hp"`
}
type GlassBottleDeclaration struct {
	Actor    uuid.UUID `json:"actor_id"`
	Object   uuid.UUID `json:"object_id"`
	Location uuid.UUID `json:"location_id"`
	Profile  string    `json:"profile"`
}

func (d GlassBottleDeclaration) Valid() bool {
	return d.Actor != uuid.Nil && d.Object != uuid.Nil && d.Location != uuid.Nil && d.Profile == GlassBottleProfile
}
func readGlassBottle(raw []byte) (*GlassBottle, bool) {
	if len(raw) == 0 {
		return nil, true
	}
	var b GlassBottle
	if !exactFields(raw, "profile", "hp") || json.Unmarshal(raw, &b) != nil || b.Profile != GlassBottleProfile || b.HP < 0 || b.HP > 2 {
		return nil, false
	}
	return &b, true
}
func ReadGlassBottleCandidate(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, object uuid.UUID) (*CohortTarget, error) {
	targets, err := readCohortObjects(ctx, db, c, pc, []uuid.UUID{object}, cohortNeeds{anywhere: true}, true)
	if err != nil || len(targets) != 1 {
		return nil, err
	}
	target := targets[0]
	f := target.Object
	if target.GlassBottle != nil || f.ArmorClass != 13 || f.Magical == nil || *f.Magical || *f.Attended || *f.Flammable || !*f.Sight || f.Cover == "total" {
		return nil, nil
	}
	return &target, nil
}
