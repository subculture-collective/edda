//go:build integration

package handlers_test

import (
	"encoding/json"
	"errors"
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
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestIntegrationSeemingAppearanceIndependentSavesAndInspection(t *testing.T) {
	f := newSorcererTable(t, 13)
	f.entitleCasting([]string{srd521.SeemingSpell, srd521.FireBoltSpell}, nil)
	build, err := srd521.SupportedBuildForConcept("Human Cleric", "Acolyte")
	f.must(err)
	stats, err := build.Stats()
	f.must(err)
	observer := func(name string) uuid.UUID {
		var id uuid.UUID
		f.must(testPool.QueryRow(t.Context(), `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,level,status,abilities,current_location_id) VALUES($1,$2,$3,$4,10,10,1,'active','[]',$5)RETURNING id`, f.campaign, testUserID, name, stats, f.location()).Scan(&id))
		return id
	}
	first, second, third, watch, watch2, unruled := observer("Willing"), observer("Unwilling failed"), observer("Unwilling saved"), observer("Witness"), observer("Witness two"), observer("Unruled")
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
			rr := c.CampaignRoutes(r)
			rr.Put("/character/seeming", handlers.AnyRulesWrite, a.SetSeemingRuling)
			rr.Put("/character/seeming-audience", handlers.AnyRulesWrite, a.SetSeemingAudience)
			rr.Get("/character/action-preview", h.PreviewAction)
			rr.Get("/action", a.GetActionReceipt)
			rr.Get("/character", h.GetCharacter)
		})
		return r
	}
	client, foreign := route(testUserID), route(uuid.New())
	call := func(r http.Handler, method, path, body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(method, "/campaigns/"+f.campaign.String()+path, strings.NewReader(body)))
		return w
	}

	facts := func(id uuid.UUID, distance int, visible, willing bool) {
		f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, id, encodeJSON(t, map[string]any{"profile": "spell-target-v1", "actor_ids": []uuid.UUID{f.actor}, "location_id": f.location(), "hidden": false, "distance_feet": distance, "line_of_sight": visible, "cover": "none", "willing": willing}))
	}
	facts(first, 30, true, true)
	facts(second, 10, true, false)
	facts(third, 10, true, false)
	body := func(id uuid.UUID, name string, height int) srd521.SeemingRecipient {
		return srd521.SeemingRecipient{Recipient: id, Disguise: srd521.DisguiseRuling{Scene: f.location(), Actual: srd521.DisguiseBody{HeightInches: 66, Arrangement: "two-arms-two-legs"}, Apparent: srd521.DisguiseBody{HeightInches: height, Arrangement: "two-arms-two-legs"}, Appearance: name, Build: "same", Observers: []uuid.UUID{watch, watch2}, TouchObservers: []uuid.UUID{watch}}}
	}
	a, b, c := body(first, "Tall merchant", 78), body(second, "Short artisan", 54), body(third, "Masked figure", 66)
	gear := uuid.New()
	f.exec(`INSERT INTO items(id,campaign_id,player_character_id,name,item_type,rarity,equipped,quantity,properties) VALUES($1,$2,$3,'Dagger','weapon','common',false,1,'{"srd521_id":"dagger"}')`, gear, f.campaign, first)
	a.Disguise.TouchObservers = []uuid.UUID{watch2}
	a.Disguise.Gear = []srd521.DisguiseGear{{Item: gear, Appearance: "Walking stick"}}

	d := srd521.SeemingRuling{Scene: f.location(), Recipients: []srd521.SeemingRecipient{a, b, c}}
	author := func(r http.Handler) *httptest.ResponseRecorder {
		return call(r, "PUT", "/character/seeming", encodeJSON(t, map[string]any{"actor_id": f.actor, "ruling": d}))
	}
	if author(foreign).Code < 400 {
		t.Fatal("foreign")
	}
	d.Recipients[0].Disguise.Apparent.HeightInches = 90
	if author(client).Code < 400 {
		t.Fatal("two feet")
	}
	d.Recipients[0] = a
	facts(first, 31, true, true)
	if author(client).Code < 400 {
		t.Fatal("31 feet")
	}
	facts(first, 30, false, true)
	if author(client).Code < 400 {
		t.Fatal("unseen")
	}
	facts(first, 30, true, true)
	d.Recipients[0].Disguise.Apparent.Arrangement = "quadruped"
	if author(client).Code < 400 {
		t.Fatal("limbs")
	}
	d.Recipients[0] = a
	if rec := author(client); rec.Code != 204 {
		t.Fatalf("author %d %s", rec.Code, rec.Body)
	}
	initial := castIntent(srd521.SeemingSpell, 5)
	for _, field := range []string{"verbal", "somatic"} {
		f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,ARRAY['srd521','casting',$2],'false') WHERE id=$1`, f.actor, field)
		if f.previewIntent(initial).Available {
			t.Fatalf("missing %s", field)
		}
		f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,ARRAY['srd521','casting',$2],'true') WHERE id=$1`, f.actor, field)
	}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,ARRAY['srd521','casting','focus'],'false') WHERE id=$1`, f.actor)
	p := f.previewIntent(initial)
	if !p.Available || len(p.Targets) != 3 || p.MaxTargets < 3 {
		t.Fatalf("targets %+v", p)
	}
	req := f.request(p, uuid.Nil)
	req.TargetIDs = []uuid.UUID{first, second, third}
	// A repeated or unoffered target cannot cast or roll.
	badReq := req
	badReq.ActionID = uuid.New()
	badReq.TargetIDs = []uuid.UUID{first, first}
	f.faces.calls = 0
	if _, err := en.ConfirmAction(t.Context(), f.campaign, badReq); err == nil || f.faces.calls != 0 {
		t.Fatal("duplicate target accepted")
	}
	badReq.TargetIDs = []uuid.UUID{unruled}
	if _, err := en.ConfirmAction(t.Context(), f.campaign, badReq); err == nil || f.faces.calls != 0 {
		t.Fatal("unoffered target accepted")
	}
	facts(first, 31, true, true)
	if _, err := en.ConfirmAction(t.Context(), f.campaign, req); !errors.Is(err, engine.ErrActionRefresh) || f.faces.calls != 0 {
		t.Fatalf("stale target %v", err)
	}
	facts(first, 30, true, true)
	p = f.previewIntent(initial)
	req = f.request(p, uuid.Nil)
	req.TargetIDs = []uuid.UUID{first, second, third}
	f.rollsBack(req, []int{1, 20}, actionStages...)
	req, result := f.races(req, 1, 20)
	f.replays(req, result)
	r := receiptAs[srd521.CohortCastReceipt](t, result)
	if r.Seeming == nil || r.After != nil || r.SlotLevel != 5 || f.slotSpent(5) != 1 || r.Seeming.End-r.TimeAfter != 28800 || len(r.Seeming.Digests) != 2 || len(r.Seeming.Saves) != 2 || r.Seeming.Saves[0].Recipient != second || r.Seeming.Saves[0].Saved || r.Seeming.Saves[0].Dice[0].Face != 1 || r.Seeming.Saves[1].Recipient != third || !r.Seeming.Saves[1].Saved || r.Seeming.Saves[1].Dice[0].Face != 20 {
		t.Fatalf("cast %+v", r)
	}
	path := func(id uuid.UUID) string {
		return "/character/action-preview?actor_id=" + id.String() + "&kind=" + srd521.SeemingObserve
	}
	preview := func(id uuid.UUID) *game.ActionPreview {
		rec := call(client, "GET", path(id), "")
		if rec.Code != 200 {
			t.Fatalf("preview %d %s", rec.Code, rec.Body)
		}
		var p game.ActionPreview
		f.must(json.Unmarshal(rec.Body.Bytes(), &p))
		return &p
	}
	view := func(id uuid.UUID) string { return strings.Join(preview(id).Options, " ") }
	if p = preview(watch); p.Available || !strings.Contains(view(watch), "Walking stick") || !strings.Contains(view(watch), a.Disguise.Appearance) || !strings.Contains(view(watch), b.Disguise.Appearance) || strings.Contains(view(watch), c.Disguise.Appearance) || view(unruled) != "" {
		t.Fatalf("witness %s", view(watch))
	}
	term, err := en.PreviewMajorObservation(t.Context(), f.campaign, watch, srd521.SeemingObserve)
	if err != nil || term.Available || strings.Join(term.Options, " ") != view(watch) {
		t.Fatalf("terminal %+v %v", term, err)
	}
	if rec := call(foreign, "GET", path(watch), ""); rec.Code < 400 {
		t.Fatal("foreign observer")
	}

	inspect := func(actor uuid.UUID, kind, entry string) *game.ActionPreview {
		rec := call(client, "GET", "/character/action-preview?actor_id="+actor.String()+"&kind="+kind+"&entry_id="+entry, "")
		if rec.Code != 200 {
			t.Fatalf("inspect %d %s", rec.Code, rec.Body)
		}
		var p game.ActionPreview
		f.must(json.Unmarshal(rec.Body.Bytes(), &p))
		return &p
	}
	study := func(actor, recipient uuid.UUID) *game.ActionPreview {
		return inspect(actor, srd521.AbilityCheck, srd521.SeemingStudyEntry(recipient))
	}
	touch := func(actor, recipient uuid.UUID) *game.ActionPreview {
		return inspect(actor, srd521.SeemingTouch, recipient.String())
	}
	if touch(watch, first).Available || study(watch, third).Available || study(unruled, first).Available {
		t.Fatal("wrong recipient/observer/physical reach")
	}
	sp := study(watch, first)
	term, err = en.PreviewMajorObservation(t.Context(), f.campaign, watch, srd521.SeemingStudyEntry(first))
	if err != nil || !term.Available || term.ExpectedRevision != sp.ExpectedRevision {
		t.Fatalf("study TUI %+v %v", term, err)
	}
	failed := receiptAs[srd521.SeemingInspectionReceipt](t, f.roll(f.request(sp, uuid.Nil), 1))
	if failed.Discerned || failed.Check == nil || failed.Check.DC != nil {
		t.Fatalf("failed inspection %+v", failed)
	}
	sp = study(watch, first)
	sr := f.request(sp, uuid.Nil)
	f.rollsBack(sr, []int{20}, actionStages...)
	sr, result = f.races(sr, 20)
	f.replays(sr, result)
	good := receiptAs[srd521.SeemingInspectionReceipt](t, result)
	if !good.Discerned || good.Recipient != first || good.Cast != r.Seeming.Cast || good.Check == nil || good.Check.DC != nil || !strings.Contains(view(watch), "discern that Tall merchant") || strings.Contains(view(watch), "discern that Short artisan") || strings.Contains(view(watch2), "discern that") {
		t.Fatalf("independent Study %+v %s %s", good, view(watch), view(watch2))
	}
	staleTouch := f.request(touch(watch, second), uuid.Nil)
	audience := srd521.DisguiseAudience{Cast: r.Seeming.Cast, Scene: f.location(), Observers: []uuid.UUID{watch2}, TouchObservers: nil}
	audienceAuthor := func(actor uuid.UUID, client http.Handler) *httptest.ResponseRecorder {
		return call(client, "PUT", "/character/seeming-audience", encodeJSON(t, map[string]any{"actor_id": actor, "ruling": audience}))
	}
	if audienceAuthor(second, foreign).Code < 400 || audienceAuthor(third, client).Code < 400 {
		t.Fatal("foreign or unaffected audience")
	}
	if rec := audienceAuthor(second, client); rec.Code != 204 {
		t.Fatalf("revoke %d %s", rec.Code, rec.Body)
	}
	f.faces.calls = 0
	if _, err := en.ConfirmAction(t.Context(), f.campaign, staleTouch); !errors.Is(err, engine.ErrActionRefresh) || f.faces.calls != 0 {
		t.Fatalf("stale audience %v", err)
	}
	if strings.Contains(view(watch), "Short artisan") || !strings.Contains(view(watch), "discern that Tall merchant") {
		t.Fatal("audience revoke unrelated body")
	}
	audience.Observers = []uuid.UUID{watch, watch2}
	audience.TouchObservers = []uuid.UUID{watch}
	if rec := audienceAuthor(second, client); rec.Code != 204 {
		t.Fatalf("restore %d", rec.Code)
	}
	tr := f.request(touch(watch, second), uuid.Nil)
	f.rollsBack(tr, nil, actionStages...)
	tr, result = f.races(tr)
	f.replays(tr, result)
	touched := receiptAs[srd521.SeemingInspectionReceipt](t, result)
	if !touched.Discerned || touched.Check != nil || touched.Recipient != second || touched.Cast != r.Seeming.Cast || !strings.Contains(touched.OutcomeText, "not solid") || !strings.Contains(view(watch), "discern that Short artisan") || strings.Contains(view(watch2), "discern that") {
		t.Fatalf("contact %+v", touched)
	}
	// A recipient moves independently; refresh its own audience without recast.
	scene := f.location()
	var dest uuid.UUID
	f.must(testPool.QueryRow(t.Context(), `INSERT INTO locations(campaign_id,name,location_type)VALUES($1,'Market','room')RETURNING id`, f.campaign).Scan(&dest))
	f.exec(`UPDATE player_characters SET current_location_id=$2 WHERE id=$1`, first, dest)
	f.exec(`UPDATE player_characters SET current_location_id=$2 WHERE id=$1`, watch, dest)
	if view(watch) != "" {
		t.Fatal("old scene audience")
	}
	audience.Scene = dest
	audience.Observers = []uuid.UUID{watch}
	audience.TouchObservers = nil
	if rec := audienceAuthor(first, client); rec.Code != 204 {
		t.Fatalf("moving audience %d %s", rec.Code, rec.Body)
	}
	if !strings.Contains(view(watch), "discern that Tall merchant") {
		t.Fatal("same cast on independently moved recipient")
	}
	f.exec(`UPDATE player_characters SET current_location_id=$2 WHERE id=$1`, first, scene)
	f.exec(`UPDATE player_characters SET current_location_id=$2 WHERE id=$1`, watch, scene)
	audience.Scene = scene
	audience.Observers = []uuid.UUID{watch, watch2}
	audience.TouchObservers = []uuid.UUID{watch2}
	if rec := audienceAuthor(first, client); rec.Code != 204 {
		t.Fatalf("return audience %d", rec.Code)
	}
	var history string
	f.must(testPool.QueryRow(t.Context(), `SELECT COALESCE(jsonb_agg(to_jsonb(l))::text,'') FROM session_logs l WHERE campaign_id=$1`, f.campaign).Scan(&history))
	if strings.Contains(history, a.Disguise.Appearance) || strings.Contains(history, second.String()) || strings.Contains(history, "Charisma saving throw") || strings.Contains(history, "not solid") || strings.Contains(history, "discern that") {
		t.Fatal("private history")
	}
	var count int
	f.must(testPool.QueryRow(t.Context(), `SELECT count(*) FROM player_characters WHERE campaign_id=$1 AND stats ? 'srd521_seeming_marks'`, f.campaign).Scan(&count))
	if count != 2 {
		t.Fatal("affected count")
	}
	if n := f.number(`SELECT count(*) FROM items WHERE id=$1 AND player_character_id=$2 AND name='Dagger' AND quantity=1 AND NOT equipped`, gear, first); n != 1 {
		t.Fatal("real gear changed")
	}
	// A later higher-slot casting chooses ONLY the willing first creature.
	d.Recipients[0].Disguise.Appearance = "Richer merchant"
	if rec := author(client); rec.Code != 204 {
		t.Fatalf("second ruling %d %s", rec.Code, rec.Body)
	}
	next := f.request(f.cast(srd521.SeemingSpell, 6), uuid.Nil)
	next.TargetIDs = []uuid.UUID{first}
	later := receiptAs[srd521.CohortCastReceipt](t, f.roll(next))
	if later.Seeming == nil || len(later.Seeming.Digests) != 1 || len(later.Seeming.Saves) != 0 || later.Seeming.End-later.TimeAfter != 28800 || f.slotSpent(6) != 1 || !strings.Contains(view(watch), "Richer merchant") || strings.Contains(view(watch), "discern that Richer merchant") || strings.Contains(view(watch), "Tall merchant") || !strings.Contains(view(watch), "Short artisan") {
		t.Fatalf("one selected and latest %+v", later)
	}

	dismiss := func(actor, cast uuid.UUID) *game.ActionPreview {
		return inspect(actor, srd521.SeemingDismiss, cast.String())
	}
	if dismiss(first, later.Seeming.Cast).Available || dismiss(f.actor, uuid.New()).Available {
		t.Fatal("foreign/wrong dismissal")
	}
	// The caster's actual incapacitating condition blocks voluntary dismissal.
	tx, err := testPool.Begin(t.Context())
	f.must(err)
	source := "srd-5.2.1:content/spells/haste"
	_, err = engine.ApplyConditionInstance(t.Context(), tx, f.campaign, f.actor, nil, srd521.ConditionInstance{ID: "seeming-incap", Condition: srd521.ConditionIncapacitated, Source: source}, &cohortDice{face: 3})
	f.must(err)
	f.must(tx.Commit(t.Context()))
	if dismiss(f.actor, later.Seeming.Cast).Available {
		t.Fatal("incapacitated dismissal")
	}
	tx, err = testPool.Begin(t.Context())
	f.must(err)
	_, err = engine.ExpireConditionInstance(t.Context(), tx, f.campaign, f.actor, nil, "seeming-incap", source)
	f.must(err)
	f.must(tx.Commit(t.Context()))
	// Capture a trusted original marker; the completed ending must defeat even
	// accidental reappearance of that marker, not merely hide it for one read.
	var beforeRaw []byte
	f.must(testPool.QueryRow(t.Context(), `SELECT stats->'srd521_seeming_marks' FROM player_characters WHERE id=$1`, first).Scan(&beforeRaw))
	f.spellRuled(f.target)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.act(combat.EncounterDodge, "", uuid.Nil)
	budget := f.encounter().Budget
	clock := f.clock()
	dp := dismiss(f.actor, later.Seeming.Cast)
	if !dp.Available || len(dp.Costs) != 0 {
		t.Fatalf("no-action dismissal %+v", dp)
	}
	dd := f.request(dp, uuid.Nil)
	f.rollsBack(dd, nil, actionStages...)
	dd, result = f.races(dd)
	f.replays(dd, result)
	ended := receiptAs[srd521.SeemingDismissReceipt](t, result)
	if ended.Count != 1 || ended.Cast != later.Seeming.Cast || !reflect.DeepEqual(budget, f.encounter().Budget) || clock != f.clock() || f.slotSpent(6) != 1 || !strings.Contains(view(watch), "discern that Tall merchant") || !strings.Contains(view(watch), "discern that Short artisan") || strings.Contains(view(watch), "Richer merchant") {
		t.Fatalf("specific ending %+v", ended)
	}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_seeming_marks}',$2::jsonb) WHERE id=$1`, first, beforeRaw)
	if strings.Contains(view(watch), "Richer merchant") || dismiss(f.actor, later.Seeming.Cast).Available {
		t.Fatal("ended source returned")
	}
	endFirst := f.request(dismiss(f.actor, r.Seeming.Cast), uuid.Nil)
	ended = receiptAs[srd521.SeemingDismissReceipt](t, f.roll(endFirst))
	if ended.Count != 2 || view(watch) != "" || view(watch2) != "" {
		t.Fatalf("all recipients own cast end %+v", ended)
	}
}
