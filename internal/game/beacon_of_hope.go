package game

import (
	"context"
	"slices"

	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
)

// BeaconOfHopeCastID returns the live Beacon of Hope cast on target at
// campaign second now, or "". The caster's saved Concentration is the
// authority, so its end ends the benefit at once.
func BeaconOfHopeCastID(ctx context.Context, database statedb.DBTX, campaign, target uuid.UUID, now int) (string, error) {
	effects, err := ReadCohortEffects(ctx, database, campaign, target, srd521.BeaconOfHopeSpell, now)
	if err != nil || len(effects) == 0 {
		return "", err
	}
	return effects[0].Concentration.ID, nil
}

func init() {
	cohortEncounterSpells = append(cohortEncounterSpells, srd521.BeaconOfHopeSpell)
}

// prepareBeaconOfHope offers every creature within range: the caster, its
// owner's characters that are not dead and the ruled creatures of the scene. In
// a fight it offers the creatures on the caster's side of it. Any number of them
// may be chosen.
func prepareBeaconOfHope(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, self CohortTarget, rangeFeet int, lock bool) (string, error) {
	encounter, err := activeEncounter(ctx, database, campaign.ID)
	if err != nil {
		return "", err
	}
	if encounter != nil {
		plan.Targets = fightSide(encounter, self, rangeFeet)
		plan.MaxTargets = max(2, len(plan.Targets))
		return "", nil
	}
	needs := cohortNeeds{rangeFeet: rangeFeet}
	characters, err := readCohortCharacters(ctx, database, campaign, pc, needs, lock)
	if err != nil {
		return "", err
	}
	creatures, err := readCohortCreatures(ctx, database, campaign, pc, needs, lock)
	if err != nil {
		return "", err
	}
	characters = slices.DeleteFunc(characters, func(t CohortTarget) bool {
		saves, err := srd521.DecodeDeathSaves(t.Raw)
		return err != nil || saves.Dead
	})
	plan.Targets = append(append([]CohortTarget{self}, characters...), creatures...)
	// MaxTargets above one selects a list, even when only one is offered.
	plan.MaxTargets = max(2, len(plan.Targets))
	return "", nil
}

// beaconChangesRoll reports an action whose roll Beacon of Hope changes on its
// actor: a Wisdom or declared save, a Death Saving Throw or its own healing.
func beaconChangesRoll(intent ActionIntent) bool {
	switch intent.Kind {
	case srd521.SavingThrow:
		return intent.Ability == "wisdom"
	case srd521.SaveDamageResolve, srd521.DeathSave, srd521.CounterspellReact, srd521.ConsumableUse,
		combat.EncounterSecondWind, combat.EncounterWholeness, combat.EncounterStart:
		return true
	}
	return false
}
