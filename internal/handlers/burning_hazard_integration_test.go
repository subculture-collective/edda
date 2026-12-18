//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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
)

func burningTable(t *testing.T) (*featureTable, uuid.UUID, uuid.UUID, uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	f := newResourceTable(t, "paladin", 5, 16)
	f.entitlePaladinCasting(srd521.SearingSmiteSpell, srd521.CureWoundsSpell)
	f.wolfFoe()
	f.spellRuled(f.target)
	circle := newCircleEnv(t, "Burning object caster template")
	var caster uuid.UUID
	f.must(testPool.QueryRow(ctx, `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,experience,level,status,abilities,current_location_id)SELECT $2,user_id,'Object caster',stats,hp,max_hp,experience,level,status,abilities,$3 FROM player_characters WHERE id=$1 RETURNING id`, circle.mira, f.campaign, f.location()).Scan(&caster))
	cast := *circle
	cast.campaign = f.campaign
	cast.location = f.location()
	cast.mira = caster
	cast.bram = f.actor
	cast.known = []uuid.UUID{f.target}
	fire := cast.object("Visible dry crate", 5, true, false)
	hidden := cast.object("Hidden fire", 5, true, false)
	unlit := cast.object("Unlit crate", 5, true, false)
	for _, id := range []uuid.UUID{fire, hidden, unlit} {
		f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_object,actor_ids}',$2::jsonb) WHERE id=$1`, id, encodeJSON(t, []uuid.UUID{caster, f.actor}))
	}
	cast.dice.face = 8
	cast.cast(srd521.FireBoltSpell, 0, fire)
	cast.cast(srd521.FireBoltSpell, 0, hidden)
	if !cast.isBurning(fire) || !cast.isBurning(hidden) || cast.isBurning(unlit) {
		t.Fatal("real ignition owner missing")
	}
	f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_object,hidden}','true'::jsonb) WHERE id=$1`, hidden)
	// An otherwise known object with a forged marker pointing to another
	// object's real completed ignition must not qualify.
	f.exec(`UPDATE npcs fake SET properties=jsonb_set(fake.properties,'{srd521_burning}',source.properties->'srd521_burning') FROM npcs source WHERE fake.id=$1 AND source.id=$2`, unlit, fire)
	// The temporary source caster is not the selected character; the
	// actual current character HTTP response should now be the Paladin.
	f.exec(`UPDATE player_characters SET created_at=clock_timestamp() WHERE id=$1`, f.actor)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	return f, fire, hidden, unlit
}
func burningState(t *testing.T, f *featureTable) *game.BurningHazard {
	var stats []byte
	f.must(testPool.QueryRow(context.Background(), `SELECT stats FROM player_characters WHERE id=$1`, f.actor).Scan(&stats))
	r, err := game.ReadBurningHazard(stats)
	f.must(err)
	return r
}
func burningTicks(t *testing.T, r *engine.TurnResult) []srd521.BurningTickReceipt {
	var p struct {
		Ticks []srd521.BurningTickReceipt `json:"burning_ticks"`
	}
	if err := json.Unmarshal(r.AppliedToolCalls[0].Result, &p); err != nil {
		t.Fatal(err)
	}
	return p.Ticks
}
func burningRuling(t *testing.T, f *featureTable, id uuid.UUID, ground bool) *game.BurningHazard {
	t.Helper()
	ctx := context.Background()
	e := f.featureEngine()
	scene, err := e.RulingScene(ctx, f.campaign, testUserID, f.actor)
	f.must(err)
	yes := true
	var contact *bool
	if id != uuid.Nil {
		contact = &yes
	}
	d := game.BurningContactDeclaration{Actor: f.actor, Location: *scene.Location, Revision: scene.BurningRevision, Object: id, Contact: contact, Ground: &ground}
	if _, err = e.DeclareBurningContact(ctx, f.campaign, uuid.New(), d); err == nil {
		t.Fatal("foreign Burning ruling")
	}
	r, err := e.DeclareBurningContact(ctx, f.campaign, testUserID, d)
	f.must(err)
	if _, err = e.DeclareBurningContact(ctx, f.campaign, testUserID, d); err == nil {
		t.Fatal("stale Burning ruling")
	}
	return r
}
func TestIntegrationBurningHazard(t *testing.T) {
	ctx := context.Background()
	f, object, hidden, unlit := burningTable(t)
	e := f.featureEngine()
	p := func() *game.ActionPreview {
		return f.previewIntent(game.ActionIntent{Kind: combat.EncounterExtinguish})
	}
	if p().Available {
		t.Fatal("no creature hazard")
	}
	scene, err := e.RulingScene(ctx, f.campaign, testUserID, f.actor)
	f.must(err)
	if len(scene.BurningObjects) != 1 || scene.BurningObjects[0].ID != object || scene.BurningRevision == "" || !scene.BurningGroundAvailable {
		t.Fatalf("known burning source: %+v", scene)
	}
	before := campaignSnapshot(t, f.campaign)
	yes := true
	for _, bad := range []uuid.UUID{hidden, unlit, uuid.New()} {
		_, err = e.DeclareBurningContact(ctx, f.campaign, testUserID, game.BurningContactDeclaration{Actor: f.actor, Location: *scene.Location, Revision: scene.BurningRevision, Object: bad, Contact: &yes, Ground: &yes})
		if !errors.Is(err, engine.ErrRulingNotFound) {
			t.Fatal("bad source", err)
		}
	}
	if campaignSnapshot(t, f.campaign) != before {
		t.Fatal("invalid declaration mutated state")
	}
	hp := f.number(`SELECT hp FROM player_characters WHERE id=$1`, f.actor)
	// An actual object fact changed after preview, so the old ruling
	// cannot approve contact against a stale source snapshot.
	f.exec(`UPDATE npcs SET name='Renamed visible crate',updated_at=clock_timestamp() WHERE id=$1`, object)
	if _, err = e.DeclareBurningContact(ctx, f.campaign, testUserID, game.BurningContactDeclaration{Actor: f.actor, Location: *scene.Location, Revision: scene.BurningRevision, Object: object, Contact: &yes, Ground: &yes}); err == nil {
		t.Fatal("stale source accepted")
	}
	fire := burningRuling(t, f, object, true)
	if body := f.characterBody(); strings.Contains(body, "srd521_burning_hazard") || strings.Contains(body, object.String()) {
		t.Fatal("source record disclosed to generic character response")
	}
	if fire.OriginObject != object || fire.OriginCast == uuid.Nil || fire.LastTick != nil || f.number(`SELECT hp FROM player_characters WHERE id=$1`, f.actor) != hp {
		t.Fatal("declaration rolled mid-turn", fire)
	}
	if !p().Available {
		t.Fatalf("extinguish preview %+v", p())
	}
	// Changing position invalidates the grounded roll ruling, not the fire.
	stale := f.request(p(), uuid.Nil)
	f.act(combat.EncounterMove, "", uuid.Nil)
	if p().Available {
		t.Fatal("stale ground accepted")
	}
	if _, err = e.ConfirmAction(ctx, f.campaign, stale); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatal("stale ground confirm", err)
	}
	refreshed := burningRuling(t, f, uuid.Nil, true)
	if refreshed.ID != fire.ID {
		t.Fatal("ground ruling ignited new fire")
	}
	preview := p()
	if !preview.Available || len(preview.Costs) != 1 || preview.Costs[0].ResourceID != "action" || preview.Costs[0].Amount != 1 {
		t.Fatal(preview)
	}
	term, err := e.PreviewExtinguish(engine.WithActor(ctx, f.actor), f.campaign)
	f.must(err)
	if term.ExpectedRevision != preview.ExpectedRevision {
		t.Fatal("TUI revision mismatch")
	}
	req := f.request(preview, uuid.Nil)
	f.rollsBack(req, nil, [2]string{"session_logs", "INSERT"}, [2]string{"player_characters", "UPDATE"})
	req, result := f.races(req)
	f.replays(req, result)
	if burningState(t, f) != nil || f.encounter().Budget.Action || !f.playerActor().IsProne() || !f.encounter().Budget.BonusAction || !strings.Contains(result.Narrative, "extinguishing") {
		t.Fatal("true action Prone extinguish", result)
	}
	if !strings.Contains(f.characterBody(), "prone") || strings.Contains(f.characterBody(), "srd521_burning_hazard") {
		t.Fatal("condition or privacy")
	}
	// No damage at the next start after actually extinguishing.
	var stillBurning bool
	f.must(testPool.QueryRow(ctx, `SELECT properties ? 'srd521_burning' FROM npcs WHERE id=$1`, object).Scan(&stillBurning))
	if !stillBurning {
		t.Fatal("rolling self removed independent object fire")
	}
	f.act(combat.EncounterStand, "", uuid.Nil)
	end := f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	if len(burningTicks(t, end)) != 0 || f.number(`SELECT hp FROM player_characters WHERE id=$1`, f.actor) != hp {
		t.Fatal("extinguished hazard ticked")
	}
}
func TestIntegrationBurningAndIndependentSearing(t *testing.T) {
	f, object, _, _ := burningTable(t)
	f.act(combat.EncounterUnarmed, "damage", f.target, 15)
	smite := f.request(f.cast(srd521.SearingSmiteSpell, 1), f.target)
	f.roll(smite, 2)
	if len(f.encounter().TurnEffectsOn(f.target)) != 1 {
		t.Fatal("real independent spell fire missing")
	}
	fire := burningRuling(t, f, object, false)
	hp := f.number(`SELECT hp FROM player_characters WHERE id=$1`, f.actor)
	p := f.previewIntent(game.ActionIntent{Kind: combat.EncounterExtinguish})
	if p.Available {
		t.Fatal("unruled ground and spent action")
	}
	end := f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil)
	// Searing d6, foe Con save fail, foe miss, own Burning d4.
	f.rollsBack(end, []int{3, 1, 1, 4}, [2]string{"session_logs", "INSERT"})
	req, result := f.races(end, 3, 1, 1, 4)
	f.replays(req, result)
	ticks := burningTicks(t, result)
	if len(ticks) != 1 || ticks[0].ID != fire.ID.String() || ticks[0].Damage != 4 || ticks[0].HPBefore != hp || ticks[0].HPAfter != hp-4 || ticks[0].Die != 4 {
		t.Fatalf("actual turn-start tick %+v", ticks)
	}
	if len(payloadOf(t, result).Saves) != 1 || payloadOf(t, result).Saves[0].Spell != srd521.SearingSmiteSpell || len(f.encounter().TurnEffectsOn(f.target)) != 1 {
		t.Fatal("independent spell fire lost")
	}
	hazard := burningState(t, f)
	if hazard == nil || hazard.LastTick == nil || *hazard.LastTick != ticks[0].Turn {
		t.Fatal("turn receipt not stored")
	}
	// Own ordinary action does not repeat turn damage.
	notTick := f.act(combat.EncounterMove, "", uuid.Nil)
	if len(burningTicks(t, notTick)) != 0 {
		t.Fatal("duplicate tick on ordinary action")
	}
	next := f.act(combat.EncounterEndTurn, "", uuid.Nil, 2, 1, 1, 1)
	again := burningTicks(t, next)
	if len(again) != 1 || again[0].ID != fire.ID.String() || again[0].Die != 1 || again[0].Damage != 1 || again[0].Turn == ticks[0].Turn {
		t.Fatal("second own turn minimum tick", again)
	}
	burningRuling(t, f, uuid.Nil, true)
	extinguished := f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterExtinguish}), uuid.Nil))
	if len(burningTicks(t, extinguished)) != 0 || burningState(t, f) != nil || len(f.encounter().TurnEffectsOn(f.target)) != 1 {
		t.Fatal("extinguish removed independent spell or repeated damage")
	}
	f.act(combat.EncounterStand, "", uuid.Nil)
	after := f.act(combat.EncounterEndTurn, "", uuid.Nil, 2, 20, 1)
	if len(burningTicks(t, after)) != 0 || len(payloadOf(t, after).Saves) != 1 || !payloadOf(t, after).Saves[0].Success {
		t.Fatal("independent fire not resolved on next turn")
	}
	if strings.Contains(fmt.Sprint(after.AppliedToolCalls), object.String()) {
		t.Fatal("source object leaked")
	}

}

func TestIntegrationBurningHazardHTTP(t *testing.T) {
	f, object, hidden, _ := burningTable(t)
	e := f.featureEngine()
	queries := statedb.New(testPool)
	logger := log.New(io.Discard)
	router := func(user uuid.UUID) http.Handler {
		r := chi.NewRouter()
		r.Use(auth.NewNoOpMiddleware(user).Authenticate)
		owner := &handlers.CampaignHandlers{Queries: queries, Logger: logger}
		a := &handlers.ActionHandlers{Queries: queries, Logger: logger, Engine: e}
		c := &handlers.CharacterHandlers{Queries: queries, Logger: logger, Pool: testPool}
		r.Route("/campaigns/{id}", func(r chi.Router) {
			x := owner.CampaignRoutes(r)
			x.Get("/rulings/scene", a.RulingScene)
			x.Post("/rulings/burning-contact", handlers.AnyRulesWrite, a.DeclareBurningContact)
			x.Get("/character/action-preview", c.PreviewAction)
			x.Post("/action/confirm", handlers.AnyRulesWrite, a.ConfirmAction)
		})
		return r
	}
	call := func(r http.Handler, method, path, body string, want int) string {
		t.Helper()
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(method, "/campaigns/"+f.campaign.String()+path, strings.NewReader(body)))
		if rec.Code != want {
			t.Fatalf("%s %s: %d %s", method, path, rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}
	owner := router(testUserID)
	var scene game.RulingScene
	body := call(owner, "GET", "/rulings/scene?actor_id="+f.actor.String(), "", 200)
	if strings.Contains(body, hidden.String()) || strings.Contains(body, "Hidden fire") || strings.Contains(body, "origin_cast") {
		t.Fatal("hidden source disclosed", body)
	}
	f.must(json.Unmarshal([]byte(body), &scene))
	yes := true
	d := game.BurningContactDeclaration{Actor: f.actor, Location: *scene.Location, Revision: scene.BurningRevision, Object: object, Contact: &yes, Ground: &yes}
	b, err := json.Marshal(d)
	f.must(err)
	before := campaignSnapshot(t, f.campaign)
	call(router(uuid.New()), "POST", "/rulings/burning-contact", string(b), 404)
	call(owner, "POST", "/rulings/burning-contact", strings.TrimSuffix(string(b), "}")+`,"damage":4}`, 422)
	call(owner, "POST", "/rulings/burning-contact", strings.Replace(string(b), scene.BurningRevision, "fake", 1), 409)
	if campaignSnapshot(t, f.campaign) != before {
		t.Fatal("refused HTTP mutated")
	}
	call(owner, "POST", "/rulings/burning-contact", string(b), 204)
	var p game.ActionPreview
	f.must(json.Unmarshal([]byte(call(owner, "GET", "/character/action-preview?actor_id="+f.actor.String()+"&kind=combat-extinguish-burning", "", 200)), &p))
	if !p.Available {
		t.Fatal("HTTP preview", p)
	}
	req := f.request(&p, uuid.Nil)
	raw, err := json.Marshal(req)
	f.must(err)
	call(owner, "POST", "/action/confirm", string(raw), 200)
	call(owner, "POST", "/action/confirm", string(raw), 200)
	if burningState(t, f) != nil || f.encounter().Budget.Action {
		t.Fatal("HTTP did not actually extinguish")
	}
}
