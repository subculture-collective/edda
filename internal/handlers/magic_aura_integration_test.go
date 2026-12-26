//go:build integration

package handlers_test

import (
	"encoding/json"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"io"
	"net/http"
	"net/http/httptest"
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

func TestIntegrationMagicAuraAdmissionAndPermanence(t *testing.T) {
	f := newWizardCastTable(t, srd521.MagicAuraSpell)
	en := f.featureEngine()
	spell := srd521.MagicAuraSpell
	f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_target,willing}','true') WHERE id=$1`, f.target)
	var object uuid.UUID
	distance := 5
	objectFacts := map[string]any{"profile": "object-v1", "actor_ids": []uuid.UUID{f.actor}, "location_id": f.location(), "hidden": false, "distance_feet": distance, "line_of_sight": false, "cover": "none", "armor_class": 10, "flammable": false, "attended": false}
	f.must(testPool.QueryRow(t.Context(), `INSERT INTO npcs(campaign_id,name,hp,location_id,properties) VALUES($1,'Rain jar',10,$2,jsonb_build_object('srd521_object',$3::jsonb)) RETURNING id`, f.campaign, f.location(), encodeJSON(t, objectFacts)).Scan(&object))
	f.exec(`UPDATE session_logs SET npcs_involved=array_append(npcs_involved,$2) WHERE campaign_id=$1 AND turn_number=1`, f.campaign, object)
	route := func(user uuid.UUID) http.Handler {
		q := statedb.New(testPool)
		logger := log.New(io.Discard)
		c := &handlers.CampaignHandlers{Queries: q, Logger: logger}
		a := &handlers.ActionHandlers{Queries: q, Engine: en, Logger: logger}
		router := chi.NewRouter()
		router.Use(auth.NewNoOpMiddleware(user).Authenticate)
		router.Route("/campaigns/{id}", func(r chi.Router) {
			c.CampaignRoutes(r).Put("/character/magic-aura-touch", handlers.AnyRulesWrite, a.SetMagicAuraTouch)
		})
		return router
	}
	client, foreign := route(testUserID), route(uuid.New())
	call := func(h http.Handler, target uuid.UUID, kind string, touch bool) *httptest.ResponseRecorder {
		input := encodeJSON(t, map[string]any{"actor_id": f.actor, "ruling": game.MagicAuraTouchInput{Target: target, Kind: kind, Touch: &touch}})
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/campaigns/"+f.campaign.String()+"/character/magic-aura-touch", strings.NewReader(string(input))))
		return rec
	}
	author := func(target uuid.UUID, kind string, touch bool) {
		if rec := call(client, target, kind, touch); rec.Code != 204 {
			t.Fatalf("author %d %s", rec.Code, rec.Body)
		}
	}
	setDay := func(day int) {
		f.exec(`INSERT INTO campaign_time(campaign_id,day,hour,minute,second) VALUES($1,$2,8,0,0)
 ON CONFLICT(campaign_id) DO UPDATE SET day=EXCLUDED.day,hour=8,minute=0,second=0`, f.campaign, day)
	}
	read := func(target uuid.UUID) srd521.MagicAura {
		var raw []byte
		f.must(testPool.QueryRow(t.Context(), `SELECT properties#>ARRAY[$2::text,$3::text] FROM npcs WHERE id=$1`, target, game.MagicAuraKey, f.actor.String()).Scan(&raw))
		var a srd521.MagicAura
		if err := json.Unmarshal(raw, &a); err != nil {
			t.Fatalf("bad state %q: %v", raw, err)
		}
		return a
	}
	setDay(1)
	if rec := call(foreign, f.target, "creature", true); rec.Code < 400 {
		t.Fatal("foreign touch author")
	}
	author(f.target, "creature", false)
	f.refused(castIntent(spell, 2), "Choose what the creature or the object that you touch should seem to be")
	author(f.target, "creature", true)
	f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_target,willing}','false') WHERE id=$1`, f.target)
	f.refused(castIntent(spell, 2), "Choose what the creature or the object that you touch should seem to be")
	f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_target,willing}','true') WHERE id=$1`, f.target)
	p := f.cast(spell, 2)
	before := campaignSnapshot(t, f.campaign)
	if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != f.target || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview %+v", p)
	}
	req := f.request(p, f.target)
	f.rollsBack(req, nil, append(slicesCloneStages(), [2]string{"npcs", "UPDATE"})...)
	req, result := f.races(req)
	f.replays(req, result)
	r := receiptAs[srd521.CohortCastReceipt](t, result)
	first := read(f.target)
	if !first.Live(f.clock()) || first.Live(f.clock()+86400) || first.Mode != "mask" || first.Days != 1 || first.Cast != req.ActionID.String() || r.SlotsBefore-r.SlotsAfter != 1 || r.After != nil {
		t.Fatalf("creature aura %+v, %+v", first, r)
	}
	f.roll(f.request(f.cast(spell, 2), f.target))
	if read(f.target).Days != 1 {
		t.Fatal("same-day casts advanced the streak")
	}
	setDay(2)
	author(f.target, "creature", true)
	if p := f.cast(spell, 2); !p.Available || !strings.Contains(strings.Join(p.Options, " "), "has expired") {
		t.Fatalf("24h expiry preview %+v", p)
	}
	setDay(3)
	author(f.target, "creature", true)
	f.roll(f.request(f.cast(spell, 2), f.target))
	if read(f.target).Days != 1 {
		t.Fatal("skipping a day preserved the streak")
	}
	setDay(4)
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.LongRest}), uuid.Nil))
	author(object, "object", true)
	f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_object,attended}','true') WHERE id=$1`, object)
	f.refused(castIntent(spell, 2), "Choose what the creature or the object that you touch should seem to be")
	f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_object,attended}','false') WHERE id=$1`, object)
	f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_object,distance_feet}','6') WHERE id=$1`, object)
	f.refused(castIntent(spell, 2), "Choose what the creature or the object that you touch should seem to be")
	f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_object,distance_feet}','5') WHERE id=$1`, object)
	objectEntry := spell + ":" + srd521.FalseAuraMagical
	for i := 1; i <= 30; i++ {
		// Regain slots by the established completed Long Rest action, never by
		// an invented reset or uncharged daily cast.
		if i > 1 {
			setDay(i + 3)
			rest := f.previewIntent(game.ActionIntent{Kind: srd521.LongRest})
			f.roll(f.request(rest, uuid.Nil))
		}
		author(object, "object", true)
		p = f.cast(objectEntry, 2)
		r = receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(p, object)))
		a := read(object)
		if r.SlotsBefore-r.SlotsAfter != 1 || a.Mode != "false-aura" || a.Days != i || a.Permanent != (i == 30) || !a.Live(f.clock()) {
			t.Fatalf("object day %d: %+v, %+v", i, a, r)
		}
	}
	// A different caster studies the apparent object with the established spell.
	observerBuild, err := srd521.SupportedBuildForConcept("Human Cleric", "Acolyte")
	f.must(err)
	observerStats, err := observerBuild.Stats()
	f.must(err)
	var observer uuid.UUID
	f.must(testPool.QueryRow(t.Context(), `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,level,status,abilities,current_location_id) VALUES($1,$2,'Observer',$3,10,10,1,'active','[]',$4) RETURNING id`, f.campaign, testUserID, observerStats, f.location()).Scan(&observer))
	facts := map[string]any{"profile": "detect-magic-v1", "bearer": "object", "actor_ids": []uuid.UUID{observer}, "location_id": f.location(), "hidden": false, "distance_feet": 30, "visible": true, "barrier": "none", "origin": "none", "school": ""}
	updateFacts := func() {
		f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_magic}',$2::jsonb) WHERE id=$1`, object, encodeJSON(t, facts))
	}
	updateFacts()
	observe := func(kind, entry string, target uuid.UUID, want string) *srd521.DetectMagicReceipt {
		c, pc, err := game.ReadActionSnapshot(t.Context(), testPool, f.campaign, observer, testUserID, false)
		f.must(err)
		p, err := game.PrepareStoredAction(t.Context(), testPool, c, pc, game.ActionIntent{Kind: kind, EntryID: entry, ActorID: observer}, false)
		f.must(err)
		if want != "" {
			if p.Preview.Available || !strings.Contains(p.Preview.Reason, want) {
				t.Fatalf("observe refusal %+v", p.Preview)
			}
			return nil
		}
		if !p.Preview.Available {
			t.Fatalf("observe preview %+v", p.Preview)
		}
		receipt, err := en.ConfirmAction(t.Context(), f.campaign, engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: p.Preview.ExpectedRevision, Intent: p.Preview.Intent, TargetID: target})
		f.must(err)
		r := receiptAs[srd521.DetectMagicReceipt](t, receipt)
		return &r
	}
	r1 := observe(srd521.SpellCast, srd521.DetectMagicID, observer, "")
	if !r1.Presence {
		t.Fatalf("appears nonmagical after adding aura: %+v", r1)
	}
	study := func(want string) *srd521.DetectMagicReceipt {
		return observe(srd521.DetectMagicStudy, "", uuid.Nil, want)
	}
	if visible := study("").Auras; len(visible) != 1 || visible[0].SubjectID != object.String() || visible[0].Origin != "other" || visible[0].School != "" {
		t.Fatalf("false presence %+v", visible)
	}
	facts["distance_feet"] = 31
	updateFacts()
	study("No magic the GM has recorded")
	facts["distance_feet"] = 30
	facts["barrier"] = "lead-thin-sheet"
	updateFacts()
	study("No magic the GM has recorded")
	facts["barrier"] = "none"
	facts["visible"] = false
	updateFacts()
	if hidden := study("").Auras; len(hidden) != 0 {
		t.Fatalf("invisible aura found %+v", hidden)
	}
	facts["visible"] = true
	facts["origin"], facts["school"] = "spell", "evocation"
	updateFacts()
	author(object, "object", true)
	for _, choice := range []string{srd521.FalseAuraNonmagical, "appear-transmutation"} {
		p = f.cast(spell+":"+choice, 2)
		if !p.Available {
			t.Fatalf("option %s unavailable %+v", choice, p)
		}
		req := f.request(p, object)
		f.rollsBack(req, nil, [2]string{"npcs", "UPDATE"})
		req, result := f.races(req)
		f.replays(req, result)
		if choice == srd521.FalseAuraNonmagical {
			study("No magic the GM has recorded")
			continue
		}
		if visible := study("").Auras; len(visible) != 1 || visible[0].School != "transmutation" {
			t.Fatalf("school overlay %+v", visible)
		}
	}
	var original string
	f.must(testPool.QueryRow(t.Context(), `SELECT properties#>>'{srd521_magic,school}' FROM npcs WHERE id=$1`, object).Scan(&original))
	if original != "evocation" {
		t.Fatalf("rewrote true object metadata: %s", original)
	}
	setDay(90)
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.LongRest}), uuid.Nil))
	if a := read(object); !a.Permanent || a.ExpiresAt != 0 || !a.Live(f.clock()) {
		t.Fatalf("permanent aura expired %+v", a)
	}
	author(object, "object", true)
	if p := f.cast(objectEntry, 2); !p.Available || !strings.Contains(strings.Join(p.Options, " "), "lasts until dispelled") {
		t.Fatalf("permanent preview %+v", p)
	}

	if a := read(f.target); a.Permanent || a.Live(f.clock()) {
		t.Fatalf("other target inherited permanence %+v", a)
	}
}

func slicesCloneStages() [][2]string { return append([][2]string{}, actionStages...) }
