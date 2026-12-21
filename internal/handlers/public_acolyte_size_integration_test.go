//go:build integration

package handlers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/config"
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestIntegrationPublicAcolyteSizeEnablesHydration(t *testing.T) {
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	q := statedb.New(testPool)
	dice := &fallFaces{}
	e, err := engine.New(testPool, nil, config.LLMConfig{}, engine.WithActionDice(dice))
	must(err)
	logger := log.Default()
	h := &handlers.ActionHandlers{Engine: e, Queries: q, Logger: logger}
	c := &handlers.CampaignHandlers{Queries: q, Logger: logger}
	provider := &creationProvider{t: t}
	startup := handlers.NewStartupHandlers(provider, q, logger, testPool)
	const key = "isolated-explicit-acolyte-size"
	r := chi.NewRouter()
	r.Use(auth.NewJWTMiddleware(key, q, nil).Authenticate)
	r.Post("/campaigns/start/world", startup.BuildWorld)
	r.Route("/campaigns/{id}", func(r chi.Router) {
		campaign := c.CampaignRoutes(r)
		campaign.Get("/rulings/scene", h.RulingScene)
		campaign.Post("/rulings/nutrition-day", handlers.AnyRulesWrite, h.DeclareNutritionDay)
	})
	owner, err := auth.GenerateToken(testUserID, key, time.Hour)
	must(err)
	var stranger uuid.UUID
	must(testPool.QueryRow(ctx, `INSERT INTO users(name) VALUES('Foreign size test') RETURNING id`).Scan(&stranger))
	t.Cleanup(func() { _, _ = testPool.Exec(context.Background(), `DELETE FROM users WHERE id=$1`, stranger) })
	foreign, err := auth.GenerateToken(stranger, key, time.Hour)
	must(err)

	call := func(method, path, token string, body any, want int) []byte {
		t.Helper()
		raw, err := json.Marshal(body)
		must(err)
		req := httptest.NewRequest(method, path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s %s: got %d want %d: %s", method, path, rec.Code, want, rec.Body.String())
		}
		return rec.Body.Bytes()
	}
	startBody := func(concept, background, version string) map[string]any {
		return map[string]any{
			"name":              "Explicit starting size " + uuid.NewString(),
			"profile":           map[string]any{"genre": "fantasy", "tone": "hopeful", "themes": []string{}},
			"character_profile": map[string]any{"name": "Mira", "concept": concept, "background": background, "personality": "An unusually large presence", "human_size": "large"},
			"rules_version":     version, "rules_mode": "crunch",
		}
	}
	const path = "/campaigns/start/world"
	for _, invalid := range []struct {
		concept, background, version string
		size                         any
	}{
		{"Human Cleric", "Acolyte", "srd-5.2.1", "large"},
		{"Human Cleric", "Acolyte", "srd-5.2.1", " Small "},
		{"Human Cleric", "Acolyte", "srd-5.2.1", ""},
		{"Human Cleric", "Acolyte", "srd-5.2.1", nil},
		{"Human Cleric", "Acolyte", "srd-5.2.1", 1},
		{"Human Fighter", "Soldier", "srd-5.2.1", "small"},
		{"Human Cleric", "Acolyte", "", "small"},
		{"Elf Cleric", "Acolyte", "srd-5.2.1", "small"},
	} {
		body := startBody(invalid.concept, invalid.background, invalid.version)
		body["human_size"] = invalid.size
		call("POST", path, owner, body, 400)
		var writes int
		must(testPool.QueryRow(ctx, `SELECT count(*) FROM campaigns WHERE name=$1`, body["name"]).Scan(&writes))
		if writes != 0 || provider.calls != 0 {
			t.Fatalf("invalid selection reached model or storage: writes=%d model=%d", writes, provider.calls)
		}
	}

	for _, size := range []string{"", "small", "medium"} {
		label := size
		if label == "" {
			label = "omitted"
		}
		t.Run(label, func(t *testing.T) {
			provider.calls = 0
			body := startBody("Human Cleric", "Acolyte", "srd-5.2.1")
			if size != "" {
				body["human_size"] = size
			}
			var created struct {
				Campaign struct {
					ID uuid.UUID `json:"id"`
				} `json:"campaign"`
			}
			must(json.Unmarshal(call("POST", path, owner, body, 200), &created))
			campaign := created.Campaign.ID
			t.Cleanup(func() { _, _ = testPool.Exec(ctx, `DELETE FROM campaigns WHERE id=$1`, campaign) })
			pcs, err := q.GetPlayerCharacterByCampaign(ctx, dbutil.ToPgtype(campaign))
			must(err)
			if len(pcs) != 1 || pcs[0].Level != 1 || !pcs[0].CurrentLocationID.Valid || provider.calls != 2 {
				t.Fatalf("ordinary start: %+v; model calls=%d", pcs, provider.calls)
			}
			var envelope map[string]json.RawMessage
			must(json.Unmarshal(pcs[0].Stats, &envelope))
			if got := srd521.CharacterSize(pcs[0].Stats); got != size || (envelope[srd521.SizeKey] != nil) != (size != "") {
				t.Fatalf("explicit size got %q, want %q", got, size)
			}
			actor := dbutil.FromPgtype(pcs[0].ID)
			prefix := "/campaigns/" + campaign.String() + "/rulings/"
			scenePath := prefix + "scene?actor_id=" + actor.String()
			var scene game.RulingScene
			must(json.Unmarshal(call("GET", scenePath, owner, nil, 200), &scene))
			if size == "" {
				if scene.Nutrition != nil {
					t.Fatal("omission activated hydration")
				}
				return
			}
			if scene.Nutrition == nil || scene.Nutrition.Day != 1 || scene.Location == nil {
				t.Fatalf("explicit size did not qualify current ordinary day: %+v", scene)
			}
			zero, yes := 0, true
			d := game.NutritionDeclaration{Actor: actor, Location: *scene.Location, Revision: scene.Nutrition.Revision, WholeDay: &yes, Water: &game.WaterDeclaration{Pints: &zero}}
			call("GET", scenePath, foreign, nil, 404)
			call("POST", prefix+"nutrition-day", foreign, d, 404)
			first := call("POST", prefix+"nutrition-day", owner, d, 200)
			var receipt game.NutritionReceipt
			must(json.Unmarshal(first, &receipt))
			if receipt.Day != 1 || receipt.TimeBefore != 28800 || receipt.TimeAfter != 86400 || receipt.Water == nil || receipt.Water.Exhaustion == nil || receipt.Water.Exhaustion.After != 1 || dice.calls != 0 {
				t.Fatalf("native intake: %+v", receipt)
			}
			if receipt.Water.Exhaustion.Died || !strings.Contains(receipt.Reason, "not removable until full day's water") || strings.Contains(receipt.Reason, "death") {
				t.Fatalf("first nonfatal receipt changed: %q", receipt.Reason)
			}
			if got := call("POST", prefix+"nutrition-day", owner, d, 200); !bytes.Equal(first, got) {
				t.Fatal("native owner replay changed receipt")
			}
			call("POST", prefix+"nutrition-day", foreign, d, 404)
			_, pc, err := game.ReadActionSnapshot(ctx, testPool, campaign, actor, testUserID, false)
			must(err)
			if pc.HP != int(pcs[0].Hp) || srd521.CharacterSize(pc.Stats) != size {
				t.Fatalf("hydration changed character identity or HP")
			}
			for day := 2; day <= 6; day++ {
				must(json.Unmarshal(call("GET", scenePath, owner, nil, 200), &scene))
				if scene.Nutrition == nil || scene.Nutrition.Day != day || scene.Location == nil {
					t.Fatalf("missing actual day %d after native previous closure: %+v", day, scene)
				}
				d.Location, d.Revision = *scene.Location, scene.Nutrition.Revision
				raw := call("POST", prefix+"nutrition-day", owner, d, 200)
				var got game.NutritionReceipt
				must(json.Unmarshal(raw, &got))
				fatal := day == 6
				if got.Day != day || got.TimeBefore != (day-1)*86400 || got.TimeAfter != day*86400 ||
					got.Water == nil || got.Water.Exhaustion == nil || got.Water.Exhaustion.Before != day-1 ||
					got.Water.Exhaustion.After != day || got.Water.Exhaustion.Died != fatal || dice.calls != 0 {
					t.Fatalf("native day %d: %+v", day, got)
				}
				_, current, err := game.ReadActionSnapshot(ctx, testPool, campaign, actor, testUserID, false)
				must(err)
				saves, err := srd521.DecodeDeathSaves(current.Stats)
				must(err)
				if !fatal {
					if current.HP != int(pcs[0].Hp) || saves.Dead || strings.Contains(got.Reason, "death") ||
						!strings.Contains(got.Reason, "not removable until full day's water") {
						t.Fatalf("living day %d: hp=%d saves=%+v receipt=%+v", day, current.HP, saves, got)
					}
					continue
				}
				var fatalStats map[string]json.RawMessage
				must(json.Unmarshal(current.Stats, &fatalStats))
				var death srd521.DeathRecord
				must(json.Unmarshal(fatalStats[srd521.DeathRecordKey], &death))
				if current.HP != 0 || !saves.Dead || death.Cause != srd521.DeathByExhaustion || death.DiedAt != day*86400 {
					t.Fatalf("fatal settlement: hp=%d saves=%+v death=%+v", current.HP, saves, death)
				}
				if !strings.Contains(got.Water.Reason, "Level 6 causes death.") ||
					!strings.Contains(got.Reason, "Level 6 causes death.") || strings.Contains(got.Reason, "not removable") {
					t.Fatalf("fatal private receipt does not report death: %q", got.Reason)
				}
				if again := call("POST", prefix+"nutrition-day", owner, d, 200); !bytes.Equal(raw, again) {
					t.Fatal("fatal native owner replay changed receipt")
				}
				call("POST", prefix+"nutrition-day", foreign, d, 404)
				_, replayed, err := game.ReadActionSnapshot(ctx, testPool, campaign, actor, testUserID, false)
				must(err)
				now, err := game.ReadSpellClock(ctx, testPool, campaign)
				must(err)
				if !bytes.Equal(current.Stats, replayed.Stats) || replayed.HP != 0 || !current.UpdatedAt.Equal(replayed.UpdatedAt) || now != got.TimeAfter {
					t.Fatal("fatal receipt recovery mutated actor or clock")
				}
				history, err := game.ReadWaterHistory(replayed.Stats)
				must(err)
				if history == nil || len(history.Days) != 6 || history.LastDay != 6 {
					t.Fatalf("unexpected private history: %+v", history)
				}
			}
			var total, leaked int
			must(testPool.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE llm_response <> 'GM ruling: one explicitly tracked daily intake owner was settled.' OR tool_calls::text ILIKE '%causes death%' OR tool_calls::text ILIKE '%exhaustion%') FROM session_logs WHERE campaign_id=$1 AND input_type='meta' AND llm_response LIKE 'GM ruling: one explicitly tracked daily intake%'`, campaign).Scan(&total, &leaked))
			if total != 6 || leaked != 0 {
				t.Fatalf("private intake leaked or replay duplicated rows: total=%d leaked=%d", total, leaked)
			}

		})
	}
}
