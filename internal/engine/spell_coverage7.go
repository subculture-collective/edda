package engine

import (
	"context"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// prismaticColors name the eight rays by their d8 face.
var prismaticColors = []string{"", "Red", "Orange", "Yellow", "Green", "Blue", "Indigo", "Violet", "the eighth ray"}

// confirmPrismaticSpray rolls each ruled creature's own d8 ray and its
// Dexterity save (#1387). Rays 1 to 5 deal 12d6 of their type, half on a
// success; the d8 is each creature's own and the caster chooses none. Rays 6, 7
// and 8 are #1388, #1389 and #1390 and are not played: a creature that rolls
// one is unaffected and rolls no save.
func confirmPrismaticSpray(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dc int, dice srd521.Dice) error {
	ruled := plan.Area
	if ruled == nil {
		return ErrActionRefresh
	}
	for _, t := range ruled.Creatures {
		ray, err := srd521.RollPrismaticRay(dice)
		if err != nil {
			return err
		}
		label := fmt.Sprintf("ray %d (%s)", ray.Face, prismaticColors[ray.Face])
		if ray.DamageType == "" {
			r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: label + " is not played yet (#1388, #1389, #1390): it is unaffected"})
			continue
		}
		saver, err := saverFor(ctx, tx, campaignID, pc.ID, pc.CurrentLocationID, t.ID, "dexterity", t.Cover, dc, encounter)
		if err != nil {
			return err
		}
		// Heightened Spell: the named creature saves with Disadvantage. Careful
		// Spell: a protected creature succeeds without a roll and takes nothing.
		heightened := plan.Metamagic.Names("heightened-spell", t.ID)
		saver.Save.Disadvantage = saver.Save.Disadvantage || heightened
		careful := plan.Metamagic.Names("careful-spell", t.ID)
		ok := careful
		if !careful {
			if ok, err = saver.Save.Resolve(dice); err != nil {
				return err
			}
		}
		var parts []srd521.DamagePart
		if amount := srd521.PrismaticRayDamage(ray.Total, ok); amount > 0 && !careful {
			parts = append(parts, srd521.DamagePart{Type: ray.DamageType, Amount: amount})
		}
		h, err := damageAreaTarget(ctx, tx, campaignID, t.ID, saver.Character, parts, "area-"+request.ActionID.String(), encounter, dice)
		if err != nil {
			return err
		}
		outcome := label + ": " + saveWord(ok, "dexterity")
		switch {
		case careful:
			outcome += " (Careful Spell)"
		case heightened:
			outcome += " (Heightened Spell, with Disadvantage)"
		}
		if len(parts) == 0 {
			outcome += ": no damage"
		} else {
			outcome += fmt.Sprintf(": takes %s damage", damageList(parts))
		}
		r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: outcome + h.Note, HPBefore: h.HPBefore, HPAfter: h.HPAfter})
	}
	return nil
}
