//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"git.subcult.tv/subculture-collective/edda/internal/auth"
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
	"strings"
	"testing"
)

func TestIntegrationIdentifyObject(t *testing.T) {
	f := newWizardCastTable(t, srd521.IdentifySpell, srd521.ContinualFlameSpell)
	ctx := context.Background()
	en := f.featureEngine()
	normal := castIntent("identify", 1)
	ritual := castIntent("identify:ritual", 0)
	f.refused(normal, "touch throughout")
	item := func(id, name string, gp, quantity int, props map[string]any) uuid.UUID {
		var key uuid.UUID
		if props == nil {
			props = map[string]any{}
		}
		props["srd521_id"] = id
		if gp > 0 {
			props["value_gp"] = gp
		}
		f.must(testPool.QueryRow(ctx, `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties) VALUES($1,$2,$3,'misc','common',$4,$5::jsonb) RETURNING id`, f.campaign, f.actor, name, quantity, encodeJSON(t, props)).Scan(&key))
		return key
	}
	wand := item(srd521.MissileWandID, "A wand", 0, 1, map[string]any{srd521.ItemChargesKey: 3})
	cloak := item(srd521.CloakOfProtectionID, "A cloak", 0, 1, nil)
	unknown := item("unknown-magic-object", "Unknown relic", 0, 1, nil)
	badCharge := item(srd521.WandOfMagicDetectionID, "Unrecorded charge wand", 0, 1, map[string]any{srd521.ItemChargesKey: nil})
	item(srd521.IdentifyPearlID, "Pearl", 99, 1, nil)
	short := 59
	continuous := true
	ruling := srd521.IdentifyRuling{Profile: srd521.IdentifyTouchProfile, Location: f.location().String(), Items: []srd521.IdentifyTouch{{ItemID: wand, Seconds: &short, Continuous: &continuous}}}
	f.must(en.SetIdentifyRuling(ctx, f.campaign, testUserID, f.actor, ruling))
	f.refused(normal, "touch throughout")
	short = 60
	f.must(en.SetIdentifyRuling(ctx, f.campaign, testUserID, f.actor, ruling))
	f.refused(normal, "100 GP")
	pearl := item(srd521.IdentifyPearlID, "Pearl", 100, 1, nil)
	f.refused(ritual, "touch throughout")
	continuous = false
	f.must(en.SetIdentifyRuling(ctx, f.campaign, testUserID, f.actor, ruling))
	f.refused(normal, "touch throughout")
	continuous = true
	short = 660
	ruling.Items = append(ruling.Items, srd521.IdentifyTouch{ItemID: cloak, Seconds: &short, Continuous: &continuous}, srd521.IdentifyTouch{ItemID: unknown, Seconds: &short, Continuous: &continuous}, srd521.IdentifyTouch{ItemID: badCharge, Seconds: &short, Continuous: &continuous})
	routerFor := func(user uuid.UUID) http.Handler {
		q := statedb.New(testPool)
		logger := log.New(io.Discard)
		owner := &handlers.CampaignHandlers{Queries: q, Logger: logger}
		action := &handlers.ActionHandlers{Engine: en, Queries: q, Logger: logger}
		character := &handlers.CharacterHandlers{Queries: q, Logger: logger}
		r := chi.NewRouter()
		r.Use(auth.NewNoOpMiddleware(user).Authenticate)
		r.Route("/campaigns/{id}", func(r chi.Router) {
			routes := owner.CampaignRoutes(r)
			routes.Put("/character/identify-touch", handlers.AnyRulesWrite, action.SetIdentifyRuling)
			routes.Get("/character", character.GetCharacter)
			routes.Get("/action", action.GetActionReceipt)
		})
		return r
	}
	base := "/campaigns/" + f.campaign.String()
	owner, foreign := routerFor(testUserID), routerFor(uuid.New())
	call := func(r http.Handler, method, path, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(method, base+path, strings.NewReader(body)))
		return rec
	}
	body, _ := json.Marshal(map[string]any{"actor_id": f.actor, "ruling": ruling})
	if rec := call(foreign, "PUT", "/character/identify-touch", string(body)); rec.Code < 400 {
		t.Fatal("foreign ruling")
	}
	if rec := call(owner, "PUT", "/character/identify-touch", string(body)); rec.Code != 204 {
		t.Fatalf("owner ruling: %d %s", rec.Code, rec.Body)
	}
	// Apply real Continual Flame to the wand. Identify names the live spell
	// from the actual item effect record, not the GM touch ruling.
	item(srd521.RubyDustID, "Ruby dust", 50, 1, nil)
	flame := f.previewIntent(castIntent(srd521.ContinualFlameSpell, 2))
	if !flame.Available {
		t.Fatalf("flame: %+v", flame)
	}
	f.roll(f.request(flame, wand))
	p := f.previewIntent(normal)
	before := campaignSnapshot(t, f.campaign)
	text, _ := json.Marshal(p)
	if !p.Available || len(p.Targets) != 2 || strings.Contains(string(text), "Current charges") || strings.Contains(string(text), "Continual Flame") || strings.Contains(string(text), "Unknown relic") || strings.Contains(string(text), "Unrecorded charge wand") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %s", text)
	}
	req := f.request(p, wand)
	// Change authoritative charge after preview, then restore with a fresh one.
	f.exec(`UPDATE items SET properties=jsonb_set(properties,'{srd521_charges}','2') WHERE id=$1`, wand)
	if _, err := en.ConfirmAction(ctx, f.campaign, req); err == nil {
		t.Fatal("stale charge confirmed")
	}
	f.exec(`UPDATE items SET properties=jsonb_set(properties,'{srd521_charges}','3') WHERE id=$1`, wand)
	req = f.request(f.previewIntent(normal), wand)
	f.rollsBack(req, nil, [2]string{"player_characters", "UPDATE"}, [2]string{"turn_attempts", "INSERT"})
	snap := campaignSnapshot(t, f.campaign)
	restore := rejectHistory(t, "Identify confirmed.")
	_, err := en.ConfirmAction(ctx, f.campaign, req)
	restore()
	if err == nil || campaignSnapshot(t, f.campaign) != snap {
		t.Fatal("history failed to rollback")
	}
	req, turn := f.races(req)
	cast := receiptAs[srd521.CohortCastReceipt](t, turn)
	if cast.TimeAfter-cast.TimeBefore != 60 || cast.SlotsAfter != cast.SlotsBefore-1 || cast.Identified == nil || cast.Identified.Charges == nil || *cast.Identified.Charges != 3 || !strings.Contains(cast.Identified.Summary(), "Continual Flame") || *cast.Identified.AttunementRequired {
		t.Fatalf("receipt: %+v", cast)
	}
	if f.number(`SELECT quantity FROM items WHERE id=$1`, pearl) != 1 {
		t.Fatal("pearl consumed")
	}
	replay, err := en.ConfirmAction(ctx, f.campaign, req)
	if err != nil || !sameTurnResult(turn, replay) {
		t.Fatal("same-ID replay changed")
	}
	if rec := call(owner, "GET", "/action?action_id="+req.ActionID.String(), ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), "Current charges: 3") || !strings.Contains(rec.Body.String(), "Continual Flame") {
		t.Fatalf("receipt: %d %s", rec.Code, rec.Body)
	}
	if rec := call(foreign, "GET", "/action?action_id="+req.ActionID.String(), ""); rec.Code < 400 || strings.Contains(rec.Body.String(), "Current charges") {
		t.Fatal("foreign receipt")
	}
	var history string
	f.must(testPool.QueryRow(ctx, `SELECT COALESCE(string_agg(llm_response||COALESCE(tool_calls::text,''),' '),'') FROM session_logs WHERE campaign_id=$1 AND llm_response LIKE 'Identify confirmed.%'`, f.campaign).Scan(&history))
	if strings.Contains(history, "Current charges") || strings.Contains(history, "A wand") || strings.Contains(history, "Continual Flame") {
		t.Fatal("public disclosure")
	}
	// Ritual consumes no slot, takes eleven minutes and reveals attunement
	// requirement independently of whether the known item is worn or attuned.
	ritualCast := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.previewIntent(ritual), cloak)))
	if ritualCast.TimeAfter-ritualCast.TimeBefore != 660 || ritualCast.SlotsAfter != ritualCast.SlotsBefore || ritualCast.Identified == nil || !*ritualCast.Identified.AttunementRequired || f.number(`SELECT quantity FROM items WHERE id=$1`, pearl) != 1 {
		t.Fatalf("ritual: %+v", ritualCast)
	}
	// A foreign target cannot be selected by forging its UUID.
	bad := f.request(f.previewIntent(normal), wand)
	bad.TargetID = uuid.New()
	if _, err := en.ConfirmAction(ctx, f.campaign, bad); err == nil {
		t.Fatal("foreign target")
	}
	// Read the charge at casting completion, after the actual dawn owner.
	dawnWand := item(srd521.MissileWandID, "Another wand", 0, 1, map[string]any{srd521.ItemChargesKey: 1})
	ruling.Items = append(ruling.Items, srd521.IdentifyTouch{ItemID: dawnWand, Seconds: &short, Continuous: &continuous})
	f.must(en.SetIdentifyRuling(ctx, f.campaign, testUserID, f.actor, ruling))
	f.exec(`UPDATE campaign_time SET day=2,hour=5,minute=59,second=30 WHERE campaign_id=$1`, f.campaign)
	dawnTurn := f.roll(f.request(f.previewIntent(normal), dawnWand), 2, 2)
	dawn := receiptAs[srd521.CohortCastReceipt](t, dawnTurn)
	if dawn.Identified == nil || dawn.Identified.Charges == nil || *dawn.Identified.Charges != 4 || f.number(`SELECT (properties->>'srd521_charges')::int FROM items WHERE id=$1`, dawnWand) != 4 {
		t.Fatalf("dawn: %+v", dawn)
	}
	if strings.Contains(string(dawnTurn.AppliedToolCalls[0].Result), "missile_recharges") {
		t.Fatal("other private wand charge changes disclosed")
	}
	// Actual authorized Ranger cast creates the berry; a trusted fixture
	// handoff preserves its originating cast identity when the Wizard receives it.
	rstats := `{"srd521":{"class":"ranger","abilities":{"strength":10,"dexterity":12,"constitution":14,"intelligence":10,"wisdom":16,"charisma":10},"skills":["survival","stealth","perception"],"armor":"none","hit_dice":1,"casting":{"verbal":true,"somatic":true,"focus":true,"prepared":false,"shield_prepared":false,"slots":0,"spell_cohort":{"profile":"ranger-spell-cohort-isolated-v1","isolated_entitlement":true,"spells":["goodberry"],"slots":[2,0,0,0,0,0,0,0,0]}}}}`
	var ranger uuid.UUID
	f.must(testPool.QueryRow(ctx, `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,experience,level,status,abilities,current_location_id) VALUES($1,$2,'Ranger',$3::jsonb,12,12,0,1,'active','[]',$4) RETURNING id`, f.campaign, testUserID, rstats, f.location()).Scan(&ranger))
	camp, pc, err := game.ReadActionSnapshot(ctx, testPool, f.campaign, ranger, testUserID, false)
	f.must(err)
	stored, err := game.PrepareStoredAction(ctx, testPool, camp, pc, game.ActionIntent{ActorID: ranger, Kind: srd521.SpellCast, EntryID: srd521.GoodberrySpell, SlotLevel: 1}, false)
	f.must(err)
	if !stored.Preview.Available {
		t.Fatalf("actual berry cast unavailable: %+v", stored.Preview)
	}
	berryRequest := engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: stored.Preview.ExpectedRevision, Intent: stored.Preview.Intent, TargetID: ranger}
	_, err = en.ConfirmAction(ctx, f.campaign, berryRequest)
	f.must(err)
	var berry uuid.UUID
	f.must(testPool.QueryRow(ctx, `SELECT id FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND properties#>>'{srd521_goodberry,cast_id}'=$3 ORDER BY id LIMIT 1`, f.campaign, ranger, berryRequest.ActionID.String()).Scan(&berry))
	f.exec(`UPDATE items SET player_character_id=$2 WHERE id=$1`, berry, f.actor)
	ruling.Items = append(ruling.Items, srd521.IdentifyTouch{ItemID: berry, Seconds: &short, Continuous: &continuous})
	f.must(en.SetIdentifyRuling(ctx, f.campaign, testUserID, f.actor, ruling))
	fruit := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.previewIntent(ritual), berry)))
	if fruit.Identified == nil || fruit.Identified.CreatedBy != "Goodberry" || !strings.Contains(fruit.Identified.Summary(), "Created by Goodberry") {
		t.Fatalf("actual spell provenance: %+v", fruit)
	}
}
