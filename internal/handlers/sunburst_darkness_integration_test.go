//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/combat"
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

func TestIntegrationSunburstEndsOnlyContainedActualDarkness(t *testing.T) {
	for _, contained := range []bool{true, false} {
		name := "disjoint"
		if contained {
			name = "contained"
		}
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			f := newCoverage7Table(t, srd521.DarknessSpell, srd521.SunburstSpell, srd521.GreaseSpell)
			origin := f.location()
			f.ruleArea(srd521.GreaseSpell, 10, f.target)
			f.ruleArea(srd521.DarknessSpell, 15, f.actor, f.target)
			f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_areas,darkness,distance_feet}','15') WHERE id=$1`, f.actor)
			if contained {
				f.ruleArea(srd521.SunburstSpell, 60, f.actor, f.target)
				f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_areas,sunburst,distance_feet}','60') WHERE id=$1`, f.actor)
			} else {
				f.ruleArea(srd521.SunburstSpell, 60)
				f.exec(`UPDATE player_characters SET stats=jsonb_set(jsonb_set(stats,'{srd521_spell_areas,sunburst,distance_feet}','61'),'{srd521_spell_areas,sunburst,creature_ids}','[]'::jsonb) WHERE id=$1`, f.actor)
			}
			// Natural darkness is its own authoritative scene light, not a spell.
			f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_scene_light}',$2::jsonb) WHERE id=$1`, f.actor, encodeJSON(t, map[string]any{"profile": "scene-light-v1", "location_id": origin, "light": map[string]string{f.actor.String(): combat.LightDark, f.target.String(): combat.LightDark}}))
			f.act(combat.EncounterStart, "", f.target, 18, 1)
			// Preserve an independently cast nonconcentration zone through Darkness
			// and Sunburst; it must not end with the Darkness source.
			grease := f.request(f.cast(srd521.GreaseSpell, 1), f.actor)
			f.roll(grease, 20)
			f.endTurnAnyway()
			dark := f.request(f.cast(srd521.DarknessSpell, 8), f.actor)
			darkness := receiptAs[srd521.CohortCastReceipt](t, f.roll(dark))
			if darkness.SlotLevel != 8 || darkness.After == nil || f.encounter().Zone == nil || f.encounter().Zone.CastID != dark.ActionID.String() || f.encounter().Zone.Slot != 8 {
				t.Fatalf("actual source darkness: %+v, %+v", darkness, f.encounter().Zone)
			}
			f.endTurnAnyway()
			f.refused(castIntent(srd521.SunburstSpell, 9), "authenticated current")
			en := f.featureEngine()
			scene, err := en.RulingScene(ctx, f.campaign, testUserID, f.actor)
			f.must(err)
			if scene.SunburstOverlapRevision == "" || scene.SunburstDarknessSlot != 8 {
				t.Fatalf("actual source missing: %+v", scene)
			}
			route := func(user uuid.UUID) http.Handler {
				q := statedb.New(testPool)
				logger := log.New(io.Discard)
				owner := &handlers.CampaignHandlers{Queries: q, Logger: logger}
				action := &handlers.ActionHandlers{Engine: en, Queries: q, Logger: logger}
				character := &handlers.CharacterHandlers{Queries: q, Pool: testPool, Logger: logger}
				router := chi.NewRouter()
				router.Use(auth.NewNoOpMiddleware(user).Authenticate)
				router.Route("/campaigns/{id}", func(r chi.Router) {
					routes := owner.CampaignRoutes(r)
					routes.Post("/rulings/sunburst-overlap", handlers.AnyRulesWrite, action.DeclareSunburstOverlap)
					routes.Get("/rulings/scene", action.RulingScene)
					routes.Get("/character", character.GetCharacter)
				})
				return router
			}
			call := func(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, httptest.NewRequest(method, "/campaigns/"+f.campaign.String()+path, strings.NewReader(body)))
				return rec
			}
			owner := route(testUserID)
			recScene := call(owner, "GET", "/rulings/scene?actor_id="+f.actor.String(), "")
			var apiScene game.RulingScene
			if recScene.Code != 200 || json.Unmarshal(recScene.Body.Bytes(), &apiScene) != nil || apiScene.SunburstOverlapRevision != scene.SunburstOverlapRevision || apiScene.SunburstDarknessSlot != 8 {
				t.Fatalf("authenticated scene %d %s", recScene.Code, recScene.Body)
			}
			declare := func(feet int, user uuid.UUID) error {
				d := game.SunburstOverlapDeclaration{Actor: f.actor, Location: origin, Revision: scene.SunburstOverlapRevision, Centers: &feet}
				rec := call(route(user), "POST", "/rulings/sunburst-overlap", encodeJSON(t, d))
				if rec.Code != 204 {
					return fmt.Errorf("HTTP %d: %s", rec.Code, rec.Body)
				}
				return nil
			}
			testDistance := 45
			testBody := encodeJSON(t, game.SunburstOverlapDeclaration{Actor: f.actor, Location: origin, Revision: scene.SunburstOverlapRevision, Centers: &testDistance})
			if rec := call(owner, "POST", "/rulings/sunburst-overlap", strings.TrimSuffix(testBody, "}")+`,"source_slot":8}`); rec.Code != 422 {
				t.Fatalf("client source slot accepted: %d", rec.Code)
			}

			before := campaignSnapshot(t, f.campaign)
			if declare(45, uuid.New()) == nil || declare(-1, testUserID) == nil || declare(100, testUserID) == nil || campaignSnapshot(t, f.campaign) != before {
				t.Fatal("foreign or physically impossible ruling committed")
			}
			f.must(declare(46, testUserID))
			f.refused(castIntent(srd521.SunburstSpell, 9), "partially crosses")
			if f.slotSpent(9) != 0 || f.encounter().Zone == nil {
				t.Fatal("partial removed darkness/spent slot")
			}
			centers := 76
			if contained {
				centers = 45
			}
			f.must(declare(centers, testUserID))
			// An actual movement-budget change invalidates the current reviewed
			// centers even if the stored area membership has not changed.
			f.act(combat.EncounterMove, "", uuid.Nil)
			f.refused(castIntent(srd521.SunburstSpell, 9), "authenticated current")
			next, err := en.RulingScene(ctx, f.campaign, testUserID, f.actor)
			f.must(err)
			if next.SunburstOverlapRevision == "" || next.SunburstOverlapRevision == scene.SunburstOverlapRevision {
				t.Fatal("moved position kept old source revision")
			}
			scene = next
			f.must(declare(centers, testUserID))
			if rec := call(owner, "GET", "/character", ""); rec.Code != 200 || strings.Contains(rec.Body.String(), game.SunburstOverlapKey) {
				t.Fatalf("private source ledger visible: %d", rec.Code)
			}
			p := f.cast(srd521.SunburstSpell, 9)
			if !p.Available {
				t.Fatalf("qualified source: %+v", p)
			}
			req := f.request(p, f.actor)
			f.must(declare(centers, testUserID)) // new actual owner receipt invalidates stale request
			before = campaignSnapshot(t, f.campaign)
			if _, err = f.featureEngine().ConfirmAction(ctx, f.campaign, req); err == nil || campaignSnapshot(t, f.campaign) != before {
				t.Fatal("stale overlap confirmed")
			}
			req = f.request(f.cast(srd521.SunburstSpell, 9), f.actor)
			dice := slices.Repeat([]int{3}, 12)
			if contained {
				dice = append(dice, 20, 3)
			}
			f.rollsBack(req, dice, actionStages...)
			req, result := f.races(req, dice...)
			f.replays(req, result)
			rec := receiptAs[srd521.CohortCastReceipt](t, result)
			if f.slotSpent(8) != 1 || f.slotSpent(9) != 1 || rec.SlotLevel != 9 || len(rec.Dice) != 12 {
				t.Fatalf("actual casts: %+v", rec)
			}
			e := f.encounter()
			if e.Light == nil || e.Light.Levels[f.actor] != combat.LightDark || e.Light.Levels[f.target] != combat.LightDark {
				t.Fatalf("nonspell darkness changed: %+v", e.Light)
			}
			if !slices.ContainsFunc(e.Ground, func(z *combat.SpellZone) bool {
				return z.CastID == grease.ActionID.String() && z.Spell == srd521.GreaseSpell
			}) {
				t.Fatal("unrelated actual grease removed")
			}
			if contained {
				if f.concentrationOf() != nil || e.Zone != nil || rec.After != nil || !strings.Contains(rec.Reason, "original slot 8, no spell-level cap") {
					t.Fatalf("contained darkness not ended: %+v, %+v", rec, e.Zone)
				}
				if !f.foe().HasFromSource(srd521.ConditionBlinded, srd521.SunburstSource) {
					t.Fatal("ordinary Sunburst failed-save effect missing")
				}
			} else {
				if f.concentrationOf() == nil || e.Zone == nil || e.Zone.CastID != dark.ActionID.String() || rec.After == nil || !strings.Contains(rec.Reason, "outside the burst") {
					t.Fatalf("disjoint source removed: %+v, %+v", rec, e.Zone)
				}
			}
		})
	}
}
