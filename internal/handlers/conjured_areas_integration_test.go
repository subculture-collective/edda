//go:build integration

package handlers_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// placePack rules the current placement or destination of the spectral pack.
func (e *circleEnv) placePack(r game.PackRuling) error {
	e.t.Helper()
	ctx := context.Background()
	en := e.engine()
	scene, err := en.RulingScene(ctx, e.campaign, testUserID, e.mira)
	e.must(err)
	r.Actor, r.Scene, r.Revision = e.mira, e.location, scene.SpectralPackRevision
	if r.Travel != nil {
		r.Cast = scene.SpectralPackCast
	}
	return en.DeclareSpectralPack(ctx, e.campaign, testUserID, r)
}

// sync takes an action that changes nothing about the area, so the encounter
// reads the current ruling.
func (e *circleEnv) syncAction(kind string) circlePayload {
	e.t.Helper()
	return payloadOf(e.t, e.action(kind))
}

func TestIntegrationConjureAnimalsPackDamageAndMovement(t *testing.T) {
	e := newRangerEnv(t, "Spectral pack damage", srd521.ConjureAnimalsSpell)
	rival := startWaveEncounter(t, e, false)
	inside := areaOptions{distance: 10, size: 10, creatures: []uuid.UUID{rival}}
	outside := areaOptions{distance: 10, size: 10}
	e.area(srd521.ConjureAnimalsSpell, inside)
	yes, no, five := true, false, 5
	e.must(e.placePack(game.PackRuling{Distance: &five, Unoccupied: &yes, Visible: &yes, Clear: &yes, Form: "wolves"}))
	e.cast(srd521.ConjureAnimalsSpell, 3, e.mira)
	// The pack appearing beside a creature is not the pack moving there.
	if z := e.encounter().Zone; z == nil || z.Spell != srd521.ConjureAnimalsSpell || !slices.Equal(z.Members, []uuid.UUID{rival}) || e.hp(rival) != "200" {
		t.Fatalf("zone: %+v hp=%s", z, e.hp(rival))
	}

	// Ending its turn there, the creature saves: Dexterity 3 + 1 fails DC 16
	// and takes all of 3d10.
	turn := e.endTurnWith(3)
	if len(turn.Saves) != 1 || turn.Saves[0].Trigger != srd521.ZoneTurnEnd || turn.Saves[0].Success || turn.Saves[0].Damage != 9 || len(turn.Saves[0].Dice) != 3 || e.hp(rival) != "191" {
		t.Fatalf("turn end: %+v hp=%s", turn.Saves, e.hp(rival))
	}
	// A success takes no damage.
	if turn = e.endTurnWith(20); len(turn.Saves) != 1 || !turn.Saves[0].Success || turn.Saves[0].Damage != 0 || e.hp(rival) != "191" {
		t.Fatalf("success: %+v hp=%s", turn.Saves, e.hp(rival))
	}

	// Entering saves once on a turn, however often the creature re-enters.
	e.area(srd521.ConjureAnimalsSpell, outside)
	e.syncAction(combat.EncounterDodge)
	e.area(srd521.ConjureAnimalsSpell, inside)
	e.endTurnWith(20)
	e.area(srd521.ConjureAnimalsSpell, outside)
	e.syncAction(combat.EncounterDodge)
	hp := e.hp(rival)
	e.area(srd521.ConjureAnimalsSpell, inside)
	moved := e.syncAction(combat.EncounterMove)
	if len(moved.Saves) != 1 || moved.Saves[0].Trigger != srd521.ZoneEnters {
		t.Fatalf("entry: %+v", moved.Saves)
	}
	if e.hp(rival) == hp {
		t.Fatal("entry did no damage")
	}
	hp = e.hp(rival)
	e.area(srd521.ConjureAnimalsSpell, outside)
	e.unavailable("conjure-animals:move-pack", 0, "ruled destination")
	e.area(srd521.ConjureAnimalsSpell, inside)
	if turn = e.endTurnWith(3); len(turn.Saves) != 1 || e.hp(rival) == hp {
		t.Fatalf("the next turn saves again: %+v", turn.Saves)
	}

	// A creature the caster can't see forces nothing: a Blinded caster.
	blind := func(on bool) {
		e.mutateEncounter(func(enc *combat.Encounter) {
			for i := range enc.Actors {
				if !enc.Actors[i].Player {
					continue
				}
				if on {
					enc.Actors[i].Conditions, _ = enc.Actors[i].WithInstance(srd521.ConditionInstance{ID: "dust", Condition: srd521.ConditionBlinded, Source: "srd-5.2.1:content/test/dust"})
				} else {
					enc.Actors[i].Conditions, enc.Actors[i].Instances = srd521.Conditions{}, nil
				}
			}
		})
	}
	blind(true)
	hp = e.hp(rival)
	if turn = e.endTurnWith(3); len(turn.Saves) != 0 || e.hp(rival) != hp {
		t.Fatalf("blinded caster: %+v", turn.Saves)
	}
	blind(false)

	// The caster spares a creature it sees, and can force the save again.
	e.cast("conjure-animals:spare-creature", 0, rival)
	if turn = e.endTurnWith(3); len(turn.Saves) != 0 || e.hp(rival) != hp {
		t.Fatalf("spared: %+v", turn.Saves)
	}
	e.cast("conjure-animals:force-save", 0, rival)
	if turn = e.endTurnWith(3); len(turn.Saves) != 1 || e.hp(rival) == hp {
		t.Fatalf("forced again: %+v", turn.Saves)
	}

	// The pack moves only after the caster has moved on their turn, to a ruled
	// visible, unoccupied destination within 30 feet.
	e.area(srd521.ConjureAnimalsSpell, outside)
	e.unavailable("conjure-animals:move-pack", 0, "move first")
	e.syncAction(combat.EncounterMove)
	e.unavailable("conjure-animals:move-pack", 0, "ruled destination")
	ten, thirty, far := 10, 30, 31
	destination := game.PackRuling{Distance: &ten, Travel: &thirty, Unoccupied: &yes, Visible: &yes, Clear: &yes, Creatures: []uuid.UUID{rival}}
	for name, change := range map[string]func(*game.PackRuling){
		"31 feet":  func(r *game.PackRuling) { r.Travel = &far },
		"occupied": func(r *game.PackRuling) { r.Unoccupied = &no },
		"unseen":   func(r *game.PackRuling) { r.Visible = &no },
		"inferred": func(r *game.PackRuling) { r.Creatures = nil },
	} {
		bad := destination
		change(&bad)
		if e.placePack(bad) == nil {
			t.Fatalf("%s: accepted", name)
		}
	}
	e.must(e.placePack(destination))
	before := campaignSnapshot(t, e.campaign)
	calls := e.dice.calls
	req := e.request(e.spell("conjure-animals:move-pack", 0), e.mira)
	if e.dice.calls != calls || campaignSnapshot(t, e.campaign) != before {
		t.Fatal("a preview wrote or rolled")
	}
	hp = e.hp(rival)
	slots := e.slotsLeft()
	// The pack moving within 10 feet of the creature makes it save, in the
	// same receipt.
	result := e.confirm(req)
	receipt := receiptAs[srd521.CohortCastReceipt](t, result)
	payload := payloadOf(t, result)
	if receipt.ConjureAnimals == nil || receipt.ConjureAnimals.Travel != 30 || receipt.ConjureAnimals.Distance != 10 || e.slotsLeft() != slots ||
		len(payload.Saves) != 1 || payload.Saves[0].Trigger != srd521.ZoneEnters || e.hp(rival) == hp || !strings.Contains(receipt.Results[0].Outcome, "moves 30 feet") {
		t.Fatalf("move: %+v saves=%+v hp=%s", receipt, payload.Saves, e.hp(rival))
	}
	after := e.hp(rival)
	if !sameTurnResult(result, e.confirm(req)) || e.hp(rival) != after {
		t.Fatal("replay applied twice")
	}
	e.unavailable("conjure-animals:move-pack", 0, "already moved")

	// Ending Concentration ends the pack; a level 4 slot deals one more die.
	e.endTurnWith(20)
	e.action(srd521.EndConcentration)
	if e.encounter().Zone != nil {
		t.Fatal("the pack outlived its concentration")
	}
	e.area(srd521.ConjureAnimalsSpell, outside)
	e.must(e.placePack(game.PackRuling{Distance: &five, Unoccupied: &yes, Visible: &yes, Clear: &yes, Form: "birds"}))
	e.cast(srd521.ConjureAnimalsSpell, 4, e.mira)
	e.area(srd521.ConjureAnimalsSpell, inside)
	// It enters on the caster's turn and ends its own turn there: two turns.
	if turn = e.endTurnWith(3); len(turn.Saves) != 2 || len(turn.Saves[0].Dice) != 4 || len(turn.Saves[1].Dice) != 4 {
		t.Fatalf("level 4: %+v", turn.Saves)
	}
}

func TestIntegrationConjureWoodlandBeingsAura(t *testing.T) {
	e := newRangerEnv(t, "Woodland beings aura", srd521.ConjureWoodlandBeingsSpell)
	rival := startWaveEncounter(t, e, false)
	inside := areaOptions{size: 10, creatures: []uuid.UUID{rival}}
	outside := areaOptions{size: 10}
	// The Emanation is measured from the caster, so the declared 5 feet settle
	// who is in it. A ruling still decides otherwise.
	if p := e.prepare(e.spell(srd521.ConjureWoodlandBeingsSpell, 4)); !p.Available {
		t.Fatalf("without a ruling: %+v", p)
	}
	e.area(srd521.ConjureWoodlandBeingsSpell, outside)
	e.unavailable(srd521.ConjureWoodlandBeingsSpell, 3, "level 4")
	// The Bonus Action Disengage needs the live spell (#1045).
	disengage := game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterDisengage, EntryID: srd521.ConjureWoodlandBeingsSpell}
	if p := e.prepare(disengage); p.Available || !strings.Contains(p.Reason, "live spell") {
		t.Fatalf("disengage without the spell: %+v", p)
	}
	cast := e.cast(srd521.ConjureWoodlandBeingsSpell, 4, e.mira)
	if cast.After == nil || cast.After.ExpiresAt-cast.After.StartedAt != 600 || e.slotsLeft() != "[4, 3, 3, 0, 0, 0, 0, 0, 0]" || e.hp(rival) != "200" {
		t.Fatalf("cast: %+v slots=%s", cast, e.slotsLeft())
	}

	// A creature that enters saves (Wisdom 3 + 1 fails DC 16: 5d8 Force), and
	// its turn's end does not repeat the save on the same turn.
	e.area(srd521.ConjureWoodlandBeingsSpell, inside)
	entry := e.syncAction(combat.EncounterMove)
	if len(entry.Saves) != 1 || entry.Saves[0].Trigger != srd521.ZoneEnters || entry.Saves[0].Damage != 15 || len(entry.Saves[0].Dice) != 5 || e.hp(rival) != "185" {
		t.Fatalf("entry: %+v hp=%s", entry.Saves, e.hp(rival))
	}
	// Ending a turn inside saves on the creature's own turn; a success takes
	// half.
	if turn := e.endTurnWith(20); len(turn.Saves) != 1 || turn.Saves[0].Trigger != srd521.ZoneTurnEnd || !turn.Saves[0].Success || turn.Saves[0].Damage != 20 || e.hp(rival) != "165" {
		t.Fatalf("turn end: %+v hp=%s", turn.Saves, e.hp(rival))
	}
	if strings.Contains(e.encode(entry.Saves), "wisdom_save") || strings.Contains(e.encode(entry.Saves), "armor") {
		t.Fatalf("receipt disclosed a modifier: %+v", entry.Saves)
	}
	// Disengage costs the Bonus Action only, once a turn, and a replay saves the
	// same result.
	r := e.request(disengage)
	if p := e.prepare(disengage); len(p.Costs) != 1 || p.Costs[0].ResourceID != "bonus-action" {
		t.Fatalf("disengage cost: %+v", p.Costs)
	}
	first := e.confirm(r)
	if enc := e.encounter(); !enc.Budget.Disengaged || enc.Budget.BonusAction || !enc.Budget.Action {
		t.Fatalf("budget: %+v", enc.Budget)
	}
	if again := e.confirm(r); again.Narrative != first.Narrative {
		t.Fatalf("replay: %q then %q", first.Narrative, again.Narrative)
	}
	if p := e.prepare(disengage); p.Available {
		t.Fatalf("a second Bonus Action: %+v", p)
	}
	e.cast("conjure-woodland-beings:spare-creature", 0, rival)
	if turn := e.endTurnWith(3); len(turn.Saves) != 0 || e.hp(rival) != "165" {
		t.Fatalf("spared: %+v", turn.Saves)
	}
	e.action(srd521.EndConcentration)
	if p := e.prepare(disengage); p.Available {
		t.Fatalf("disengage after the spell ended: %+v", p)
	}
	if e.encounter().Zone != nil {
		t.Fatal("the aura outlived its concentration")
	}
}
