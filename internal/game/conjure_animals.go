package game

import (
	"context"
	"encoding/json"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

func init() {
	cohortRules[srd521.ConjureAnimalsSpell] = "A Large pack of spectral, intangible animals appears in an unoccupied space that you can see within 60 feet while you concentrate, up to 10 minutes. You have Advantage on Strength saving throws while you're within 5 feet of the pack. When the pack moves within 10 feet of a creature you can see, or such a creature comes that near it or ends its turn there, that creature makes a Dexterity saving throw, once a turn: 3d10 Slashing damage on a failure, +1d10 for each slot level above 3. The pack spares you, your allies, and any creature you choose with conjure-animals:spare-creature. When you move on your turn, you can also move the pack up to 30 feet to an unoccupied space you can see: conjure-animals:move-pack."
	cohortEncounterSpells = append(cohortEncounterSpells, srd521.ConjureAnimalsSpell)
}

const (
	fieldBeside = "beside"

	packUnseen = "The pack needs an unoccupied space you can see, and you are Blinded."

	// farFeet bounds a distance that no spell's range bounds.
	farFeet = 10000
)

// PackStrengthCast is the caster's live Conjure Animals whose pack they stand within 5
// feet of, or "". It holds from the storyteller's answer until the caster moves, whoever
// else moves.
func PackStrengthCast(ctx context.Context, db statedb.DBTX, campaign, actor uuid.UUID, now int, enc *combat.Encounter) (string, error) {
	_, pc, err := ReadActionSnapshot(ctx, db, campaign, actor, uuid.Nil, false)
	if err != nil {
		return "", err
	}
	var env struct {
		Build srd521.Build `json:"srd521"`
	}
	if json.Unmarshal(pc.Stats, &env) != nil {
		return "", nil
	}
	cast := liveAreaCast(env.Build.Casting, srd521.ConjureAnimalsSpell, now)
	if cast == nil {
		return "", nil
	}
	spell, _ := srd521.CohortSpellByID(srd521.ConjureAnimalsSpell)
	r, ok := ReadAreaRuling(pc.Stats, pc.CurrentLocationID, spell, cast.SlotLevel)
	if !ok || !r.Beside {
		return "", nil
	}
	if enc == nil {
		if enc, err = ReadEncounter(ctx, db, campaign); err != nil {
			return "", err
		}
	}
	if zone := packZone(enc, cast.CastID); zone != nil {
		if zone.Steps != r.Steps {
			return "", nil
		}
	} else if !r.Stands(pc.CurrentLocationID, enc) {
		return "", nil
	}
	return cast.CastID, nil
}

// packZone is the pack of a cast as a fight knows it, or nil.
func packZone(enc *combat.Encounter, cast string) *combat.SpellZone {
	if enc == nil || enc.Status != "active" || enc.Zone == nil || enc.Zone.CastID != cast {
		return nil
	}
	return enc.Zone
}

// PackSteps is the count of the caster's steps that a fight starts with, as it comes to
// know a spectral pack: the one that the ruling states, or another if the ruling is
// about another fight.
func (r AreaRuling) PackSteps(location *uuid.UUID, enc *combat.Encounter) int {
	if r.Stands(location, enc) || r.Stands(location, nil) {
		return r.Steps
	}
	return r.Steps + 1
}

// packArea words the form of a spectral pack: who is near it, and whether its caster is
// beside it.
func packArea(form *SceneForm, live bool, creatures []SceneOption, ruling AreaRuling) {
	form.Title = "Where the spectral pack appears"
	form.Help = "Conjure Animals' Large pack, 10 feet across, appears in an unoccupied space that you can see within 60 feet. Edda keeps no map, so say who is within 10 feet of it. Nobody saves as it appears."
	if live {
		form.Title = "Who is near your spectral pack now"
		form.Help = "Your spectral pack is 10 feet across, and creatures can pass through it. Edda keeps no map, so say who is within 10 feet of it now. A creature that wasn't that near before has come near it, and saves."
	}
	form.Fields = []SceneField{
		{ID: fieldInside, Label: "Creatures within 10 feet of the pack", Kind: SceneMany, Options: creatures, Value: idStrings(ruling.Creatures)},
		{ID: fieldBeside, Label: "You are within 5 feet of the pack (Advantage on Strength saves)", Kind: SceneOne, Options: yesNo(), Value: []string{yesOr(ruling.Beside)}},
	}
}

// packDistance is how far the pack is from its caster by the declared distances of the
// creatures near it, or why that can't be.
func packDistance(inside []uuid.UUID, feet map[uuid.UUID]int, beside bool, reach int) (int, error) {
	if beside {
		reach = srd521.PackBeside
	}
	distance, err := areaDistance(inside, feet, false, srd521.PackSpace+srd521.PackReach, reach)
	if err != nil && beside {
		return 0, fmt.Errorf("One of those creatures is too far from you: you can't be within 5 feet of the pack while it is within 10 feet of them.")
	}
	return distance, err
}

// packText says where everyone is around the pack.
func packText(creatures []SceneOption, r AreaRuling) string {
	return "The GM ruled that " + areaNames(creatures, r.Creatures, "stand") + " within 10 feet of the spectral pack" + besideText(r.Beside) + "."
}

func besideText(beside bool) string {
	if beside {
		return ", and that its caster is within 5 feet of it"
	}
	return ""
}
