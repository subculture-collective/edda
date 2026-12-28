package engine

import (
	"cmp"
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
	// landing is where a Dimension Door ends in the fight.
	landing *game.Teleport
	receipt *srd521.CohortCastReceipt
	dice    srd521.Dice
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

// company names those who go along.
func (t *traveller) company() string {
	names := []string{}
	for _, c := range t.plan.Who {
		names = append(names, c.Name)
	}
	return strings.Join(names, ", ")
}

// arrive takes the caster and the company to a place, out of any fight.
func (t *traveller) arrive(to game.TripPlace, how string) error {
	if err := game.MakeTrip(t.ctx, t.tx, t.campaign, t.pc.ID, to.ID, t.plan.Who); err != nil {
		return err
	}
	outcome := how + to.Name
	if with := t.company(); with != "" {
		outcome += " with " + with
	}
	if t.encounter != nil && t.encounter.Status == "active" {
		t.encounter.Depart()
		outcome += ", out of the fight"
	}
	t.result(uuid.Nil, t.spell.Label, outcome)
	return nil
}

// through takes the caster with their company, or with alone only the company, through
// the way that a spell opened.
func (t *traveller) through(to game.TripPlace, others bool) error {
	if others {
		if len(t.plan.Who) == 0 {
			return ErrActionRefresh
		}
		if err := game.MakeTrip(t.ctx, t.tx, t.campaign, uuid.Nil, to.ID, t.plan.Who); err != nil {
			return err
		}
		t.result(uuid.Nil, t.spell.Label, t.company()+" went through, to "+to.Name+". You stay where you are")
		return nil
	}
	if stays, err := t.caged(); err != nil || stays {
		return err
	}
	how := "you step into the plant and out of the other. You are at "
	switch t.spell.ID {
	case srd521.WellOfManyWorldsID:
		how = "you go through the portal. You are " + srd521.InPlane(to.Plane) + " now, in or near "
	case srd521.GateSpell:
		how = "you go through the front of the portal. You are " + srd521.InPlane(to.Plane) + " now, in or near "
	case srd521.TeleportCircleSpell:
		how = "you step into the circle. You are at "
	}
	return t.arrive(to, how)
}

// bring opens a Gate beside the creature it names and has the creature come through. It
// returns where the portal leads, and what happens.
func (t *traveller) bring() (game.TripPlace, *srd521.CohortResult, error) {
	to, err := t.destination()
	n := t.plan.Named
	if err != nil || n == nil || t.pc.CurrentLocationID == nil {
		return to, nil, cmp.Or(err, ErrActionRefresh)
	}
	if n.ID == uuid.Nil {
		m, _, err := srd521.FoeRecord(n.Block)
		if err != nil {
			return to, nil, ErrActionRefresh
		}
		if err := t.tx.QueryRow(t.ctx, `INSERT INTO npcs(campaign_id,name,description,hp,location_id) VALUES($1,$2,$3,$4,$5) RETURNING id`,
			t.campaign, n.Name, fmt.Sprintf("%s of the %s that came through the portal %s opened with Gate.", m.Name, to.Plane, t.pc.Name), m.HP.Average, to.ID).Scan(&n.ID); err != nil {
			return to, nil, fmt.Errorf("add the creature a Gate brings: %w", err)
		}
	}
	if err := game.MakeTrip(t.ctx, t.tx, t.campaign, uuid.Nil, *t.pc.CurrentLocationID, []game.Traveller{n.Traveller}); err != nil {
		return to, nil, err
	}
	if !n.Party {
		if err := logSummoned(t.ctx, t.tx, t.campaign, t.spell.Label, n.Name+" comes through the portal.", n.ID); err != nil {
			return to, nil, err
		}
	}
	if n.Block != "" {
		if err := game.JoinCompany(t.ctx, t.tx, t.campaign, t.pc, game.ServantRecord{ID: n.ID, Name: n.Name, Block: n.Block, Version: n.Version, Feet: n.Feet}); err != nil {
			return to, nil, err
		}
	}
	outcome := fmt.Sprintf("comes through the portal and stands %d feet from you. You have no power over it, and it does as it likes", n.Feet)
	if t.encounter != nil && t.encounter.Status == "active" {
		outcome += ". It takes no part in this fight"
	}
	return to, &srd521.CohortResult{TargetID: n.ID.String(), Target: n.Name, Outcome: outcome}, nil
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
	if t.plan.Trip.Exact {
		return t.door()
	}
	if !t.plan.Trip.Object {
		if stays, err := t.caged(); err != nil || stays {
			return err
		}
	}
	if t.plan.Trip.Familiar {
		return t.teleport()
	}
	if use := t.receipt.Charges; use != nil && use.Failed {
		return t.stray()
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
		how = "you are " + srd521.InPlane(to.Plane) + " now, in or near "
	}
	return t.arrive(to, how)
}

// stray takes the wearer of an Amulet of the Planes whose check failed, with everybody near
// enough, to a random place on the plane that the amulet's table rolls.
func (t *traveller) stray() error {
	plane := t.plan.Ruling.Plane
	if t.plan.To != nil {
		plane = t.plan.To.Plane
	}
	stray, err := srd521.RollStray(plane, t.dice)
	if err != nil {
		return err
	}
	rolled := fmt.Sprintf("1d100 shows %d", stray.D100)
	if stray.Die > 0 {
		rolled += fmt.Sprintf(", and the second die %d", stray.Die)
	}
	where := srd521.InPlane(stray.Plane)
	to, err := game.UnknownPlace(t.ctx, t.tx, t.campaign, stray.Plane)
	if err != nil {
		return err
	}
	t.plan.Who = t.plan.Caught
	if err := t.arrive(to, rolled+". You are at a random place "+where+" now, called "); err != nil {
		return err
	}
	if len(t.plan.Caught) > 0 {
		t.receipt.Results[len(t.receipt.Results)-1].Outcome += fmt.Sprintf(". Everybody within %d feet of you came along, willing or not", srd521.AmuletFeet)
	}
	return nil
}

// door takes everyone to the exact spot of a Dimension Door. When it is taken, they are
// hurt and stay.
func (t *traveller) door() error {
	if t.plan.Ruling == nil {
		return ErrActionRefresh
	}
	fight := t.plan.Here && t.encounter != nil && t.encounter.Status == "active"
	if !fight {
		if stays, err := t.caged(); err != nil || stays {
			return err
		}
	} else if stays, err := leaveCage(t.ctx, t.tx, t.campaign, t.pc.ID, t.encounter, t.landing, t.dice); err != nil || stays != "" {
		if stays != "" {
			t.result(uuid.Nil, t.spell.Label, stays)
		}
		return err
	}
	spot := "“" + t.plan.Ruling.What + "”. "
	if t.plan.Ruling.Blocked {
		t.result(uuid.Nil, t.spell.Label, spot+"The space there is taken, so the teleportation fails and hurts. Everybody stays")
		return t.hurt(srd521.RollCollision)
	}
	to, err := t.destination()
	if err != nil {
		return err
	}
	if !t.plan.Here {
		return t.arrive(to, spot+"You are at once at ")
	}
	outcome := spot + "You are there at once"
	if with := t.company(); with != "" {
		outcome += ", with " + with + " beside you"
	}
	if fight {
		text, err := land(t.ctx, t.tx, t.campaign, t.pc, t.encounter, t.landing, t.plan.Who)
		if err != nil {
			return err
		}
		outcome += "; " + text
	} else {
		gone := []uuid.UUID{t.pc.ID}
		for _, c := range t.plan.Who {
			gone = append(gone, c.ID)
		}
		if err := game.LeaveWalls(t.ctx, t.tx, t.campaign, gone...); err != nil {
			return err
		}
	}
	t.result(uuid.Nil, t.spell.Label, outcome)
	return nil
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
		if err := t.hurt(srd521.RollMishap); err != nil {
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

// hurt deals each traveller, or the object, Force damage of its own.
func (t *traveller) hurt(roll func(srd521.Dice) ([]int, int, error)) error {
	source := fmt.Sprintf("%s-%s-%d", t.spell.ID, t.action, len(t.receipt.Results))
	hurt := func(id uuid.UUID, name string, character, recorded bool) error {
		dice, total, err := roll(t.dice)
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
	// The damage can break the caster's Concentration.
	var kept []byte
	if err := t.tx.QueryRow(t.ctx, `SELECT stats#>'{srd521,casting,concentration}' FROM player_characters WHERE id=$1 AND campaign_id=$2`, t.pc.ID, t.campaign).Scan(&kept); err != nil {
		return fmt.Errorf("read the caster's concentration: %w", err)
	}
	if len(kept) == 0 || string(kept) == "null" {
		t.receipt.After = nil
	}
	for _, c := range t.plan.Who {
		if err := hurt(c.ID, c.Name, c.Party, c.Recorded); err != nil {
			return err
		}
	}
	return nil
}
