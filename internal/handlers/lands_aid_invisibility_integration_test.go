//go:build integration

package handlers_test

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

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

func TestIntegrationLandsAidRevealsOnlyDamagingDruid(t *testing.T) {
	for _, c := range []struct {
		name, spell    string
		slot           int
		damage, resist bool
		faces          []int
		taken          int
		after          string
	}{
		{"damage", "invisibility", 3, true, false, []int{3, 4, 2}, 7, ""},
		{"fully-prevented", "invisibility", 3, true, true, []int{1, 1, 20}, 0, srd521.InvisibilitySource},
		{"heal-only", "invisibility", 3, false, false, []int{3, 4, 5, 6}, 0, srd521.InvisibilitySource},
		{"greater", "greater-invisibility", 4, true, false, []int{3, 4, 2}, 7, srd521.GreaterInvisibilitySource},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx := t.Context()
			f := newResourceTable(t, "druid", 5, 10)
			f.spend(map[string]any{"subclass": srd521.CircleOfTheLand})
			f.wolfFoe()
			f.spellRuled(f.target)
			if c.resist {
				f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_resistances}','[{"id":"necrotic-resistance","damage_type":"necrotic","name":"Necrotic Resistance","origin":"srd-5.2.1:content/test","ends":"after this case"}]') WHERE id=$1`, f.target)
			}
			// Use the published isolated character entitlement for the genuine
			// separate cast; never write an Invisibility condition or effect row.
			source := newCoverage7Table(t, c.spell)
			var caster uuid.UUID
			f.must(testPool.QueryRow(ctx, `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,level,experience,status,current_location_id,abilities)
     SELECT $2,user_id,'Bram',stats,hp,max_hp,level,experience,'active',$3,abilities FROM player_characters WHERE id=$1 RETURNING id`,
				source.actor, f.campaign, f.location()).Scan(&caster))
			ruling := map[string]any{"profile": "spell-target-v1", "actor_ids": []uuid.UUID{caster}, "location_id": f.location(), "hidden": false, "distance_feet": 0, "line_of_sight": true, "cover": "none", "willing": true}
			f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, f.actor, encodeJSON(t, ruling))
			camp, pc, err := game.ReadActionSnapshot(ctx, testPool, f.campaign, caster, testUserID, false)
			f.must(err)
			cast, err := game.PrepareStoredAction(ctx, testPool, camp, pc, game.ActionIntent{ActorID: caster, Kind: srd521.SpellCast, EntryID: c.spell, SlotLevel: c.slot}, false)
			f.must(err)
			if !cast.Preview.Available {
				t.Fatalf("cast not available: %+v", cast.Preview)
			}
			castReq := f.request(cast.Preview, f.actor)
			if c.spell == srd521.InvisibilitySpell {
				castReq.TargetID = uuid.Nil
				castReq.TargetIDs = []uuid.UUID{f.actor, caster}
			}
			f.roll(castReq)
			check := func(actor uuid.UUID, want string) {
				t.Helper()
				now, err := game.ReadSpellClock(ctx, testPool, f.campaign)
				f.must(err)
				got, err := game.SpellInvisibility(ctx, testPool, f.campaign, actor, now)
				f.must(err)
				if got != want {
					t.Fatalf("actor %s: invisibility=%q, want %q", actor, got, want)
				}
			}
			expected := srd521.InvisibilitySource
			if c.spell == srd521.GreaterInvisibilitySpell {
				expected = srd521.GreaterInvisibilitySource
			}
			check(f.actor, expected)
			start := f.previewIntent(game.ActionIntent{Kind: combat.EncounterStart})
			f.roll(f.request(start, f.target), 18, 14, 1)
			if f.encounter().Active().ID != f.actor || f.encounter().Active().SpellInvisible != expected {
				t.Fatalf("wrong active Druid or missing source: %+v", f.encounter().Active())
			}
			intent := game.ActionIntent{Kind: combat.EncounterLandsAid}
			target := f.target
			if !c.damage {
				intent.EntryID = srd521.LandsAidHealPrefix + f.actor.String()
				target = uuid.Nil
			}
			req := f.request(f.previewIntent(intent), target)
			hp := f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target)
			if c.name == "damage" {
				f.rollsBack(req, c.faces, actionStages[1:]...)
				check(f.actor, expected)
			}
			e := f.featureEngine()
			key := "signed-lands-aid-invisibility-test"
			token, err := auth.GenerateToken(testUserID, key, time.Hour)
			f.must(err)
			q := statedb.New(testPool)
			router := chi.NewRouter()
			router.Use(auth.NewJWTMiddleware(key, q, nil).Authenticate)
			h := &handlers.ActionHandlers{Engine: e, Logger: log.Default()}
			router.Post("/campaigns/{id}/confirm", h.ConfirmAction)
			rpc := func() *httptest.ResponseRecorder {
				input := httptest.NewRequest("POST", "/campaigns/"+f.campaign.String()+"/confirm", strings.NewReader(encodeJSON(t, req)))
				input.Header.Set("Content-Type", "application/json")
				input.Header.Set("Authorization", "Bearer "+token)
				w := httptest.NewRecorder()
				router.ServeHTTP(w, input)
				if w.Code != 200 {
					t.Fatalf("native signed confirm: %d %s", w.Code, w.Body)
				}
				return w
			}
			f.faces.calls, f.faces.faces = 0, c.faces
			first := rpc()
			if f.faces.calls != len(c.faces) {
				t.Fatalf("dice calls=%d, want %d", f.faces.calls, len(c.faces))
			}
			stored, err := e.GetActionReceipt(ctx, f.campaign, req.ActionID)
			f.must(err)
			aid := receiptAs[srd521.LandsAidReceipt](t, stored.Result)
			if len(aid.Results) != 1 || aid.UsesBefore != 2 || aid.UsesAfter != 1 || aid.Results[0].Damage != c.taken || f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != hp-c.taken {
				t.Fatalf("wrong paid outcome: %+v", aid)
			}
			check(f.actor, c.after)
			if f.encounter().Active().SpellInvisible != c.after || f.encounter().Budget.Action {
				t.Fatalf("wrong encounter result: %+v", f.encounter())
			}
			if c.spell == srd521.InvisibilitySpell {
				check(caster, srd521.InvisibilitySource)
			}
			again := rpc()
			if f.faces.calls != len(c.faces) || !jsonEqual(t, json.RawMessage(first.Body.Bytes()), json.RawMessage(again.Body.Bytes())) {
				t.Fatal("receipt replay rerolled or changed output")
			}
		})
	}
}
