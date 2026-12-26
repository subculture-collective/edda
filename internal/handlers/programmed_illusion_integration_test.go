//go:build integration

package handlers_test

import (
	"encoding/json"
	"errors"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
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
		h := &handlers.CharacterHandlers{Queries: q, Pool: testPool, Logger: logger}
		r := chi.NewRouter()
		r.Use(auth.NewNoOpMiddleware(user).Authenticate)
		r.Route("/campaigns/{id}", func(r chi.Router) {
			cr := c.CampaignRoutes(r)
			cr.Put("/character/programmed-illusion", handlers.AnyRulesWrite, a.ProgrammedIllusionRuling)
			cr.Put("/character/programmed-discovery", handlers.AnyRulesWrite, a.ProgrammedDiscoveryAudience)
			cr.Get("/character/action-preview", h.PreviewAction)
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

	build, err := srd521.SupportedBuildForConcept("Human Cleric", "Acolyte")
	f.must(err)
	stats, err := build.Stats()
	f.must(err)
	observer := func(name string) uuid.UUID {
		var id uuid.UUID
		f.must(testPool.QueryRow(t.Context(), `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,level,status,abilities,current_location_id) VALUES($1,$2,$3,$4,10,10,1,'active','[]',$5)RETURNING id`, f.campaign, testUserID, name, stats, f.location()).Scan(&id))
		return id
	}
	first, second, hearOnly, unknown := observer("First"), observer("Reach"), observer("Hear only"), observer("Unknown")
	observerSheet, err := srd521.Project(stats, 1, 10, 10, 0)
	f.must(err)
	needed := 12 - observerSheet.Skills["investigation"].Value
	preview := func(client http.Handler, actor uuid.UUID, kind, entry string) (*game.ActionPreview, int) {
		rr := httptest.NewRecorder()
		client.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/campaigns/"+f.campaign.String()+"/character/action-preview?actor_id="+actor.String()+"&kind="+kind+"&entry_id="+entry, nil))
		var p game.ActionPreview
		if rr.Code == 200 {
			f.must(json.Unmarshal(rr.Body.Bytes(), &p))
		}
		return &p, rr.Code
	}
	view := func(actor uuid.UUID) string {
		p, code := preview(owner, actor, srd521.ProgrammedObserve, "")
		if code != 200 {
			t.Fatalf("view %d", code)
		}
		if p.Available {
			t.Fatal("read writes")
		}
		return strings.Join(p.Options, " ")
	}
	study := func(actor, point uuid.UUID) *game.ActionPreview {
		p, code := preview(owner, actor, srd521.AbilityCheck, srd521.ProgrammedStudyEntry(point))
		if code != 200 {
			t.Fatalf("study %d", code)
		}
		return p
	}
	touch := func(actor, point uuid.UUID) *game.ActionPreview {
		p, code := preview(owner, actor, srd521.ProgrammedTouch, point.String())
		if code != 200 {
			t.Fatalf("touch %d", code)
		}
		return p
	}
	authorAudience := func(client http.Handler, a srd521.ProgrammedAudience) *httptest.ResponseRecorder {
		rr := httptest.NewRecorder()
		client.ServeHTTP(rr, httptest.NewRequest(http.MethodPut, "/campaigns/"+f.campaign.String()+"/character/programmed-discovery", strings.NewReader(string(encodeJSON(t, map[string]any{"actor_id": f.actor, "ruling": a})))))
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
	f.refused(castIntent(spell, 6), "at 25 GP or more")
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

	if r.ProgrammedIllusion.OriginProof == "" {
		t.Fatal("original proof missing")
	}
	if view(first) != "" {
		t.Fatal("armed image leaked")
	}
	witnesses := []srd521.ProgrammedWitness{{Actor: first, Sees: &yes, Hears: &yes, Reachable: &no}, {Actor: second, Sees: &yes, Hears: &yes, Reachable: &yes}, {Actor: hearOnly, Sees: &no, Hears: &yes, Reachable: &no}}
	audience := srd521.ProgrammedAudience{Cast: req.ActionID, Point: d.Site.Point, Playback: uuid.New(), Scene: f.location(), Witnesses: witnesses}
	if authorAudience(owner, audience).Code < 400 {
		t.Fatal("armed audience accepted")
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

	if a.PlaybackProof == "" {
		t.Fatal("active source proof missing")
	}
	if view(first) != "" {
		t.Fatal("unruled observer sees performance")
	}
	audience.Playback = activate.ActionID
	if authorAudience(foreign, audience).Code < 400 {
		t.Fatal("foreign audience")
	}
	badAudience := audience
	badAudience.Cast = uuid.New()
	if authorAudience(owner, badAudience).Code < 400 {
		t.Fatal("wrong cast")
	}
	badAudience = audience
	badAudience.Playback = uuid.New()
	if authorAudience(owner, badAudience).Code < 400 {
		t.Fatal("wrong playback")
	}
	badAudience = audience
	badAudience.Witnesses = []srd521.ProgrammedWitness{{Actor: uuid.New(), Sees: &yes, Hears: &yes, Reachable: &yes}}
	if authorAudience(owner, badAudience).Code < 400 {
		t.Fatal("unknown witness")
	}
	if rec := authorAudience(owner, audience); rec.Code != 204 {
		t.Fatalf("witness author %d %s", rec.Code, rec.Body)
	}
	if !strings.Contains(view(first), d.Appearance) || !strings.Contains(view(first), privateSound) || strings.Contains(view(hearOnly), d.Appearance) || !strings.Contains(view(hearOnly), privateSound) || view(unknown) != "" {
		t.Fatal("separate allowed senses")
	}
	if touch(first, d.Site.Point).Available || study(hearOnly, d.Site.Point).Available || study(unknown, d.Site.Point).Available || study(first, uuid.New()).Available {
		t.Fatal("wrong inspection authority")
	}
	if _, code := preview(foreign, first, srd521.ProgrammedObserve, ""); code < 400 {
		t.Fatal("foreign read")
	}
	// Change current caster's ability after the committed original source.
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,abilities,intelligence}','20') WHERE id=$1`, f.actor)
	p = study(first, d.Site.Point)
	term, err := en.PreviewProgrammedDiscovery(t.Context(), f.campaign, first, srd521.ProgrammedStudyEntry(d.Site.Point))
	if err != nil || !term.Available || term.ExpectedRevision != p.ExpectedRevision {
		t.Fatalf("terminal Study %+v %v", term, err)
	}
	low := receiptAs[srd521.ProgrammedDiscoveryReceipt](t, f.roll(f.request(p, uuid.Nil), needed-1))
	if low.Discerned || low.Check == nil || low.Check.DC != nil {
		t.Fatalf("original DC failure %+v", low)
	}
	p = study(first, d.Site.Point)
	sr := f.request(p, uuid.Nil)
	f.rollsBack(sr, []int{needed}, actionStages...)
	sr, result := f.races(sr, needed)
	f.replays(sr, result)
	known := receiptAs[srd521.ProgrammedDiscoveryReceipt](t, result)
	if !known.Discerned || known.Check == nil || known.Check.DC != nil || known.Cast != req.ActionID || !strings.Contains(view(first), "see through") || !strings.Contains(view(first), "hollow") || strings.Contains(view(second), "hollow") || strings.Contains(view(hearOnly), "hollow") {
		t.Fatalf("observer-specific original DC %+v", known)
	}
	stale := f.request(touch(second, d.Site.Point), uuid.Nil)
	audience.Witnesses = []srd521.ProgrammedWitness{witnesses[0], witnesses[2]}
	if rec := authorAudience(owner, audience); rec.Code != 204 {
		t.Fatalf("revoke %d", rec.Code)
	}
	f.faces.calls = 0
	if _, err := en.ConfirmAction(t.Context(), f.campaign, stale); !errors.Is(err, engine.ErrActionRefresh) || f.faces.calls != 0 {
		t.Fatalf("revoked stale %v", err)
	}
	audience.Witnesses = witnesses
	if rec := authorAudience(owner, audience); rec.Code != 204 {
		t.Fatalf("restore %d", rec.Code)
	}
	tr := f.request(touch(second, d.Site.Point), uuid.Nil)
	f.rollsBack(tr, nil, actionStages...)
	tr, result = f.races(tr)
	f.replays(tr, result)
	contact := receiptAs[srd521.ProgrammedDiscoveryReceipt](t, result)
	if !contact.Discerned || contact.Check != nil || !strings.Contains(contact.OutcomeText, "passes through") || !strings.Contains(view(second), "hollow") || strings.Contains(view(hearOnly), "hollow") {
		t.Fatalf("physical inspection %+v", contact)
	}
	// Historical pre-discovery marks play but do not infer a DC/receipt.
	var original []byte
	f.must(testPool.QueryRow(t.Context(), `SELECT stats->'srd521_programmed_illusion_marks' FROM player_characters WHERE id=$1`, f.actor).Scan(&original))
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,ARRAY['srd521_programmed_illusion_marks',$2],((stats#>ARRAY['srd521_programmed_illusion_marks',$2])-'discovery_dc'-'discovery_slot'-'last_action_id')) WHERE id=$1`, f.actor, d.Site.Point.String())
	if view(first) != "" || study(first, d.Site.Point).Available {
		t.Fatal("legacy mark inferred DC")
	}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_programmed_illusion_marks}',$2::jsonb) WHERE id=$1`, f.actor, original)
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
		if tt.state == "performing" {
			if !strings.Contains(view(first), "hollow") {
				t.Fatal("early disappearance")
			}
		} else if view(first) != "" || study(first, d.Site.Point).Available {
			t.Fatal("nonperforming disclosure")
		}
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
	nextTrigger := f.request(f.cast(trigger, 0), d.Site.Point)
	r = receiptAs[srd521.CohortCastReceipt](t, f.roll(nextTrigger))
	if r.ProgrammedIllusion == nil || r.ProgrammedIllusion.State != "performing" || strings.Contains(r.Reason, "PRIVATE") {
		t.Fatalf("unwitnessed outcome %+v", r)
	}

	if view(first) != "" || authorAudience(owner, audience).Code < 400 {
		t.Fatal("old cycle audience reused")
	}
	audience.Playback = nextTrigger.ActionID
	if rec := authorAudience(owner, audience); rec.Code != 204 {
		t.Fatalf("new cycle audience %d %s", rec.Code, rec.Body)
	}
	if !strings.Contains(view(first), "see through") || !strings.Contains(view(second), "hollow") || !strings.Contains(view(hearOnly), privateSound) || strings.Contains(view(hearOnly), "hollow") {
		t.Fatal("same casting discernment across separate playback")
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
