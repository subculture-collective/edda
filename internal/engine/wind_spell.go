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

// blownBack pushes creature id up to feet straight away from the caster. It returns the
// words that follow its name.
func blownBack(encounter *combat.Encounter, id uuid.UUID, feet int) string {
	if !activeEncounter(encounter) || encounterActor(encounter, id) == nil {
		return fmt.Sprintf("is pushed %d feet away from you", feet)
	}
	moved := encounter.Blast(id, feet)
	if moved == 0 {
		return "stays where it is, because something is in the way"
	}
	return fmt.Sprintf("is pushed %d feet away from you: the distance is now %d feet", moved, encounter.DistanceTo(id))
}

// applyGust makes everyone in the Line of a new Gust of Wind save against the push.
func applyGust(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, area srd521.AreaSpell, ruled *game.CohortArea, encounter *combat.Encounter, r *srd521.CohortCastReceipt, dc int, dice srd521.Dice) error {
	if err := blowsAlong(ctx, tx, campaign, "a Line of strong wind, 60 feet long and 10 feet wide, blasts from you while you concentrate", ruled, r, dice); err != nil {
		return err
	}
	for _, t := range ruled.Creatures {
		if a := encounterActor(encounter, t.ID); a != nil && a.HP <= 0 && t.Kind == "creature" {
			continue
		}
		if by := plan.Protection(t.ID); by != "" {
			r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: saveWord(true, area.Ability) + " (" + by + ") and stands firm"})
			continue
		}
		saved, says, err := savesWith(ctx, tx, campaign, pc.ID, pc.CurrentLocationID, t.ID, area.Ability, dc, encounter, dice)
		if err != nil {
			return err
		}
		if saved {
			says += " and stands firm"
		} else {
			says += " and " + blownBack(encounter, t.ID, srd521.GustPushFeet)
		}
		r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: says})
	}
	return nil
}

// confirmGustTurn blows a live Gust of Wind along the Line that was ruled for it. Whoever
// is in it now saves when it ends a turn there.
func confirmGustTurn(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, encounter *combat.Encounter, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	if plan.Area == nil || r.Before == nil {
		return ErrActionRefresh
	}
	if err := blowsAlong(ctx, tx, campaign, "the wind turns and blows along another Line from you", plan.Area, r, dice); err != nil {
		return err
	}
	if activeEncounter(encounter) && encounter.Zone != nil && encounter.Zone.CastID == r.Before.ID {
		encounter.Zone.Members = ruledMembers(encounter, plan.Area.Ruling)
	}
	return game.TurnGust(ctx, tx, campaign, pc, plan.Area.Ruling)
}

// blowsAlong tells where the wind blows now, and puts out the flames in the Line: every
// unprotected one, and half of the protected ones by chance.
func blowsAlong(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, how string, ruled *game.CohortArea, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	flames := 0
	if ruled.Ruling.Flames != nil {
		flames = *ruled.Ruling.Flames
	}
	rolls, out, err := srd521.BlowOut(flames, dice)
	if err != nil {
		return err
	}
	outcome := how + "; it disperses gas and vapor and puts out candles and other unprotected flames; ruled in it: " + ruled.Names()
	if flames > 0 {
		outcome += fmt.Sprintf("; protected flames that go out: %d of %d (d100: %s; %d or less)", out, flames, strings.Trim(fmt.Sprint(rolls), "[]"), srd521.GustFlameChance)
	}
	r.Results = append(r.Results, srd521.CohortResult{Target: "Gust of Wind", Outcome: outcome})
	if len(ruled.Objects) == 0 {
		return nil
	}
	if _, err := douse(ctx, tx, campaign, ruled); err != nil {
		return err
	}
	for _, o := range ruled.Objects {
		if o.Burning {
			r.Results = append(r.Results, srd521.CohortResult{TargetID: o.ID.String(), Target: o.Name, Outcome: "stops burning"})
		}
	}
	return nil
}

// gustTurnEnd is the saving throw of a creature that ends its turn in the wind.
func (r *emanationRun) gustTurnEnd(encounter *combat.Encounter, receipt *srd521.AreaSaveReceipt, id uuid.UUID) {
	if receipt.Success {
		receipt.Reason += " It stands firm."
		return
	}
	from := encounter.DistanceTo(id)
	receipt.Reason += " It " + blownBack(encounter, id, srd521.GustPushFeet) + "."
	r.blown = encounter.DistanceTo(id) - from
}
