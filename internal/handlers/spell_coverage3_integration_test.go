//go:build integration

package handlers_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// The third spell-coverage wave runs through the spell cohort path, so these
// tests entitle the isolated Cleric fixture (Mira, level 11: slots 4, 3, 3, 3,
// 2 and 1, Armor Class 11) to it. The fixture foe's Unarmed Strike is +2 for 1
// bludgeoning damage and hits Armor Class 11 on a d20 of 9 or more.

func TestIntegrationMirrorImage(t *testing.T) {
	e := newCircleEnv(t, "Mirror Image")
	e.entitle(srd521.MirrorImageSpell)
	e.unavailable("mirror-image", 2, "active encounter")
	rival := startWaveEncounter(t, e, false)
	cast := e.cast("mirror-image", 2, e.mira)
	if e.encounter().MirrorImages(e.mira) != 3 || e.concentrating() != "" || !strings.Contains(cast.Results[0].Outcome, "3 illusory duplicates") {
		t.Fatalf("cast: %+v images %d concentrating %q", cast.Results, e.encounter().MirrorImages(e.mira), e.concentrating())
	}
	// A miss rolls no d6 and keeps all three.
	hp := e.playerHP()
	if turn := e.hitPlayer(3); turn.NPC[0].Outcome != "miss" || turn.NPC[0].MirrorImage != nil || e.encounter().MirrorImages(e.mira) != 3 {
		t.Fatalf("miss: %+v", turn.NPC)
	}
	// A hit rolls a d6 for each: 1, 1 and 6 send it to a duplicate, which is
	// destroyed, and the player takes nothing.
	e.dice.queue = []int{15, 1, 1, 6}
	turn := payloadOf(e.t, e.action(combat.EncounterEndTurn))
	m := turn.NPC[0].MirrorImage
	if turn.NPC[0].Outcome != "duplicate-hit" || m == nil || !m.Redirected || !slices.Equal(m.Dice, []int{1, 1, 6}) || m.After != 2 || turn.NPC[0].Damage != 0 || e.playerHP() != hp || e.encounter().MirrorImages(e.mira) != 2 {
		t.Fatalf("redirect: %+v hp %d", turn.NPC, e.playerHP())
	}
	// Two low d6s leave the real creature hit, and both duplicates stay.
	e.dice.queue = []int{15, 2, 1}
	turn = payloadOf(e.t, e.action(combat.EncounterEndTurn))
	m = turn.NPC[0].MirrorImage
	if turn.NPC[0].Outcome != "hit" || m == nil || m.Redirected || m.After != 2 || e.playerHP() != hp-1 || e.encounter().MirrorImages(e.mira) != 2 {
		t.Fatalf("not redirected: %+v hp %d", turn.NPC, e.playerHP())
	}
	// A foe that is Blinded is not fooled and rolls nothing (its attack has
	// Disadvantage, so it rolls two d20s).
	e.mutateEncounter(func(enc *combat.Encounter) {
		for i := range enc.Actors {
			if enc.Actors[i].ID == rival {
				enc.Actors[i].Instances = append(enc.Actors[i].Instances, srd521.ConditionInstance{ID: "blind", Condition: srd521.ConditionBlinded})
			}
		}
	})
	e.dice.queue = []int{15, 15}
	turn = payloadOf(e.t, e.action(combat.EncounterEndTurn))
	if m = turn.NPC[0].MirrorImage; m == nil || m.Redirected || m.Bypassed == "" || len(m.Dice) != 0 || e.encounter().MirrorImages(e.mira) != 2 {
		t.Fatalf("blinded: %+v", turn.NPC)
	}
	// The last duplicate ends the spell, and casting again makes three more.
	e.mutateEncounter(func(enc *combat.Encounter) {
		enc.SetMirrorImages(e.mira, 1)
		for i := range enc.Actors {
			if enc.Actors[i].ID == rival {
				enc.Actors[i].Instances = nil
			}
		}
	})
	e.dice.queue = []int{15, 6}
	turn = payloadOf(e.t, e.action(combat.EncounterEndTurn))
	if !turn.NPC[0].MirrorImage.Redirected || e.encounter().MirrorImages(e.mira) != 0 || len(e.encounter().TurnEffectsOn(e.mira)) != 0 {
		t.Fatalf("last duplicate: %+v", turn.NPC)
	}
	e.refill()
	e.cast("mirror-image", 2, e.mira)
	e.endTurnWith(3)
	e.mutateEncounter(func(enc *combat.Encounter) { enc.SetMirrorImages(e.mira, 1) })
	e.cast("mirror-image", 2, e.mira)
	if e.encounter().MirrorImages(e.mira) != 3 || len(e.encounter().TurnEffectsOn(e.mira)) != 1 {
		t.Fatalf("recast: %+v", e.encounter().TurnEffectsOn(e.mira))
	}
}

func TestIntegrationFireShield(t *testing.T) {
	e := newCircleEnv(t, "Fire Shield")
	e.entitle(srd521.FireShieldSpell)
	e.unavailable("fire-shield:warm", 4, "active encounter")
	rival := startWaveEncounter(t, e, false)
	if p := e.prepare(e.spell("fire-shield", 4)); p.Available {
		t.Fatalf("no choice: %+v", p)
	}
	cast := e.cast("fire-shield:warm", 4, e.mira)
	if cast.SlotLevel != 4 || e.concentrating() != "" || !strings.Contains(cast.Results[0].Outcome, "Resistance to cold damage") {
		t.Fatalf("cast: %+v concentrating %q", cast, e.concentrating())
	}
	// A miss does nothing to the foe.
	if turn := e.hitPlayer(3); turn.NPC[0].Outcome != "miss" || turn.NPC[0].FireShield != nil || e.hp(rival) != "200" {
		t.Fatalf("miss: %+v hp %s", turn.NPC, e.hp(rival))
	}
	// A melee hit from within 5 feet erupts: 2d8 Fire, no Reaction spent.
	e.dice.face = 15
	turn := payloadOf(e.t, e.action(combat.EncounterEndTurn))
	e.dice.face = 3
	f := turn.NPC[0].FireShield
	if turn.NPC[0].Outcome != "hit" || f == nil || f.DamageType != "fire" || f.Damage != 16 || e.hp(rival) != "184" || !e.encounter().Reaction.Available {
		t.Fatalf("eruption: %+v hp %s", turn.NPC, e.hp(rival))
	}
	// The chill shield is the other way round, and a new cast replaces it.
	e.endTurnWith(3)
	e.refill()
	e.cast("fire-shield:chill", 4, e.mira)
	if _, choice := e.encounter().FireShieldOf(e.mira); choice != "chill" || len(e.encounter().TurnEffectsOn(e.mira)) != 1 {
		t.Fatalf("chill: %+v", e.encounter().TurnEffectsOn(e.mira))
	}
	e.dice.face = 15
	turn = payloadOf(e.t, e.action(combat.EncounterEndTurn))
	e.dice.face = 3
	if f = turn.NPC[0].FireShield; f == nil || f.DamageType != "cold" || e.hp(rival) != "168" {
		t.Fatalf("chill eruption: %+v hp %s", turn.NPC, e.hp(rival))
	}
	// It lasts 10 minutes: 100 rounds, no Concentration.
	if fs := e.encounter().TurnEffectsOn(e.mira)[0]; fs.Concentration || fs.EndsRound-e.encounter().Round < 98 {
		t.Fatalf("span: %+v round %d", fs, e.encounter().Round)
	}
}

func TestIntegrationExpeditiousRetreat(t *testing.T) {
	e := newCircleEnv(t, "Expeditious Retreat")
	e.entitle(srd521.ExpeditiousRetreatSpell)
	e.unavailable("expeditious-retreat", 1, "active encounter")
	startWaveEncounter(t, e, false)
	dash := game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterDash, EntryID: srd521.ExpeditiousRetreatEntry}
	if p := e.prepare(dash); p.Available {
		t.Fatalf("before the spell: %+v", p)
	}
	before := e.encounter().Budget.Movement
	cast := e.cast("expeditious-retreat", 1, e.mira)
	enc := e.encounter()
	if e.concentrating() != "expeditious-retreat" || enc.Budget.Movement != before+30 || !enc.Budget.Action || enc.Budget.BonusAction || !strings.Contains(cast.Results[0].Outcome, "Dash action now") {
		t.Fatalf("cast: %+v movement %d bonus %v", cast.Results, enc.Budget.Movement, enc.Budget.BonusAction)
	}
	// The Bonus Action is spent by the cast; next turn the Dash costs it.
	e.endTurnWith(3)
	p := e.prepare(dash)
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "bonus-action", Amount: 1}) {
		t.Fatalf("preview: %+v", p)
	}
	moved := e.encounter().Budget.Movement
	e.confirm(e.request(dash))
	enc = e.encounter()
	if enc.Budget.Movement != moved+30 || enc.Budget.BonusAction || !enc.Budget.Action {
		t.Fatalf("dash: %+v", enc.Budget)
	}
	// Once a turn: the Bonus Action is gone, so a second Dash is refused.
	if p := e.prepare(dash); p.Available {
		t.Fatalf("second dash: %+v", p)
	}
	// Ending the Concentration ends the Dash.
	e.action(srd521.EndConcentration)
	e.endTurnWith(3)
	if p := e.prepare(dash); p.Available {
		t.Fatalf("after the Concentration: %+v", p)
	}
}

func TestIntegrationHaste(t *testing.T) {
	e := newCircleEnv(t, "Haste")
	e.entitle(srd521.HasteSpell)
	e.unavailable("haste", 3, "active encounter")
	rival := startWaveEncounter(t, e, false)
	before := e.encounter().Budget.Movement
	cast := e.cast("haste", 3, e.mira)
	enc := e.encounter()
	if e.concentrating() != "haste" || !enc.Hasted(e.mira) || enc.Budget.Movement != 2*before || !enc.Budget.HasteAction || enc.ArmorBonus(e.mira) != 2 || !strings.Contains(cast.Results[0].Outcome, "Speed doubled") {
		t.Fatalf("cast: %+v budget %+v", cast.Results, enc.Budget)
	}
	// +2 Armor Class: the foe's 9 + 2 = 11 no longer hits Armor Class 13.
	e.dice.queue = []int{9}
	if turn := payloadOf(e.t, e.action(combat.EncounterEndTurn)); turn.NPC[0].Outcome != "miss" || turn.NPC[0].Total != 11 {
		t.Fatalf("armor: %+v", turn.NPC)
	}
	// Every turn has the extra action, for one attack, Dash, Disengage or Hide.
	if !e.encounter().Budget.HasteAction {
		t.Fatalf("no extra action: %+v", e.encounter().Budget)
	}
	dash := game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterDash}
	e.confirm(e.request(dash))
	if enc = e.encounter(); enc.Budget.HasteAction || !enc.Budget.Action {
		t.Fatalf("dash: %+v", enc.Budget)
	}
	// Concentration on another spell ends it and the Speed returns.
	e.entitle(srd521.HeroismSpell)
	e.refill()
	e.cast("heroism", 1, e.mira)
	if enc = e.encounter(); enc.Hasted(e.mira) || e.actorOf(e.mira).HasteSpell || enc.Budget.HasteAction {
		t.Fatalf("after: %+v", enc.TurnEffectsOn(e.mira))
	}
	_ = rival
}

// Bestow Curse (#1840 to #1844): Wisdom save against 15 (the foe's d20 of 3
// plus its modifier fails; a 20 succeeds). Mira has two level 5 slots.
func TestIntegrationBestowCurse(t *testing.T) {
	e := newCircleEnv(t, "Bestow Curse")
	e.entitle(srd521.BestowCurseSpell)
	e.unavailable("bestow-curse:attack", 3, "active encounter")
	rival := startWaveEncounter(t, e, false)
	if p := e.prepare(e.spell("bestow-curse", 3)); p.Available {
		t.Fatalf("no choice: %+v", p)
	}
	e.unavailable("bestow-curse:attack", 2, "level 3")
	// A success is no effect, and no curse is left.
	e.dice.face = 20
	if saved := e.cast("bestow-curse:attack", 3, rival); !strings.Contains(saved.Results[0].Outcome, "no effect") || e.encounter().Cursed(rival) != "" {
		t.Fatalf("saved: %+v", saved.Results)
	}
	e.dice.face = 3
	e.endTurnWith(3)
	e.refill()

	// Disadvantage on attack rolls against the caster, for one minute.
	cast := e.cast("bestow-curse:attack", 3, rival)
	if e.encounter().Cursed(rival) != srd521.BestowCurseAttack || e.concentrating() != "bestow-curse" || !strings.Contains(cast.Results[0].Outcome, "Disadvantage on attack rolls against you") {
		t.Fatalf("attack curse: %+v", cast.Results)
	}
	if fx := e.encounter().TurnEffectsOn(rival)[0]; fx.EndsRound-e.encounter().Round != 10 {
		t.Fatalf("span: %+v", fx)
	}
	turn := e.endTurnWith(15)
	a := turn.NPC[0]
	if !slices.Contains(a.Disadvantage, srd521.BestowCurseAttackDisadvantage) || len(a.D20s) != 2 || !slices.Contains(a.SourceIDs, srd521.BestowCurseSource) {
		t.Fatalf("curse attack: %+v", a)
	}
	// Ending the Concentration lifts it.
	e.action(srd521.EndConcentration)
	if e.encounter().Cursed(rival) != "" {
		t.Fatal("the curse outlived the Concentration")
	}
	e.refill()

	// An ability: its saves with that ability have Disadvantage.
	e.cast("bestow-curse:wisdom", 3, rival)
	if !e.encounter().CursedSave(rival, "wisdom") || e.encounter().CursedSave(rival, "strength") {
		t.Fatalf("ability curse: %q", e.encounter().Cursed(rival))
	}
	e.action(srd521.EndConcentration)
	e.endTurnWith(3)
	e.refill()

	// 1d8 Necrotic more on an attack roll that hits the cursed creature.
	e.cast("bestow-curse:necrotic", 4, rival)
	if fx := e.encounter().TurnEffectsOn(rival)[0]; fx.EndsRound-e.encounter().Round != 100 {
		t.Fatalf("a level 4 slot lasts 10 minutes: %+v", fx)
	}
	e.endTurnWith(3)
	e.dice.face = 15
	hit := e.cast("ray-of-frost", 0, rival)
	e.dice.face = 3
	if !strings.Contains(hit.Results[0].Outcome, "Bestow Curse adds 8 Necrotic") {
		t.Fatalf("necrotic: %+v", hit.Results)
	}
	// A miss adds nothing.
	e.endTurnWith(3)
	if miss := e.cast("ray-of-frost", 0, rival); strings.Contains(miss.Results[0].Outcome, "Bestow Curse") {
		t.Fatalf("a miss: %+v", miss.Results)
	}
	e.action(srd521.EndConcentration)
	e.refill()

	// Dodge: a failed Wisdom save at the start of its turn costs it its action.
	e.endTurnWith(3)
	e.refill()
	e.cast("bestow-curse:dodge", 3, rival)
	hp := e.playerHP()
	turn = e.endTurnWith(3)
	if len(turn.NPC) != 0 || e.playerHP() != hp || !e.actorOf(rival).Dodging || len(turn.Saves) != 1 || turn.Saves[0].Success || !strings.Contains(turn.Saves[0].Reason, "takes the Dodge action") {
		t.Fatalf("dodge: %+v saves %+v", turn.NPC, turn.Saves)
	}
	if facts, _, err := e.encounter().PlayerAttack(); err != nil || !slices.Contains(facts.Disadvantage, combat.DodgeDisadvantage) {
		t.Fatalf("attacks against it: %+v %v", facts, err)
	}
	// A success: it acts as usual.
	turn = e.endTurnWith(20)
	if len(turn.NPC) != 1 || len(turn.Saves) != 1 || !turn.Saves[0].Success || e.actorOf(rival).Dodging {
		t.Fatalf("saved: %+v saves %+v", turn.NPC, turn.Saves)
	}
}

// Bestow Curse with a higher slot (#1844): a level 5 or 6 slot needs no
// Concentration and lasts 8 hours, so the curse outlasts the caster's
// Concentration on another spell and stays to the end of the encounter.
func TestIntegrationBestowCurseHigherSlotNeedsNoConcentration(t *testing.T) {
	for _, slot := range []int{5, 6} {
		t.Run(fmt.Sprintf("slot %d", slot), func(t *testing.T) {
			e := newCircleEnv(t, "Bestow Curse Higher Slot")
			e.entitle(srd521.BestowCurseSpell, srd521.HeroismSpell)
			rival := startWaveEncounter(t, e, false)
			// Heroism's Concentration first: the higher curse does not end it.
			e.cast("heroism", 1, e.mira)
			if e.concentrating() != "heroism" {
				t.Fatalf("heroism: %q", e.concentrating())
			}
			e.endTurnWith(3)
			e.refill()
			p := e.prepare(e.spell("bestow-curse:attack", slot))
			if !p.Available || slices.ContainsFunc(p.Options, func(o string) bool { return strings.Contains(o, "Replaces your current concentration") }) {
				t.Fatalf("preview: %+v", p)
			}
			cast := e.cast("bestow-curse:attack", slot, rival)
			if !strings.Contains(cast.Results[0].Outcome, "8 hours with no Concentration") || cast.After == nil || cast.After.Spell != "heroism" {
				t.Fatalf("level %d: %+v after %+v", slot, cast.Results, cast.After)
			}
			enc := e.encounter()
			fx := enc.TurnEffectsOn(rival)
			if enc.Cursed(rival) != srd521.BestowCurseAttack || len(fx) != 1 || fx[0].Concentration || fx[0].EndsRound-enc.Round != 4800 {
				t.Fatalf("effect: %+v", fx)
			}
			if e.concentrating() != "heroism" {
				t.Fatalf("the curse took the Concentration: %q", e.concentrating())
			}
			// Ending the Concentration on Heroism leaves the curse.
			e.action(srd521.EndConcentration)
			if e.encounter().Cursed(rival) != srd521.BestowCurseAttack {
				t.Fatal("ending another Concentration lifted the curse")
			}
			// It still works: the foe's attack has Disadvantage.
			turn := e.endTurnWith(15)
			if len(turn.NPC) != 1 || !slices.Contains(turn.NPC[0].Disadvantage, srd521.BestowCurseAttackDisadvantage) {
				t.Fatalf("curse attack: %+v", turn.NPC)
			}
			// A saved Wisdom save leaves nothing, whatever the slot.
			e.refill()
			e.dice.face = 20
			if saved := e.cast("bestow-curse:dodge", slot, rival); !strings.Contains(saved.Results[0].Outcome, "no effect") {
				t.Fatalf("saved: %+v", saved.Results)
			}
			e.dice.face = 3
		})
	}
}

// Confusion (#1274 to #1276): a Wisdom save against 15 for each creature in the
// ruled Sphere. The foe's turn-start d10 comes first in its turn's dice, then
// its attack's d20, then its end-of-turn save's d20.
func TestIntegrationConfusion(t *testing.T) {
	e := newCircleEnv(t, "Confusion")
	e.entitle(srd521.ConfusionSpell)
	rival := startWaveEncounter(t, e, false)
	// The Sphere is 10 feet in radius at a level 4 slot and 15 at level 5.
	e.area("confusion", areaOptions{distance: 30, size: 10, creatures: []uuid.UUID{rival}})
	cast := e.cast("confusion", 4, e.mira)
	if !e.encounter().Confused(rival) || e.concentrating() != "confusion" || !strings.Contains(cast.Results[0].Outcome, "can't take Bonus Actions or Reactions") || e.encounter().CanOpportunityAttack(rival) {
		t.Fatalf("cast: %+v", cast.Results)
	}
	// 2 to 6: no move and no action; the end-of-turn save (3) fails.
	e.dice.queue = []int{4}
	hp := e.playerHP()
	turn := payloadOf(e.t, e.action(combat.EncounterEndTurn))
	if len(turn.NPC) != 0 || e.playerHP() != hp || len(turn.Saves) != 2 || !slices.Equal(turn.Saves[0].Dice, []int{4}) || !strings.Contains(turn.Saves[0].Reason, "takes no action") || turn.Saves[1].Success || !e.encounter().Confused(rival) {
		t.Fatalf("idle: %+v saves %+v", turn.NPC, turn.Saves)
	}
	// 7 or 8: no move, one melee attack on the creature within reach (the d20 15
	// hits Armor Class 11; the damage's Concentration save, a 20, holds).
	e.dice.queue = []int{7, 15, 20}
	turn = payloadOf(e.t, e.action(combat.EncounterEndTurn))
	if len(turn.NPC) != 1 || turn.NPC[0].Outcome != "hit" || e.playerHP() != hp-1 || !strings.Contains(turn.Saves[0].Reason, "one melee attack") {
		t.Fatalf("attack: %+v saves %+v", turn.NPC, turn.Saves)
	}

	// 9 or 10: it chooses its behavior, which is its usual attack here (a 3 misses).
	e.dice.queue = []int{9, 3}
	turn = payloadOf(e.t, e.action(combat.EncounterEndTurn))
	if len(turn.NPC) != 1 || turn.NPC[0].Outcome != "miss" || !strings.Contains(turn.Saves[0].Reason, "chooses its behavior") {
		t.Fatalf("normal: %+v saves %+v", turn.NPC, turn.Saves)
	}
	// A success at the end of its turn ends the spell on it.
	e.dice.queue = []int{10, 3, 20}
	turn = payloadOf(e.t, e.action(combat.EncounterEndTurn))
	if e.encounter().Confused(rival) || len(turn.Saves) != 2 || !turn.Saves[1].Success || !strings.Contains(turn.Saves[1].Reason, "Confusion ends on it") {
		t.Fatalf("ended: %+v", turn.Saves)
	}
	// Ending the Concentration ends it too; a success on the first save is no effect.
	e.refill()
	e.area("confusion", areaOptions{distance: 30, size: 15, creatures: []uuid.UUID{rival}})
	e.cast("confusion", 5, e.mira)
	if !e.encounter().Confused(rival) {
		t.Fatal("a level 5 slot did not confuse it")
	}
	e.action(srd521.EndConcentration)
	if e.encounter().Confused(rival) {
		t.Fatal("it outlived the Concentration")
	}
	e.endTurnWith(3)
	e.refill()
	e.dice.face = 20
	if saved := e.cast("confusion", 5, e.mira); !strings.Contains(saved.Results[0].Outcome, "no effect") || e.encounter().Confused(rival) {
		t.Fatalf("saved: %+v", saved.Results)
	}
	e.dice.face = 3
}
