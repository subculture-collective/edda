//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
)

const windWalk = srd521.WindWalkSpell

// walkers are the creatures that a Wind Walk holds, a cloud in capitals.
func (s sceneTable) walkers() string {
	s.t.Helper()
	return s.text(`SELECT COALESCE(string_agg(CASE WHEN (w->>'cloud')::boolean THEN upper(name) ELSE name END,', ' ORDER BY name),'') FROM (
SELECT name,stats->'srd521_wind_walk' AS w FROM player_characters WHERE campaign_id=$1 UNION ALL SELECT name,properties->'srd521_wind_walk' FROM npcs WHERE campaign_id=$1) c WHERE w IS NOT NULL`, s.campaign)
}

// changes gives the caster its other form, or everybody theirs.
func (s sceneTable) changes(entry string) string {
	s.t.Helper()
	return s.featureTable.act(srd521.WindWalkTurn, entry, uuid.Nil).Narrative
}

// aloftAt rules how high the caster flies.
func (s sceneTable) aloftAt(feet int) {
	s.t.Helper()
	no, yes := false, true
	_, err := s.featureEngine().DeclareFall(s.t.Context(), s.campaign, testUserID, s.actor, game.DeclaredFall{Landing: srd521.FallSolid, Flying: &yes, OntoCreature: &no, FallPrevention: &no, HeightFeet: &feet})
	s.must(err)
}

// Wind Walk (#2349 F11) makes the caster and their company clouds that only fly, and each
// of them takes its own shape and becomes a cloud again on its own.
func TestIntegrationWindWalk(t *testing.T) {
	s := travelTable(t, "druid", windWalk, srd521.DispelMagicLow)
	s.beside("Bram")
	s.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_conditions}','{"prone":true}') WHERE id=$1`, s.actor)
	turn := game.ActionIntent{Kind: srd521.WindWalkTurn}
	s.refused(turn, "Wind Walk doesn't hold you.")
	own := s.sheet()
	form := s.shown(castIntent(windWalk, 6)).SceneForm
	if form == nil {
		t.Fatal("nobody is asked along")
	}
	r := s.trip(windWalk, 6, game.SceneAnswers{"who": {"Ash", "Bram"}, "near": {"Bram"}})
	has(t, outcomes(r), "With you: Ash, Bram.", "It lasts 8 hours.")
	me := strings.ToUpper(s.name())
	names := func(all ...string) string { slices.Sort(all); return strings.Join(all, ", ") }
	if got := s.walkers(); got != names("ASH", "BRAM", me) {
		t.Fatalf("clouds: %s", got)
	}
	if sheet := s.sheet(); sheet.FlySpeed != 300 || !hasCapability(sheet, srd521.WindWalkCloud) || game.ReadConditions([]byte(s.text(`SELECT stats::text FROM player_characters WHERE id=$1`, s.actor))).IsProne() {
		t.Fatalf("the cloud: Fly Speed %d, %+v", sheet.FlySpeed, sheet.Capabilities)
	}
	s.mustTell("is a wisp of cloud (Wind Walk, 8 hours left)")
	s.mustTell("holds others with its Wind Walk as wisps of cloud: Ash and Bram")

	// All it can do is look around, Dash and change back.
	s.refill()
	s.refused(castIntent(srd521.DispelMagicLow, 3), srd521.WindWalkReason)
	for _, intent := range []game.ActionIntent{{Kind: srd521.EquipmentRemove, EntryID: "armor"}, {Kind: srd521.TradeBuy}, {Kind: srd521.FirstAid}} {
		s.refused(intent, srd521.WindWalkReason)
	}
	s.refused(game.ActionIntent{Kind: srd521.TravelHour}, srd521.WindWalkHourReason)
	if p := s.previewIntent(game.ActionIntent{Kind: srd521.AbilityCheck, Skill: "perception", Ability: "wisdom"}); !p.Available {
		t.Fatalf("a cloud can't look: %s", p.Reason)
	}

	// The caster alone takes its own shape, which takes a minute.
	now := s.clock()
	p := s.previewIntent(turn)
	if !slices.Equal(p.Costs, []game.ActionCost{{ResourceID: "magic-action", Amount: 1}, {ResourceID: "campaign-minute", Amount: 1}}) {
		t.Fatalf("%+v", p.Costs)
	}
	has(t, strings.Join(p.Options, " "), "You take your own shape again with a Magic action. It takes 1 minute.")
	has(t, s.changes(""), s.name()+" takes its own shape again. That takes 1 minute.")
	if sheet := s.sheet(); s.clock() != now+60 || sheet.FlySpeed != own.FlySpeed || !hasCapability(sheet, srd521.WindWalkOwnShape) || s.walkers() != names("ASH", "BRAM", s.name()) {
		t.Fatalf("after %d seconds: Fly Speed %d, %s", s.clock()-now, sheet.FlySpeed, s.walkers())
	}
	s.mustTell("has its own shape and can become a wisp of cloud again with an action and 1 minute")

	// Dispel Magic takes one creature out of the wind, and the storyteller another.
	has(t, s.dispels(3, "Ash", 20), "ends on Ash")
	if got := s.walkers(); got != names("BRAM", s.name()) {
		t.Fatalf("after the dispel: %s", got)
	}
	s.refill()
	has(t, s.changes(srd521.WindWalkAll), s.name()+" becomes a wisp of cloud. That takes 1 minute.")
	has(t, s.changes(srd521.WindWalkAll), " take their own shape again. That takes 1 minute.")
	has(t, s.changes(srd521.WindWalkAll), " become wisps of cloud. That takes 1 minute.")
	if got := s.walkers(); got != names("BRAM", me) {
		t.Fatalf("together: %s", got)
	}
	if _, err := game.NewStoryService(testPool).EndMagic(t.Context(), s.campaign, s.actor, tools.MagicEnd{Spell: "Wind Walk", Which: "Bram", Reason: "Bram has had enough"}); err != nil {
		t.Fatal(err)
	}
	if live := s.storyMagic(); s.walkers() != me || len(live) != 1 || len(live[0].Wind) != 1 {
		t.Fatalf("%s under %+v", s.walkers(), live)
	}

	// Dismissing it sets a cloud down from 600 feet at most.
	s.aloftAt(600)
	s.follow(windWalk + ":" + srd521.StoryEnd)
	if fall, aloft := s.falling(); fall != "" || aloft || s.walkers() != "" || len(s.storyMagic()) != 0 {
		t.Fatalf("dismissed: fall %q, aloft %v, %s", fall, aloft, s.walkers())
	}
	s.trip(windWalk, 6, game.SceneAnswers{"who": {}})
	s.aloftAt(700)
	s.passes(8*3600 - 60)
	if fall, _ := s.falling(); fall != "" || s.walkers() != me {
		t.Fatalf("the spell ended early: %q", s.walkers())
	}
	s.passes(60)
	if fall, aloft := s.falling(); fall == "" || aloft || s.walkers() != "" || s.number(`SELECT (stats#>>'{srd521_fall,height_feet}')::int FROM player_characters WHERE id=$1`, s.actor) != 100 {
		t.Fatalf("700 feet up: fall %q, aloft %v, %s", fall, aloft, s.walkers())
	}
}

// Whoever takes its own shape in the air falls, and a new casting takes a creature over
// from an older one.
func TestIntegrationWindWalkFallsAndMoves(t *testing.T) {
	s := travelTable(t, "druid", windWalk)
	s.beside("Bram")
	s.trip(windWalk, 6, game.SceneAnswers{"who": {"Ash", "Bram"}, "near": {"Bram"}})
	s.aloftAt(40)
	has(t, strings.Join(s.previewIntent(game.ActionIntent{Kind: srd521.WindWalkTurn}).Options, " "), "You are in the air: unless something else holds you up, you fall when it is done.")
	s.changes("")
	if fall, aloft := s.falling(); fall == "" || aloft {
		t.Fatalf("fall %q, aloft %v", fall, aloft)
	}
	s.exec(`UPDATE player_characters SET stats=stats-'srd521_fall' WHERE id=$1`, s.actor)
	s.trip(windWalk, 6, game.SceneAnswers{"who": {"Bram"}, "near": {"Bram"}})
	live := s.storyMagic()
	if len(live) != 2 || len(live[0].Wind) != 1 || live[0].Wind[0].Name != "Ash" || len(live[1].Wind) != 2 {
		t.Fatalf("%+v", live)
	}
}

// In a fight a cloud has 300 feet of movement and half damage from a bite. It takes its own
// shape again over ten rounds, Stunned all the while.
func TestIntegrationWindWalkInAFight(t *testing.T) {
	s := newSceneTable(t, "druid", 8, false, nil)
	s.hold(windWalk)
	s.trip(windWalk, 6, nil)
	s.exec(`UPDATE player_characters SET hp=60 WHERE id=$1`, s.actor)
	s.besets("wolf", 5, 20, 1)
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		e.SetHP(s.names["Foe"], 300)
		e.SetHP(s.actor, 60)
		return nil
	})
	s.exec(`UPDATE npcs SET hp=300 WHERE id=$1`, s.names["Foe"])
	if e := s.encounter(); e.Budget.Movement != 300 || e.Active().Speed != 300 {
		t.Fatalf("%+v at Speed %d", e.Budget, e.Active().Speed)
	}
	for _, kind := range []string{combat.EncounterUnarmed, combat.EncounterDodge, combat.EncounterDisengage} {
		s.refused(game.ActionIntent{Kind: kind}, srd521.WindWalkReason)
	}
	s.refused(game.ActionIntent{Kind: srd521.WindWalkTurn, EntryID: srd521.WindWalkAll}, "In a fight each creature changes its own form")
	s.step(combat.EncounterDash)
	if e := s.encounter(); e.Budget.Movement != 600 || e.Budget.Action {
		t.Fatalf("after a Dash: %+v", e.Budget)
	}
	// d6 6 + 2 = 8 Piercing, halved, and nothing knocks a cloud down.
	hp := s.myHP()
	s.ends(19, 6)
	s.featureTable.act(combat.EncounterDecline, "", uuid.Nil)
	if s.myHP() != hp-4 || s.actor2(s.actor).IsProne() {
		t.Fatalf("%d Hit Points after %d, Prone %v", s.myHP(), hp, s.actor2(s.actor).IsProne())
	}
	now := s.clock()
	has(t, strings.Join(s.previewIntent(game.ActionIntent{Kind: srd521.WindWalkTurn}).Options, " "), "You are Stunned until it is done, ten rounds from now.")
	has(t, s.changes(""), "begins to take its own shape again with a Magic action, and is Stunned until that is done, in 1 minute.")
	if me := s.actor2(s.actor); !me.Has(srd521.ConditionStunned) || s.encounter().Budget.Action {
		t.Fatalf("%+v", me)
	}
	told := ""
	for range 10 {
		if !hasCapability(s.sheet(), srd521.WindWalkCloud) {
			t.Fatalf("in its own shape after %d seconds", s.clock()-now)
		}
		s.exec(`UPDATE player_characters SET hp=60 WHERE id=$1`, s.actor)
		told = s.misses()
	}
	has(t, told, "You have your own shape again.")
	me := s.actor2(s.actor)
	if s.clock() != now+60 || me.Has(srd521.ConditionStunned) || me.Speed == 300 || me.WalkBeforeFlight != 0 || !hasCapability(s.sheet(), srd521.WindWalkOwnShape) {
		t.Fatalf("%d seconds later: %+v", s.clock()-now, me)
	}
	// Becoming a cloud again takes as long, with its own shape until then.
	has(t, s.changes(""), "begins to become a wisp of cloud with a Magic action. That is done in 1 minute.")
	for range 10 {
		s.exec(`UPDATE player_characters SET hp=60 WHERE id=$1`, s.actor)
		told = s.misses()
	}
	has(t, told, "You are a wisp of cloud again.")
	if me := s.actor2(s.actor); me.Speed != 300 {
		t.Fatalf("Speed %d", me.Speed)
	}
	// Once the fight is over, the rest of the minute passes.
	s.changes("")
	now = s.clock()
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		e.SetHP(s.names["Foe"], 1)
		e.AddSelfSpell(combat.TurnEffect{ID: "shield", Kind: combat.TurnEffectFireShield, Spell: srd521.FireShieldSpell, CasterID: s.actor, TargetID: s.actor, Choice: srd521.FireShieldChill}, 100)
		return nil
	})
	s.exec(`UPDATE npcs SET hp=1 WHERE id=$1`, s.names["Foe"])
	s.all(19)
	has(t, s.confirm(s.request(s.previewIntent(game.ActionIntent{Kind: combat.EncounterDecline}), uuid.Nil), 4).Narrative, "You have your own shape again.")
	if e := s.encounter(); e.Status == "active" || s.clock() != now+60 || !s.previewIntent(game.ActionIntent{Kind: srd521.WindWalkTurn}).Available {
		t.Fatalf("%s after %d seconds", e.Status, s.clock()-now)
	}
}

// An ally that is a cloud does not attack, and weapons do half damage to it.
func TestIntegrationWindWalkOnAnAlly(t *testing.T) {
	f, dagger := newRogueTable(t, 5)
	ally := f.addNPC("Hound", 30)
	f.wolfFacts(f.target, 40, 5, "foe", ally)
	f.wolfFacts(ally, 30, 10, "ally")
	f.exec(`UPDATE npcs SET properties=properties||jsonb_build_object('srd521_wind_walk',jsonb_build_object('cast_id',$2::text,'caster_id',$3::text,'slot',6,'at',0,'until',100000000,'cloud',true)) WHERE id=$1`, ally, uuid.NewString(), f.actor.String())
	f.act(combat.EncounterStart, dagger.String(), f.target, 18, 1, 1)
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error { d := 30; e.Space.DistanceFeet = &d; return nil })
	// The foe bites it for 4 + 2, halved, and it doesn't bite back.
	result := f.act(combat.EncounterEndTurn, "", uuid.Nil, 15, 4)
	if got := npcReceipts(t, result); len(got) != 1 || f.number(`SELECT hp FROM npcs WHERE id=$1`, ally) != 27 || f.actor2(ally).IsProne() {
		t.Fatalf("%+v, %s", got, result.Narrative)
	}
}
