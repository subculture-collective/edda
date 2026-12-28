package engine

import (
	"context"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// confirmSpheres sends lightning spheres at creatures, one for each target. Each discharges
// at its creature and is gone; one whose creature an earlier sphere has killed stays. It
// reports whether none is left.
func confirmSpheres(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, targets []game.CohortTarget, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dc int, dice srd521.Dice) (bool, error) {
	spheres := plan.Spheres
	if spheres == nil || len(targets) == 0 || len(targets) > spheres.Left {
		return false, ErrActionRefresh
	}
	each, dead, gone := srd521.SphereDamage(spheres.Made), map[uuid.UUID]bool{}, 0
	for i, t := range targets {
		if dead[t.ID] {
			continue
		}
		faces, total, err := srd521.RollCohortDice(each.Count, each.Sides, dice)
		if err != nil {
			return false, err
		}
		saver, err := saverFor(ctx, tx, campaign, pc.ID, pc.CurrentLocationID, t.ID, "dexterity", "none", dc, encounter)
		if err != nil || saver.Character || saver.Defense == nil {
			return false, cmpErr(err)
		}
		saver.notSpell()
		save, err := saver.Save.Roll(dice)
		if err != nil {
			return false, err
		}
		if save.Success {
			total /= 2
		}
		h, err := damageAreaTarget(ctx, tx, campaign, t.ID, false, []srd521.DamagePart{{Type: each.Type, Amount: total}}, fmt.Sprintf("sphere-%d-%s", i, request.ActionID), encounter, dice)
		if err != nil {
			return false, err
		}
		r.Dice, r.Total = append(r.Dice, faces...), r.Total+total
		dead[t.ID] = h.Killed
		gone++
		r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: fmt.Sprintf("a sphere discharges at it. It %s%s: takes %d %s damage", saveWord(save.Success, "dexterity"), saver.from(), h.Taken, each.Type) + h.Note, HPBefore: h.HPBefore, HPAfter: h.HPAfter})
	}
	magic, _, _, err := game.ReadCasterMagic(ctx, tx, campaign, pc.ID)
	if err != nil {
		return false, err
	}
	i := slices.IndexFunc(magic.Magic, func(m game.StoryMagic) bool { return m.Cast == spheres.Cast && m.Told != nil })
	if i < 0 {
		return false, ErrActionRefresh
	}
	magic.Magic[i].Told.Gone += gone
	left := spheres.Left - gone
	if left > 0 {
		r.Results = append(r.Results, srd521.CohortResult{Target: "Lightning spheres", Outcome: srd521.CountOf("sphere", left) + " left"})
		return false, game.SaveHeldMagic(ctx, tx, campaign, magic)
	}
	r.Results = append(r.Results, srd521.CohortResult{Target: "Lightning spheres", Outcome: "none is left, and your Concentration ends"})
	magic.Magic = slices.Delete(magic.Magic, i, i+1)
	return true, game.SaveHeldMagic(ctx, tx, campaign, magic)
}
