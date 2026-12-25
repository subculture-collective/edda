package game

import (
	"context"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// leapFeet is how far a bolt of Chain Lightning or a Chromatic Orb leaps from one target
// to another.
const leapFeet = 30

// prepareLeaps finds whom Chain Lightning or Chromatic Orb can leap to. The storyteller
// says who stands within 30 feet of whom. Without that only those count whose distances
// from the caster leave no doubt. A target that a leap reaches needn't be within the
// caster's own range or sight, so plan.Targets gets it with Leap set: it can't come first.
func prepareLeaps(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, slot int, lock bool) error {
	bolts := plan.Spell.ID == srd521.ChainLightningSpell
	most, steps := srd521.ChromaticTargets(slot), srd521.ChromaticTargets(slot)-1
	if bolts {
		// Every other bolt leaps from the first target.
		most, steps = srd521.ChainLightningTargets(slot), 1
	}
	plan.Linked, plan.ChainFromFirst, plan.MaxTargets = true, bolts, 1
	if len(plan.Targets) == 0 {
		return nil
	}
	here, err := readCohortCreatures(ctx, database, campaign, pc, cohortNeeds{anywhere: true}, lock)
	if err != nil {
		return err
	}
	if here, err = withDefense(ctx, database, campaign.ID, here, lock); err != nil {
		return err
	}
	if bolts {
		objects, err := readCohortObjects(ctx, database, campaign, pc, nil, cohortNeeds{anywhere: true}, lock)
		if err != nil {
			return err
		}
		here = append(here, objects...)
	}
	if plan.Chain = ReadChainLinks(pc.Stats, pc.CurrentLocationID); plan.Chain == nil {
		plan.Chain = sureLinks(here)
	}
	if len(plan.Chain) == 0 {
		return nil
	}
	plan.MaxTargets = most
	reached := []uuid.UUID{}
	for _, t := range plan.Targets {
		reached = append(reached, t.ID)
	}
	for range steps {
		var next []CohortTarget
		for _, t := range here {
			if !slices.Contains(reached, t.ID) && slices.ContainsFunc(reached, func(from uuid.UUID) bool { return slices.Contains(plan.Chain[from], t.ID) }) {
				t.Leap, t.Detail = true, " (only a leap reaches it)"
				next = append(next, t)
			}
		}
		for _, t := range next {
			reached = append(reached, t.ID)
		}
		plan.Targets = append(plan.Targets, next...)
	}
	return nil
}

// sureLinks are the pairs that surely stand within 30 feet of each other, wherever they
// stand around the caster: at 10 and 15 feet from the caster two creatures do.
func sureLinks(here []CohortTarget) map[uuid.UUID][]uuid.UUID {
	var links map[uuid.UUID][]uuid.UUID
	for _, x := range here {
		for _, y := range here {
			if x.ID != y.ID && x.Distance+y.Distance <= leapFeet {
				if links == nil {
					links = map[uuid.UUID][]uuid.UUID{}
				}
				links[x.ID] = append(links[x.ID], y.ID)
			}
		}
	}
	return links
}
