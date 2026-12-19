//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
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
	"strconv"
	"strings"
	"testing"
)

func TestIntegrationFlamingSpherePlacement(t *testing.T) {
	ctx := context.Background()
	f := newSorcererTable(t, 3)
	f.entitleCasting([]string{srd521.FlamingSphereSpell}, nil)
	cast := &circleEnv{t: t, campaign: f.campaign, location: f.location(), mira: f.actor, known: []uuid.UUID{f.target}}
	touching := cast.object("Dry crate", 60, true, false)
	held := cast.object("Held dry cloth", 60, true, true)
	other := cast.object("Dry untouched crate", 60, true, false)
	bright, dim, unlit := f.target, cast.npc("Dim witness", true, 20, map[string]any{}), cast.npc("Dark witness", true, 20, map[string]any{})
	sight := func(id uuid.UUID, dist int) *spatialFixture {
		s := &spatialFixture{t: t, actor: f.actor, campaign: f.campaign, target: id, dice: &spatialDice{}}
		s.facts(`"distance_feet":` + strconv.Itoa(dist) + `,"line_of_sight":true,"cover":"none","light":"dark","obscurement":"none"`)
		s.senses(`{"darkvision_feet":0}`)
		return s
	}
	b, d, u := sight(bright, 60), sight(dim, 40), sight(unlit, 20)
	if b.sight(bright).Available || d.sight(dim).Available || u.sight(unlit).Available {
		t.Fatal("unlit witnesses visible")
	}
	en := f.featureEngine()
	if p := f.cast(srd521.FlamingSphereSpell, 2); p.Available {
		t.Fatal("unruled sphere")
	}
	scene := func() *game.RulingScene {
		s, err := en.RulingScene(ctx, f.campaign, testUserID, f.actor)
		f.must(err)
		return s
	}
	decl := func(feet, size int, ground, empty, clear bool, contacts []uuid.UUID) game.FlamingSphereRuling {
		s := scene()
		return game.FlamingSphereRuling{Actor: f.actor, Location: *s.Location, Revision: s.FlamingSphereRevision, Distance: &feet, Diameter: size, Ground: &ground, Unoccupied: &empty, ClearPath: &clear, Contacts: contacts, LightTargets: []game.SphereLightTarget{{ID: bright, Distance: 20}, {ID: dim, Distance: 21}, {ID: unlit, Distance: 41}}}
	}
	reject := func(r game.FlamingSphereRuling, owner uuid.UUID) {
		t.Helper()
		before := campaignSnapshot(t, f.campaign)
		if en.DeclareFlamingSphere(ctx, f.campaign, owner, r) == nil || campaignSnapshot(t, f.campaign) != before {
			t.Fatal("bad placement", r)
		}
	}
	reject(decl(61, 5, true, true, true, []uuid.UUID{touching}), testUserID)
	reject(decl(60, 10, true, true, true, []uuid.UUID{touching}), testUserID)
	reject(decl(60, 5, false, true, true, []uuid.UUID{touching}), testUserID)
	reject(decl(60, 5, true, false, true, []uuid.UUID{touching}), testUserID)
	reject(decl(60, 5, true, true, false, []uuid.UUID{touching}), testUserID)
	reject(decl(60, 5, true, true, true, []uuid.UUID{held}), testUserID)
	reject(decl(60, 5, true, true, true, []uuid.UUID{uuid.New()}), testUserID)
	reject(decl(60, 5, true, true, true, []uuid.UUID{touching}), uuid.New())
	rule := decl(60, 5, true, true, true, []uuid.UUID{touching})
	q := statedb.New(testPool)
	logger := log.New(io.Discard)
	router := func(user uuid.UUID) http.Handler {
		r := chi.NewRouter()
		r.Use(auth.NewNoOpMiddleware(user).Authenticate)
		c := &handlers.CampaignHandlers{Queries: q, Logger: logger}
		a := &handlers.ActionHandlers{Queries: q, Logger: logger, Engine: en}
		ch := &handlers.CharacterHandlers{Queries: q, Logger: logger, Pool: testPool}
		r.Route("/campaigns/{id}", func(r chi.Router) {
			x := c.CampaignRoutes(r)
			x.Get("/rulings/scene", a.RulingScene)
			x.Post("/rulings/flaming-sphere", handlers.AnyRulesWrite, a.DeclareFlamingSphere)
			x.Get("/character/action-preview", ch.PreviewAction)
		})
		return r
	}
	call := func(user uuid.UUID, method, path, body string, want int) string {
		t.Helper()
		rec := httptest.NewRecorder()
		router(user).ServeHTTP(rec, httptest.NewRequest(method, "/campaigns/"+f.campaign.String()+path, strings.NewReader(body)))
		if rec.Code != want {
			t.Fatalf("%s %s: %d %s", method, path, rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}
	var actual game.RulingScene
	f.must(json.Unmarshal([]byte(call(testUserID, "GET", "/rulings/scene?actor_id="+f.actor.String(), "", 200)), &actual))
	if actual.FlamingSphereRevision != rule.Revision {
		t.Fatal("HTTP scene mismatch")
	}
	rawRule := encodeJSON(t, rule)
	call(uuid.New(), "POST", "/rulings/flaming-sphere", rawRule, 404)
	call(testUserID, "POST", "/rulings/flaming-sphere", strings.TrimSuffix(rawRule, "}")+`,"damage":5}`, 422)
	call(testUserID, "POST", "/rulings/flaming-sphere", rawRule, 204)
	call(testUserID, "POST", "/rulings/flaming-sphere", rawRule, 409)
	reject(rule, testUserID)
	if p := f.cast(srd521.FlamingSphereSpell, 3); p.Available {
		t.Fatal("unqualified upcast")
	}
	p := f.cast(srd521.FlamingSphereSpell, 2)
	if !p.Available {
		t.Fatal(p)
	}
	var web game.ActionPreview
	f.must(json.Unmarshal([]byte(call(testUserID, "GET", "/character/action-preview?actor_id="+f.actor.String()+"&kind=spell-cast&entry_id=flaming-sphere&slot_level=2", "", 200)), &web))
	terminal, err := en.PreviewSpellCohort(engine.WithActor(ctx, f.actor), f.campaign, srd521.FlamingSphereSpell, 2)
	f.must(err)
	if !web.Available || web.ExpectedRevision != p.ExpectedRevision || terminal.ExpectedRevision != p.ExpectedRevision {
		t.Fatal("web/TUI mismatch", web, terminal)
	}
	hp := f.hp()
	targetHP := f.number(`SELECT hp FROM npcs WHERE id=$1`, bright)
	// Preparation writes and lights nothing.
	if cast.isBurning(touching) || b.sight(bright).Available {
		t.Fatal("preview mutated light/fire")
	}
	req := f.request(p, f.actor)
	f.rollsBack(req, nil, [2]string{"player_characters", "UPDATE"}, [2]string{"npcs", "UPDATE"}, [2]string{"session_logs", "INSERT"})
	winner, res := f.races(req)
	f.replays(winner, res)
	receipt := receiptAs[srd521.CohortCastReceipt](t, res)
	mark := receipt.FlamingSphere
	if mark == nil || mark.Diameter != 5 || mark.Bright != 20 || mark.Dim != 20 || receipt.After == nil || receipt.After.ExpiresAt-receipt.After.StartedAt != 60 || receipt.SlotLevel != 2 || len(f.ledger().SlotsSpent) != 2 || f.ledger().SlotsSpent[0] != 0 || f.ledger().SlotsSpent[1] != 1 || !cast.isBurning(touching) || cast.isBurning(held) || cast.isBurning(other) {
		t.Fatalf("receipt %+v mark %+v concentration %+v slots %v burning %t %t %t", receipt, mark, receipt.After, f.ledger().SlotsSpent, cast.isBurning(touching), cast.isBurning(held), cast.isBurning(other))
	}
	if f.hp() != hp || f.number(`SELECT hp FROM npcs WHERE id=$1`, bright) != targetHP || len(receipt.Dice) != 0 {
		t.Fatal("placement dealt unqualified damage")
	}
	valid, err := game.ValidIgnitionSource(ctx, testPool, f.campaign, touching, winner.ActionID)
	f.must(err)
	if !valid {
		t.Fatal("actual ignition not recognized")
	}
	pb, pd, pu := b.sight(bright), d.sight(dim), u.sight(unlit)
	if !pb.Available || !strings.Contains(strings.Join(pb.Options, " "), "bright") || strings.Contains(strings.Join(pb.Options, " "), "Disadvantage") || !pd.Available || !strings.Contains(strings.Join(pd.Options, " "), "Disadvantage") || pu.Available {
		t.Fatal(pb, pd, pu)
	}
	if p := f.previewIntent(game.ActionIntent{Kind: combat.EncounterStart}); p.Available || !strings.Contains(p.Reason, "Stationary Flaming Sphere") {
		t.Fatal("combat admitted or wrong refusal", p)
	}
	// Changed actual point-to-target facts invalidate the original light ruling.
	d.facts(`"distance_feet":41,"line_of_sight":true,"cover":"none","light":"dark","obscurement":"none"`)
	if d.sight(dim).Available {
		t.Fatal("stale relative light geometry")
	}
	// The live mark is bound to the actual cast receipt, not just arbitrary stats.
	var raw []byte
	f.must(testPool.QueryRow(ctx, `SELECT stats->'srd521_flaming_sphere' FROM player_characters WHERE id=$1`, f.actor).Scan(&raw))
	var forged game.FlamingSphereMark
	f.must(json.Unmarshal(raw, &forged))
	forged.Lights[0].Distance = 41
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_flaming_sphere}',$2::jsonb) WHERE id=$1`, f.actor, encodeJSON(t, forged))
	if b.sight(bright).Available {
		t.Fatal("forged mark lit target")
	}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_flaming_sphere}',$2::jsonb) WHERE id=$1`, f.actor, raw)
	if !b.sight(bright).Available {
		t.Fatal("valid mark missing")
	}
	end := mark.Expires
	f.exec(`INSERT INTO campaign_time(campaign_id,day,hour,minute,second) VALUES($1,$2,$3,$4,$5) ON CONFLICT(campaign_id) DO UPDATE SET day=EXCLUDED.day,hour=EXCLUDED.hour,minute=EXCLUDED.minute,second=EXCLUDED.second`, f.campaign, 1+(end-1)/86400, (end-1)%86400/3600, (end-1)%3600/60, (end-1)%60)
	if !b.sight(bright).Available {
		t.Fatal("expired early")
	}
	f.exec(`UPDATE campaign_time SET day=$2,hour=$3,minute=$4,second=$5 WHERE campaign_id=$1`, f.campaign, 1+end/86400, end%86400/3600, end%3600/60, end%60)
	if b.sight(bright).Available || !cast.isBurning(touching) {
		t.Fatal("expiry or independent real fire incorrect")
	}

	f.refused(game.ActionIntent{Kind: srd521.EndConcentration}, "No live owned")
	f.exec(`UPDATE campaign_time SET day=$2,hour=$3,minute=$4,second=$5 WHERE campaign_id=$1`, f.campaign, 1+(end-1)/86400, (end-1)%86400/3600, (end-1)%3600/60, (end-1)%60)
	f.conditions(`{"incapacitated":true}`)
	f.refused(game.ActionIntent{Kind: srd521.EndConcentration}, "Incapacitated")
	f.conditions(`{}`)
	endPreview := f.previewIntent(game.ActionIntent{Kind: srd521.EndConcentration})
	terminalEnd, err := en.PreviewFaithAction(ctx, f.campaign, f.actor, true)
	f.must(err)
	var webEnd game.ActionPreview
	f.must(json.Unmarshal([]byte(call(testUserID, "GET", "/character/action-preview?actor_id="+f.actor.String()+"&kind=concentration-end", "", 200)), &webEnd))
	if !endPreview.Available || len(endPreview.Costs) != 0 || !webEnd.Available || !terminalEnd.Available || webEnd.ExpectedRevision != terminalEnd.ExpectedRevision || !b.sight(bright).Available {
		t.Fatal("dismissal preview", endPreview, webEnd, terminalEnd)
	}
	ending := f.request(endPreview, uuid.Nil)
	f.rollsBack(ending, nil, actionStages...)
	endWinner, done := f.races(ending)
	f.replays(endWinner, done)
	stopped := receiptAs[srd521.EffectReceipt](t, done)
	if stopped.Before == nil || stopped.Before.ID != winner.ActionID.String() || stopped.After != nil || stopped.TimeBefore != stopped.TimeAfter || stopped.SlotsBefore != stopped.SlotsAfter || b.sight(bright).Available || !cast.isBurning(touching) {
		t.Fatalf("dismissal %+v", stopped)
	}
}
