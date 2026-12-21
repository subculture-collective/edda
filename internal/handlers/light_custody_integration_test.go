//go:build integration

package handlers_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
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

func TestIntegrationNativeLightNeedsTouchableOwnedObject(t *testing.T) {
	t.Helper()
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
	ch := &handlers.CharacterHandlers{Pool: testPool, Queries: q, Logger: log.Default()}
	campaignRoutes := &handlers.CampaignHandlers{Queries: q, Logger: log.Default()}
	startup := handlers.NewStartupHandlers(&medicineStartupProvider{creationProvider{t: t}}, q, log.Default(), testPool)
	r := chi.NewRouter()
	const secret = "isolated-native-touchable-light"
	r.Use(auth.NewJWTMiddleware(secret, q, nil).Authenticate)
	r.Post("/start", startup.BuildWorld)
	r.Route("/campaigns/{id}", func(r chi.Router) {
		g := campaignRoutes.CampaignRoutes(r)
		g.Get("/character/action-preview", ch.PreviewAction)
		g.Post("/economy/offers", handlers.AnyRulesWrite, h.OpenOffer)
		g.Post("/rulings/backpack-volume", handlers.AnyRulesWrite, h.DeclareBackpackVolume)
		g.Post("/transport/animals", handlers.AnyRulesWrite, h.DeclareTransport(srd521.TransportAnimal))
		g.Post("/action/confirm", handlers.AnyRulesWrite, h.ConfirmAction)
	})
	owner, err := auth.GenerateToken(testUserID, secret, time.Hour)
	must(err)
	stranger, err := q.CreateUser(ctx, t.Name()+"-outsider")
	must(err)
	foreign, err := auth.GenerateToken(dbutil.FromPgtype(stranger.ID), secret, time.Hour)
	must(err)
	call := func(method, path, raw, token string, status int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(raw))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		if raw != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, rec.Code, status, rec.Body.String())
		}
		return rec
	}
	var created struct {
		Campaign struct{ ID uuid.UUID } `json:"campaign"`
	}
	draft := `{"name":"Native Touchable Light","profile":{"genre":"fantasy","tone":"hopeful","themes":[]},"character_profile":{"name":"Mira","concept":"Human Cleric","background":"Acolyte"},"rules_version":"srd-5.2.1","rules_mode":"crunch"}`
	must(json.Unmarshal(call(http.MethodPost, "/start", draft, owner, 200).Body.Bytes(), &created))
	campaign := created.Campaign.ID
	t.Cleanup(func() { _, _ = testPool.Exec(ctx, `DELETE FROM campaigns WHERE id=$1`, campaign) })
	pcs, err := q.GetPlayerCharacterByCampaign(ctx, dbutil.ToPgtype(campaign))
	must(err)
	if len(pcs) != 1 || pcs[0].Level != 1 || !pcs[0].CurrentLocationID.Valid {
		t.Fatalf("ordinary startup: %+v", pcs)
	}
	actor, location := dbutil.FromPgtype(pcs[0].ID), dbutil.FromPgtype(pcs[0].CurrentLocationID)
	prefix := "/campaigns/" + campaign.String()
	preview := func(query string) game.ActionPreview {
		t.Helper()
		var p game.ActionPreview
		raw := call(http.MethodGet, prefix+"/character/action-preview?actor_id="+actor.String()+"&"+query, "", owner, 200)
		must(json.Unmarshal(raw.Body.Bytes(), &p))
		return p
	}
	request := func(p game.ActionPreview) engine.PreparedAction {
		t.Helper()
		if !p.Available {
			t.Fatalf("unavailable: %+v", p)
		}
		return engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: p.ExpectedRevision, Intent: p.Intent}
	}
	confirm := func(action engine.PreparedAction) *httptest.ResponseRecorder {
		t.Helper()
		return call(http.MethodPost, prefix+"/action/confirm", encodeJSON(t, action), owner, 200)
	}

	buy := func(identity, paid string) uuid.UUID {
		t.Helper()
		var offer game.EconomyRecord
		raw := encodeJSON(t, game.OfferFacts{LocationID: location, Direction: srd521.OfferSells, Identity: identity})
		must(json.Unmarshal(call("POST", prefix+"/economy/offers", raw, owner, 200).Body.Bytes(), &offer))
		action := request(preview(coinQuery(srd521.TradeBuy, offer.ID.String(), "paid", paid)))
		confirm(action)
		var item uuid.UUID
		must(testPool.QueryRow(ctx, `SELECT id FROM items WHERE campaign_id=$1 AND player_character_id=$2
    AND properties#>>'{srd521_acquisition,receipt}'=$3 AND properties->>'srd521_item'=$4`, campaign, actor, action.ActionID.String(), identity).Scan(&item))
		return item
	}
	book := buy(srd521.EquipmentIdentityForSlug("book"), "25gp")
	bag := buy(srd521.BackpackIdentity, "2gp")
	raw := encodeJSON(t, map[string]any{"actor_id": actor, "item_id": book, "unit_volume_milli_cuft": 500})
	call("POST", prefix+"/rulings/backpack-volume", raw, owner, 204)
	var animal game.Transport
	raw = encodeJSON(t, map[string]any{"actor_id": actor, "name": "Courier Mule", "row": "mule"})
	must(json.Unmarshal(call("POST", prefix+"/transport/animals", raw, owner, 200).Body.Bytes(), &animal))
	pack := func(items ...uuid.UUID) { confirm(request(preview(backpackQuery(bag, items...)))) }
	load := func(items ...uuid.UUID) { confirm(request(preview(loadQuery(animal.ID, items...)))) }
	active := func() srd521.LightEffect {
		t.Helper()
		var raw []byte
		must(testPool.QueryRow(ctx, `SELECT stats#>'{srd521,casting,light}' FROM player_characters WHERE campaign_id=$1 AND id=$2`, campaign, actor).Scan(&raw))
		var effect srd521.LightEffect
		must(json.Unmarshal(raw, &effect))
		return effect
	}
	lightQuery := coinQuery(srd521.SpellCast, "light:blue")
	coverQuery := coinQuery(srd521.CoverLight, "")
	uncoverQuery := coinQuery(srd521.UncoverLight, "")
	listed := func(p game.ActionPreview) bool {
		for _, target := range p.Targets {
			if target.ID == book {
				return true
			}
		}
		return false
	}
	refuseTouch := func(query string) {
		t.Helper()
		p := preview(query)
		if query == lightQuery && listed(p) || query != lightQuery && (p.Available || !strings.Contains(p.Reason, "not within reach")) {
			t.Fatalf("action addressed a stowed Book: %+v", p)
		}
	}
	deny := func(action engine.PreparedAction) {
		t.Helper()
		before := campaignSnapshot(t, campaign)
		call("POST", prefix+"/action/confirm", encodeJSON(t, action), owner, 409)
		if campaignSnapshot(t, campaign) != before {
			t.Fatal("unreachable target refusal wrote state")
		}
	}
	light := func() engine.PreparedAction {
		t.Helper()
		p := preview(lightQuery)
		if !listed(p) {
			t.Fatalf("available Book was not offered: %+v", p)
		}
		action := request(p)
		action.TargetID = book
		return action
	}
	cast := light()
	pack(book)
	refuseTouch(lightQuery)
	deny(cast)
	// A fresh available preview for another object still cannot authorize the omitted Book.
	otherTarget := request(preview(lightQuery))
	otherTarget.TargetID = book
	deny(otherTarget)
	pack()
	cast = light()
	call("POST", prefix+"/action/confirm", encodeJSON(t, cast), foreign, 404)
	confirm(cast)
	original := active()
	if original.ItemID != book.String() || original.Color != "blue" || original.Covered {
		t.Fatalf("actual cast: %+v", original)
	}

	cover := request(preview(coverQuery))
	pack(book)
	refuseTouch(coverQuery)
	deny(cover)
	if after := active(); after != original {
		t.Fatalf("packing wrongly changed the spell: %+v", after)
	}
	pack()
	cover = request(preview(coverQuery))
	confirm(cover)
	covered := original
	covered.Covered = true
	if after := active(); after != covered {
		t.Fatalf("valid cover changed more than its bit: %+v", after)
	}
	uncover := request(preview(uncoverQuery))
	load(book)
	refuseTouch(lightQuery)
	refuseTouch(uncoverQuery)
	deny(uncover)
	if after := active(); after != covered {
		t.Fatalf("cargo wrongly changed the spell: %+v", after)
	}
	load()
	uncover = request(preview(uncoverQuery))
	first := confirm(uncover)
	again := confirm(uncover)
	if !jsonEqual(t, json.RawMessage(first.Body.Bytes()), json.RawMessage(again.Body.Bytes())) {
		t.Fatal("uncover replay drifted")
	}
	if after := active(); after != original {
		t.Fatalf("valid unload and uncover altered duration or ownership: %+v", after)
	}
}
