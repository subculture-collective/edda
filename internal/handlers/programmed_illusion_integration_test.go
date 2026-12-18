//go:build integration

package handlers_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestIntegrationProgrammedIllusionAuthorizedPerformance(t *testing.T) {
	f := newWizardCastTable(t, srd521.ProgrammedIllusionSpell)
	en := f.featureEngine()
	route := func(user uuid.UUID) http.Handler {
		q := statedb.New(testPool)
		logger := log.New(io.Discard)
		c := &handlers.CampaignHandlers{Queries: q, Logger: logger}
		a := &handlers.ActionHandlers{Queries: q, Engine: en, Logger: logger}
		r := chi.NewRouter()
		r.Use(auth.NewNoOpMiddleware(user).Authenticate)
		r.Route("/campaigns/{id}", func(r chi.Router) {
			cr := c.CampaignRoutes(r)
			cr.Put("/character/programmed-illusion", handlers.AnyRulesWrite, a.ProgrammedIllusionRuling)
			cr.Get("/action", a.GetActionReceipt)
		})
		return r
	}
	owner, foreign := route(testUserID), route(uuid.New())
	call := func(h http.Handler, key string, payload any) *httptest.ResponseRecorder {
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, httptest.NewRequest(http.MethodPut, "/campaigns/"+f.campaign.String()+"/character/programmed-illusion", strings.NewReader(string(encodeJSON(t, map[string]any{"actor_id": f.actor, key: payload})))))
		return rr
	}
	yes, no := true, false
	dist := 120
	privateSound := "PRIVATE chime suggests the hiding place."
	d := srd521.ProgrammedDeclaration{Site: srd521.IllusionSite{Scene: f.location(), Point: uuid.New(), Corner: []int{0, 2, 6}, Side: 30}, Known: &yes, ClearPath: &yes, Distance: &dist, Phenomenon: "creature", Appearance: "PRIVATE brass raven", Behavior: "PRIVATE gestures three times", Sounds: &privateSound, Seconds: 300, Sense: "audible", Trigger: "PRIVATE silver bell ringing"}
	stage := func(key string, p any) {
		if rr := call(owner, key, p); rr.Code != 204 {
			t.Fatalf("stage %s %d %s", key, rr.Code, rr.Body)
		}
	}
	if rr := call(foreign, "declaration", d); rr.Code < 400 {
		t.Fatal("foreign declaration")
	}
	tooFar := 121
	r1 := d
	r1.Distance = &tooFar
	r2 := d
	r2.Site.Side = 31
	r3 := d
	r3.Seconds = 301
	r4 := d
	r4.Sense = "thought"
	for _, bad := range []srd521.ProgrammedDeclaration{r1, r2, r3, r4} {
		if rr := call(owner, "declaration", bad); rr.Code < 400 {
			t.Fatal("invalid declaration accepted")
		}
	}
	stage("declaration", d)
	spell := srd521.ProgrammedIllusionSpell
	trigger := spell + ":" + srd521.ProgrammedIllusionTrigger
	review := spell + ":" + srd521.ProgrammedIllusionStatus
	var dust uuid.UUID
	f.must(testPool.QueryRow(t.Context(), `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties) VALUES($1,$2,'Jade dust','misc','common',1,'{"srd521_id":"jade-dust","value_gp":24}') RETURNING id`, f.campaign, f.actor).Scan(&dust))
	f.refused(castIntent(spell, 6), "25+ GP")
	f.exec(`UPDATE items SET properties=jsonb_set(properties,'{value_gp}','25') WHERE id=$1`, dust)
	before := campaignSnapshot(t, f.campaign)
	p := f.cast(spell, 6)
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "spell-slot-6", Amount: 1}) || len(p.Targets) != 1 || p.Targets[0].ID != d.Site.Point || strings.Contains(string(encodeJSON(t, p)), "PRIVATE") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("inert private preview %+v", p)
	}
	req := f.request(p, d.Site.Point)
	f.rollsBack(req, nil, actionStages...)
	req, cast := f.races(req)
	f.replays(req, cast)
	r := receiptAs[srd521.CohortCastReceipt](t, cast)
	if r.ProgrammedIllusion == nil || r.ProgrammedIllusion.Cast != req.ActionID || r.ProgrammedIllusion.State != "armed" || r.SlotsBefore-r.SlotsAfter != 1 || r.After != nil || f.number(`SELECT quantity FROM items WHERE id=$1`, dust) != 1 {
		t.Fatalf("armed %+v", r)
	}
	if strings.Contains(r.Reason, "PRIVATE") {
		t.Fatal("dormant illusion script is perceptible")
	}
	o := srd521.ProgrammedObservation{Event: uuid.New(), Cast: req.ActionID, Point: d.Site.Point, Sense: "audible", Distance: new(int), Perceptible: &yes, Matches: &yes, WitnessSees: &yes, WitnessHears: &yes}
	*o.Distance = 30
	if rr := call(foreign, "observation", o); rr.Code < 400 {
		t.Fatal("foreign observation")
	}
	x := o
	x.Cast = uuid.New()
	if rr := call(owner, "observation", x); rr.Code < 400 {
		t.Fatal("wrong cast observation")
	}
	beyond := 31
	x, y, z := o, o, o
	x.Distance, y.Sense, z.Matches = &beyond, "visual", &no
	for _, bad := range []srd521.ProgrammedObservation{x, y, z} {
		stage("observation", bad)
		f.refused(castIntent(trigger, 0), "cannot activate")
	}
	stage("observation", o)
	p = f.cast(trigger, 0)
	if !p.Available || len(p.Costs) != 0 || strings.Contains(string(encodeJSON(t, p)), "PRIVATE") {
		t.Fatalf("event preview %+v", p)
	}
	t0 := f.clock()
	activate := f.request(p, d.Site.Point)
	f.rollsBack(activate, nil, actionStages...)
	activate, did := f.races(activate)
	f.replays(activate, did)
	r = receiptAs[srd521.CohortCastReceipt](t, did)
	a := r.ProgrammedIllusion
	if a == nil || a.Appearance != d.Appearance || a.Behavior != d.Behavior || a.Sound != privateSound || a.EndsAt != t0+300 || a.ReadyAt != t0+900 || r.SlotsBefore != r.SlotsAfter || r.TimeBefore != r.TimeAfter {
		t.Fatalf("performance %+v", r)
	}
	set := func(second int) {
		f.exec(`INSERT INTO campaign_time(campaign_id,day,hour,minute,second)VALUES($1,1+($2::int/86400),($2::int%86400)/3600,($2::int%3600)/60,$2::int%60) ON CONFLICT(campaign_id) DO UPDATE SET day=EXCLUDED.day,hour=EXCLUDED.hour,minute=EXCLUDED.minute,second=EXCLUDED.second`, f.campaign, second)
	}
	status := func(want string) {
		q := f.cast(review, 0)
		r := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(q, d.Site.Point)))
		if r.ProgrammedIllusion == nil || r.ProgrammedIllusion.State != want || strings.Contains(r.Reason, "PRIVATE") {
			t.Fatalf("review %+v", r)
		}
	}
	for _, tt := range []struct {
		after int
		state string
	}{{299, "performing"}, {300, "cooling-down"}, {899, "cooling-down"}, {900, "armed"}} {
		set(t0 + tt.after)
		status(tt.state)
		next := o
		next.Event = uuid.New()
		if tt.state == "armed" {
			next.Event = o.Event
		}
		stage("observation", next)
		f.refused(castIntent(trigger, 0), "cannot activate")
	}
	o.Event, o.WitnessSees, o.WitnessHears = uuid.New(), &no, &no
	stage("observation", o)
	r = receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast(trigger, 0), d.Site.Point)))
	if r.ProgrammedIllusion == nil || r.ProgrammedIllusion.State != "performing" || strings.Contains(r.Reason, "PRIVATE") {
		t.Fatalf("unwitnessed outcome %+v", r)
	}
	if strings.Contains(f.characterBody(), "PRIVATE") || f.number(`SELECT count(*) FROM session_logs WHERE campaign_id=$1 AND (llm_response||tool_calls::text) LIKE '%PRIVATE%'`, f.campaign) != 0 {
		t.Fatal("private script leaked")
	}
	for _, h := range []http.Handler{owner, foreign} {
		got := httptest.NewRecorder()
		h.ServeHTTP(got, httptest.NewRequest(http.MethodGet, "/campaigns/"+f.campaign.String()+"/action?action_id="+activate.ActionID.String(), nil))
		if (h == owner) != strings.Contains(got.Body.String(), privateSound) {
			t.Fatalf("receipt privacy %d %s", got.Code, got.Body)
		}
	}
}
