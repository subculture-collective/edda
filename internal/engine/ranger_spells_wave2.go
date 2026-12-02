package engine

import (
	"context"
	"fmt"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// confirmWave2 commits the second wave of Ranger spells' effects in the cast's
// transaction. Their effects on the caster's saved state (the flame, a
// concentration's recipients) are already in the caster's saved build.
func confirmWave2(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, prepared *game.StoredAction, sheet *srd521.CharacterSheet, targets []game.CohortTarget, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	plan := prepared.Cohort
	spell, first := plan.Spell, targets[0]
	result := func(t game.CohortTarget, outcome string) {
		r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: outcome})
	}
	switch spell.ID {
	case srd521.DruidcraftSpell:
		outcome, ok := srd521.DruidcraftOutcome(plan.Choice, plan.Weather)
		if !ok {
			return ErrActionRefresh
		}
		result(first, outcome)
	case srd521.ElementalismSpell:
		outcome, ok := srd521.ElementalismOutcome(plan.Choice)
		if !ok {
			return ErrActionRefresh
		}
		result(first, outcome)
	case srd521.ProduceFlameSpell:
		switch plan.Choice {
		case "":
			result(first, "a flame appears in your hand for 10 minutes, shedding "+srd521.FlameLight+". Casting it again ends it; you can dismiss it with no action")
		case srd521.CohortExtinguish:
			result(first, "your flame is dismissed")
		case srd521.FlameAttack:
			_, err := confirmSpellAttack(ctx, tx, campaignID, pc, sheet, plan, first, encounter, request, r, dice)
			return err
		default:
			return ErrActionRefresh
		}
	case srd521.ProtectionFromEnergySpell:
		result(first, fmt.Sprintf("has Resistance to %s damage for up to 1 hour", plan.Choice))
	case srd521.SpeakWithPlantsSpell:
		outcome := "the plants in a 30-foot Emanation around you can talk with you for 10 minutes; they follow simple commands and cannot move or uproot, and they tell nothing of the past day"
		if len(plan.PlantEvents) > 0 {
			outcome = "the plants in a 30-foot Emanation around you can talk with you for 10 minutes; they follow simple commands and cannot move or uproot. From the past day they tell:"
			for _, e := range plan.PlantEvents {
				outcome += fmt.Sprintf(" %d hours ago, %s;", e.HoursAgo, e.Event)
			}
			outcome = strings.TrimSuffix(outcome, ";")
		}
		result(first, outcome)
	case srd521.LocateAnimalsOrPlants:
		label := "The closest " + srd521.LocateKind(plan.Choice)
		if plan.Found == nil {
			r.Results = append(r.Results, srd521.CohortResult{Target: label, Outcome: "none is sensed within 5 miles"})
			break
		}
		r.Results = append(r.Results, srd521.CohortResult{Target: label, Outcome: fmt.Sprintf("is %d feet away, to the %s", plan.Found.DistanceFeet, plan.Found.Direction)})
	default:
		return ErrActionRefresh
	}
	return nil
}
