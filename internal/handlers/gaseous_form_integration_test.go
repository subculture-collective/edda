//go:build integration

package handlers_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
)

// #2151 #1340–#1342: a level 4 slot turns two creatures to mist. One leaves it
// with a Magic action and falls from the height it was ruled at; the other keeps
// it until the caster's Concentration ends.
func TestIntegrationGaseousForm(t *testing.T) {
	ctx := t.Context()
	e := newCircleEnv(t, "Gaseous Form")
	e.entitle(srd521.GaseousFormSpell)
	e.setClock(1000)
	f := &featureTable{spatialFixture: &spatialFixture{t: t, campaign: e.campaign, actor: e.bram}, faces: &fallFaces{}}
	speed := e.sheetOf(e.bram).SpeedFeet()
	if p := e.prepare(e.spell(srd521.GaseousFormSpell, 3)); !p.Available || p.MaxTargets > 1 {
		t.Fatalf("a level 3 slot: %+v", p)
	}
	leave := game.ActionIntent{ActorID: e.bram, Kind: srd521.EndGaseousForm}
	if p := e.prepare(leave); p.Available || !strings.Contains(p.Reason, "not in Gaseous Form") {
		t.Fatalf("left without the spell: %+v", p)
	}
	cast := e.cast(srd521.GaseousFormSpell, 4, e.mira, e.bram)
	if len(cast.Results) != 2 || !strings.Contains(cast.Results[1].Outcome, "mist") || e.concentrating() != srd521.GaseousFormSpell {
		t.Fatalf("cast: %+v", cast)
	}
	for _, id := range []uuid.UUID{e.mira, e.bram} {
		s := e.sheetOf(id)
		if s.FlySpeed != 10 || s.ClimbSpeed != 0 || s.SwimSpeed != 0 || !hasCapability(s, srd521.GaseousFormSpell) {
			t.Errorf("the mist flies %d, climbs %d, swims %d: %v", s.FlySpeed, s.ClimbSpeed, s.SwimSpeed, hasCapability(s, srd521.GaseousFormSpell))
		}
	}

	// It can't cast, talk or handle anything; it can still look around and rest.
	e.unavailable(srd521.BlurSpell, 2, "cloud of mist")
	for _, intent := range []game.ActionIntent{
		{ActorID: e.bram, Kind: srd521.EquipmentRemove, EntryID: "armor"},
		{ActorID: e.bram, Kind: srd521.TradeBuy},
		{ActorID: e.bram, Kind: srd521.TravelHour},
	} {
		if p := e.prepare(intent); p.Available || !strings.Contains(p.Reason, "cloud of mist") {
			t.Errorf("%s: %+v", intent.Kind, p)
		}
	}
	if p := e.prepare(game.ActionIntent{ActorID: e.bram, Kind: srd521.AbilityCheck, Skill: "perception", Ability: "wisdom"}); !p.Available {
		t.Errorf("a cloud of mist can't look: %s", p.Reason)
	}
	saves := e.prepare(game.ActionIntent{ActorID: e.bram, Kind: srd521.SavingThrow, Ability: "dexterity"})
	if !strings.Contains(strings.Join(saves.Options, " "), "Advantage") {
		t.Errorf("a Dexterity save: %v", saves.Options)
	}

	// Nothing knocks it Prone.
	f.trusted(func(tx pgx.Tx, encounter *combat.Encounter) error {
		r, err := engine.ApplyConditionInstance(ctx, tx, e.campaign, e.bram, encounter, srd521.ConditionInstance{ID: "down", Condition: srd521.ConditionProne, Source: "srd-5.2.1:content/monsters/wolf"}, f.faces)
		if err == nil && r.After.Prone {
			t.Error("the mist fell Prone")
		}
		return err
	})

	// Bram hovers 30 feet up and takes his own shape again.
	yes, no, height := true, false, 30
	landing, err := e.engine().DeclareFall(ctx, e.campaign, testUserID, e.bram, game.DeclaredFall{HeightFeet: &height, Landing: srd521.FallSolid, Flying: &yes, OntoCreature: &no, FallPrevention: &no})
	e.must(err)
	falling := func() bool {
		return e.scalar(`SELECT COALESCE(stats#>>'{srd521_fall,id}','') FROM player_characters WHERE id=$1`, e.bram) == landing.ID
	}
	if falling() {
		t.Fatal("fell while drifting")
	}
	p := e.prepare(leave)
	if !p.Available || p.Costs[0].ResourceID != "magic-action" || !strings.Contains(strings.Join(p.Options, " "), "in the air") {
		t.Fatalf("leaving: %+v", p)
	}
	req := e.request(leave)
	f.rollsBack(req, nil, actionStages...)
	req, result := f.races(req)
	f.replays(req, result)
	if r := receiptAs[srd521.GaseousFormReceipt](t, result); r.Potion || !strings.Contains(r.Reason, "takes its own shape again") {
		t.Fatalf("left: %+v", r)
	}
	if s := e.sheetOf(e.bram); !falling() || s.FlySpeed != 0 || s.SpeedFeet() != speed || hasCapability(s, srd521.GaseousFormSpell) {
		t.Fatalf("Bram: falling %v, Fly Speed %d, Speed %d", falling(), s.FlySpeed, s.SpeedFeet())
	}
	if e.sheetOf(e.mira).FlySpeed != 10 || e.concentrating() != srd521.GaseousFormSpell {
		t.Fatal("Bram's choice ended Mira's mist")
	}
	e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: srd521.EndConcentration}))
	if s := e.sheetOf(e.mira); s.FlySpeed != 0 || !e.prepare(e.spell(srd521.BlurSpell, 2)).Available {
		t.Fatalf("Mira is still mist: Fly Speed %d", s.FlySpeed)
	}
}

// In a fight the mist has 10 feet of movement, takes half damage from a bite that
// can't knock it down, and comes back with a Magic action, or at 0 Hit Points.
func TestIntegrationGaseousFormInAFight(t *testing.T) {
	f := newWizardCastTable(t, srd521.GaseousFormSpell)
	f.monkWolfFoe(5)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	walk := f.encounter().Budget.Movement
	concentrating := func() bool {
		return f.number(`SELECT (stats#>'{srd521,casting,concentration}' IS NOT NULL)::int FROM player_characters WHERE id=$1`, f.actor) == 1
	}
	becomeMist := func() {
		t.Helper()
		f.roll(f.request(f.previewIntent(castIntent(srd521.GaseousFormSpell, 3)), f.actor))
	}
	becomeMist()
	if e := f.encounter(); e.Budget.Movement != 10 || e.Active().Speed != 10 || e.Active().WalkBeforeFlight != walk {
		t.Fatalf("drifting: %+v, Speed %d over %d", e.Budget, e.Active().Speed, e.Active().WalkBeforeFlight)
	}
	endTurn := func(faces ...int) circlePayload {
		t.Helper()
		return payloadOf(t, f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), faces...))
	}
	f.exec(`UPDATE player_characters SET hp=20 WHERE id=$1`, f.actor)
	f.refused(game.ActionIntent{Kind: combat.EncounterUnarmed}, "cloud of mist")
	// d6 6 + 2 = 8 Piercing, halved, and the save for Concentration has Advantage.
	// No window opens for Shield, which the mist can't cast.
	bite := endTurn(19, 6, 1, 15)
	if len(bite.NPC) != 1 || bite.NPC[0].Outcome != "hit" || f.hp() != 16 {
		t.Fatalf("the bite: %+v, hp %d", bite.NPC, f.hp())
	}
	if player := f.playerActor(); player.IsProne() || bite.NPC[0].Condition != "prone-immune" {
		t.Fatalf("the bite knocked a cloud of mist Prone: %q", bite.NPC[0].Condition)
	}
	f.refused(castIntent("fire-bolt", 0), "cloud of mist")
	f.act(srd521.EndGaseousForm, "", uuid.Nil)
	if e := f.encounter(); e.Budget.Movement != walk || e.Active().WalkBeforeFlight != 0 || e.Budget.Action || concentrating() {
		t.Fatalf("back on foot: %+v, Speed %d, concentrating %v", e.Budget, e.Active().Speed, concentrating())
	}
	endTurn(1)

	// At 0 Hit Points the spell ends on its target, also on its caster.
	becomeMist()
	f.exec(`UPDATE player_characters SET hp=1 WHERE id=$1`, f.actor)
	// The last die is the Death Saving Throw that starts the next turn.
	endTurn(19, 6, 10)
	if s := f.sheet(); f.hp() != 0 || s.FlySpeed != 0 || hasCapability(s, srd521.GaseousFormSpell) || concentrating() {
		t.Fatalf("at 0 Hit Points: hp %d, Fly Speed %d, concentrating %v", f.hp(), s.FlySpeed, concentrating())
	}
}

// #2357 I32: a Potion of Gaseous Form gives the mist for an hour with no
// Concentration, and its drinker leaves it with a Bonus Action.
func TestIntegrationPotionOfGaseousForm(t *testing.T) {
	f := newPotionFight(t)
	potion := f.potion(srd521.PotionOfGaseousFormID, "standard")
	r := f.itemOnce(srd521.ItemUse, potion.String(), nil, itemStages...)
	if e := f.encounter(); !strings.Contains(r.Reason, "Gaseous Form for 1 hour") || f.owned(potion) || e.Budget.Movement != 10 || e.Budget.BonusAction {
		t.Fatalf("drunk: %s %+v", r.Reason, e.Budget)
	}
	f.refused(attackIntent(f.weapon), "cloud of mist")
	f.refused(game.ActionIntent{Kind: srd521.EndGaseousForm}, "onus")
	f.passTurn(1)
	p := f.previewIntent(game.ActionIntent{Kind: srd521.EndGaseousForm})
	if !p.Available || p.Costs[0].ResourceID != "bonus-action" {
		t.Fatalf("leaving: %+v", p)
	}
	left := receiptAs[srd521.GaseousFormReceipt](t, f.roll(f.request(p, uuid.Nil)))
	if e := f.encounter(); !left.Potion || f.livePotions() != 0 || e.Budget.BonusAction || !e.Budget.Action || e.Budget.Movement != 30 {
		t.Fatalf("left: %+v, %d live, %+v", left, f.livePotions(), e.Budget)
	}
	if hit := receiptAs[srd521.AttackReceipt](t, f.roll(f.request(f.previewIntent(attackIntent(f.weapon)), f.target), 15, 4)); hit.Outcome != "hit" {
		t.Fatalf("the attack after it: %+v", hit)
	}

	// Outside a fight it wears off in the air after an hour.
	f = newPotionTable(t)
	f.drinks(f.potion(srd521.PotionOfGaseousFormID, "standard"))
	if s := f.sheet(); s.FlySpeed != 10 {
		t.Fatalf("Fly Speed %d", s.FlySpeed)
	}
	no, yes, height := false, true, 30
	_, err := f.featureEngine().DeclareFall(t.Context(), f.campaign, testUserID, f.actor, game.DeclaredFall{Landing: srd521.FallSolid, Flying: &yes, OntoCreature: &no, FallPrevention: &no, HeightFeet: &height})
	f.must(err)
	falling := func() int {
		return f.number(`SELECT (stats ? 'srd521_fall')::int FROM player_characters WHERE id=$1`, f.actor)
	}
	if f.advance(0, 59); falling() != 0 {
		t.Fatal("fell while the potion worked")
	}
	if f.advance(0, 1); falling() != 1 || f.sheet().FlySpeed != 0 {
		t.Fatalf("the potion's end: falling %d, Fly Speed %d", falling(), f.sheet().FlySpeed)
	}
}

// The storyteller reads that the character is a cloud of mist, and a check that
// asks it to use its gear is turned down.
func TestIntegrationStoryKnowsTheMist(t *testing.T) {
	f := newStoryFixture(t)
	f.carries("Rope", "rope")
	f.say("I look around.")
	if strings.Contains(f.model.systems[0], "- Magic: the character") {
		t.Fatalf("magic on a character without any:\n%s", f.model.systems[0])
	}
	now, err := game.ReadSpellClock(t.Context(), testPool, f.campaign)
	f.must(err)
	potion := srd521.PotionEffect{ID: uuid.NewString(), Potion: srd521.PotionOfGaseousFormID, Spell: srd521.GaseousFormSpell, StartedAt: now, ExpiresAt: now + 3600}
	raw, err := json.Marshal([]srd521.PotionEffect{potion})
	f.must(err)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_potions}',$2::jsonb) WHERE id=$1`, f.actor, raw)
	f.say("I drift to the door.")
	if !strings.Contains(f.model.systems[0], "- Magic: the character is a cloud of mist (Gaseous Form)") {
		t.Fatalf("the storyteller read:\n%s", f.model.systems[0])
	}
	f.refused(uses(tools.RequestCheckToolName, map[string]any{"kind": "ability-check", "ability": "strength", "gear": "Rope", "dc": 12, "reason": "Haul it up"}))
	if !slices.ContainsFunc(f.model.heard, func(said string) bool { return strings.Contains(said, "cloud of mist and can't use Rope") }) {
		t.Errorf("the storyteller heard %q", f.model.heard)
	}
}
