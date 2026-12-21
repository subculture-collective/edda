//go:build integration

package handlers_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestIntegrationSignedNativeWarlockPactBlade(t *testing.T) {
	c := newNativeWarlockWithInvocation(t, srd521.FeaturePactOfTheBlade)
	ctx := t.Context()
	e := c.engine()
	const secret = "isolated-native-warlock-pact-blade"
	token, err := auth.GenerateToken(testUserID, secret, time.Hour)
	c.must(err)
	a := &handlers.ActionHandlers{Engine: e, Queries: c.queries, Logger: log.New(io.Discard)}
	owner := &handlers.CampaignHandlers{Queries: c.queries, Logger: a.Logger}
	r := chi.NewRouter()
	r.Use(auth.NewJWTMiddleware(secret, c.queries, nil).Authenticate)
	r.Route("/campaigns/{id}", func(r chi.Router) {
		owner.CampaignRoutes(r).Post("/action/confirm", handlers.AnyRulesWrite, a.ConfirmAction)
	})
	call := func(req engine.PreparedAction, signed bool, status int) []byte {
		t.Helper()
		raw, err := json.Marshal(req)
		c.must(err)
		in := httptest.NewRequest(http.MethodPost, "/campaigns/"+c.campaign.String()+"/action/confirm", bytes.NewReader(raw))
		in.Header.Set("Content-Type", "application/json")
		if signed {
			in.Header.Set("Authorization", "Bearer "+token)
		}
		out := httptest.NewRecorder()
		r.ServeHTTP(out, in)
		if out.Code != status {
			t.Fatalf("status %d != %d: %s", out.Code, status, out.Body.String())
		}
		return out.Body.Bytes()
	}
	exact := engine.WithActor(ctx, c.actor)
	p, err := e.PreviewPactBlade(exact, c.campaign, "dagger")
	c.must(err)
	if p.Available {
		t.Fatal("pending admission allowed Pact Blade")
	}
	call(c.request(game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: "b"}, uuid.Nil), true, http.StatusOK)
	if _, err := e.PreviewPactBlade(ctx, c.campaign, "dagger"); err == nil {
		t.Fatal("native TUI allowed unnamed default actor")
	}
	if _, err := e.PreviewPactBlade(engine.WithActor(ctx, uuid.New()), c.campaign, "dagger"); err == nil {
		t.Fatal("native TUI allowed a missing exact actor")
	}
	if !srd521.HasFeature(c.sheet(), srd521.FeaturePactOfTheBlade) || c.sheet().Proficiency.Value != 2 {
		t.Fatal("public admission did not persist level-one invocation")
	}
	req := func(entry string) engine.PreparedAction {
		t.Helper()
		p, err := e.PreviewPactBlade(exact, c.campaign, entry)
		c.must(err)
		if !p.Available || p.ExpectedRevision == "" || p.Intent != (game.ActionIntent{ActorID: c.actor, Kind: srd521.FeaturePactOfTheBlade, EntryID: entry}) || len(p.Targets) != 0 {
			t.Fatalf("not an exact native Pact Blade preview: %+v", p)
		}
		return engine.PreparedAction{Intent: p.Intent, ExpectedRevision: p.ExpectedRevision, ActionID: uuid.New()}
	}
	summon := req("dagger")
	call(summon, false, http.StatusUnauthorized)
	first := call(summon, true, http.StatusOK)
	if again := call(summon, true, http.StatusOK); !jsonEqual(t, json.RawMessage(first), json.RawMessage(again)) {
		t.Fatal("native receipt replay changed")
	}
	var bond uuid.UUID
	c.must(testPool.QueryRow(ctx, `SELECT id FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND equipped AND properties->>'srd521_id'='dagger' AND jsonb_exists(properties,$3)`, c.campaign, c.actor, srd521.PactWeaponKey).Scan(&bond))
	stale := req("greatsword")
	// This trusted away observation currently has no signed production author.
	// Fixture only: prove its native effective lifetime enters the revision.
	now, err := game.ReadSpellClock(ctx, testPool, c.campaign)
	c.must(err)
	c.exec(`UPDATE items SET properties=properties||jsonb_build_object('srd521_pact_away',jsonb_build_object('profile','pact-away-v1','feet',6,'since',$2::int)) WHERE id=$1`, bond, now-60)
	before := campaignSnapshot(t, c.campaign)
	call(stale, true, http.StatusConflict)
	if campaignSnapshot(t, c.campaign) != before {
		t.Fatal("stale bond review changed durable state")
	}
	replacement := req("greatsword")
	if replacement.ExpectedRevision == stale.ExpectedRevision {
		t.Fatal("lapsed effective bond reused stale native revision")
	}
	call(replacement, true, http.StatusOK)
	call(req(srd521.PactBladeEnd), true, http.StatusOK)
	var count int
	c.must(testPool.QueryRow(ctx, `SELECT count(*) FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND jsonb_exists(properties,$3)`, c.campaign, c.actor, srd521.PactWeaponKey).Scan(&count))
	if count != 0 {
		t.Fatal("native dismissal left a pact weapon")
	}
}
