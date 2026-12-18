//go:build integration

package handlers_test

import (
	"errors"
	"io"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestIntegrationArcaneSwordCreatedAttack(t *testing.T) {
	f := newResourceTable(t, "wizard", 13, 16)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,abilities,intelligence}','16') WHERE id=$1`, f.actor)
	f.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1`, f.actor)
	f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
	book := []string{"magic-missile", "shield", "sleep", srd521.ArcaneSwordSpell}
	f.spend(map[string]any{"spellbook": map[string]any{"cantrips": []string{"acid-splash", "chill-touch", "dancing-lights", "fire-bolt", "light"}, "book": book, "prepared": book}})
	f.entitleCasting([]string{}, nil)
	f.spellRuled(f.target)
	f.exec(`UPDATE npcs SET properties=jsonb_set(jsonb_set(properties,'{srd521_spell_target,distance_feet}','95'),'{srd521_spell_target,cover}','"half"') WHERE id=$1`, f.target)
	en := f.featureEngine()
	in := castIntent(srd521.ArcaneSwordSpell, 7)
	f.refused(in, "point within 90")
	yes, no := true, false
	ninety, reach := 90, 5
	x := srd521.ArcaneSwordPoint{Scene: f.location(), Point: uuid.New(), Target: f.target, OriginDistance: &ninety, ClearOrigin: &yes, TargetDistance: &reach, Cover: "none"}
	call := func(user uuid.UUID, method, path string, body any) *httptest.ResponseRecorder {
		q := statedb.New(testPool)
		logger := log.New(io.Discard)
		c := &handlers.CampaignHandlers{Queries: q, Logger: logger}
		a := &handlers.ActionHandlers{Queries: q, Engine: en, Logger: logger}
		router := chi.NewRouter()
		router.Use(auth.NewNoOpMiddleware(user).Authenticate)
		router.Route("/campaigns/{id}", func(r chi.Router) {
			z := c.CampaignRoutes(r)
			z.Put("/character/arcane-sword", handlers.AnyRulesWrite, a.SetArcaneSwordRuling)
			z.Get("/action", a.GetActionReceipt)
		})
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(method, "/campaigns/"+f.campaign.String()+path, strings.NewReader(string(encodeJSON(t, body)))))
		return w
	}
	stage := func(p srd521.ArcaneSwordPoint) {
		t.Helper()
		if r := call(testUserID, "PUT", "/character/arcane-sword", map[string]any{"actor_id": f.actor, "ruling": p}); r.Code != 204 {
			t.Fatalf("ruling %d: %s", r.Code, r.Body)
		}
	}
	if r := call(uuid.New(), "PUT", "/character/arcane-sword", map[string]any{"actor_id": f.actor, "ruling": x}); r.Code < 400 {
		t.Fatal("foreign ruling")
	}
	far, wide := 91, 6
	for _, change := range []func(*srd521.ArcaneSwordPoint){
		func(p *srd521.ArcaneSwordPoint) { p.OriginDistance = &far },
		func(p *srd521.ArcaneSwordPoint) { p.ClearOrigin = &no },
		func(p *srd521.ArcaneSwordPoint) { p.TargetDistance = &wide },
		func(p *srd521.ArcaneSwordPoint) { p.Cover = "total" },
	} {
		bad := x
		change(&bad)
		stage(bad)
		f.refused(in, "point within 90")
	}
	unknown := x
	unknown.Target = uuid.New()
	stage(unknown)
	f.refused(in, "No matching known creature")
	stage(x)
	add := func(gp int) uuid.UUID {
		t.Helper()
		var id uuid.UUID
		f.must(testPool.QueryRow(t.Context(), `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties) VALUES($1,$2,'Miniature sword','misc','common',1,$3::jsonb) RETURNING id`, f.campaign, f.actor, encodeJSON(t, map[string]any{"srd521_id": srd521.ArcaneSwordFocusID, "value_gp": gp})).Scan(&id))
		return id
	}
	_ = add(249)
	f.refused(in, "250+ GP")
	focus := add(250)
	f.refused(castIntent(srd521.ArcaneSwordSpell, 6), "level 7")
	base := campaignSnapshot(t, f.campaign)
	preview := f.cast(srd521.ArcaneSwordSpell, 7)
	if campaignSnapshot(t, f.campaign) != base || len(preview.Targets) != 1 || preview.Targets[0].ID != f.target {
		t.Fatalf("inert preview %+v", preview)
	}
	stale := f.request(preview, f.target)
	revised := x
	revised.Point = uuid.New()
	stage(revised)
	if _, e := en.ConfirmAction(t.Context(), f.campaign, stale); !errors.Is(e, engine.ErrActionRefresh) {
		t.Fatalf("stale point %v", e)
	}
	stage(x)
	req := f.request(f.cast(srd521.ArcaneSwordSpell, 7), f.target)
	faces := []int{6, 2, 3, 4, 5}
	f.rollsBack(req, faces, [2]string{"npcs", "UPDATE"}, [2]string{"session_logs", "INSERT"}, [2]string{"player_characters", "UPDATE"})
	req, result := f.races(req, faces...)
	got := receiptAs[srd521.CohortCastReceipt](t, result)
	if got.ArcaneSword == nil || got.ArcaneSword.Point != x.Point || !got.ArcaneSword.Live(f.actor, got.After, got.TimeAfter) ||
		got.ArcaneSword.Live(f.actor, got.After, got.TimeAfter+60) || got.ArcaneSword.Cast != req.ActionID || got.After.ExpiresAt != got.TimeAfter+60 ||
		got.SlotsBefore-got.SlotsAfter != 1 || got.SlotLevel != 7 || got.TimeAfter != got.TimeBefore || !slices.Equal(got.Dice, faces[1:]) || got.Total != 17 ||
		len(got.Results) != 1 || !strings.Contains(got.Results[0].Outcome, "17 force") || f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != 83 ||
		f.number(`SELECT quantity FROM items WHERE id=$1`, focus) != 1 {
		t.Fatalf("sword cast %+v", got)
	}
	f.replays(req, result)
	path := "/action?action_id=" + req.ActionID.String()
	if r := call(testUserID, "GET", path, nil); r.Code != 200 || !strings.Contains(r.Body.String(), x.Point.String()) {
		t.Fatalf("owner receipt %d %s", r.Code, r.Body)
	}
	if r := call(uuid.New(), "GET", path, nil); r.Code < 400 || strings.Contains(r.Body.String(), x.Point.String()) {
		t.Fatal("foreign receipt")
	}
	var public bool
	f.must(testPool.QueryRow(t.Context(), `SELECT EXISTS(SELECT 1 FROM session_logs WHERE campaign_id=$1 AND row_to_json(session_logs)::text LIKE '%'||$2||'%')`, f.campaign, x.Point.String()).Scan(&public))
	if public {
		t.Fatal("public sword point")
	}
}
