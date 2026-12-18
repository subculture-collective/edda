//go:build integration

package handlers_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestIntegrationWordsOfCreationPair(t *testing.T) {
	for _, spell := range []string{srd521.PowerWordHealSpell, srd521.PowerWordKillSpell} {
		t.Run(spell, func(t *testing.T) {
			ctx := context.Background()
			e := newBardEnv(t, "Words of Creation pair", bardOptions{level: 20, charisma: 20}, "cure-wounds")
			f := &featureTable{spatialFixture: &spatialFixture{t: t, campaign: e.campaign, actor: e.mira}, faces: &fallFaces{}}
			en := f.featureEngine()
			first, second := e.mira, e.bram
			var faces []int
			if spell == srd521.PowerWordHealSpell {
				e.exec(`UPDATE player_characters SET hp=1 WHERE id IN ($1,$2)`, first, second)
			} else {
				first = e.creature("Bandit", 100, 40, "none")
				second = e.creature("Ogre", 101, 60, "none")
				faces = []int{3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3}
			}
			check := func() *game.ActionPreview { return f.cast(spell, 9) }
			if p := check(); !p.Available || p.MaxTargets > 1 {
				t.Fatalf("without pair: %+v", p)
			}
			write := func(user uuid.UUID, feet int) *httptest.ResponseRecorder {
				q := statedb.New(testPool)
				logger := log.New(io.Discard)
				c := &handlers.CampaignHandlers{Queries: q, Logger: logger}
				a := &handlers.ActionHandlers{Queries: q, Engine: en, Logger: logger}
				router := chi.NewRouter()
				router.Use(auth.NewNoOpMiddleware(user).Authenticate)
				router.Route("/campaigns/{id}", func(r chi.Router) {
					c.CampaignRoutes(r).Put("/character/words-of-creation-pair", handlers.AnyRulesWrite, a.SetWordsPair)
				})
				rec := httptest.NewRecorder()
				opts := game.WordsPairRuling{First: first, Second: second, Feet: &feet}
				router.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/campaigns/"+e.campaign.String()+"/character/words-of-creation-pair", strings.NewReader(e.encode(map[string]any{"actor_id": e.mira, "ruling": opts}))))
				return rec
			}
			if rec := write(uuid.New(), 10); rec.Code < 400 {
				t.Fatal("foreign author")
			}
			author := func(feet int) {
				if rec := write(testUserID, feet); rec.Code != 204 {
					t.Fatalf("author %d: %d %s", feet, rec.Code, rec.Body)
				}
			}
			author(11)
			if p := check(); p.MaxTargets > 1 {
				t.Fatalf("eleven feet admitted %+v", p)
			}
			invalid := e.request(e.spell(spell, 9), first)
			invalid.TargetID, invalid.TargetIDs = uuid.Nil, []uuid.UUID{first, second}
			if _, err := en.ConfirmAction(ctx, e.campaign, invalid); err == nil {
				t.Fatal("forced pair succeeded")
			}
			author(10)
			p := check()
			if !p.Available || p.MaxTargets != 2 || !slices.Contains(p.SourceIDs, srd521.WordsOfCreationSource) ||
				!slices.Contains(p.Costs, game.ActionCost{ResourceID: "magic-action", Amount: 1}) ||
				!slices.Contains(p.Costs, game.ActionCost{ResourceID: "spell-slot-9", Amount: 1}) {
				t.Fatalf("ten feet preview %+v", p)
			}
			// Both base targets must still be visible and within range. Authoring
			// a pair is not permission to read or target the hidden member.
			table, column := "player_characters", "stats"
			if spell == srd521.PowerWordKillSpell {
				table, column = "npcs", "properties"
			}
			for _, v := range [][3]string{{"hidden", "true", "false"}, {"distance_feet", "61", "5"}} {
				if v[0] == "distance_feet" && spell == srd521.PowerWordKillSpell {
					v[2] = "60"
				}
				q := "UPDATE " + table + " SET " + column + "=jsonb_set(" + column + ",ARRAY['srd521_spell_target',$2],$3::jsonb) WHERE id=$1"
				e.exec(q, second, v[0], v[1])
				if p := check(); p.MaxTargets > 1 || slices.ContainsFunc(p.Targets, func(t game.ActionTarget) bool { return t.ID == second }) {
					t.Fatalf("unavailable target leaked %+v", p)
				}
				e.exec(q, second, v[0], v[2])
			}

			req := e.request(e.spell(spell, 9), first, second)
			author(11)
			if _, err := en.ConfirmAction(ctx, e.campaign, req); err == nil {
				t.Fatal("stale pair succeeded")
			}
			if spell == srd521.PowerWordKillSpell {
				// Real multi-foe initiative supplies visible in-encounter geometry
				// and a tracked Magic action; the numeric pair is declared separately.
				f.packFacts(first, 5, second)
				f.packFacts(second, 5, first)
				f.spellRuled(first)
				f.spellRuled(second)
				f.exec(`UPDATE npcs SET hp=101 WHERE id=$1`, second)
				start := f.previewIntent(game.ActionIntent{Kind: combat.EncounterStart})
				f.roll(f.request(start, first), 18, 1, 1)
			}
			author(10)
			req = e.request(e.spell(spell, 9), first, second)
			for _, illegal := range [][]uuid.UUID{{first, first}, {first, uuid.New()}} {
				bad := req
				bad.TargetIDs = illegal
				if _, err := en.ConfirmAction(ctx, e.campaign, bad); err == nil {
					t.Fatal("illegal pair succeeded")
				}
			}
			f.rollsBack(req, faces, actionStages...)
			req, result := f.races(req, faces...)
			f.replays(req, result)
			r := receiptAs[srd521.CohortCastReceipt](t, result)
			if r.SlotLevel != 9 || r.SlotsBefore-r.SlotsAfter != 1 || len(r.Results) != 2 || !slices.Contains(r.SourceIDs, srd521.WordsOfCreationSource) {
				t.Fatalf("paired cast %+v", r)
			}
			if spell == srd521.PowerWordHealSpell {
				if count := f.number(`SELECT count(*) FROM player_characters WHERE campaign_id=$1 AND id IN ($2,$3) AND hp=max_hp`, e.campaign, first, second); count != 2 {
					t.Fatal("both did not heal")
				}
			} else if e.hp(first) != "0" || e.hp(second) != "65" || len(r.Results[0].DamageDice) != 0 || len(r.Results[1].DamageDice) != 12 || r.Total != 36 {
				t.Fatalf("split Kill outcomes %+v, %s/%s", r, e.hp(first), e.hp(second))
			} else if e.encounter().Budget.Action || !e.encounter().Budget.SpellSlotSpent {
				t.Fatal("paired Kill did not spend exactly its Magic action and slot")
			}
		})
	}
}

func TestIntegrationWordsOfCreationNeedsBard20(t *testing.T) {
	e := newBardEnv(t, "Words of Creation lower level", bardOptions{level: 19, charisma: 20}, srd521.PowerWordHealSpell)
	feet := 10
	r := game.WordsPairRuling{First: e.mira, Second: e.bram, Feet: &feet}
	if err := e.engine().SetWordsPair(t.Context(), e.campaign, testUserID, e.mira, r); err == nil {
		t.Fatal("Bard 19 got Words of Creation")
	}
	p := e.prepare(e.spell(srd521.PowerWordHealSpell, 9))
	if !p.Available || p.MaxTargets > 1 {
		t.Fatalf("Bard19 ordinary spell %+v", p)
	}
}
