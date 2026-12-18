//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"io"
	"net/http"
	"net/http/httptest"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"strings"
	"testing"
)

func TestIntegrationMagicMouthImplant(t *testing.T) {
	for _, class := range []string{"wizard", "bard"} {
		t.Run(class, func(t *testing.T) {
			var f *featureTable
			if class == "wizard" {
				f = newWizardCastTable(t, srd521.MagicMouthSpell, srd521.IdentifySpell)
			} else {
				f = newBardCastTable(t, 3, nil, srd521.MagicMouthSpell)
			}

			ctx := context.Background()
			en := f.featureEngine()
			normal := castIntent(srd521.MagicMouthSpell, 2)
			ritual := castIntent("magic-mouth:ritual", 0)
			f.refused(normal, "GM-attested spoken declaration")
			item := func(name, id string, q, gp int) uuid.UUID {
				props := map[string]any{"srd521_id": id}
				if gp > 0 {
					props["value_gp"] = gp
				}
				var key uuid.UUID
				f.must(testPool.QueryRow(ctx, "INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties) VALUES($1,$2,$3,'misc','common',$4,$5::jsonb) RETURNING id", f.campaign, f.actor, name, q, encodeJSON(t, props)).Scan(&key))
				return key
			}
			object := item("A bell", "bell", 1, 0)
			other := item("Two bells", "bell", 2, 0)
			_ = item("Dust below value", "jade-dust", 1, 9)
			yes, no := true, false
			dist := 30
			d := srd521.MagicMouthDeclaration{Profile: "magic-mouth-declaration-v1", Location: f.location(), Object: object, Distance: &dist, Visible: &yes, CarriedByOther: &no, Spoken: &yes, Message: "PRIVATE MESSAGE " + strings.TrimSpace(strings.Repeat("word ", 23)), DeliverySeconds: 600, TriggerSense: "audible", Trigger: "PRIVATE TRIGGER a silver bell rings", Repeat: &yes}
			if en.SetMagicMouthRuling(ctx, f.campaign, uuid.New(), f.actor, d) == nil {
				t.Fatal("foreign ruling")
			}
			bad := d
			bad.Object = other
			if en.SetMagicMouthRuling(ctx, f.campaign, testUserID, f.actor, bad) == nil {
				t.Fatal("stacked object")
			}
			bad = d
			bad.Message = strings.TrimSpace(strings.Repeat("word ", 26))
			if en.SetMagicMouthRuling(ctx, f.campaign, testUserID, f.actor, bad) == nil {
				t.Fatal("26 words")
			}
			bad = d
			bad.DeliverySeconds = 601
			if en.SetMagicMouthRuling(ctx, f.campaign, testUserID, f.actor, bad) == nil {
				t.Fatal("601 seconds")
			}
			bad = d
			bad.TriggerSense = "telepathic"
			if en.SetMagicMouthRuling(ctx, f.campaign, testUserID, f.actor, bad) == nil {
				t.Fatal("non sensory")
			}
			bad = d
			bad.Spoken = &no
			if en.SetMagicMouthRuling(ctx, f.campaign, testUserID, f.actor, bad) == nil {
				t.Fatal("not spoken")
			}
			routerFor := func(user uuid.UUID) http.Handler {
				q := statedb.New(testPool)
				logger := log.New(io.Discard)
				owner := &handlers.CampaignHandlers{Queries: q, Logger: logger}
				action := &handlers.ActionHandlers{Engine: en, Queries: q, Logger: logger}
				character := &handlers.CharacterHandlers{Queries: q, Logger: logger}
				router := chi.NewRouter()
				router.Use(auth.NewNoOpMiddleware(user).Authenticate)
				router.Route("/campaigns/{id}", func(r chi.Router) {
					routes := owner.CampaignRoutes(r)
					routes.Put("/character/magic-mouth", handlers.AnyRulesWrite, action.SetMagicMouthRuling)
					routes.Get("/character", character.GetCharacter)
					routes.Get("/action", action.GetActionReceipt)
				})
				return router
			}
			owner, foreign := routerFor(testUserID), routerFor(uuid.New())
			call := func(r http.Handler, method, path, body string) *httptest.ResponseRecorder {
				rec := httptest.NewRecorder()
				r.ServeHTTP(rec, httptest.NewRequest(method, "/campaigns/"+f.campaign.String()+path, strings.NewReader(body)))
				return rec
			}
			rawRuling, _ := json.Marshal(map[string]any{"actor_id": f.actor, "ruling": d})
			if rec := call(foreign, "PUT", "/character/magic-mouth", string(rawRuling)); rec.Code < 400 {
				t.Fatal("foreign route")
			}
			if rec := call(owner, "PUT", "/character/magic-mouth", string(rawRuling)); rec.Code != 204 {
				t.Fatalf("owner route %d %s", rec.Code, rec.Body)
			}
			if rec := call(owner, "GET", "/character", ""); rec.Code != 200 || strings.Contains(rec.Body.String(), "PRIVATE MESSAGE") || strings.Contains(rec.Body.String(), "PRIVATE TRIGGER") {
				t.Fatalf("sheet leakage %d %s", rec.Code, rec.Body)
			}
			f.refused(normal, "separate jade dust")
			jade := item("Jade dust", "jade-dust", 2, 10)
			over := 31
			bad = d
			bad.Distance = &over
			f.must(en.SetMagicMouthRuling(ctx, f.campaign, testUserID, f.actor, bad))
			f.refused(normal, "within 30 feet")
			bad = d
			bad.Visible = &no
			f.must(en.SetMagicMouthRuling(ctx, f.campaign, testUserID, f.actor, bad))
			f.refused(normal, "visible object")
			bad = d
			bad.CarriedByOther = &yes
			f.must(en.SetMagicMouthRuling(ctx, f.campaign, testUserID, f.actor, bad))
			f.refused(normal, "carried by another")
			f.must(en.SetMagicMouthRuling(ctx, f.campaign, testUserID, f.actor, d))
			p := f.previewIntent(normal)
			if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != object || !strings.Contains(strings.Join(p.Options, " "), d.Message) {
				t.Fatalf("preview %+v", p)
			}
			req := f.request(p, object)
			changed := d
			changed.Trigger = "changed spoken trigger"
			f.must(en.SetMagicMouthRuling(ctx, f.campaign, testUserID, f.actor, changed))
			if _, err := en.ConfirmAction(ctx, f.campaign, req); err == nil {
				t.Fatal("stale declaration committed")
			}
			f.must(en.SetMagicMouthRuling(ctx, f.campaign, testUserID, f.actor, d))
			req = f.request(f.previewIntent(normal), object)
			f.rollsBack(req, nil, actionStages...)
			req, turn := f.races(req)
			f.replays(req, turn)
			if rec := call(owner, "GET", "/action?action_id="+req.ActionID.String(), ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), "PRIVATE MESSAGE") || !strings.Contains(rec.Body.String(), "PRIVATE TRIGGER") {
				t.Fatalf("private receipt %d %s", rec.Code, rec.Body)
			}
			if rec := call(foreign, "GET", "/action?action_id="+req.ActionID.String(), ""); rec.Code < 400 || strings.Contains(rec.Body.String(), "PRIVATE MESSAGE") || strings.Contains(rec.Body.String(), "PRIVATE TRIGGER") {
				t.Fatal("foreign receipt")
			}
			got := receiptAs[srd521.CohortCastReceipt](t, turn)
			if got.MagicMouth == nil || got.MagicMouth.Declaration.Message != d.Message || got.MagicMouth.Declaration.Trigger != d.Trigger || got.SlotsBefore != got.SlotsAfter+1 || got.TimeAfter-got.TimeBefore != 60 {
				t.Fatalf("cast %+v", got)
			}
			var quantity int
			f.must(testPool.QueryRow(ctx, "SELECT quantity FROM items WHERE id=$1", jade).Scan(&quantity))
			if quantity != 1 {
				t.Fatal("exact component cost", quantity)
			}
			d.Message = "SECOND PRIVATE MESSAGE"
			d.TriggerSense = "visual"
			d.Trigger = "PRIVATE TRIGGER a creature approaches"
			d.Repeat = &no
			f.must(en.SetMagicMouthRuling(ctx, f.campaign, testUserID, f.actor, d))
			req = f.request(f.previewIntent(ritual), object)
			req, turn = f.races(req)
			f.replays(req, turn)
			got = receiptAs[srd521.CohortCastReceipt](t, turn)
			if got.MagicMouth == nil || got.TimeAfter-got.TimeBefore != 660 || got.SlotsBefore != got.SlotsAfter || got.MagicMouth.Declaration.Message != d.Message || *got.MagicMouth.Declaration.Repeat {
				t.Fatalf("ritual %+v", got)
			}
			f.must(testPool.QueryRow(ctx, "SELECT quantity FROM items WHERE id=$1", jade).Scan(&quantity))
			if quantity != 0 {
				t.Fatal("ritual component cost", quantity)
			}
			f.refused(ritual, "separate jade dust")
			var raw []byte
			f.must(testPool.QueryRow(ctx, "SELECT properties FROM items WHERE id=$1", object).Scan(&raw))
			marks, e := srd521.DecodeMagicMouthMarks(raw)
			f.must(e)
			if len(marks) != 2 || !strings.HasPrefix(marks[0].Declaration.Message, "PRIVATE MESSAGE ") || len(strings.Fields(marks[0].Declaration.Message)) != 25 || marks[1].Declaration.Message != d.Message || game.PlayerItemProperties(raw)[srd521.MagicMouthItemKey] != nil {
				t.Fatal("durable and private records", marks)
			}
			var history string
			f.must(testPool.QueryRow(ctx, "SELECT COALESCE(string_agg(llm_response||COALESCE(tool_calls::text,''),' '),'') FROM session_logs WHERE campaign_id=$1", f.campaign).Scan(&history))
			if strings.Contains(history, "PRIVATE MESSAGE") || strings.Contains(history, "PRIVATE TRIGGER") || strings.Contains(history, object.String()) {
				t.Fatal("message leaked to history", history)
			}
		})
	}
}
