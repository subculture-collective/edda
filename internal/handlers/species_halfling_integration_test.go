//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// halflingFight is a created Fighter of species on its first turn. The
// campaign owner ruled the foes: Bruin, a Large Brown Bear 5 feet away, and
// Bones, a Medium Skeleton 40 feet away behind Half Cover.
func halflingFight(t *testing.T, species string) (e *circleEnv, bear, bones uuid.UUID) {
	t.Helper()
	e = createdSpecies(t, "fighter", "criminal", "a", species, "")
	r := ruledTable{&featureTable{spatialFixture: &spatialFixture{t: t, campaign: e.campaign, actor: e.mira}, faces: &fallFaces{}}}
	bear, bones = r.creature("Bruin"), r.creature("Bones")
	r.disclose("Bruin")
	r.disclose("Bones")
	r.admit("brown-bear", bear, 5, "none")
	r.admit("skeleton", bones, 40, "half")
	// The character rolls 20 for Initiative and each foe 1.
	e.dice.face, e.dice.queue = 1, []int{20}
	e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterStart}, bear))
	e.dice.face = 3
	if enc := e.encounter(); !enc.Active().Player || len(enc.Actors) != 3 {
		t.Fatalf("start: %+v", enc.Actors)
	}
	return e, bear, bones
}

func (e *circleEnv) halflingStep(kind string) game.ActionIntent {
	return game.ActionIntent{ActorID: e.mira, Kind: kind}
}

// between is the ruling as the owner would make it now.
func (e *circleEnv) between(creature *uuid.UUID, foes ...uuid.UUID) game.CreatureBetween {
	e.t.Helper()
	s, err := e.engine().RulingScene(context.Background(), e.campaign, testUserID, e.mira)
	e.must(err)
	if s.BetweenRevision == "" {
		e.t.Fatal("the owner can't rule on a creature in the way")
	}
	return game.CreatureBetween{Actor: e.mira, Location: *s.Location, Revision: s.BetweenRevision, Creature: creature, Foes: foes}
}

func (e *circleEnv) ruleBetween(creature *uuid.UUID, foes ...uuid.UUID) {
	e.t.Helper()
	e.must(e.engine().DeclareCreatureBetween(context.Background(), e.campaign, testUserID, e.between(creature, foes...)))
}

func (e *circleEnv) stepRefused(kind, contains string) {
	e.t.Helper()
	p := e.prepare(e.halflingStep(kind))
	if p.Available || !strings.Contains(p.Reason, contains) {
		e.t.Fatalf("%s: available %t, %q", kind, p.Available, p.Reason)
	}
	playerText(e.t, p.Reason)
}

func TestIntegrationHalflingNimblenessMovesThroughALargerCreature(t *testing.T) {
	e, bear, bones := halflingFight(t, "halfling")

	// Without a ruling, the bear is the nearest foe and can't be approached.
	e.stepRefused(combat.EncounterApproach, "")
	before := campaignSnapshot(t, e.campaign)
	stranger := uuid.New()
	for name, r := range map[string]game.CreatureBetween{
		"an unknown creature": e.between(&stranger, bones),
		"an unknown foe":      e.between(&bear, stranger),
		"no foe behind it":    e.between(&bear),
		"itself":              e.between(&bear, bear),
		"a wrong size":        func() game.CreatureBetween { r := e.between(&bear, bones); r.Size = "tiny"; return r }(),
	} {
		if err := e.engine().DeclareCreatureBetween(context.Background(), e.campaign, testUserID, r); err == nil {
			t.Fatalf("ruled with %s", name)
		}
	}
	if err := e.engine().DeclareCreatureBetween(context.Background(), e.campaign, uuid.New(), e.between(&bear, bones)); err == nil {
		t.Fatal("a stranger ruled")
	}
	if campaignSnapshot(t, e.campaign) != before {
		t.Fatal("a refused ruling wrote")
	}

	e.ruleBetween(&bear, bones)
	p := e.prepare(e.halflingStep(combat.EncounterApproach))
	// The bear's space is 10 feet at double cost, then 5 feet beyond it.
	if text := strings.Join(p.Options, " "); !p.Available || p.Costs[0].Amount != 25 || !strings.Contains(text, "Halfling Nimbleness: move 15 feet toward Bones, through Bruin's space") || !strings.Contains(text, "Difficult Terrain") || !slices.Contains(p.SourceIDs, srd521.HalflingSource) {
		t.Fatalf("preview: %+v", p)
	}
	playerText(t, strings.Join(p.Options, " "))
	movement := e.encounter().Budget.Movement
	request := e.request(e.halflingStep(combat.EncounterApproach))
	e.failsWhole(request, [2]string{"turn_attempts", "INSERT"}, [2]string{"session_logs", "INSERT"})
	result := e.confirm(request)
	enc := e.encounter()
	if enc.DistanceTo(bones) != 25 || enc.SpaceOf(bones).Cover != "none" || enc.Budget.Movement != movement-25 || !strings.Contains(result.Narrative, "moved 15 feet through Bruin's space for 25 feet of movement") {
		t.Fatalf("at %d, %+v: %s", enc.DistanceTo(bones), enc.Budget, result.Narrative)
	}
	before = campaignSnapshot(t, e.campaign)
	if again := e.confirm(request); again.Narrative != result.Narrative || campaignSnapshot(t, e.campaign) != before {
		t.Fatal("a replay changed something")
	}
	// The ruling was for the old positions: the next step is an ordinary one.
	p = e.prepare(e.halflingStep(combat.EncounterApproach))
	if strings.Contains(strings.Join(p.Options, " "), "Nimbleness") || p.Available && p.Costs[0].Amount != 5 {
		t.Fatalf("a used ruling still applies: %+v", p)
	}

	// Another ruling is not enough when the step would end inside the space:
	// the client names the foe, and 25 feet leave room, but 15 would not.
	e.mutateEncounter(func(enc *combat.Encounter) {
		s := *enc.SpaceOf(bones)
		feet := 15
		s.DistanceFeet, s.Cover = &feet, "half"
		enc.SetFoeSpace(bones, s)
	})
	e.ruleBetween(&bear, bones)
	e.stepRefused(combat.EncounterApproach, "no room beyond Bruin")
}

func TestIntegrationNaturallyStealthyHidesBehindALargerCreature(t *testing.T) {
	e, bear, bones := halflingFight(t, "halfling")
	e.stepRefused(combat.EncounterHide, "ask the GM to rule")
	// The bear is a foe itself, and nothing hides the Halfling from it.
	e.ruleBetween(&bear, bones)
	e.stepRefused(combat.EncounterHide, "Bruin")

	// A friendly Medium Wolf stands between another Halfling and its only foe.
	e = createdSpecies(t, "fighter", "soldier", "a", "halfling", "")
	_, version, err := srd521.BeastRecord("wolf-v1")
	e.must(err)
	wolf := func(name, side string, feet int) uuid.UUID {
		return e.npc(name, true, 30, map[string]any{"srd521_target": map[string]any{"profile": "wolf-v1", "actor_id": e.mira, "encounter_group": "pack", "side": side, "distance_feet": feet, "line_of_sight": true, "cover": "none", "within_5_feet": []uuid.UUID{}, "pack_ally": map[string]any{"present": false}, "beast": map[string]any{"version": version, "action_id": "bite", "target_size": "small"}}})
	}
	hound, foe := wolf("Hound", "ally", 5), wolf("Fang", "foe", 30)
	e.dice.face, e.dice.queue = 1, []int{20}
	e.confirm(e.request(e.halflingStep(combat.EncounterStart), foe))
	e.dice.face = 3
	e.stepRefused(combat.EncounterHide, "ask the GM to rule")
	e.ruleBetween(&hound, foe)
	p := e.prepare(e.halflingStep(combat.EncounterHide))
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "Naturally Stealthy: Hound stands between you and your foes") {
		t.Fatalf("hide: %+v", p)
	}
	stale := e.request(e.halflingStep(combat.EncounterHide))
	// A withdrawn ruling makes the previewed Hide stale.
	e.ruleBetween(nil)
	e.refused(stale)
	e.stepRefused(combat.EncounterHide, "Three-Quarters")
	e.ruleBetween(&hound, foe)

	// Luck: the Stealth check's 1 becomes 14, which is enough for DC 15.
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,abilities,dexterity}','20') WHERE id=$1`, e.mira)
	request := e.request(e.halflingStep(combat.EncounterHide))
	e.dice.queue = []int{1, 14}
	e.failsWhole(request, [2]string{"session_logs", "INSERT"})
	e.dice.queue = []int{1, 14}
	result := e.confirm(request)
	check := receiptAs[engine.HideReceipt](t, result).Check
	if check.Luck == nil || check.Luck.New != 14 || check.Dice[0].Value != 14 || !strings.Contains(result.Narrative, "Luck: 1 rerolled to 14.") || e.actorOf(e.mira).Hidden == nil {
		t.Fatalf("hide: %+v %s", check, result.Narrative)
	}
	calls := e.dice.calls
	if again := e.confirm(request); again.Narrative != result.Narrative || e.dice.calls != calls {
		t.Fatal("a replay rolled")
	}
}

// Only a Halfling is offered the ruling, and no other species rerolls a 1.
func TestIntegrationOtherSpeciesHaveNoHalflingTraits(t *testing.T) {
	e, _, _ := halflingFight(t, "human")
	s, err := e.engine().RulingScene(context.Background(), e.campaign, testUserID, e.mira)
	e.must(err)
	if s.BetweenRevision != "" || len(s.BetweenCreatures) != 0 {
		t.Fatalf("offered: %+v", s.BetweenCreatures)
	}
	if p := e.prepare(e.halflingStep(combat.EncounterHide)); p.Available || strings.Contains(p.Reason, "Naturally Stealthy") {
		t.Fatalf("hide: %q", p.Reason)
	}
	e = createdSpecies(t, "fighter", "criminal", "a", "human", "")
	check := e.request(game.ActionIntent{ActorID: e.mira, Kind: srd521.AbilityCheck, Ability: "strength"})
	e.dice.queue = []int{1}
	result := e.confirm(check)
	if r := receiptAs[srd521.CheckReceipt](t, result); r.Luck != nil || r.Dice[0].Value != 1 || strings.Contains(result.Narrative, "Luck") {
		t.Fatalf("check: %+v", r)
	}
}

// Luck covers the Halfling's own rolls in a fight and none of its foes'.
func TestIntegrationHalflingLuckInAFight(t *testing.T) {
	e, bear, _ := halflingFight(t, "halfling")
	sword := uuid.MustParse(e.scalar(`SELECT id::text FROM items WHERE player_character_id=$1 AND name='Greatsword'`, e.mira))
	attack := func(faces ...int) (srd521.AttackReceipt, string) {
		t.Helper()
		strike := attackIntent(sword)
		strike.ActorID = e.mira
		request := e.request(strike, bear)
		e.dice.queue = faces
		result := e.confirm(request)
		e.dice.queue = nil
		return receiptAs[srd521.AttackReceipt](t, result), result.Narrative
	}
	// A 1 on the d20 is rerolled; a 1 on the damage die is not.
	calls := e.dice.calls
	r, text := attack(1, 15, 1, 1)
	if r.Luck == nil || r.Die != 15 || r.Outcome != "hit" || e.dice.calls != calls+4 || strings.Count(text, "Luck:") != 1 {
		t.Fatalf("attack: %+v %s", r, text)
	}
	// Both foes roll a 1 on their turns, and neither is rerolled.
	e.dice.face = 1
	result := e.action(combat.EncounterEndTurn)
	e.dice.face = 3
	npc := payloadOf(t, result).NPC
	if len(npc) == 0 || strings.Contains(result.Narrative, "Luck") {
		t.Fatalf("foes: %d attacks, %s", len(npc), result.Narrative)
	}
	for _, attack := range npc {
		if attack.Die != 1 || attack.Luck != nil {
			t.Fatalf("a foe rerolled: %+v", attack)
		}
	}
	// A second 1 stands and misses.
	if r, _ = attack(1, 1); r.Luck == nil || r.Luck.New != 1 || r.Die != 1 || r.Outcome != "miss" {
		t.Fatalf("second 1: %+v", r)
	}
}

func TestIntegrationHalflingLuckOnInitiativeAndDeathSaves(t *testing.T) {
	e := createdSpecies(t, "fighter", "criminal", "a", "halfling", "")
	// A character at 0 HP rerolls the natural 1 that would be two failures.
	e.exec(`UPDATE player_characters SET hp=0,stats=jsonb_set(stats,'{srd521_conditions}','{"unconscious":true,"prone":true}') WHERE id=$1`, e.mira)
	e.dice.queue = []int{1, 12}
	result := e.confirm(e.request(e.halflingStep(srd521.DeathSave)))
	save := receiptAs[srd521.ZeroHPReceipt](t, result)
	if save.Luck == nil || save.Luck.New != 12 || save.After.Successes != 1 || save.After.Failures != 0 || !strings.Contains(result.Narrative, "Luck: 1 rerolled to 12.") {
		t.Fatalf("death save: %+v %s", save, result.Narrative)
	}

	e = createdSpecies(t, "rogue", "criminal", "a", "halfling", "")
	foe := e.creature("Rival", 50, 5, "none")
	e.exec(`UPDATE npcs SET properties=properties||jsonb_build_object('srd521_target',$2::jsonb) WHERE id=$1`, foe, rosterRuling(t, e.mira, "skeleton", 5))
	// The Halfling's 1 becomes 15; the foe's 1 stays.
	e.dice.queue = []int{1, 15, 1}
	result = e.confirm(e.request(e.halflingStep(combat.EncounterStart), foe))
	halfling := e.actorOf(e.mira)
	if halfling.InitiativeDie != 15 || halfling.InitiativeRoll == nil || halfling.InitiativeRoll.Luck == nil || e.actorOf(foe).InitiativeDie != 1 || strings.Count(result.Narrative, "Luck: 1 rerolled to 15.") != 1 || strings.Contains(result.Narrative, "()") {
		t.Fatalf("Initiative: %+v %s", halfling, result.Narrative)
	}
}

func TestIntegrationCreatureBetweenHTTP(t *testing.T) {
	e, bear, bones := halflingFight(t, "halfling")
	logger := log.New(io.Discard)
	queries := statedb.New(testPool)
	route := func(user uuid.UUID) http.Handler {
		owner := &handlers.CampaignHandlers{Queries: queries, Logger: logger}
		actions := &handlers.ActionHandlers{Engine: e.engine(), Queries: queries, Logger: logger}
		r := chi.NewRouter()
		r.Use(auth.NewNoOpMiddleware(user).Authenticate)
		r.Route("/campaigns/{id}", func(r chi.Router) {
			x := owner.CampaignRoutes(r)
			x.Get("/rulings/scene", actions.RulingScene)
			x.Post("/rulings/creature-between", handlers.AnyRulesWrite, actions.DeclareCreatureBetween)
			x.Post("/action/confirm", handlers.AnyRulesWrite, actions.ConfirmAction)
		})
		return r
	}
	call := func(router http.Handler, method, path, body string, want int) string {
		t.Helper()
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(method, "/campaigns/"+e.campaign.String()+path, strings.NewReader(body)))
		if rec.Code != want {
			t.Fatalf("%s %s: %d %s", method, path, rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}
	owner := route(testUserID)
	var scene game.RulingScene
	e.must(json.Unmarshal([]byte(call(owner, "GET", "/rulings/scene?actor_id="+e.mira.String(), "", 200)), &scene))
	if len(scene.BetweenCreatures) != 2 || !slices.ContainsFunc(scene.BetweenCreatures, func(c game.BetweenChoice) bool {
		return c.ID == bear && c.Foe && slices.Equal(c.Sizes, []string{"large"})
	}) {
		t.Fatalf("choices: %+v", scene.BetweenCreatures)
	}
	body := e.encode(map[string]any{"actor_id": e.mira, "location_id": scene.Location, "revision": scene.BetweenRevision, "creature_id": bear, "foe_ids": []uuid.UUID{bones}})
	before := campaignSnapshot(t, e.campaign)
	call(route(uuid.New()), "POST", "/rulings/creature-between", body, 404)
	call(owner, "POST", "/rulings/creature-between", strings.Replace(body, scene.BetweenRevision, "invented", 1), 409)
	call(owner, "POST", "/rulings/creature-between", strings.TrimSuffix(body, "}")+`,"speed":60}`, 422)
	call(owner, "POST", "/rulings/creature-between", strings.TrimSuffix(body, "}")+`,"ruling_id":"`+uuid.NewString()+`"}`, 422)
	if campaignSnapshot(t, e.campaign) != before {
		t.Fatal("a refusal wrote")
	}
	call(owner, "POST", "/rulings/creature-between", body, 204)
	call(owner, "POST", "/rulings/creature-between", body, 409)

	// A client that names the bear goes past it to the foe behind.
	p := e.prepare(e.halflingStep(combat.EncounterApproach))
	call(owner, "POST", "/action/confirm", e.encode(engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: p.ExpectedRevision, Intent: p.Intent, TargetID: bear}), 200)
	if got := e.encounter().DistanceTo(bones); got != 25 {
		t.Fatalf("Bones is %d feet away", got)
	}
}
