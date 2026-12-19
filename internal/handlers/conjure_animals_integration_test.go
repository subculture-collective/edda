//go:build integration

package handlers_test

import (
	"errors"
	"io"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/config"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/internal/server"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/charmbracelet/log"
	"github.com/google/uuid"
)

func TestIntegrationConjureAnimalsVerifiedStationaryPack(t *testing.T) {
	ctx := t.Context()
	e := newRangerEnv(t, "Confirmed spectral pack", srd521.ConjureAnimalsSpell)
	f := &featureTable{spatialFixture: &spatialFixture{t: t, campaign: e.campaign, actor: e.mira}, faces: &fallFaces{}}
	en := f.featureEngine()
	foe := e.creature("Training skeleton", 13, 10, "none")
	e.exec(`UPDATE npcs SET properties=properties||jsonb_build_object('srd521_target',$2::jsonb) WHERE id=$1`, foe, rosterRuling(t, e.mira, srd521.FoeSkeleton, 10))
	get := func() *game.RulingScene {
		r, err := en.RulingScene(ctx, e.campaign, testUserID, e.mira)
		f.must(err)
		return r
	}
	yes, no := true, false
	feet := 5
	r := game.PackRuling{Actor: e.mira, Scene: e.location, Revision: get().SpectralPackRevision, Distance: &feet, Unoccupied: &yes, Visible: &yes, Clear: &yes, Form: "birds"}
	intent := castIntent(srd521.ConjureAnimalsSpell, 3)
	if f.previewIntent(intent).Available {
		t.Fatal("no placement")
	}
	before := campaignSnapshot(t, e.campaign)
	feet = 61
	if err := en.DeclareSpectralPack(ctx, e.campaign, testUserID, r); err == nil {
		t.Fatal("61 feet")
	}
	feet = 5
	r.Unoccupied = &no
	if err := en.DeclareSpectralPack(ctx, e.campaign, testUserID, r); err == nil {
		t.Fatal("occupied")
	}
	r.Unoccupied = &yes
	r.Visible = &no
	if err := en.DeclareSpectralPack(ctx, e.campaign, testUserID, r); err == nil {
		t.Fatal("not visible")
	}
	r.Visible = &yes
	if err := en.DeclareSpectralPack(ctx, e.campaign, uuid.New(), r); err == nil || before != campaignSnapshot(t, e.campaign) {
		t.Fatal("foreign or refusal changed state")
	}
	cfg := config.Config{}
	cfg.Server.JWTSecret = "pack-stationary-test"
	router := server.NewRouterWithProvider(log.New(io.Discard), en, statedb.New(testPool), nil, testPool, testUserID, cfg, nil)
	call := func(user uuid.UUID, method, path, body string) *httptest.ResponseRecorder {
		tok, err := auth.GenerateToken(user, cfg.Server.JWTSecret, time.Hour)
		f.must(err)
		req := httptest.NewRequest(method, "/api/v1/campaigns/"+e.campaign.String()+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	if rec := call(uuid.New(), "POST", "/rulings/spectral-pack", encodeJSON(t, r)); rec.Code < 400 {
		t.Fatal("foreign HTTP")
	}
	if rec := call(testUserID, "POST", "/rulings/spectral-pack", encodeJSON(t, r)); rec.Code != 204 {
		t.Fatalf("HTTP %d %s", rec.Code, rec.Body)
	}
	raw := f.previewIntent(intent)
	tui, err := en.PreviewSpellCohort(engine.WithActor(ctx, e.mira), e.campaign, srd521.ConjureAnimalsSpell, 3)
	f.must(err)
	if !tui.Available || !raw.Available || raw.ExpectedRevision != tui.ExpectedRevision {
		t.Fatalf("TUI %+v shared %+v", tui, raw)
	}
	req := f.request(raw, e.mira)
	f.rollsBack(req, nil, actionStages...)
	req, res := f.races(req)
	f.replays(req, res)
	rec := receiptAs[srd521.CohortCastReceipt](t, res)
	if rec.ConjureAnimals == nil || rec.ConjureAnimals.Cast != req.ActionID.String() || rec.ConjureAnimals.Form != "birds" || rec.After == nil ||
		rec.After.ExpiresAt-rec.After.StartedAt != 600 || rec.SlotsBefore-rec.SlotsAfter != 1 || e.slotsLeft() != "[4, 3, 2, 1, 0, 0, 0, 0, 0]" {
		t.Fatalf("cast %+v slots %s", rec, e.slotsLeft())
	}
	remeasure := func(feet int) {
		s := get()
		f.must(en.DeclareSpectralPack(ctx, e.campaign, testUserID, game.PackRuling{Actor: e.mira, Scene: e.location, Revision: s.SpectralPackRevision, Cast: s.SpectralPackCast, Distance: &feet}))
	}
	save := game.ActionIntent{Kind: srd521.SavingThrow, Ability: "strength"}
	has := func(p *game.ActionPreview) bool {
		return strings.Contains(strings.Join(p.Options, " "), "Conjure Animals: Advantage")
	}
	if p := f.previewIntent(save); !p.Available || !has(p) {
		t.Fatalf("5 feet preview %+v", p)
	}
	roll := func(i game.ActionIntent, faces ...int) srd521.CheckReceipt {
		target := uuid.Nil
		if i.Kind == srd521.SavingThrow {
			target = e.mira
		}
		return receiptAs[srd521.CheckReceipt](t, f.roll(f.request(f.previewIntent(i), target), faces...))
	}
	a := roll(save, 3, 17)
	if len(a.Dice) != 2 || !slices.Contains(a.AdvantageFrom, srd521.ConjureAnimalsAdvantage) || !slices.Contains(a.SourceIDs, srd521.ConjureAnimalsSource) {
		t.Fatalf("save %+v", a)
	}
	for _, i := range []game.ActionIntent{{Kind: srd521.AbilityCheck, Ability: "strength"}, {Kind: srd521.SavingThrow, Ability: "dexterity"}} {
		if p := f.previewIntent(i); has(p) {
			t.Fatal("non-Strength save leaked " + p.Intent.Kind)
		}
		a := roll(i, 7)
		if len(a.Dice) != 1 || slices.Contains(a.AdvantageFrom, srd521.ConjureAnimalsAdvantage) {
			t.Fatalf("invalid save %+v", a)
		}
	}
	remeasure(6)
	if p := f.previewIntent(save); !p.Available || has(p) {
		t.Fatalf("6 feet got advantage %+v", p)
	}
	plain := roll(save, 9)
	if len(plain.Dice) != 1 {
		t.Fatalf("6 feet save %+v", plain)
	}
	remeasure(5)
	f.declare(`{"id":"pack-resistance","ability":"strength","dc":15,"dc_known":true,"on_success":"half","damage_type":"bludgeoning","dice_count":1,"die_sides":6}`)
	remeasure(5)
	damage := game.ActionIntent{Kind: srd521.SaveDamageResolve, EntryID: "pack-resistance"}
	prepared, err := en.PreviewSaveDamage(engine.WithActor(ctx, e.mira), e.campaign)
	f.must(err)
	if !prepared.Available || !has(prepared) {
		t.Fatalf("declared save TUI %+v", prepared)
	}
	hit := receiptAs[srd521.SaveDamageReceipt](t, f.roll(f.request(f.previewIntent(damage), uuid.Nil), 6, 3, 15, 15))
	if hit.Check == nil || len(hit.Check.Dice) != 2 || hit.Damage != 3 || !slices.Contains(hit.Check.AdvantageFrom, srd521.ConjureAnimalsAdvantage) {
		t.Fatalf("actual forced save %+v", hit)
	}
	// Real actor movement through the encounter owner invalidates the spatial
	// witness. No implicit pack movement is synthesized for this leaf.
	e.dice.queue = []int{18, 1}
	e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterStart}, foe))
	remeasure(5)
	enc := e.encounter()
	now, err := game.ReadSpellClock(ctx, testPool, e.campaign)
	f.must(err)
	got, err := game.PackStrengthCast(ctx, testPool, e.campaign, e.mira, now, enc)
	f.must(err)
	if got != req.ActionID.String() {
		t.Fatal("actual current encounter witness lost")
	}
	e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterMove}))
	got, err = game.PackStrengthCast(ctx, testPool, e.campaign, e.mira, now, e.encounter())
	f.must(err)
	if got != "" {
		t.Fatal("movement retained stale proximity")
	}
	e.setClock(rec.After.ExpiresAt)
	if s := get(); s.SpectralPackCast != nil {
		t.Fatal("600s expiry not enforced")
	}
	if got := f.number(`SELECT count(*) FROM npcs WHERE campaign_id=$1`, e.campaign); got != 1 {
		t.Fatalf("tangible summon created, NPC count=%d", got)
	}
	if _, err = en.ConfirmAction(ctx, uuid.New(), req); !errors.Is(err, engine.ErrActionIDConflict) {
		t.Fatalf("foreign replay %v", err)
	}
}
