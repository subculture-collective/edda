package engine

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// maxMishaps bounds the mishaps of one Teleport. A hundred in a row can't happen
// with fair dice.
const maxMishaps = 100

// traveller makes the journey of one confirmed travel spell.
type traveller struct {
	ctx       context.Context
	tx        pgx.Tx
	campaign  uuid.UUID
	pc        domain.PlayerCharacter
	spell     srd521.StorySpell
	plan      *game.TripPlan
	encounter *combat.Encounter
	action    uuid.UUID
	receipt   *srd521.CohortCastReceipt
	dice      srd521.Dice
}

func (t *traveller) result(id uuid.UUID, target, outcome string) *srd521.CohortResult {
	r := srd521.CohortResult{Target: target, Outcome: outcome}
	if id != uuid.Nil {
		r.TargetID = id.String()
	}
	t.receipt.Results = append(t.receipt.Results, r)
	return &t.receipt.Results[len(t.receipt.Results)-1]
}

// destination is the place the trip aims at. One that is new to the story is
// added to it.
func (t *traveller) destination() (game.TripPlace, error) {
	if t.plan.To != nil {
		return *t.plan.To, nil
	}
	if t.plan.Ruling == nil {
		return game.TripPlace{}, ErrActionRefresh
	}
	place, sees := t.plan.Fresh()
	return game.MakePlace(t.ctx, t.tx, t.campaign, place, sees)
}

// arrive takes the caster and the company to a place, out of any fight.
func (t *traveller) arrive(to game.TripPlace, how string) error {
	if err := game.MakeTrip(t.ctx, t.tx, t.campaign, t.pc.ID, to.ID, t.plan.Who); err != nil {
		return err
	}
	names := []string{}
	for _, c := range t.plan.Who {
		names = append(names, c.Name)
	}
	outcome := how + to.Name
	if len(names) > 0 {
		outcome += " with " + strings.Join(names, ", ")
	}
	if t.encounter != nil && t.encounter.Status == "active" {
		t.encounter.Depart()
		outcome += ", out of the fight"
	}
	t.result(uuid.Nil, t.spell.Label, outcome)
	return nil
}

// caged reports that a Forcecage keeps the caster, who then stays with everyone
// that was to go along.
func (t *traveller) caged() (bool, error) {
	stays, err := cagedTraveller(t.ctx, t.tx, t.campaign, t.pc.ID, t.encounter, t.receipt.TimeAfter, t.dice)
	if stays != "" {
		t.result(uuid.Nil, t.spell.Label, stays)
	}
	return stays != "", err
}

// confirm casts a spell that takes the caster to its destination.
func (t *traveller) confirm() error {
	if !t.plan.Trip.Object {
		if stays, err := t.caged(); err != nil || stays {
			return err
		}
	}
	if t.plan.Trip.Familiar {
		return t.teleport()
	}
	to, err := t.destination()
	if err != nil {
		return err
	}
	if rod := t.plan.Attune; rod != uuid.Nil {
		if err := game.AttuneRod(t.ctx, t.tx, t.campaign, t.pc.ID, rod, to.Plane); err != nil {
			return err
		}
		t.result(uuid.Nil, "Forked metal rod", "it is attuned to the "+to.Plane)
	}
	how := "you are at once at "
	if t.plan.Trip.Planes {
		how = "you are on the " + to.Plane + " now, in or near "
	}
	return t.arrive(to, how)
}

// teleport rolls on the Teleportation Outcome table, as often as a mishap makes
// it, and takes everyone, or the object, where that says.
func (t *traveller) teleport() error {
	row, ruling := t.plan.Familiarity(), t.plan.Ruling
	if ruling == nil || row.ID == "" {
		return ErrActionRefresh
	}
	var roll srd521.ArrivalRoll
	for n := 0; ; n++ {
		if n == maxMishaps {
			return errors.New("too many mishaps in a row")
		}
		var err error
		if roll, err = row.RollArrival(t.dice); err != nil {
			return err
		}
		if roll.Outcome != srd521.ArrivalMishap {
			break
		}
		t.result(uuid.Nil, "Teleportation Outcome", fmt.Sprintf("d100 %d: a mishap. The journey hurts, and the table is rolled again", roll.D100))
		if err := t.mishap(); err != nil {
			return err
		}
	}
	rolled := fmt.Sprintf("d100 %d: ", roll.D100)
	if t.plan.Trip.Object {
		return t.send(rolled, roll.Outcome)
	}
	if roll.Outcome == srd521.ArrivalSimilar {
		aim, _ := t.plan.Fresh()
		if t.plan.To != nil {
			aim = *t.plan.To
		}
		to, err := game.MakePlace(t.ctx, t.tx, t.campaign, game.TripPlace{Name: t.plan.SimilarName(aim.Name), Plane: t.plan.From.Plane}, "A place much like "+aim.Name+", but not that place.")
		if err != nil {
			return err
		}
		return t.arrive(to, rolled+"not where you meant to go, but at the closest place like it: ")
	}
	to, err := t.destination()
	if err != nil {
		return err
	}
	if roll.Outcome == srd521.ArrivalOff {
		miles, direction, err := srd521.RollOffTarget(t.dice)
		if err != nil {
			return err
		}
		if to, err = game.PlaceNear(t.ctx, t.tx, t.campaign, to, miles, direction); err != nil {
			return err
		}
		return t.arrive(to, rolled+"off target. You are ")
	}
	return t.arrive(to, rolled+"on target. You are at ")
}

// send says where the object goes. The storyteller plays what comes of it.
func (t *traveller) send(rolled, outcome string) error {
	to := t.plan.Ruling.What
	if t.plan.To != nil {
		to = t.plan.To.Name
	}
	switch outcome {
	case srd521.ArrivalSimilar:
		rolled += "it is not at " + to + ", but at the closest place like it"
	case srd521.ArrivalOff:
		miles, direction, err := srd521.RollOffTarget(t.dice)
		if err != nil {
			return err
		}
		rolled += fmt.Sprintf("off target. It is %d miles %s of %s", miles, direction, to)
	default:
		rolled += "on target. It is at " + to
	}
	t.result(uuid.Nil, t.plan.Ruling.Thing, rolled)
	return nil
}

// mishap deals each traveller, or the object, 3d10 Force damage of its own.
func (t *traveller) mishap() error {
	source := fmt.Sprintf("teleport-%s-%d", t.action, len(t.receipt.Results))
	hurt := func(id uuid.UUID, name string, character, recorded bool) error {
		dice, total, err := srd521.RollMishap(t.dice)
		if err != nil {
			return err
		}
		if !recorded {
			t.result(id, name, fmt.Sprintf("takes %d Force damage", total)).DamageDice = dice
			return nil
		}
		h, err := damageAreaTarget(t.ctx, t.tx, t.campaign, id, character, []srd521.DamagePart{{Type: "force", Amount: total}}, source, t.encounter, t.dice)
		if err != nil {
			return err
		}
		r := t.result(id, name, fmt.Sprintf("takes %d Force damage%s", h.Taken, h.Note))
		r.DamageDice, r.HPBefore, r.HPAfter = dice, h.HPBefore, h.HPAfter
		return nil
	}
	if t.plan.Trip.Object {
		return hurt(uuid.Nil, t.plan.Ruling.Thing, false, false)
	}
	if err := hurt(t.pc.ID, t.pc.Name, true, true); err != nil {
		return err
	}
	for _, c := range t.plan.Who {
		if err := hurt(c.ID, c.Name, c.Party, c.Recorded); err != nil {
			return err
		}
	}
	return nil
}
