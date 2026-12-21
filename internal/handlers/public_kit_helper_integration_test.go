//go:build integration

package handlers_test

import (
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/config"
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestIntegrationPublicPurchasedKitHelper(t *testing.T) {
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	q := statedb.New(testPool)
	dice := &fallFaces{}
	e, err := engine.New(testPool, nil, config.LLMConfig{}, engine.WithActionDice(dice))
	must(err)
	h := &handlers.ActionHandlers{Engine: e, Logger: log.Default()}
	startup := handlers.NewStartupHandlers(&medicineStartupProvider{creationProvider{t: t}}, q, log.Default(), testPool)
	r := chi.NewRouter()
	const key = "isolated-kit-helper-native-http"
	r.Use(auth.NewJWTMiddleware(key, q, nil).Authenticate)
	r.Post("/start", startup.BuildWorld)
	r.Post("/campaigns/{id}/character/fall", h.DeclareFall)
	r.Post("/campaigns/{id}/confirm", h.ConfirmAction)
	r.Get("/campaigns/{id}/rulings/healers-kit-helper", h.ListKitHelpers)
	r.Post("/campaigns/{id}/rulings/healers-kit-helper", h.DeclareKitHelper)
	r.Post("/campaigns/{id}/economy/offers", h.OpenOffer)
	ch := &handlers.CharacterHandlers{Pool: testPool, Queries: q, Logger: log.Default()}
	r.Get("/campaigns/{id}/character/action-preview", ch.PreviewAction)
	owner, err := auth.GenerateToken(testUserID, key, time.Hour)
	must(err)
	send := func(method, path, raw, token string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}
	call := func(method, path, raw, token string, want int) *httptest.ResponseRecorder {
		t.Helper()
		rec := send(method, path, raw, token)
		if rec.Code != want {
			t.Fatalf("%s %s: got %d want %d: %s", method, path, rec.Code, want, rec.Body.String())
		}
		return rec
	}
	var created struct {
		Campaign struct {
			ID uuid.UUID `json:"id"`
		} `json:"campaign"`
	}
	must(json.Unmarshal(call("POST", "/start", `{"name":"Public Healer’s Kit","profile":{"genre":"fantasy","tone":"hopeful","themes":[]},"character_profile":{"name":"Mira","concept":"Human Cleric","background":"Acolyte"},"rules_version":"srd-5.2.1","rules_mode":"crunch"}`, owner, 200).Body.Bytes(), &created))
	campaign := created.Campaign.ID
	t.Cleanup(func() { _, _ = testPool.Exec(ctx, `DELETE FROM campaigns WHERE id=$1`, campaign) })
	pcs, err := q.GetPlayerCharacterByCampaign(ctx, dbutil.ToPgtype(campaign))
	must(err)
	if len(pcs) != 1 || pcs[0].Level != 1 || !pcs[0].CurrentLocationID.Valid {
		t.Fatalf("ordinary startup: %+v", pcs)
	}
	actor, location := dbutil.FromPgtype(pcs[0].ID), dbutil.FromPgtype(pcs[0].CurrentLocationID)
	var helper, hidden, unknown uuid.UUID
	must(testPool.QueryRow(ctx, `SELECT id FROM npcs WHERE campaign_id=$1 AND location_id=$2 AND name='Priest Acolyte' AND alive AND hp IS NULL`, campaign, location).Scan(&helper))
	must(testPool.QueryRow(ctx, `INSERT INTO npcs(campaign_id,name,location_id,properties) VALUES($1,'Hidden helper',$2,'{"hidden":true}') RETURNING id`, campaign, location).Scan(&hidden))
	must(testPool.QueryRow(ctx, `INSERT INTO npcs(campaign_id,name,location_id) VALUES($1,'Undisclosed helper',$2) RETURNING id`, campaign, location).Scan(&unknown))
	must(game.NewNPCService(q).LogNPCDialogue(ctx, domain.NPCDialogueLogEntry{CampaignID: campaign, LocationID: location, NPCID: helper, FormattedDialogue: "Priest Acolyte: Welcome."}))
	must(game.NewNPCService(q).LogNPCDialogue(ctx, domain.NPCDialogueLogEntry{CampaignID: campaign, LocationID: location, NPCID: hidden, FormattedDialogue: "A voice remains hidden."}))
	prefix := "/campaigns/" + campaign.String()
	author := prefix + "/rulings/healers-kit-helper"
	list := author + "?actor_id=" + actor.String()
	call("GET", list, "", "", 401)
	call("GET", list, "", owner, 404)
	var fall game.DeclaredFall
	requestFall := map[string]any{"actor_id": actor, "height_feet": 20, "landing": "solid", "flying": false, "onto_creature": false, "fall_prevention": false}
	must(json.Unmarshal(call("POST", prefix+"/character/fall", encodeJSON(t, requestFall), owner, 200).Body.Bytes(), &fall))
	preview := func(kind, entry string, extra ...string) *game.ActionPreview {
		t.Helper()
		var p game.ActionPreview
		raw := call("GET", prefix+"/character/action-preview?actor_id="+actor.String()+"&"+coinQuery(kind, entry, extra...), "", owner, 200)
		must(json.Unmarshal(raw.Body.Bytes(), &p))
		return &p
	}
	confirm := func(p *game.ActionPreview, target uuid.UUID, faces ...int) (engine.PreparedAction, *httptest.ResponseRecorder) {
		t.Helper()
		if !p.Available {
			t.Fatalf("unavailable action: %+v", p)
		}
		dice.calls, dice.faces = 0, faces
		req := engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: p.ExpectedRevision, Intent: p.Intent, TargetID: target}
		rec := call("POST", prefix+"/confirm", encodeJSON(t, req), owner, 200)
		if dice.calls != len(faces) {
			t.Fatalf("unexpected dice: %d for %v", dice.calls, faces)
		}
		return req, rec
	}
	// Real $5 GP listed item via signed native offer and confirmed paid purchase.
	purchases := map[uuid.UUID]uuid.UUID{}
	buyKit := func() uuid.UUID {
		t.Helper()
		var offer game.EconomyRecord
		must(json.Unmarshal(call("POST", prefix+"/economy/offers", encodeJSON(t, game.OfferFacts{LocationID: location, Direction: srd521.OfferSells, Identity: srd521.HealersKitSource}), owner, 200).Body.Bytes(), &offer))
		buy, _ := confirm(preview(srd521.TradeBuy, offer.ID.String(), "paid", "5gp"), uuid.Nil)
		var kit uuid.UUID
		must(testPool.QueryRow(ctx, `SELECT id FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND properties#>>'{srd521_acquisition,receipt}'=$3 AND properties#>>'{srd521_acquisition,price_cp}'='500'`, campaign, actor, buy.ActionID.String()).Scan(&kit))
		purchases[kit] = buy.ActionID
		return kit
	}
	first, other := buyKit(), buyKit()
	confirm(preview(srd521.FallResolve, fall.ID), uuid.Nil, 5, 5)
	kitAid := func(id uuid.UUID) *game.ActionPreview {
		return preview(srd521.AllyAid, id.String()+game.PurchasedHealersKitSuffix)
	}
	if p := kitAid(first); p.Available {
		t.Fatalf("unruled purchased kit: %+v", p)
	}
	outsider, err := q.CreateUser(ctx, "isolated-kit-outsider")
	must(err)
	foreign, err := auth.GenerateToken(dbutil.FromPgtype(outsider.ID), key, time.Hour)
	must(err)
	call("GET", list, "", foreign, 404)
	get := func() game.KitHelperItem {
		t.Helper()
		var s game.KitHelperScene
		rec := call("GET", list, "", owner, 200)
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("kit author response cacheable")
		}
		must(json.Unmarshal(rec.Body.Bytes(), &s))
		if s.ActorID != actor || s.LocationID != location || len(s.Kits) != 2 || len(s.Helpers) != 1 || s.Helpers[0].ID != helper {
			t.Fatalf("wrong authorized choices: %s", rec.Body.String())
		}
		for _, i := range s.Kits {
			if i.ID == first {
				return i
			}
		}
		t.Fatal("exact native purchased Kit was not found")
		return game.KitHelperItem{}
	}
	yes, no := true, false
	feet, far := 5, 6
	d := game.KitHelperDeclaration{ActorID: actor, NPCID: helper, LocationID: location, ItemID: first, Revision: get().Revision, Distance: &feet, Willing: &yes, Conscious: &yes, ClearPath: &yes, AbleToUseKit: &yes}
	call("POST", author, encodeJSON(t, d), foreign, 404)
	bad := d
	bad.ItemID = other
	call("POST", author, encodeJSON(t, bad), owner, 409)
	bad = d
	bad.NPCID = hidden
	call("POST", author, encodeJSON(t, bad), owner, 404)
	bad = d
	bad.NPCID = unknown
	call("POST", author, encodeJSON(t, bad), owner, 404)
	bad = d
	bad.Distance = &far
	call("POST", author, encodeJSON(t, bad), owner, 422)
	bad = d
	bad.AbleToUseKit = &no
	call("POST", author, encodeJSON(t, bad), owner, 422)
	var cert struct {
		Token uuid.UUID `json:"token"`
	}
	must(json.Unmarshal(call("POST", author, encodeJSON(t, d), owner, 200).Body.Bytes(), &cert))
	if cert.Token == uuid.Nil {
		t.Fatal("private Kit certificate did not commit")
	}
	if p := preview(srd521.AllyAid, first.String()+game.HealersKitSuffix); p.Available {
		t.Fatal("legacy Kit acquired private certificate")
	}
	if p := kitAid(other); p.Available {
		t.Fatal("consent leaked to different exact Kit")
	}
	if p := preview(srd521.AllyAid, srd521.AllyAidMedicine); p.Available {
		t.Fatal("Kit-only helper leaks to Medicine")
	}
	before := campaignSnapshot(t, campaign)
	p := kitAid(first)
	if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != helper || len(p.Costs) != 1 || campaignSnapshot(t, campaign) != before {
		t.Fatalf("Kit preview not inert: %+v", p)
	}
	req := engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: p.ExpectedRevision, Intent: p.Intent, TargetID: helper}
	deny := req
	deny.TargetID = hidden
	call("POST", prefix+"/confirm", encodeJSON(t, deny), owner, 409)
	restore := rejectWrite(t, "session_logs", "INSERT")
	dice.calls, dice.faces = 0, nil
	_, err = e.ConfirmAction(ctx, campaign, req)
	restore()
	if err == nil || !strings.Contains(err.Error(), "injected stage failure") || campaignSnapshot(t, campaign) != before {
		t.Fatalf("Kit rollback: %v", err)
	}
	// Separate independent engines racing distinct actions against the same
	// version may settle only one 10→9 and one Stable transition.
	otherReq := req
	otherReq.ActionID = uuid.New()
	type completion struct {
		request engine.PreparedAction
		result  *engine.TurnResult
		err     error
	}
	results := make(chan completion, 2)
	for _, r := range []engine.PreparedAction{req, otherReq} {
		worker, err := engine.New(testPool, nil, config.LLMConfig{})
		must(err)
		go func() { result, err := worker.ConfirmAction(ctx, campaign, r); results <- completion{r, result, err} }()
	}
	var won completion
	for range 2 {
		next := <-results
		if next.err == nil {
			if won.result != nil {
				t.Fatal("distinct concurrent Kit confirms both committed")
			}
			won = next
		} else if !errors.Is(next.err, engine.ErrActionRefresh) && !errors.Is(next.err, engine.ErrTurnInProgress) {
			t.Fatalf("unexpected concurrent result: %v", next.err)
		}
	}
	if won.result == nil {
		t.Fatal("no Kit confirmation won")
	}
	out := receiptAs[srd521.ZeroHPReceipt](t, won.result)
	if out.HealersKit == nil || out.HealersKit.UsesBefore != 10 || out.HealersKit.UsesAfter != 9 || !out.After.Stable || out.HPAfter != 0 || out.DeathSave != nil {
		t.Fatalf("native Kit settlement: %+v", out)
	}
	var history, stored string
	var hp, slots, quantity, uses int
	must(testPool.QueryRow(ctx, `SELECT p.hp,(p.stats#>>'{srd521,casting,slots}')::int,i.quantity,(i.properties->>'srd521_healers_kit_uses')::int FROM player_characters p,items i WHERE p.id=$1 AND i.id=$2`, actor, first).Scan(&hp, &slots, &quantity, &uses))
	must(testPool.QueryRow(ctx, `SELECT row_to_json(session_logs)::text FROM session_logs WHERE campaign_id=$1 AND turn_number=$2`, campaign, won.result.TurnNumber).Scan(&history))
	must(testPool.QueryRow(ctx, `SELECT final_result::text FROM turn_attempts WHERE id=$1 AND campaign_id=$2`, won.request.ActionID, campaign).Scan(&stored))
	if hp != 0 || slots != 2 || quantity != 1 || uses != 9 {
		t.Fatalf("Kit settlement HP%d slots%d qty%d uses%d", hp, slots, quantity, uses)
	}
	replay, err := e.ConfirmAction(ctx, campaign, won.request)
	if err != nil || !sameTurnResult(won.result, replay) {
		t.Fatalf("same ID replay: %v", err)
	}
	confirmedBytes, err := json.Marshal(won.result)
	must(err)
	replayBytes, err := json.Marshal(replay)
	must(err)
	httpReplay := call("POST", prefix+"/confirm", encodeJSON(t, won.request), owner, 200)
	if out.HelperID != "" || out.Helper != "" || !strings.Contains(out.Reason, "An authorized ally") {
		t.Fatalf("non-neutral Kit receipt: %+v", out)
	}
	for label, payload := range map[string]string{
		"race winner": string(confirmedBytes), "native replay": string(replayBytes), "signed HTTP replay": httpReplay.Body.String(),
		"durable final result": stored, "shared session log": history,
	} {
		for _, value := range []string{helper.String(), "Priest Acolyte", first.String(), other.String(), purchases[first].String(), purchases[other].String(),
			cert.Token.String(), d.Revision, hidden.String(), unknown.String(), "clear_path", "able_to_use_kit"} {
			if strings.Contains(payload, value) {
				t.Fatalf("private Kit authority leaked into %s: %q", label, value)
			}
		}
	}

	// Recover from Stable via native clock, then actually fall again: not even
	// the very same patient/Kit/helper can use the older 10-use authorization.
	confirm(preview(srd521.DeathSave, ""), uuid.Nil, 1)
	requestFall["height_feet"] = 10
	must(json.Unmarshal(call("POST", prefix+"/character/fall", encodeJSON(t, requestFall), owner, 200).Body.Bytes(), &fall))
	confirm(preview(srd521.FallResolve, fall.ID), uuid.Nil, 1)
	if p := kitAid(first); p.Available || len(p.Targets) != 0 {
		t.Fatalf("stale Kit grant applied on future fall: %+v", p)
	}
	call("POST", author, encodeJSON(t, d), owner, 409)
}
