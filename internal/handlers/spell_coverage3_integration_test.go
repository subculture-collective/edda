//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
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
