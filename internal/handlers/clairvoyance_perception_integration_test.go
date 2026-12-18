//go:build integration

package handlers_test

import (
	"context"
	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestIntegrationClairvoyanceSenseAndOrb(t *testing.T) {
	f := newCoverage5Table(t, srd521.ClairvoyanceSpell)
	ctx := context.Background()
	en := f.featureEngine()
	var scene uuid.UUID
	f.must(testPool.QueryRow(ctx, `INSERT INTO locations(campaign_id,name,location_type,player_known,player_visited) VALUES($1,'Remote grove','room',true,true) RETURNING id`, f.campaign).Scan(&scene))
	f.exec(`INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties) VALUES($1,$2,'Glass eye','misc','common',1,'{"srd521_id":"glass-eye","value_gp":100}')`, f.campaign, f.actor)
	dist := 5280
	f.must(en.SetClairvoyanceRuling(ctx, f.campaign, testUserID, f.actor, srd521.ClairvoyanceRuling{Profile: "clairvoyance-location-v1", CasterLocation: f.location(), Destination: scene, Familiarity: "visited", DistanceFeet: &dist}))
	perceive, switchSense := "clairvoyance:perceive", "clairvoyance:switch-sense"
	if p := f.cast(perceive, 0); p.Available {
		t.Fatal("no live source accepted")
	}
	initial := f.request(f.cast("clairvoyance:seeing", 3), f.actor)
	r := receiptAs[srd521.CohortCastReceipt](t, f.roll(initial))
	if r.After == nil {
		t.Fatal("no active sensor")
	}
	const visual = "A violet pennant hangs by the root."
	const audible = "Three bells ring from beyond the grove."
	view := srd521.ClairvoyanceViewRuling{Cast: initial.ActionID, Location: scene, Seeing: visual, Hearing: audible}
	if err := en.SetClairvoyanceView(ctx, f.campaign, uuid.New(), f.actor, view); err == nil {
		t.Fatal("foreign view author")
	}
	bad := view
	bad.Cast = uuid.New()
	if err := en.SetClairvoyanceView(ctx, f.campaign, testUserID, f.actor, bad); err == nil {
		t.Fatal("forged sensor")
	}
	routerFor := func(user uuid.UUID) http.Handler {
		q := statedb.New(testPool)
		logger := log.New(io.Discard)
		campaign := &handlers.CampaignHandlers{Queries: q, Logger: logger}
		action := &handlers.ActionHandlers{Engine: en, Queries: q, Logger: logger}
		character := &handlers.CharacterHandlers{Queries: q, Logger: logger, Pool: testPool}
		router := chi.NewRouter()
		router.Use(auth.NewNoOpMiddleware(user).Authenticate)
		router.Route("/campaigns/{id}", func(r chi.Router) {
			routes := campaign.CampaignRoutes(r)
			routes.Put("/character/clairvoyance-view", handlers.AnyRulesWrite, action.SetClairvoyanceView)
			routes.Put("/character/clairvoyance-orb", handlers.AnyRulesWrite, action.SetClairvoyanceOrb)
			routes.Get("/character", character.GetCharacter)
		})
		return router
	}
	call := func(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(method, "/campaigns/"+f.campaign.String()+path, strings.NewReader(body)))
		return rec
	}
	owner, foreign := routerFor(testUserID), routerFor(uuid.New())
	body := string(encodeJSON(t, map[string]any{"actor_id": f.actor, "ruling": view}))
	if rec := call(foreign, "PUT", "/character/clairvoyance-view", body); rec.Code < 400 {
		t.Fatal("foreign view route accepted")
	}
	if rec := call(owner, "PUT", "/character/clairvoyance-view", body); rec.Code != 204 {
		t.Fatalf("view route %d %s", rec.Code, rec.Body)
	}
	observe := func(want, absent string) {
		t.Helper()
		p := f.cast(perceive, 0)
		if !p.Available || len(p.Costs) != 0 || strings.Contains(string(encodeJSON(t, p)), want) || strings.Contains(string(encodeJSON(t, p)), absent) {
			t.Fatalf("private preview %+v", p)
		}
		receipt := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(p, f.actor)))
		if receipt.SlotLevel != 0 || len(receipt.Results) != 1 || !strings.Contains(receipt.Results[0].Outcome, want) || strings.Contains(receipt.Results[0].Outcome, absent) {
			t.Fatalf("only selected sense %+v", receipt)
		}
	}
	observe(visual, audible)

	// A different actual native level-11 observer can cast See Invisibility
	// and True Seeing; ordinary observer and its same-scene companion cannot.
	source := newSorcererTable(t, 11)
	source.entitleCasting([]string{srd521.TrueSeeingSpell, srd521.SeeInvisibilitySpell}, nil)
	clone := func(name string) uuid.UUID {
		var id uuid.UUID
		f.must(testPool.QueryRow(ctx, `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,level,experience,status,abilities,current_location_id) SELECT $1,user_id,$2,stats,hp,max_hp,level,experience,status,abilities,$3 FROM player_characters WHERE id=$4 RETURNING id`, f.campaign, name, scene, source.actor).Scan(&id))
		return id
	}
	ordinary, observer := clone("Ordinary witness"), clone("Seer")
	o := &featureTable{spatialFixture: &spatialFixture{t: t, campaign: f.campaign, actor: observer, target: f.target}, faces: &fallFaces{}}
	clear := true
	feet := 120
	orb := srd521.ClairvoyanceOrbRuling{Caster: f.actor, Cast: initial.ActionID, Location: scene, Distance: &feet, ClearPath: &clear, Light: "bright", Obscurement: "none"}
	authorOrb := func(id uuid.UUID, r srd521.ClairvoyanceOrbRuling) {
		t.Helper()
		f.must(en.SetClairvoyanceOrb(ctx, f.campaign, testUserID, id, r))
	}
	authorOrb(observer, orb)
	authorOrb(ordinary, orb)
	visible := func(id uuid.UUID) bool {
		t.Helper()
		row, err := statedb.New(testPool).GetPlayerCharacterByID(ctx, dbutil.ToPgtype(id))
		f.must(err)
		sheet, err := game.ProjectCharacterSheet(ctx, testPool, row)
		f.must(err)
		return slices.ContainsFunc(sheet.Capabilities, func(c srd521.Capability) bool {
			return c.ID == "clairvoyance-visible-orb" && strings.Contains(c.Label, "luminous orb")
		})
	}
	if visible(observer) || visible(ordinary) {
		t.Fatal("ordinary observer sees invisible sensor")
	}
	o.roll(o.request(o.cast(srd521.SeeInvisibilitySpell, 2), observer))
	authorOrb(observer, orb)
	authorOrb(ordinary, orb)
	if !visible(observer) || visible(ordinary) {
		t.Fatal("See Invisibility was not receiver-scoped")
	}
	orbBody := string(encodeJSON(t, map[string]any{"actor_id": observer, "ruling": orb}))
	if rec := call(foreign, "PUT", "/character/clairvoyance-orb", orbBody); rec.Code < 400 {
		t.Fatal("foreign orb route accepted")
	}
	if rec := call(owner, "PUT", "/character/clairvoyance-orb", orbBody); rec.Code != 204 {
		t.Fatalf("orb route %d %s", rec.Code, rec.Body)
	}
	if rec := call(owner, "GET", "/character", ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), "luminous orb") || strings.Contains(rec.Body.String(), visual) || strings.Contains(rec.Body.String(), audible) || strings.Contains(rec.Body.String(), f.actor.String()) {
		t.Fatalf("observer web private projection %d %s", rec.Code, rec.Body)
	}
	if rec := call(foreign, "GET", "/character", ""); rec.Code < 400 || strings.Contains(rec.Body.String(), "luminous orb") {
		t.Fatal("foreign observation")
	}

	dark := orb
	dark.Light = "dark"
	authorOrb(observer, dark)
	if visible(observer) {
		t.Fatal("ordinary visual spell sees without light")
	}
	var powder uuid.UUID
	f.must(testPool.QueryRow(ctx, `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties) VALUES($1,$2,'Mushroom powder','misc','common',1,'{"srd521_id":"mushroom-powder","value_gp":25}') RETURNING id`, f.campaign, observer).Scan(&powder))
	trueCast := o.cast(srd521.TrueSeeingSpell, 6)
	o.roll(o.request(trueCast, observer))
	authorOrb(observer, dark)
	if !visible(observer) || visible(ordinary) || f.number(`SELECT quantity FROM items WHERE id=$1`, powder) != 0 {
		t.Fatal("actual True Seeing or material authority")
	}
	far := 121
	dark.Distance = &far
	authorOrb(observer, dark)
	if visible(observer) {
		t.Fatal("Truesight beyond 120 feet")
	}
	dark.Distance = &feet
	dark.Obscurement = "heavy"
	authorOrb(observer, dark)
	if visible(observer) {
		t.Fatal("heavy obscurement leaked orb")
	}

	// A real Bonus Action in an actual encounter switches the same sensor;
	// no spell slot, Action, new sensor or both senses is granted.
	f.openFoe()
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.must(en.SetClairvoyanceView(ctx, f.campaign, testUserID, f.actor, view))
	p := f.cast(switchSense, 0)
	if !p.Available || !slices.Equal(p.Costs, []game.ActionCost{{ResourceID: "bonus-action", Amount: 1}}) || !strings.Contains(strings.Join(p.Options, " "), "No new cast, slot, component or sensor") {
		t.Fatalf("switch preview %+v", p)
	}
	terminal, err := en.PreviewSpellCohort(engine.WithActor(ctx, f.actor), f.campaign, switchSense, 0)
	if err != nil || !terminal.Available || !slices.Equal(terminal.Costs, p.Costs) || !slices.Equal(terminal.Options, p.Options) {
		t.Fatalf("terminal %+v %v", terminal, err)
	}
	stale := f.request(p, f.actor)
	changed := view
	changed.Hearing = "A different authorized sound."
	f.must(en.SetClairvoyanceView(ctx, f.campaign, testUserID, f.actor, changed))
	if _, err := en.ConfirmAction(ctx, f.campaign, stale); err == nil {
		t.Fatal("obsolete view preview accepted")
	}
	f.must(en.SetClairvoyanceView(ctx, f.campaign, testUserID, f.actor, view))
	p = f.cast(switchSense, 0)
	req := f.request(p, f.actor)
	f.rollsBack(req, nil, actionStages...)
	req, result := f.races(req)
	f.replays(req, result)
	receipt := receiptAs[srd521.CohortCastReceipt](t, result)
	if receipt.After == nil || receipt.After.ID != initial.ActionID.String() || receipt.SlotLevel != 0 || !strings.Contains(receipt.Results[0].Outcome, audible) || strings.Contains(receipt.Results[0].Outcome, visual) || f.encounter().Budget.BonusAction || !f.encounter().Budget.Action {
		t.Fatalf("switch %+v budget %+v", receipt, f.encounter().Budget)
	}
	f.refused(castIntent(switchSense, 0), "bonus action")
	observe(audible, visual)
	if !f.encounter().Budget.Action || f.encounter().Budget.BonusAction {
		t.Fatal("perceiving spent a resource or revived the bonus action")
	}
	authorOrb(observer, orb)
	if !visible(observer) {
		t.Fatal("same sensor stopped being visible to the authorized receiver")
	}
	if n := f.number(`SELECT count(*) FROM session_logs WHERE campaign_id=$1 AND (llm_response LIKE '%'||$2||'%' OR llm_response LIKE '%'||$3||'%' OR tool_calls::text LIKE '%'||$2||'%' OR tool_calls::text LIKE '%'||$3||'%')`, f.campaign, visual, audible); n != 0 {
		t.Fatal("public history disclosed remote observations")
	}
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.EndConcentration}), uuid.Nil))
	if p := f.cast(perceive, 0); p.Available {
		t.Fatal("ended sensor remains readable")
	}
	if visible(observer) {
		t.Fatal("ended sensor orb remains visible")
	}
	authorErr := en.SetClairvoyanceView(ctx, f.campaign, testUserID, f.actor, view)
	if authorErr == nil {
		t.Fatal("dead sensor accepted")
	}
}
