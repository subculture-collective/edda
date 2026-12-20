//go:build integration

package handlers_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/config"
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestIntegrationPublicFaithRecipientRuling(t *testing.T) {
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	q := statedb.New(testPool)
	e, err := engine.New(testPool, nil, config.LLMConfig{})
	must(err)
	h := &handlers.ActionHandlers{Engine: e, Logger: log.Default()}
	startup := handlers.NewStartupHandlers(&creationProvider{t: t}, q, log.Default(), testPool)
	r := chi.NewRouter()
	const secret = "isolated-faith-recipient-native-http"
	r.Use(auth.NewJWTMiddleware(secret, q, nil).Authenticate)
	r.Post("/start", startup.BuildWorld)
	r.Get("/campaigns/{id}/rulings/faith-recipients", h.ListFaithRecipients)
	r.Post("/campaigns/{id}/rulings/faith-recipients", h.DeclareFaithRecipient)
	r.Post("/campaigns/{id}/confirm", h.ConfirmAction)
	token, err := auth.GenerateToken(testUserID, secret, time.Hour)
	must(err)
	call := func(method, path, body, bearer string, want int) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		if bearer != "" {
			request.Header.Set("Authorization", "Bearer "+bearer)
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, request)
		if rec.Code != want {
			t.Fatalf("%s %s returned %d, want %d: %s", method, path, rec.Code, want, rec.Body.String())
		}
		return rec
	}
	draft := `{"name":"Native Faith","profile":{"genre":"fantasy","tone":"hopeful","themes":[]},"character_profile":{"name":"Mira","concept":"Human Cleric","background":"Acolyte"},"rules_version":"srd-5.2.1","rules_mode":"crunch"}`
	var started struct {
		Campaign struct {
			ID uuid.UUID `json:"id"`
		} `json:"campaign"`
	}
	must(json.Unmarshal(call("POST", "/start", draft, token, 200).Body.Bytes(), &started))
	campaign := started.Campaign.ID
	t.Cleanup(func() { _, _ = testPool.Exec(ctx, `DELETE FROM campaigns WHERE id=$1`, campaign) })
	pcs, err := q.GetPlayerCharacterByCampaign(ctx, dbutil.ToPgtype(campaign))
	must(err)
	if len(pcs) != 1 || pcs[0].Level != 1 || !pcs[0].CurrentLocationID.Valid {
		t.Fatalf("ordinary startup actors: %+v", pcs)
	}
	actor, location := dbutil.FromPgtype(pcs[0].ID), dbutil.FromPgtype(pcs[0].CurrentLocationID)
	if strings.Contains(string(pcs[0].Stats), "isolated_recipient_effects") {
		t.Fatal("fixture entitlement escaped into ordinary startup")
	}
	base := "/campaigns/" + campaign.String()
	url := base + "/rulings/faith-recipients"
	listURL := url + "?actor_id=" + actor.String()
	var plant, guard, hidden, notDisclosed uuid.UUID
	// The ordinary startup made Guard. The scene transcript explicitly introduces
	// that same durable row to the campaign; two comparisons stay undisclosed/hidden.
	must(testPool.QueryRow(ctx, `UPDATE npcs SET hp=15 WHERE campaign_id=$1 AND name='Guard' RETURNING id`, campaign).Scan(&guard))
	must(testPool.QueryRow(ctx, `INSERT INTO npcs(campaign_id,name,location_id,hp,properties) VALUES($1,'Hidden comparison',$2,6,'{"hidden":true}') RETURNING id`, campaign, location).Scan(&hidden))
	must(testPool.QueryRow(ctx, `INSERT INTO npcs(campaign_id,name,location_id,hp) VALUES($1,'Undisclosed comparison',$2,6) RETURNING id`, campaign, location).Scan(&notDisclosed))
	fern := map[string]any{"srd521_plant": map[string]any{"profile": "plant-v1", "actor_ids": []uuid.UUID{actor}, "location_id": location, "hidden": false, "distance_feet": 25, "line_of_sight": true, "cover": "none", "magical": false}}
	must(testPool.QueryRow(ctx, `INSERT INTO npcs(campaign_id,name,location_id,hp,properties) VALUES($1,'Green fern',$2,9,$3::jsonb) RETURNING id`, campaign, location, encodeJSON(t, fern)).Scan(&plant))
	_, err = testPool.Exec(ctx, `INSERT INTO session_logs(campaign_id,turn_number,location_id,player_input,input_type,llm_response,npcs_involved)
 SELECT $1,COALESCE(MAX(turn_number),0)+1,$2,'Look around','game_action','The Guard stands beside a Green fern.',$3 FROM session_logs WHERE campaign_id=$1`, campaign, location, []uuid.UUID{guard, hidden, plant})
	must(err)
	prepare := func() *game.ActionPreview {
		p, err := e.PreviewFaithAction(ctx, campaign, actor, false)
		must(err)
		return p
	}
	if p := prepare(); !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != actor {
		t.Fatalf("unruled preview: %+v", p)
	}
	call("GET", listURL, "", "", 401)
	get := func() game.FaithRecipientChoice {
		response := call("GET", listURL, "", token, 200)
		if response.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("ruling candidates are cacheable")
		}
		var scene game.FaithRecipientScene
		must(json.Unmarshal(response.Body.Bytes(), &scene))
		if scene.LocationID != location || len(scene.Recipients) != 1 || scene.Recipients[0].ID != guard ||
			strings.Contains(response.Body.String(), "comparison") || strings.Contains(response.Body.String(), "\"hp\"") {
			t.Fatalf("private disclosure: %s", response.Body.String())
		}
		return scene.Recipients[0]
	}
	open := true
	distance := 60
	d := game.FaithRecipientDeclaration{ActorID: actor, NPCID: guard, LocationID: location, Revision: get().Revision, Distance: &distance, Sight: &open, Cover: "none"}
	forged := d
	foreign, err := auth.GenerateToken(uuid.New(), secret, time.Hour)
	must(err)
	call("GET", listURL, "", foreign, 404)
	call("POST", url, encodeJSON(t, d), foreign, 404)
	forged.NPCID = plant
	call("POST", url, encodeJSON(t, forged), token, 404)
	var certified bool
	must(testPool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM srd521_faith_recipient_rulings WHERE campaign_id=$1)`, campaign).Scan(&certified))
	if certified {
		t.Fatal("unauthorized creature certification")
	}
	forged.NPCID = hidden
	call("POST", url, encodeJSON(t, forged), token, 404)
	forged.NPCID = notDisclosed
	call("POST", url, encodeJSON(t, forged), token, 404)
	forged.NPCID = uuid.New()
	call("POST", url, encodeJSON(t, forged), token, 404)
	forged = d
	forged.Cover = "total"
	call("POST", url, encodeJSON(t, forged), token, 422)
	tooFar := 61
	forged = d
	forged.Distance = &tooFar
	call("POST", url, encodeJSON(t, forged), token, 422)
	noSight := false
	forged = d
	forged.Sight = &noSight
	call("POST", url, encodeJSON(t, forged), token, 422)
	_, err = testPool.Exec(ctx, `UPDATE npcs SET updated_at=clock_timestamp() WHERE id=$1`, guard)
	must(err)
	call("POST", url, encodeJSON(t, d), token, 409)
	d.Revision = get().Revision
	authored := call("POST", url, encodeJSON(t, d), token, 200)
	var saved struct {
		Token uuid.UUID `json:"token"`
	}
	must(json.Unmarshal(authored.Body.Bytes(), &saved))
	if saved.Token == uuid.Nil || !jsonEqual(t, json.RawMessage(authored.Body.Bytes()), json.RawMessage(call("POST", url, encodeJSON(t, d), token, 200).Body.Bytes())) {
		t.Fatal("owner certification retry changed token")
	}
	p := prepare()
	if !p.Available || len(p.Targets) != 2 || p.Targets[1].ID != guard || p.Targets[1].DistanceFeet == nil || *p.Targets[1].DistanceFeet != 60 {
		t.Fatalf("native TUI preview: %+v", p)
	}
	req := engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: p.ExpectedRevision, Intent: p.Intent, TargetID: guard}
	wrong := req
	wrong.TargetID = hidden
	if _, err = e.ConfirmAction(ctx, campaign, wrong); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatalf("hidden direct target: %v", err)
	}
	baseline := campaignSnapshot(t, campaign)
	restore := rejectWrite(t, "session_logs", "INSERT")
	_, err = e.ConfirmAction(ctx, campaign, req)
	restore()
	if err == nil || !strings.Contains(err.Error(), "injected stage failure") || campaignSnapshot(t, campaign) != baseline {
		t.Fatalf("non-atomic Faith: %v", err)
	}
	first := call("POST", base+"/confirm", encodeJSON(t, req), token, 200)
	second := call("POST", base+"/confirm", encodeJSON(t, req), token, 200)
	if !jsonEqual(t, json.RawMessage(first.Body.Bytes()), json.RawMessage(second.Body.Bytes())) {
		t.Fatal("faith replay changed")
	}
	var slots int
	var rawHistory string
	must(testPool.QueryRow(ctx, `SELECT (stats#>>'{srd521,casting,slots}')::int FROM player_characters WHERE id=$1`, actor).Scan(&slots))
	must(testPool.QueryRow(ctx, `SELECT COALESCE(tool_calls::text,'') FROM session_logs WHERE campaign_id=$1 ORDER BY turn_number DESC LIMIT 1`, campaign).Scan(&rawHistory))
	if slots != 1 || !strings.Contains(rawHistory, guard.String()) {
		t.Fatalf("missing paid known-recipient receipt: slots=%d", slots)
	}
	for _, value := range []string{saved.Token.String(), d.Revision, plant.String(), hidden.String(), notDisclosed.String(), "distance_feet", "line_of_sight", "three-quarters"} {
		if strings.Contains(rawHistory, value) || strings.Contains(first.Body.String(), value) {
			t.Fatalf("certificate/private field leaked: %q", value)
		}
	}
	now, err := game.ReadSpellClock(ctx, testPool, campaign)
	must(err)
	faith, err := game.ReadFaithEffect(ctx, testPool, campaign, guard, now)
	must(err)
	if faith == nil || faith.ID != req.ActionID || faith.ExpiresAt-faith.StartedAt != 600 {
		t.Fatalf("no committed recipient effect: %+v", faith)
	}
	// The separate, established Acid Arrow attacker does not supply the
	// Cleric's eligibility or targeting knowledge. Its native attack is an
	// independent consumer of the living Guard's spell-adjusted AC.
	stats, err := os.ReadFile("../rules/srd521/testdata/wizard3_acid_arrow.json")
	must(err)
	wizard, err := q.CreatePlayerCharacter(ctx, statedb.CreatePlayerCharacterParams{
		CampaignID: dbutil.ToPgtype(campaign), UserID: dbutil.ToPgtype(testUserID), Name: "Attack witness",
		Stats: stats, Hp: 20, MaxHp: 20, Level: 3, Experience: 900, Status: "active", Abilities: []byte("[]"),
	})
	must(err)
	wizardID := dbutil.FromPgtype(wizard.ID)
	_, err = testPool.Exec(ctx, `UPDATE player_characters SET current_location_id=$2 WHERE id=$1`, wizardID, location)
	must(err)
	attackSpace := fmt.Sprintf(`{"profile":"ordinary-spatial-fixture-v1","actor_id":"%s","distance_feet":30,"line_of_sight":true,"cover":"none"}`, wizardID)
	_, err = testPool.Exec(ctx, `UPDATE npcs SET properties=properties||jsonb_build_object('srd521_target',$2::jsonb),updated_at=clock_timestamp() WHERE id=$1`, guard, attackSpace)
	must(err)
	prepareAttack := func(intent game.ActionIntent) *game.ActionPreview {
		t.Helper()
		c, w, err := game.ReadActionSnapshot(ctx, testPool, campaign, wizardID, testUserID, false)
		must(err)
		result, err := game.PrepareStoredAction(ctx, testPool, c, w, intent, false)
		must(err)
		if !result.Preview.Available {
			t.Fatalf("native AC witness unavailable: %+v", result.Preview)
		}
		return result.Preview
	}
	dice := &lifecycleIntegrationDice{values: []int{19, 0}}
	attacker, err := engine.New(testPool, nil, config.LLMConfig{}, engine.WithActionDice(dice))
	must(err)
	start := prepareAttack(game.ActionIntent{ActorID: wizardID, Kind: combat.EncounterStart})
	_, err = attacker.ConfirmAction(ctx, campaign, engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: start.ExpectedRevision, Intent: start.Intent, TargetID: guard})
	must(err)
	enc, err := game.ReadEncounter(ctx, testPool, campaign)
	must(err)
	if enc == nil || enc.Status != "active" || !enc.IsFoe(guard) || enc.Active().ID != wizardID || !enc.Active().Player {
		t.Fatalf("attack gained no legitimate live encounter: %+v", enc)
	}
	call("GET", listURL, "", token, 404)
	call("POST", url, encodeJSON(t, d), token, 404)
	arrow := game.ActionIntent{ActorID: wizardID, Kind: srd521.SpellCast, EntryID: srd521.AcidArrowSpell, SlotLevel: 2}
	attack := prepareAttack(arrow)
	dice.calls, dice.values = 0, []int{5, 0, 0, 0, 0}
	result, err := attacker.ConfirmAction(ctx, campaign, engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: attack.ExpectedRevision, Intent: attack.Intent, TargetID: guard})
	must(err)
	hit := receiptAs[srd521.AcidArrowReceipt](t, result)
	if hit.Attack.Total != 11 || hit.Attack.Outcome != "miss" || hit.Delayed != nil {
		t.Fatalf("native threshold 11 should miss AC12 rather than hit base AC10: %+v", hit)
	}
}
