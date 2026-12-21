//go:build integration

package handlers_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/export"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestIntegrationNativeCharmPersonNaturalAwareness(t *testing.T) {
	c := newNativeWarlock(t)
	ctx := t.Context()
	e := c.engine()
	const secret = "signed-native-charm-expiry"
	token, err := auth.GenerateToken(testUserID, secret, time.Hour)
	c.must(err)
	router := chi.NewRouter()
	router.Use(auth.NewJWTMiddleware(secret, c.queries, nil).Authenticate)
	a := &handlers.ActionHandlers{Engine: e, Logger: log.Default()}
	w := &handlers.WorldHandlers{Queries: c.queries, Logger: log.Default()}
	owner := &handlers.CampaignHandlers{Queries: c.queries, Logger: log.Default()}
	ex := export.NewHandlers(export.NewStore(testPool))
	router.Route("/campaigns/{id}", func(r chi.Router) {
		routes := owner.CampaignRoutes(r)
		routes.Post("/confirm", handlers.AnyRulesWrite, a.ConfirmAction)
		routes.Get("/npcs", w.ListNPCs)
		routes.Get("/npcs/{nid}", w.GetNPC)
		routes.Get("/export/json", ex.ExportJSON)
		routes.Get("/history", owner.GetSessionHistory)
	})
	rpc := func(method, path string, body any) string {
		t.Helper()
		raw, err := json.Marshal(body)
		c.must(err)
		r := httptest.NewRequest(method, "/campaigns/"+c.campaign.String()+path, strings.NewReader(string(raw)))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Authorization", "Bearer "+token)
		out := httptest.NewRecorder()
		router.ServeHTTP(out, r)
		if out.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", path, out.Code, out.Body)
		}
		return out.Body.String()
	}
	rpc("POST", "/confirm", c.request(game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: "a"}, uuid.Nil))
	// Known opponent and spatial facts are setup, not a claimed public
	// hostile creation route. The player still starts the real encounter.
	target := c.foe(10, "none")
	defense := `{"profile":"spell-defense-v1","armor_class":14,"constitution_save_modifier":2,"wisdom_save_modifier":1,"plant":false,"sleeps":true,"exhaustion_immune":false,"humanoid":true}`
	space := fmt.Sprintf(`{"profile":"spell-target-v1","actor_ids":[%q],"location_id":%q,"hidden":false,"distance_feet":10,"line_of_sight":true,"cover":"none","willing":false,"max_hp":60,"dexterity_save_modifier":1}`, c.actor, c.location)
	c.exec(`UPDATE npcs SET properties=properties||jsonb_build_object('srd521_spell_defense',$2::jsonb,'srd521_spell_target',$3::jsonb,'rank','sentry') WHERE id=$1`, target, defense, space)
	c.dice.values, c.dice.calls = []int{14, 0}, 0
	rpc("POST", "/confirm", c.request(game.ActionIntent{Kind: combat.EncounterStart}, target))
	if c.dice.calls != 2 {
		t.Fatal("native encounter did not roll both initiative dice")
	}
	c.dice.values, c.dice.calls = []int{2, 2}, 0
	cast := c.request(game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.CharmPersonSpell, SlotLevel: 1}, target)
	rpc("POST", "/confirm", cast)
	enc, err := game.ReadEncounter(ctx, testPool, c.campaign)
	c.must(err)
	if enc == nil || enc.Active().ID != c.actor || len(enc.Afflictions) != 1 || enc.Afflictions[0].CastID != cast.ActionID.String() {
		t.Fatal("native Charm Person did not create the real encounter affliction")
	}
	awareness := func() string {
		var raw string
		c.must(testPool.QueryRow(ctx, `SELECT COALESCE(properties->'srd521_charm_aware','null')::text FROM npcs WHERE id=$1`, target).Scan(&raw))
		return raw
	}
	if awareness() != "null" {
		t.Fatal("creature knew before actual ending")
	}
	// Fast-forward only the encounter round fixture, retaining the native
	// cast's authentic duration, spell identity, target, and condition.
	enc.Round = enc.Afflictions[0].EndsRound - 1
	blob, err := json.Marshal([]map[string]any{{"Result": map[string]any{"encounter": enc}}})
	c.must(err)
	c.exec(`INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response,tool_calls)
SELECT $1,MAX(turn_number)+1,'Fixture advances round','meta','',$2 FROM session_logs WHERE campaign_id=$1`, c.campaign, blob)
	end := c.request(game.ActionIntent{Kind: combat.EncounterEndTurn}, uuid.Nil)
	c.rollsBack(end, nil, [2]string{"npcs", "UPDATE"}, [2]string{"session_logs", "INSERT"})
	if awareness() != "null" {
		t.Fatal("failed turn persisted awareness")
	}
	c.dice.values, c.dice.calls = nil, 0
	first := rpc("POST", "/confirm", end)
	if again := rpc("POST", "/confirm", end); !jsonEqual(t, json.RawMessage(first), json.RawMessage(again)) {
		t.Fatal("exact turn replay drift")
	}
	current, err := game.ReadEncounter(ctx, testPool, c.campaign)
	c.must(err)
	if current == nil || len(current.Afflictions) != 0 {
		t.Fatal("real expiry did not end the original charm")
	}
	var found srd521.CharmAwareness
	c.must(json.Unmarshal([]byte(awareness()), &found))
	if found.Spell != srd521.CharmPersonSpell || found.CastID != cast.ActionID.String() || found.CasterID != c.actor.String() {
		t.Fatalf("incorrect target-only native expiry awareness: %+v", found)
	}
	var affected int
	c.must(testPool.QueryRow(ctx, `SELECT COUNT(*) FROM npcs WHERE campaign_id=$1 AND properties ? 'srd521_charm_aware'`, c.campaign).Scan(&affected))
	if affected != 1 {
		t.Fatal("awareness leaked to another creature")
	}
	check := func(out string) {
		t.Helper()
		if strings.Contains(out, srd521.CharmAwareKey) || strings.Contains(out, "charm_awareness") {
			t.Fatal("private awareness exposed")
		}
	}
	check(first)
	for _, p := range []string{"/npcs", "/npcs/" + target.String(), "/history", "/export/json"} {
		check(rpc("GET", p, nil))
	}
}
