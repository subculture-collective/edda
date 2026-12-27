package engine

import (
	"context"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// mendAlly gives Hit Points to another creature that a class feature heals and says what
// happened. scene is the fight, or the Gathering outside one, where a dying character wakes.
func mendAlly(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, prepared *game.StoredAction, scene *combat.Encounter, id uuid.UUID, total int, dice srd521.Dice) (string, error) {
	a := encounterActor(scene, id)
	if a == nil || a.Player || a.HP <= 0 && !scene.CanHeal(*a) {
		return "", ErrActionRefresh
	}
	if scene.Gathered() {
		target := prepared.Companion(id)
		if target == nil {
			return "", ErrActionRefresh
		}
		healed, err := healCohortTarget(ctx, tx, campaign, *target, total, nil, dice)
		return healed.Outcome, err
	}
	if err := mendInFight(ctx, tx, campaign, scene, a, total); err != nil {
		return "", err
	}
	return regainsNow(scene, id, total), nil
}

// mendInFight gives a creature of the fight Hit Points, unless something keeps it from
// regaining any.
func mendInFight(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, scene *combat.Encounter, a *combat.EncounterActor, total int) error {
	hp := min(a.MaxHP, a.HP+total)
	if scene.HealingBlocked(a.ID) || hp == a.HP {
		return nil
	}
	if err := guarded(ctx, tx, `UPDATE npcs SET hp=$1,updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 AND alive`, hp, a.ID, campaign); err != nil {
		return err
	}
	scene.SetHP(a.ID, hp)
	return nil
}

// saveTouched keeps the conditions that a Lay On Hands left on its creature: on its actor
// in a fight, and in its record outside one.
func saveTouched(ctx context.Context, tx pgx.Tx, campaign, pc uuid.UUID, prepared *game.StoredAction, scene *combat.Encounter, id uuid.UUID, conditions srd521.Conditions) error {
	if !scene.Gathered() {
		if a := encounterActor(scene, id); a != nil {
			a.Conditions = conditions
		}
		return nil
	}
	if target := prepared.Companion(id); target != nil && target.Kind == "creature" {
		return saveIndigoConditions(ctx, tx, campaign, id, conditions)
	} else if target == nil && id != pc {
		return ErrActionRefresh
	}
	return saveConditions(ctx, tx, campaign, id, conditions)
}
