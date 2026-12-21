//go:build integration

package handlers_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestIntegrationNativeIllusoryScriptDismissDuringEncounter(t *testing.T) {
	c := newNativeWarlockPrepared(t, srd521.IllusoryScriptSpell, srd521.ExpeditiousRetreatSpell)
	ctx := t.Context()
	e := c.engine()
	const secret = "script-dismiss-real-created-warlock"
	token, err := auth.GenerateToken(testUserID, secret, time.Hour)
	c.must(err)
	h := &handlers.ActionHandlers{Engine: e, Logger: log.Default()}
	router := chi.NewRouter()
	router.Use(auth.NewJWTMiddleware(secret, c.queries, nil).Authenticate)
	router.Put("/campaigns/{id}/character/illusory-script", h.SetScriptRuling)
	router.Post("/campaigns/{id}/confirm", h.ConfirmAction)
	call := func(method, path string, body any, want int) string {
		t.Helper()
		raw, err := json.Marshal(body)
		c.must(err)
		r := httptest.NewRequest(method, "/campaigns/"+c.campaign.String()+path, strings.NewReader(string(raw)))
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s: %d want %d: %s", path, w.Code, want, w.Body)
		}
		return w.Body.String()
	}
	call("POST", "/confirm", c.request(game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: "a"}, uuid.Nil), http.StatusOK)
	var book uuid.UUID
	c.must(testPool.QueryRow(ctx, `SELECT id FROM items WHERE player_character_id=$1 AND campaign_id=$2 AND properties->>'srd521_id'='book' AND quantity=1`, c.actor, c.campaign).Scan(&book))
	yes := true
	const private = "The left gate is only an illusion."
	d := srd521.ScriptDeclaration{Profile: "illusory-script-declaration-v1", Location: c.location, Material: book,
		TouchSeconds: 60, Suitable: &yes, Original: private, Mode: "unintelligible"}
	call("PUT", "/character/illusory-script", map[string]any{"actor_id": c.actor, "ruling": d}, http.StatusNoContent)
	paid := game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.IllusoryScriptSpell, SlotLevel: 1}
	call("POST", "/confirm", c.request(paid, book), http.StatusOK)
	read := func() *srd521.ScriptMark {
		t.Helper()
		var raw []byte
		c.must(testPool.QueryRow(ctx, "SELECT properties FROM items WHERE id=$1 AND player_character_id=$2", book, c.actor).Scan(&raw))
		mark, err := srd521.DecodeScriptMark(raw)
		c.must(err)
		if mark == nil {
			t.Fatal("native book lacks actual spell mark")
		}
		return mark
	}
	original := read()
	call("POST", "/confirm", c.request(game.ActionIntent{Kind: srd521.ShortRest}, uuid.Nil), http.StatusOK)
	foe := c.foe(60, "none")
	c.dice.values, c.dice.calls = []int{14, 0}, 0
	call("POST", "/confirm", c.request(game.ActionIntent{Kind: combat.EncounterStart}, foe), http.StatusOK)
	if c.dice.calls != 2 {
		t.Fatal("native initiative did not roll both sides")
	}
	// The original fixture owns known combat geometry; only the actual
	// signed Hide action rolls and creates a Hidden instance.
	c.exec(`UPDATE npcs SET properties=jsonb_set(jsonb_set(properties,'{srd521_target,line_of_sight}','false'),'{srd521_target,cover}','"three-quarters"') WHERE id=$1`, foe)
	c.dice.values, c.dice.calls = []int{17}, 0
	call("POST", "/confirm", c.request(game.ActionIntent{Kind: combat.EncounterHide}, uuid.Nil), http.StatusOK)
	if c.dice.calls != 1 {
		t.Fatal("native Hide did not roll")
	}
	before, err := game.ReadEncounter(ctx, testPool, c.campaign)
	c.must(err)
	if before == nil || before.Active().ID != c.actor || before.Budget.Action || before.Active().Hidden == nil {
		t.Fatal("ordinary encounter does not have a successful live Hide and spent Action")
	}
	dismiss := game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.IllusoryScriptSpell + ":" + srd521.ScriptDismiss}
	preview := c.prepare(dismiss)
	if !preview.Available || len(preview.Costs) != 0 || len(preview.Targets) != 1 || preview.Targets[0].ID != book {
		t.Fatalf("exact slotless no-action dismissal not available: %+v", preview)
	}
	req := c.request(dismiss, book)
	a := call("POST", "/confirm", req, http.StatusOK)
	b := call("POST", "/confirm", req, http.StatusOK)
	if !jsonEqual(t, json.RawMessage(a), json.RawMessage(b)) {
		t.Fatal("exact replay changed")
	}
	after, err := game.ReadEncounter(ctx, testPool, c.campaign)
	c.must(err)
	if after == nil || !reflect.DeepEqual(after.Budget, before.Budget) || after.Turn != before.Turn || after.Round != before.Round {
		t.Fatal("dismissal spent or moved a turn")
	}
	// Private spell history intentionally omits the spell payload. Check
	// the authorized saved result as well as authoritative reloaded state.
	receipt, err := e.GetActionReceipt(ctx, c.campaign, req.ActionID)
	c.must(err)
	if receipt.Result == nil || len(receipt.Result.AppliedToolCalls) != 1 {
		t.Fatal("missing exact saved action")
	}
	var payload struct {
		Encounter *combat.Encounter `json:"encounter"`
	}
	c.must(json.Unmarshal(receipt.Result.AppliedToolCalls[0].Result, &payload))
	if payload.Encounter == nil || payload.Encounter.Active().Hidden == nil ||
		!reflect.DeepEqual(payload.Encounter.Active().Hidden, before.Active().Hidden) ||
		!reflect.DeepEqual(after.Active().Hidden, before.Active().Hidden) {
		t.Fatal("dismissal ended the existing Hide")
	}
	if m := read(); !m.Dismissed || m.CastID != original.CastID || m.Script.Original != private {
		t.Fatal("dismissal changed unrelated source or original writing")
	}
	var spent int
	c.must(testPool.QueryRow(ctx, `SELECT COALESCE((stats#>>'{srd521,features,pact_slots_spent}')::int,0) FROM player_characters WHERE id=$1`, c.actor).Scan(&spent))
	if spent != 0 {
		t.Fatal("dismissal spent another slot")
	}
	verbal := game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.ExpeditiousRetreatSpell, SlotLevel: 1}
	call("POST", "/confirm", c.request(verbal, c.actor), http.StatusOK)
	control, err := game.ReadEncounter(ctx, testPool, c.campaign)
	c.must(err)
	if control == nil || control.Active().Hidden != nil {
		t.Fatal("actual verbal nonattack control failed to end Hide")
	}
	var history string
	c.must(testPool.QueryRow(ctx, `SELECT COALESCE(string_agg(llm_response||COALESCE(tool_calls::text,''),' '),'') FROM session_logs WHERE campaign_id=$1`, c.campaign).Scan(&history))
	if strings.Contains(history, private) {
		t.Fatal("original text entered public history")
	}
}
