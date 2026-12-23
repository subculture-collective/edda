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

var prismaticColors = []string{"", "Red", "Orange", "Yellow", "Green", "Blue", "Indigo", "Violet"}

// Each creature rolls its own rays and one Dexterity save, including when
// an eight produces a pair. No condition from the first ray changes the save.
func confirmPrismaticSpray(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dc int, dice srd521.Dice) error {
	if plan.Area == nil || !activeEncounter(encounter) {
		return ErrActionRefresh
	}
	for _, t := range plan.Area.Creatures {
		roll, err := srd521.RollPrismaticSpray(dice)
		if err != nil {
			return err
		}
		saver, err := saverFor(ctx, tx, campaignID, pc.ID, pc.CurrentLocationID, t.ID, "dexterity", t.Cover, dc, encounter)
		if err != nil {
			return err
		}
		heightened := plan.Metamagic.Names("heightened-spell", t.ID)
		saver.Save.Disadvantage = saver.Save.Disadvantage || heightened
		protection := plan.Protection(t.ID)
		saver.Save.AutoSucceed = saver.Save.AutoSucceed || protection != ""
		save, err := saver.Save.Roll(dice)
		if err != nil {
			return err
		}
		roll.SaveDice = save.Dice
		outcome := saveWord(save.Success, "dexterity")
		switch {
		case protection != "":
			outcome += " (" + protection + ")"
		case heightened:
			outcome += " (Heightened Spell, with Disadvantage)"
		}
		result := srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Prismatic: roll}
		var labels, effects []string
		killed := false
		for i, ray := range roll.Rays {
			labels = append(labels, fmt.Sprintf("ray %d (%s)", ray.Face, prismaticColors[ray.Face]))
			rayID := fmt.Sprintf("%s:%s:%d", request.ActionID, t.ID, i)
			effect := "no effect"
			switch {
			case killed:
				effect = "the creature has already died"
			case ray.DamageType != "":
				amount := srd521.PrismaticRayDamage(ray.Total, save.Success)
				effect = "no damage"
				if protection == "" {
					parts := []srd521.DamagePart{{Type: ray.DamageType, Amount: amount}}
					h, err := damageAreaTarget(ctx, tx, campaignID, t.ID, saver.Character, parts, "area-"+rayID, encounter, dice)
					if err != nil {
						return err
					}
					killed = h.Killed
					if result.HPBefore == nil {
						result.HPBefore = h.HPBefore
					}
					result.HPAfter = h.HPAfter
					effect = "takes " + damageList(parts) + " damage" + h.Note
				}
			case !save.Success && ray.Face == 6:
				effect, err = confirmPrismaticIndigo(ctx, tx, campaignID, pc, t, encounter, rayID, dc, dice)
			case !save.Success && ray.Face == 7:
				effect, err = confirmPrismaticViolet(ctx, tx, campaignID, pc, t, encounter, rayID, dc, dice, plan.Area.Violet)
			}
			if err != nil {
				return err
			}
			effects = append(effects, effect)
		}
		result.Outcome = strings.Join(labels, " and ") + ": " + outcome + ": " + strings.Join(effects, ", then ")
		r.Results = append(r.Results, result)
	}
	return nil
}
