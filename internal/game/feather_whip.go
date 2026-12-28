package game

import (
	"context"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// liveWhip is the whip of a Feather Token that floats where the character is, or nil.
func liveWhip(pc domain.PlayerCharacter, now int) *StoryMagic {
	for _, m := range StoryMagicOn(pc.Stats, pc.CurrentLocationID, now) {
		if m.Spell == srd521.WhipID && m.Told != nil {
			return &m
		}
	}
	return nil
}

// whipReaches keeps the creatures that the floating whip can lash at. Its attack starts from
// the whip and not from its user.
func whipReaches(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan) (string, error) {
	encounter, err := activeEncounter(ctx, database, campaign.ID)
	if err != nil {
		return "", err
	}
	last := plan.Whip.Told.Beside
	plan.Targets = slices.DeleteFunc(plan.Targets, func(t CohortTarget) bool {
		if last != uuid.Nil && encounter != nil && slices.ContainsFunc(encounter.Actors, func(a combat.EncounterActor) bool { return a.ID == last }) {
			return t.ID != last && !encounter.InReach(last, t.ID, srd521.WhipFliesFeet)
		}
		return t.Distance > srd521.WhipReachFeet
	})
	if len(plan.Targets) == 0 {
		return "The whip reaches no creature that you can see.", nil
	}
	for i := range plan.Targets {
		plan.Targets[i].Distance, plan.Targets[i].Cover, plan.Targets[i].SwordOrigin = weaponAttackFeet, "none", true
	}
	return "", nil
}

// LashedAt records at whom the whip lashed.
func LashedAt(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, now int, whip *StoryMagic, target uuid.UUID) error {
	live, _, _, err := readStoryMagic(ctx, database, campaign, actor, now, true)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(live, func(m StoryMagic) bool { return m.Cast == whip.Cast && m.Told != nil })
	if i < 0 {
		return fmt.Errorf("the whip is gone")
	}
	live[i].Told.Beside = target
	return SaveStoryMagic(ctx, database, campaign, actor, live)
}
