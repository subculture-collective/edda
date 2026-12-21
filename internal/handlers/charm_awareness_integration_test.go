//go:build integration

package handlers_test

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestIntegrationCharmAwarenessStaysPrivateAndSourceBound(t *testing.T) {
	for _, c := range []struct {
		spell     string
		slot      int
		awareness bool
	}{
		{srd521.CharmPersonSpell, 1, true},
		{srd521.CharmMonsterSpell, 4, true},
		{srd521.HypnoticPatternSpell, 3, false},
	} {
		t.Run(c.spell, func(t *testing.T) {
			e := newCircleEnv(t, "Private charm ending")
			e.entitle(c.spell)
			npc := startWaveEncounter(t, e, false)
			e.exec(`UPDATE npcs SET properties=jsonb_set(jsonb_set(properties,'{srd521_spell_defense,humanoid}','true'),'{rank}','"sentry"') WHERE id=$1`, npc)
			target := npc
			if c.spell == srd521.HypnoticPatternSpell {
				e.area(c.spell, areaOptions{distance: 100, size: 30, creatures: []uuid.UUID{npc}})
				target = e.mira
			}
			e.dice.face = 3
			cast := e.cast(c.spell, c.slot, target)
			if !e.actorOf(npc).Has(srd521.ConditionCharmed) {
				t.Fatalf("native charm absent: %+v", cast)
			}
			if e.scalar(`SELECT (properties ? 'srd521_charm_aware')::text FROM npcs WHERE id=$1`, npc) != "false" {
				t.Fatal("awareness before end")
			}
			e.endTurnWith(3)
			e.dice.face = 3
			req := e.request(e.spell("sacred-flame", 0), npc)
			q := statedb.New(testPool)
			const key = "charm-awareness-signed-test"
			token, err := auth.GenerateToken(testUserID, key, time.Hour)
			e.must(err)
			router := chi.NewRouter()
			router.Use(auth.NewJWTMiddleware(key, q, nil).Authenticate)
			a := &handlers.ActionHandlers{Engine: e.engine(), Logger: log.Default()}
			w := &handlers.WorldHandlers{Queries: q, Logger: log.Default()}
			router.Post("/campaigns/{id}/confirm", a.ConfirmAction)
			router.Get("/campaigns/{id}/npcs", w.ListNPCs)
			router.Get("/campaigns/{id}/npcs/{nid}", w.GetNPC)
			base := "/campaigns/" + e.campaign.String()
			rpc := func(method, path, body string) string {
				t.Helper()
				r := httptest.NewRequest(method, base+path, strings.NewReader(body))
				r.Header.Set("Content-Type", "application/json")
				r.Header.Set("Authorization", "Bearer "+token)
				out := httptest.NewRecorder()
				router.ServeHTTP(out, r)
				if out.Code != 200 {
					t.Fatalf("%s: %d %s", path, out.Code, out.Body)
				}
				return out.Body.String()
			}
			before := e.hp(npc)
			result := rpc("POST", "/confirm", e.encode(req))
			if before == e.hp(npc) || e.actorOf(npc).Has(srd521.ConditionCharmed) {
				t.Fatal("native damage/condition ending did not settle")
			}
			raw := e.scalar(`SELECT COALESCE(properties->'srd521_charm_aware','null')::text FROM npcs WHERE id=$1`, npc)
			var stored srd521.CharmAwareness
			if c.awareness {
				e.must(json.Unmarshal([]byte(raw), &stored))
				if stored.CasterID != e.mira.String() || stored.Spell != c.spell || stored.CastID == "" {
					t.Fatalf("wrong exact source awareness: %s", raw)
				}
			} else if raw != "null" {
				t.Fatalf("Hypnotic Pattern invented knowledge: %s", raw)
			}
			for _, path := range []string{"/npcs", "/npcs/" + npc.String()} {
				if got := rpc("GET", path, ""); strings.Contains(got, srd521.CharmAwareKey) || stored.CastID != "" && strings.Contains(got, stored.CastID) || !strings.Contains(got, `"rank":"sentry"`) {
					t.Fatalf("private/unrelated property projection %s: %s", path, got)
				}
			}
			history := e.scalar(`SELECT llm_response||COALESCE(tool_calls::text,'') FROM session_logs WHERE campaign_id=$1 ORDER BY turn_number DESC LIMIT 1`, e.campaign)
			for _, out := range []string{result, history} {
				if strings.Contains(out, srd521.CharmAwareKey) || strings.Contains(out, "charm_awareness") {
					t.Fatalf("awareness leaked in public output: %s", out)
				}
			}
		})
	}
}
