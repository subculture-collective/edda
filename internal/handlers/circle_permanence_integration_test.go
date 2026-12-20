//go:build integration

package handlers_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestIntegrationTeleportCirclePermanence1423(t *testing.T) {
	ctx := t.Context()
	f := newSorcererTable(t, 9)
	f.entitleCasting([]string{srd521.TeleportCircleSpell}, nil)
	en := f.featureEngine()
	q := statedb.New(testPool)
	logger := log.New(io.Discard)
	action := &handlers.ActionHandlers{Engine: en, Queries: q, Logger: logger}
	owner := &handlers.CampaignHandlers{Queries: q, Logger: logger}
	router := chi.NewRouter()
	const secret = "isolated-test-circle-1423"
	router.Use(auth.NewJWTMiddleware(secret, q, nil).Authenticate)
	router.Route("/campaigns/{id}", func(r chi.Router) {
		routes := owner.CampaignRoutes(r)
		routes.Post("/character/teleportation-circle/floors", handlers.AnyRulesWrite, action.RegisterCircleFloor)
		routes.Get("/character/teleportation-circle/floors", action.GetCircleAuthoring)
		routes.Put("/character/teleportation-circle", handlers.AnyRulesWrite, action.SetCircleTeleport)
	})
	token, err := auth.GenerateToken(testUserID, secret, time.Hour)
	f.must(err)
	foreign, err := auth.GenerateToken(uuid.New(), secret, time.Hour)
	f.must(err)
	call := func(m, path string, payload any, bearer string) *httptest.ResponseRecorder {
		t.Helper()
		body, err := json.Marshal(payload)
		f.must(err)
		req := httptest.NewRequest(m, "/campaigns/"+f.campaign.String()+"/character/teleportation-circle"+path, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	authoring := func(actor uuid.UUID) game.CircleAuthoringView {
		t.Helper()
		rec := call(http.MethodGet, "/floors?actor_id="+actor.String(), nil, token)
		if rec.Code != http.StatusOK {
			t.Fatalf("authoring view %d %s", rec.Code, rec.Body)
		}
		if strings.Contains(rec.Body.String(), "private sigil") || strings.Contains(rec.Body.String(), "old north private") || strings.Contains(rec.Body.String(), "old south private") {
			t.Fatal("Circle GET exposed a raw sigil")
		}
		var view game.CircleAuthoringView
		f.must(json.Unmarshal(rec.Body.Bytes(), &view))
		if view.Actor != actor || view.Revision.IsZero() || view.Destinations == nil {
			t.Fatalf("authoring identity: %+v", view)
		}
		return view
	}
	revision := func() time.Time { return authoring(f.actor).Revision }
	scene := f.location()
	register := func(x int, preexisting string, bearer string, want int) srd521.CircleFloor {
		t.Helper()
		y, z := 0, 0
		rule := srd521.CircleFloorDeclaration{Scene: scene, Plane: "material", Center: []*int{&x, &y, &z}, Solid: true, Radius: 5, ExistingSigil: preexisting}
		rec := call(http.MethodPost, "/floors", map[string]any{"actor_id": f.actor, "actor_revision": revision(), "floor": rule}, bearer)
		if rec.Code != want {
			t.Fatalf("register %d %s", rec.Code, rec.Body)
		}
		var floor srd521.CircleFloor
		if want == 201 {
			f.must(json.Unmarshal(rec.Body.Bytes(), &floor))
		}
		return floor
	}
	// The clock fallback used by legacy preview may never begin a permanent ledger.
	f.exec("DELETE FROM campaign_time WHERE campaign_id=$1", f.campaign)
	register(0, "", token, http.StatusUnprocessableEntity)
	clock := func(day, h, m, s int) {
		f.exec(`INSERT INTO campaign_time(campaign_id,day,hour,minute,second) VALUES($1,$2,$3,$4,$5)
     ON CONFLICT(campaign_id) DO UPDATE SET day=EXCLUDED.day,hour=EXCLUDED.hour,minute=EXCLUDED.minute,second=EXCLUDED.second`, f.campaign, day, h, m, s)
	}
	clock(1, 8, 0, 0)
	register(0, "", foreign, http.StatusNotFound)
	floor := register(0, "", token, 201)
	register(0, "forged early sigil", token, http.StatusConflict)
	other := register(18, "deep vault private sigil", token, 201)
	drift := register(1, "", token, 201)
	place := func(r srd521.CircleRuling, want int) {
		t.Helper()
		rec := call(http.MethodPut, "", map[string]any{"actor_id": f.actor, "ruling": r}, token)
		if rec.Code != want {
			t.Fatalf("rule %d %s", rec.Code, rec.Body)
		}
	}
	// Legacy known sigils remain usable but cannot become permanent-ledger records.
	var a, b uuid.UUID
	f.must(testPool.QueryRow(ctx, "INSERT INTO locations(campaign_id,name) VALUES($1,'Old North') RETURNING id", f.campaign).Scan(&a))
	f.must(testPool.QueryRow(ctx, "INSERT INTO locations(campaign_id,name) VALUES($1,'Old South') RETURNING id", f.campaign).Scan(&b))
	place(srd521.CircleRuling{Initial: []srd521.CircleSigil{{Location: a, Sequence: "old north private", Permanent: true, Plane: "material"}, {Location: b, Sequence: "old south private", Permanent: true, Plane: "material"}}, Observed: &srd521.CircleSigil{WorldID: other.ID}}, 204)
	if got := authoring(f.actor).Destinations; !slices.Equal(got, []game.CircleDestinationView{{ID: a, Label: "Old North"}, {ID: b, Label: "Old South"}}) {
		t.Fatalf("known legacy only before registered Study: %+v", got)
	}
	study := castIntent(srd521.TeleportCircleSpell+":"+srd521.TeleportCircleStudy, 0)
	studied := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.previewIntent(study), f.actor)))
	if !strings.Contains(studied.Reason, other.Sigil) || studied.SlotsAfter != studied.SlotsBefore {
		t.Fatalf("registered Study: %+v", studied)
	}
	cast := castIntent(srd521.TeleportCircleSpell, 5)
	attestation := func(at, dest uuid.UUID) srd521.CircleRuling {
		r := srd521.CircleRuling{Placement: &srd521.CirclePlacement{FloorID: at, Scene: scene, Plane: "material", Distance: 10, Radius: 5, Ground: true, Destination: dest}}
		if at != uuid.Nil {
			rev := revision()
			r.Placement.ActorRevision = &rev
		}
		return r
	}
	progress := func(id uuid.UUID) game.CircleProgress {
		t.Helper()
		p, err := game.ReadCircleProgress(ctx, testPool, f.campaign, id, f.actor)
		f.must(err)
		return p
	}
	finish := func(at, dest uuid.UUID, probe bool) {
		t.Helper()
		var ink uuid.UUID
		f.must(testPool.QueryRow(ctx, `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties)
    VALUES($1,$2,'rare inks','misc','common',1,'{"srd521_id":"rare-inks","value_gp":50}'::jsonb) RETURNING id`, f.campaign, f.actor).Scan(&ink))
		place(attestation(at, dest), 204)
		p := f.previewIntent(cast)
		if !p.Available {
			t.Fatalf("prepare cast: %+v", p)
		}
		req := f.request(p, f.actor)
		before := progress(at)
		if probe {
			f.rollsBack(req, nil, [2]string{"srd521_circle_paid_days", "INSERT"}, [2]string{"srd521_circle_floors", "UPDATE"}, [2]string{"session_logs", "INSERT"})
			if progress(at) != before || f.number("SELECT quantity FROM items WHERE id=$1", ink) != 1 {
				t.Fatal("rolled-back cast changed ink or permanence")
			}
			req, res := f.races(req)
			f.replays(req, res)
			r := receiptAs[srd521.CohortCastReceipt](t, res)
			if !strings.Contains(r.Reason, "permanent circle") {
				t.Fatalf("no promotion receipt: %+v", r)
			}
		} else {
			r := receiptAs[srd521.CohortCastReceipt](t, f.roll(req))
			if r.SlotsBefore-r.SlotsAfter != 1 || r.TimeAfter-r.TimeBefore != 60 {
				t.Fatalf("not paid: %+v", r)
			}
		}
		if f.number("SELECT quantity FROM items WHERE id=$1", ink) != 0 {
			t.Fatal("ink not consumed")
		}
	}
	// The real source will not manufacture an unpaid cast or honor stale/foreign floor facts.
	bad := attestation(floor.ID, other.ID)
	bad.Placement.ActorRevision = &time.Time{}
	place(bad, http.StatusConflict)
	bad = attestation(drift.ID, other.ID)
	bad.Placement.Plane = "astral"
	place(bad, http.StatusUnprocessableEntity)
	place(attestation(floor.ID, other.ID), 204)
	f.refused(cast, "50+ GP")
	if progress(floor.ID).Streak != 0 {
		t.Fatal("unpaid/failed cast counted")
	}
	finish(uuid.Nil, a, false)
	if progress(floor.ID).Streak != 0 {
		t.Fatal("legacy portal counted")
	}
	rest := func(day int) {
		clock(day, 8, 0, 0)
		f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.LongRest}), uuid.Nil))
	}
	rest(2)
	clock(2, 23, 59, 30)
	finish(floor.ID, a, false)
	if p := progress(floor.ID); p.Streak != 1 || p.Day != 2 {
		t.Fatalf("midnight completion: %+v", p)
	}
	rest(3)
	finish(floor.ID, other.ID, false)
	if p := progress(floor.ID); p.Streak != 1 {
		t.Fatalf("same day advanced: %+v", p)
	}
	rest(5)
	finish(drift.ID, other.ID, false)
	if p := progress(floor.ID); p.Streak != 1 || p.Day != 2 {
		t.Fatalf("different floor touched original: %+v", p)
	}
	for count := 1; count <= 365; count++ {
		rest(5 + count)
		finish(floor.ID, other.ID, count == 365)
		if p := progress(floor.ID); p.Streak != count {
			t.Fatalf("count %d: %+v", count, p)
		}
		var permanent bool
		f.must(testPool.QueryRow(ctx, "SELECT sigil IS NOT NULL FROM srd521_circle_floors WHERE id=$1", floor.ID).Scan(&permanent))
		if permanent != (count == 365) {
			t.Fatalf("permanence at %d: %v", count, permanent)
		}
	}
	issued, err := game.ReadCircleFloor(ctx, testPool, f.campaign, floor.ID, false)
	f.must(err)
	if issued == nil || issued.Sigil == "" || issued.Provenance != "consecutive-paid-casts" {
		t.Fatalf("world sigil %+v", issued)
	}
	place(srd521.CircleRuling{Observed: &srd521.CircleSigil{WorldID: floor.ID}}, 204)
	learned := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.previewIntent(study), f.actor)))
	if !strings.Contains(learned.Reason, issued.Sigil) || learned.SlotsAfter != learned.SlotsBefore {
		t.Fatalf("earned Study %+v", learned)
	}
	rest(371)
	finish(drift.ID, floor.ID, false)
	var raw []byte
	f.must(testPool.QueryRow(ctx, "SELECT stats FROM player_characters WHERE id=$1", f.actor).Scan(&raw))
	state, ok := game.ReadCircleState(raw)
	if !ok || state.Portal == nil || state.Portal.Destination != floor.ID || state.Portal.Ends-state.Portal.At != 6 {
		t.Fatalf("earned sigil did not open native portal: %+v", state)
	}
	var newer uuid.UUID
	// An explicitly requested older owner character keeps its own learned
	// addresses; the owner's newer character starts with none.
	f.must(testPool.QueryRow(ctx, `INSERT INTO player_characters(campaign_id,user_id,name,stats,level,hp,max_hp,experience,current_location_id,status)
      SELECT campaign_id,user_id,'Newer caster',stats-$2::text,level,hp,max_hp,experience,current_location_id,status
      FROM player_characters WHERE id=$1 RETURNING id`, f.actor, srd521.TeleportCircleKey).Scan(&newer))
	if got := authoring(newer).Destinations; len(got) != 0 {
		t.Fatalf("newer caster learned older knowledge: %+v", got)
	}
	own := authoring(f.actor).Destinations
	if len(own) != 4 || own[0].ID != a || own[1].ID != b || own[2].ID != other.ID || own[3].ID != floor.ID {
		t.Fatalf("older caster's exact legacy/registered addresses: %+v", own)
	}
	if rec := call(http.MethodGet, "/floors?actor_id="+f.actor.String(), nil, foreign); rec.Code != http.StatusNotFound {
		t.Fatalf("foreign Circle authoring became available: %d", rec.Code)
	}
	for _, value := range []string{floor.ID.String(), other.Sigil, issued.Sigil} {
		if f.number(`SELECT count(*) FROM session_logs WHERE campaign_id=$1 AND (coalesce(llm_response,'')||coalesce(tool_calls::text,'')) LIKE $2`, f.campaign, fmt.Sprintf("%%%s%%", value)) != 0 {
			t.Fatal("private Circle identity disclosed in shared history")
		}
	}
}
