package engine

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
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

// beaconSave gives s Advantage on a Wisdom saving throw while id is under a
// live Beacon of Hope.
func beaconSave(ctx context.Context, tx pgx.Tx, campaignID, id uuid.UUID, ability string, encounter *combat.Encounter, s *areaSaver) error {
	if ability != "wisdom" {
		return nil
	}
	now, err := damageClock(ctx, tx, campaignID, encounter)
	if err != nil {
		return err
	}
	cast, err := game.BeaconOfHopeCastID(ctx, tx, campaignID, id, now)
	if err != nil || cast == "" {
		return err
	}
	s.Save.Advantage = true
	s.Notes = append(s.Notes, srd521.BeaconOfHopeAdvantage)
	return nil
}
