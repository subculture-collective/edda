//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestIntegrationSpeakDead(t *testing.T) {
	f := newWizardCastTable(t, srd521.SpeakDeadSpell)
	ctx := context.Background()
	en := f.featureEngine()
	cast := castIntent(srd521.SpeakDeadSpell, 3)
	f.refused(cast, "No qualified")
	corpse := f.addRemains("Known corpse", 10, "corpse", "medium")
	f.exec("UPDATE npcs SET properties=jsonb_set(properties,'{srd521_death}',$2::jsonb) WHERE id=$1", corpse, encodeJSON(t, srd521.NewDeathRecord(100, srd521.DeathByDamage)))
	yes, no := true, false
	r := srd521.DeadRuling{CorpseID: corpse, DiedAt: 100, Mouth: &yes, UndeadAtDeath: &no, Enemy: true, Languages: []string{"Common"}, Questions: []srd521.DeadQuestion{}}
	for i := 0; i < 6; i++ {
		r.Questions = append(r.Questions, srd521.DeadQuestion{ID: uuid.New(), Language: "Common", Question: fmt.Sprintf("Question %d?", i+1), Knowledge: "life", Answer: fmt.Sprintf("PRIVATE-%d", i+1), Understood: true, Untruthful: i == 0})
	}
	r.Questions[1].Knowledge = "post-death"
	r.Questions[1].Answer = ""
	r.Questions[2].Knowledge = "future"
	r.Questions[2].Answer = ""
	if err := en.SetSpeakDeadRuling(ctx, f.campaign, uuid.New(), f.actor, r); err == nil {
		t.Fatal("foreign GM ruling")
	}
	routerFor := func(user uuid.UUID) http.Handler {
		q := statedb.New(testPool)
		logger := log.New(io.Discard)
		owner := &handlers.CampaignHandlers{Queries: q, Logger: logger}
		action := &handlers.ActionHandlers{Engine: en, Queries: q, Logger: logger}
		character := &handlers.CharacterHandlers{Queries: q, Pool: testPool, Logger: logger}
		world := &handlers.WorldHandlers{Queries: q, Logger: logger}
		router := chi.NewRouter()
		router.Use(auth.NewNoOpMiddleware(user).Authenticate)
		router.Route("/campaigns/{id}", func(r chi.Router) {
			routes := owner.CampaignRoutes(r)
			routes.Put("/character/speak-with-dead", handlers.AnyRulesWrite, action.SetSpeakDeadRuling)
			routes.Get("/character", character.GetCharacter)
			routes.Get("/action", action.GetActionReceipt)
			routes.Get("/npcs/{nid}", world.GetNPC)
		})
		return router
	}
	owner, foreign := routerFor(testUserID), routerFor(uuid.New())
	call := func(router http.Handler, method, path, body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(method, "/campaigns/"+f.campaign.String()+path, strings.NewReader(body)))
		return w
	}
	body, _ := json.Marshal(map[string]any{"actor_id": f.actor, "ruling": r})
	if w := call(foreign, "PUT", "/character/speak-with-dead", string(body)); w.Code < 400 {
		t.Fatal("foreign HTTP author")
	}
	if w := call(owner, "PUT", "/character/speak-with-dead", string(body)); w.Code != 204 {
		t.Fatalf("owner ruling %d %s", w.Code, w.Body)
	}

	p := f.previewIntent(cast)
	raw, _ := json.Marshal(p)
	if !p.Available || strings.Contains(string(raw), "PRIVATE") || len(p.Targets) != 1 || p.Targets[0].ID != corpse {
		t.Fatalf("cast preview %+v", p)
	}
	req := f.request(p, corpse)
	f.rollsBack(req, nil, actionStages...)
	req, turn := f.races(req)
	receipt := receiptAs[srd521.CohortCastReceipt](t, turn)
	if receipt.Dead == nil || receipt.Dead.Window == nil || receipt.Dead.Window.ExpiresAt-receipt.TimeAfter != 600 || receipt.SlotsBefore != receipt.SlotsAfter+1 {
		t.Fatalf("cast receipt %+v", receipt)
	}
	if replay, err := en.ConfirmAction(ctx, f.campaign, req); err != nil || !sameTurnResult(turn, replay) {
		t.Fatal("cast replay")
	}
	if f.number("SELECT hp FROM npcs WHERE id=$1 AND NOT alive", corpse) != 0 {
		t.Fatal("corpse resurrected")
	}
	if got := f.sheet(); got.Spellcasting == nil || !strings.Contains(fmt.Sprint(got.Spellcasting.Spells), r.Questions[0].ID.String()) {
		t.Fatal("private question choices missing")
	}
	if w := call(owner, "GET", "/character", ""); w.Code != 200 || strings.Contains(w.Body.String(), "PRIVATE") || !strings.Contains(w.Body.String(), "Question 1?") {
		t.Fatalf("private character choices %d %s", w.Code, w.Body)
	}
	if w := call(owner, "GET", "/npcs/"+corpse.String(), ""); w.Code != 200 || strings.Contains(w.Body.String(), srd521.SpeakDeadTargetKey) || strings.Contains(w.Body.String(), "PRIVATE") {
		t.Fatalf("NPC projection %d %s", w.Code, w.Body)
	}

	ask := func(i int) game.ActionIntent {
		return castIntent("speak-with-dead:dead-ask-"+r.Questions[i].ID.String(), 0)
	}
	// Another eligible caster targeting the same physical corpse cannot bypass the cooldown.
	var second uuid.UUID
	f.must(testPool.QueryRow(ctx, `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,experience,level,status,abilities,current_location_id) SELECT campaign_id,user_id,'Second wizard',jsonb_build_object('srd521',stats->'srd521'),hp,max_hp,experience,level,'active','[]',current_location_id FROM player_characters WHERE id=$1 RETURNING id`, f.actor).Scan(&second))
	f.exec("UPDATE npcs SET properties=jsonb_set(properties,'{srd521_remains,actor_ids}',$2::jsonb) WHERE id=$1", corpse, encodeJSON(t, []uuid.UUID{f.actor, second}))
	f.must(en.SetSpeakDeadRuling(ctx, f.campaign, testUserID, second, r))
	camp, cp, err := game.ReadActionSnapshot(ctx, testPool, f.campaign, second, testUserID, false)
	f.must(err)
	cross := cast
	cross.ActorID = second
	stored, err := game.PrepareStoredAction(ctx, testPool, camp, cp, cross, false)
	f.must(err)
	if !stored.Preview.Available {
		t.Fatalf("second caster preview %+v", stored.Preview)
	}
	crossTurn, err := en.ConfirmAction(ctx, f.campaign, engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: stored.Preview.ExpectedRevision, Intent: stored.Preview.Intent, TargetID: corpse})
	f.must(err)
	crossReceipt := receiptAs[srd521.CohortCastReceipt](t, crossTurn)
	if crossReceipt.Dead == nil || crossReceipt.Dead.Window != nil || crossReceipt.SlotsBefore != crossReceipt.SlotsAfter+1 {
		t.Fatalf("cross-caster repeat %+v", crossReceipt)
	}

	f.refused(castIntent("speak-with-dead:dead-ask-"+uuid.NewString(), 0), "No qualified")
	stale := f.request(f.previewIntent(ask(0)), corpse)
	r.Questions[0].Answer = "PRIVATE-REVISED"
	f.must(en.SetSpeakDeadRuling(ctx, f.campaign, testUserID, f.actor, r))
	if _, err := en.ConfirmAction(ctx, f.campaign, stale); err == nil {
		t.Fatal("stale GM answer committed")
	}

	for i := 0; i < 5; i++ {
		p := f.previewIntent(ask(i))
		raw, _ := json.Marshal(p)
		if !p.Available || strings.Contains(string(raw), "PRIVATE") {
			t.Fatalf("question %d preview %+v", i, p)
		}
		qreq := f.request(p, corpse)
		if i == 0 {
			f.rollsBack(qreq, nil, actionStages...)
		}
		qreq, qt := f.races(qreq)
		got := receiptAs[srd521.CohortCastReceipt](t, qt)
		if got.Dead == nil || got.Dead.Answer != r.Questions[i].Outcome() || got.Dead.Window.Asked != i+1 || got.SlotsBefore != got.SlotsAfter {
			t.Fatalf("question %d %+v", i, got)
		}
		if w := call(owner, "GET", "/action?action_id="+qreq.ActionID.String(), ""); w.Code != 200 || !strings.Contains(w.Body.String(), got.Dead.Answer) {
			t.Fatalf("private answer receipt %d %s", w.Code, w.Body)
		}
		if w := call(foreign, "GET", "/action?action_id="+qreq.ActionID.String(), ""); w.Code < 400 || strings.Contains(w.Body.String(), "PRIVATE") {
			t.Fatal("foreign private receipt")
		}

		if replay, err := en.ConfirmAction(ctx, f.campaign, qreq); err != nil || !sameTurnResult(qt, replay) {
			t.Fatal("question replay")
		}
	}
	f.refused(ask(5), "No qualified")
	var history string
	f.must(testPool.QueryRow(ctx, "SELECT COALESCE(string_agg(llm_response||COALESCE(tool_calls::text,''),' '),'') FROM session_logs WHERE campaign_id=$1", f.campaign).Scan(&history))
	if strings.Contains(history, "PRIVATE") || strings.Contains(history, "Question 1?") {
		t.Fatal("public private answers")
	}

	// Nine day target remains blocked, but confirmation spends the slot and reveals no eligibility fact.
	at := receipt.TimeAfter + 9*86400
	f.exec("UPDATE campaign_time SET day=$2,hour=$3,minute=$4,second=$5 WHERE campaign_id=$1", f.campaign, at/86400+1, (at/3600)%24, (at/60)%60, at%60)
	failed := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.previewIntent(cast), corpse)))
	if failed.Dead == nil || failed.Dead.Window != nil || failed.SlotsBefore != failed.SlotsAfter+1 || len(failed.Results) != 1 || failed.Results[0].Outcome != "The spell takes no effect." {
		t.Fatalf("repeat %+v", failed)
	}
	f.refused(ask(0), "No qualified")
	// Ten complete days since the previous target allows a fresh window.
	at += 10 * 86400
	f.exec("UPDATE campaign_time SET day=$2,hour=$3,minute=$4,second=$5 WHERE campaign_id=$1", f.campaign, at/86400+1, (at/3600)%24, (at/60)%60, at%60)
	fresh := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.previewIntent(cast), corpse)))
	if fresh.Dead == nil || fresh.Dead.Window == nil {
		t.Fatalf("fresh %+v", fresh)
	}
	end := fresh.Dead.Window.ExpiresAt
	f.exec("UPDATE campaign_time SET day=$2,hour=$3,minute=$4,second=$5 WHERE campaign_id=$1", f.campaign, end/86400+1, (end/3600)%24, (end/60)%60, end%60)
	f.refused(ask(0), "No qualified")
}

func TestIntegrationSpeakDeadInvalidCorpseAndDeadCharacter(t *testing.T) {
	f := newWizardCastTable(t, srd521.SpeakDeadSpell)
	ctx := context.Background()
	en := f.featureEngine()
	yes, no := true, false
	add := func(name string, distance int, kind string, mouth, undead bool) uuid.UUID {
		id := f.addRemains(name, distance, "corpse", "medium")
		f.exec(`UPDATE npcs SET properties=jsonb_set(jsonb_set(properties,'{srd521_death}',$2::jsonb),'{`+srd521.AnimateRemainsKey+`,creature_type}',to_jsonb($3::text)) WHERE id=$1`, id, encodeJSON(t, srd521.NewDeathRecord(100, srd521.DeathByDamage)), kind)
		facts := srd521.DeadRuling{CorpseID: id, DiedAt: 100, Mouth: &mouth, UndeadAtDeath: &undead, Languages: []string{"Common"}, Questions: []srd521.DeadQuestion{}}
		if distance > 10 {
			if err := en.SetSpeakDeadRuling(ctx, f.campaign, testUserID, f.actor, facts); err == nil {
				t.Fatal("out of range allowed")
			}
		} else {
			f.must(en.SetSpeakDeadRuling(ctx, f.campaign, testUserID, f.actor, facts))
		}
		return id
	}
	mouthless := add("Mouthless corpse", 5, "humanoid", false, false)
	undead := add("Former undead corpse", 5, "undead", true, true)
	add("Distant corpse", 11, "humanoid", true, false)
	cast := castIntent(srd521.SpeakDeadSpell, 3)
	for _, id := range []uuid.UUID{mouthless, undead} {
		p := f.previewIntent(cast)
		if !p.Available || len(p.Targets) != 2 {
			t.Fatalf("invalid target preview disclosed private reason %+v", p)
		}
		r := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(p, id)))
		if r.Dead == nil || r.Dead.Window != nil || r.SlotsBefore != r.SlotsAfter+1 || len(r.Results) != 1 || r.Results[0].Outcome != "The spell takes no effect." {
			t.Fatalf("invalid target %+v", r)
		}
	}
	var dead uuid.UUID
	f.must(testPool.QueryRow(ctx, `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,experience,level,status,abilities,current_location_id) SELECT campaign_id,user_id,'Dead wizard',jsonb_build_object('srd521',stats->'srd521')||$2::jsonb,0,max_hp,experience,level,'active','[]',current_location_id FROM player_characters WHERE id=$1 RETURNING id`, f.actor, encodeJSON(t, map[string]any{
		"srd521_death": srd521.NewDeathRecord(100, srd521.DeathBySaves), "srd521_death_saves": srd521.DeathSaves{Dead: true, Failures: 3},
		"srd521_spell_target": map[string]any{"profile": "spell-target-v1", "actor_ids": []uuid.UUID{f.actor}, "location_id": f.location(), "hidden": false, "distance_feet": 5, "line_of_sight": true, "cover": "none", "willing": false},
	})).Scan(&dead))
	ruling := srd521.DeadRuling{CorpseID: dead, DiedAt: 100, Mouth: &yes, UndeadAtDeath: &no, Languages: []string{"Common"}, Questions: []srd521.DeadQuestion{{ID: uuid.New(), Language: "Common", Question: "Who?", Knowledge: "life", Answer: "The captain", Understood: true}}}
	f.must(en.SetSpeakDeadRuling(ctx, f.campaign, testUserID, f.actor, ruling))
	pcCast := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.previewIntent(cast), dead)))
	if pcCast.Dead == nil || pcCast.Dead.Window == nil {
		t.Fatalf("dead PC %+v", pcCast)
	}
	p := f.previewIntent(castIntent("speak-with-dead:dead-ask-"+ruling.Questions[0].ID.String(), 0))
	answer := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(p, dead)))
	if answer.Dead == nil || answer.Dead.Answer != "The captain" {
		t.Fatalf("dead PC answer %+v", answer)
	}
	if f.number("SELECT hp FROM player_characters WHERE id=$1 AND stats#>'{srd521_death_saves,dead}'='true'::jsonb", dead) != 0 {
		t.Fatal("dead PC revived")
	}
	p = f.previewIntent(castIntent("speak-with-dead:dead-dismiss", 0))
	if !p.Available {
		t.Fatalf("dismiss %+v", p)
	}
	f.roll(f.request(p, dead))
	f.refused(castIntent("speak-with-dead:dead-ask-"+ruling.Questions[0].ID.String(), 0), "No qualified")
}
