package engine

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// beaconDice is the dice source for a healing roll on healee at campaign second
// now: a live Beacon of Hope shows every healing die at its largest face.
func beaconDice(ctx context.Context, tx pgx.Tx, campaignID, healee uuid.UUID, now int, dice srd521.Dice) (srd521.Dice, error) {
	cast, err := game.BeaconOfHopeCastID(ctx, tx, campaignID, healee, now)
	if err != nil {
		return nil, err
	}
	return srd521.BeaconDice(cast != "", dice), nil
}
