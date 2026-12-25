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

// confirmHeatObject heats the metal object that the player named, or heats it again: Fire
// damage to everyone in contact with it, and a Constitution save to drop it for those that
// can. The caster burns last, since that can end the spell. Outside a fight each later use
// takes a turn of the campaign's clock.
func confirmHeatObject(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dc int, dice srd521.Dice) error {
	if r.After == nil {
		return ErrActionRefresh
	}
	heat, cast, slot := plan.Heat, r.After.ID, r.SlotLevel
	if plan.Choice == srd521.CohortRepeat {
		slot = plan.RepeatSlot
		if !activeEncounter(encounter) {
			r.TimeAfter += srd521.NextTurnSeconds
		}
	}
	tell := func(outcome string) {
		r.Results = append(r.Results, srd521.CohortResult{Target: "“" + heat.Object.What + "”", Outcome: outcome})
	}
	if len(heat.Near) == 0 {
		tell("glows red-hot; nobody is in contact with it")
		return game.SaveHeated(ctx, tx, campaignID, pc.ID, cast, heat.Object)
	}
	rolls, total, err := srd521.RollCohortDice(srd521.HeatMetalDice(slot), 8, dice)
	if err != nil {
		return err
	}
	r.Dice, r.Total = rolls, total
	tell(fmt.Sprintf("glows red-hot: %d Fire damage to whoever is in contact with it", total))
	near := slices.Clone(heat.Near)
	slices.SortStableFunc(near, func(a, b game.CohortTarget) int {
		if a.ID == pc.ID {
			return 1
		}
		if b.ID == pc.ID {
			return -1
		}
		return 0
	})
	for _, t := range near {
		h, err := damageAreaTarget(ctx, tx, campaignID, t.ID, t.Kind != "creature", []srd521.DamagePart{{Type: "fire", Amount: total}}, "heat-metal-"+request.ActionID.String(), encounter, dice)
		if err != nil {
			return err
		}
		outcome := fmt.Sprintf("takes %d fire damage%s", h.Taken, h.Note)
		down := h.Killed || h.HPAfter != nil && *h.HPAfter == 0
		seared := false
		switch {
		case h.Taken == 0:
		case down:
			if !heat.Wears(t.ID) {
				heat.Drops(t.ID)
			}
			if h.Killed && t.Kind == "creature" {
				outcome += " and falls"
			}
		case heat.Holds(t.ID):
			held, says, err := savesWith(ctx, tx, campaignID, pc.ID, pc.CurrentLocationID, t.ID, "constitution", dc, encounter, dice)
			if err != nil {
				return err
			}
			if seared = held; held {
				outcome += "; it " + says + " and keeps hold"
			} else {
				heat.Drops(t.ID)
				outcome += "; it " + says + " and drops it"
			}
		case heat.Wears(t.ID):
			seared = true
			outcome += "; it can't get rid of it"
		}
		if seared {
			outcome += ": Disadvantage on its attack rolls and ability checks until the start of your next turn"
			if activeEncounter(encounter) && encounterActor(encounter, t.ID) != nil {
				encounter.AddTurnEffect(combat.TurnEffect{ID: cast + ":seared", Kind: combat.TurnEffectSeared, Spell: srd521.HeatMetalSpell, CasterID: pc.ID, TargetID: t.ID}, 1)
			}
		}
		r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: outcome, HPBefore: h.HPBefore, HPAfter: h.HPAfter})
	}
	lasts, err := concentrates(ctx, tx, campaignID, pc.ID, cast)
	if err != nil {
		return err
	}
	if !lasts {
		r.After = nil
		r.Results = append(r.Results, srd521.CohortResult{Target: plan.Spell.Label, Outcome: "ends at once: you lose your Concentration"})
		return nil
	}
	return game.SaveHeated(ctx, tx, campaignID, pc.ID, cast, heat.Object)
}
