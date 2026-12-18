//go:build integration

package handlers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	states "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func TestIntegrationPrivateHearingContacts(t *testing.T) {
	ctx := context.Background()
	f := newResourceTable(t, "bard", 5, 16)
	e := f.featureEngine()
	q := states.New(testPool)
	route := func(user uuid.UUID) http.Handler {
		logger := log.New(io.Discard)
		owner := &handlers.CampaignHandlers{Queries: q, Logger: logger}
		ah := &handlers.ActionHandlers{Queries: q, Logger: logger, Engine: e}
		r := chi.NewRouter()
		r.Use(auth.NewNoOpMiddleware(user).Authenticate)
		r.Route("/campaigns/{id}", func(r chi.Router) {
			cr := owner.CampaignRoutes(r)
			cr.Post("/rulings/hearing", handlers.AnyRulesWrite, ah.DeclareHearingContact)
			cr.Delete("/rulings/hearing/{token}", handlers.AnyRulesWrite, ah.RevokeHearingContact)
			cr.Get("/character/hearing-contacts", ah.HearingContacts)
		})
		return r
	}
	owner, foreign := route(testUserID), route(uuid.New())
	base := "/campaigns/" + f.campaign.String()
	call := func(router http.Handler, method, path string, data any) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(data)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(method, base+path, bytes.NewReader(raw)))
		return rec
	}
	var npc, other, npc2 uuid.UUID
	privateName := "Never disclosed creature"
	f.must(testPool.QueryRow(ctx, `INSERT INTO npcs(campaign_id,name,hp,location_id)VALUES($1,$2,20,$3)RETURNING id`, f.campaign, privateName, f.location()).Scan(&npc))
	f.must(testPool.QueryRow(ctx, `INSERT INTO npcs(campaign_id,name,hp,location_id)VALUES($1,'Second secret',20,$2)RETURNING id`, f.campaign, f.location()).Scan(&npc2))
	f.must(testPool.QueryRow(ctx, `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,level,current_location_id)
 SELECT campaign_id,user_id,'Private second listener',stats,hp,max_hp,level,current_location_id FROM player_characters WHERE id=$1 RETURNING id`, f.actor).Scan(&other))
	before := campaignSnapshot(t, f.campaign)
	d, clear := 15, true
	declaration := game.HearingDeclaration{ListenerID: f.actor, LocationID: f.location(), NPCID: npc, DistanceFeet: &d, ClearSoundPath: &clear}
	path := "/character/hearing-contacts?listener_id=" + f.actor.String()
	get := func(actor uuid.UUID) []game.HearingContact {
		rec := call(owner, "GET", "/character/hearing-contacts?listener_id="+actor.String(), nil)
		if rec.Code != 200 {
			t.Fatal(rec.Code, rec.Body.String())
		}
		var out []game.HearingContact
		f.must(json.Unmarshal(rec.Body.Bytes(), &out))
		return out
	}
	post := func(decl game.HearingDeclaration) uuid.UUID {
		rec := call(owner, "POST", "/rulings/hearing", decl)
		if rec.Code != 200 {
			t.Fatal(rec.Code, rec.Body.String())
		}
		var result map[string]uuid.UUID
		f.must(json.Unmarshal(rec.Body.Bytes(), &result))
		return result["token"]
	}
	for _, bad := range []game.HearingDeclaration{
		{ListenerID: f.actor, LocationID: f.location(), NPCID: npc, DistanceFeet: &d},
		{ListenerID: f.actor, LocationID: f.location(), NPCID: npc, DistanceFeet: new(int), ClearSoundPath: new(bool)},
	} {
		if r := call(owner, "POST", "/rulings/hearing", bad); r.Code != 422 {
			t.Fatalf("invalid %+v: %d", bad, r.Code)
		}
	}
	bad := declaration
	outOfRange := 61
	bad.DistanceFeet = &outOfRange
	if r := call(owner, "POST", "/rulings/hearing", bad); r.Code != 422 {
		t.Fatal(r.Code)
	}
	bad = declaration
	bad.NPCID = uuid.New()
	if r := call(owner, "POST", "/rulings/hearing", bad); r.Code != 404 {
		t.Fatal(r.Code)
	}
	bad = declaration
	bad.LocationID = uuid.New()
	if r := call(owner, "POST", "/rulings/hearing", bad); r.Code != 404 {
		t.Fatal(r.Code)
	}
	if r := call(foreign, "POST", "/rulings/hearing", declaration); r.Code != 404 {
		t.Fatal(r.Code)
	}
	if r := call(foreign, "GET", path, nil); r.Code != 404 {
		t.Fatal(r.Code)
	}
	// Inject the only durable write, then retry it. No shared history changes.
	failed := declaration
	failed.NPCID = npc2
	restore := rejectWrite(t, "srd521_hearing_contacts", "INSERT")
	if _, err := e.DeclareHearingContact(ctx, f.campaign, testUserID, failed); err == nil || !strings.Contains(err.Error(), "injected stage failure") {
		restore()
		t.Fatal(err)
	}
	restore()
	if n := f.number("SELECT count(*) FROM srd521_hearing_contacts WHERE campaign_id=$1", f.campaign); n != 0 {
		t.Fatal(n)
	}
	// Competing identical deliveries commit one private row and return the
	// same opaque token, rather than reauthoring the listener's contact.
	var wg sync.WaitGroup
	var tokens [2]uuid.UUID
	var raceErrs [2]error
	for i := range tokens {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			tokens[i], raceErrs[i] = e.DeclareHearingContact(ctx, f.campaign, testUserID, declaration)
		}(i)
	}
	wg.Wait()
	token := uuid.Nil
	for i, err := range raceErrs {
		if err != nil {
			if !errors.Is(err, engine.ErrTurnInProgress) {
				t.Fatal(err)
			}
			continue
		}
		if token != uuid.Nil && token != tokens[i] {
			t.Fatal(tokens)
		}
		token = tokens[i]
	}
	if token == uuid.Nil || token == npc || post(declaration) != token {
		t.Fatalf("race %v %v", tokens, raceErrs)
	}
	if n := f.number("SELECT count(*) FROM srd521_hearing_contacts WHERE campaign_id=$1", f.campaign); n != 1 {
		t.Fatal(n)
	}
	rec := call(owner, "GET", path, nil)
	if rec.Code != 200 || rec.Header().Get("Cache-Control") != "no-store" || strings.Contains(rec.Body.String(), npc.String()) || strings.Contains(rec.Body.String(), privateName) {
		t.Fatal(rec.Code, rec.Body.String())
	}
	contacts := get(f.actor)
	if len(contacts) != 1 || contacts[0].Token != token || contacts[0].DistanceFeet != 15 || len(get(other)) != 0 {
		t.Fatal(contacts)
	}
	terminal, err := e.PreviewHearingContacts(engine.WithActor(ctx, f.actor), f.campaign)
	f.must(err)
	if !reflect.DeepEqual(contacts, terminal) {
		t.Fatalf("terminal %+v browser %+v", terminal, contacts)
	}
	if campaignSnapshot(t, f.campaign) != before || f.number("SELECT count(*) FROM session_logs WHERE campaign_id=$1 AND $2=ANY(npcs_involved)", f.campaign, npc) != 0 {
		t.Fatal("private contact entered shared history")
	}
	// Invalid generic target and opaque contact are independently absent from
	// the ordinary melee target directory: private tokens aren't NPC handles.
	preview := f.previewIntent(game.ActionIntent{Kind: combat.EncounterStart})
	for _, candidate := range preview.Targets {
		if candidate.ID == token || candidate.ID == npc {
			t.Fatal("private identity became general target")
		}
	}
	// Another listener cannot revoke the actor's contact.
	if r := call(owner, "DELETE", "/rulings/hearing/"+token.String()+"?listener_id="+other.String(), nil); r.Code != 404 {
		t.Fatal(r.Code)
	}
	f.exec("UPDATE npcs SET updated_at=clock_timestamp() WHERE id=$1", npc)
	if len(get(f.actor)) != 0 {
		t.Fatal("stale target revision accepted")
	}
	rotated := post(declaration)
	if rotated == token {
		t.Fatal("stale token reused")
	}
	if r := call(owner, "DELETE", "/rulings/hearing/"+token.String()+"?listener_id="+f.actor.String(), nil); r.Code != 404 {
		t.Fatal(r.Code)
	}
	// Explicit Deafened state makes the contact unavailable even if its
	// private hearing fact remains current.
	cond := srd521.Conditions{Instances: []srd521.ConditionInstance{{ID: "deaf-test", Condition: srd521.ConditionDeafened, Source: srd521.SourceID("blindness-deafness")}}}
	raw, _ := json.Marshal(cond)
	f.conditions(string(raw))
	if len(get(f.actor)) != 0 {
		t.Fatal("deaf listener heard")
	}
	f.conditions("{}")
	if r := call(owner, "DELETE", "/rulings/hearing/"+rotated.String()+"?listener_id="+f.actor.String(), nil); r.Code != 204 {
		t.Fatal(r.Code)
	}
	if len(get(f.actor)) != 0 {
		t.Fatal("revoked contact available")
	}
}

func TestIntegrationHearingContactEncounterRevision(t *testing.T) {
	f := newResourceTable(t, "bard", 5, 16)
	ctx := context.Background()
	e := f.featureEngine()
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	enc := f.encounter()
	d := *enc.Space.DistanceFeet
	clear := true
	declaration := game.HearingDeclaration{ListenerID: f.actor, LocationID: f.location(), NPCID: f.target, DistanceFeet: &d, ClearSoundPath: &clear}
	token, err := e.DeclareHearingContact(ctx, f.campaign, testUserID, declaration)
	f.must(err)
	if token == uuid.Nil {
		t.Fatal("contact unavailable")
	}
	targets, err := e.HearingContacts(ctx, f.campaign, testUserID, f.actor)
	f.must(err)
	if len(targets) != 1 {
		t.Fatal(targets)
	}
	// Moving in the actual encounter invalidates source authority before
	// another consumer sees the old token.
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error { next := d + 5; e.Space.DistanceFeet = &next; return nil })
	targets, err = e.HearingContacts(ctx, f.campaign, testUserID, f.actor)
	f.must(err)
	if len(targets) != 0 {
		t.Fatal("old distance retained", targets)
	}
	if _, err = e.DeclareHearingContact(ctx, f.campaign, testUserID, declaration); err == nil {
		t.Fatal("wrong-distance fact accepted")
	}
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.Space.Cover = "total"; return nil })
	next := d + 5
	declaration.DistanceFeet = &next
	if _, err = e.DeclareHearingContact(ctx, f.campaign, testUserID, declaration); err == nil {
		t.Fatal("occluded contact accepted")
	}
}
