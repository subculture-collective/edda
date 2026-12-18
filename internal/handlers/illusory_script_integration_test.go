//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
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

func TestIntegrationIllusoryScriptWriteAndRead(t *testing.T) {
	f := newWarlockTable(t, 1, map[string]any{}, srd521.IllusoryScriptSpell)
	ctx := context.Background()
	en := f.featureEngine()
	cast := castIntent(srd521.IllusoryScriptSpell, 1)
	ritual := castIntent("illusory-script:ritual", 0)
	f.refused(cast, "GM-attested writing declaration")
	reader := func(name string) uuid.UUID {
		var id uuid.UUID
		f.must(testPool.QueryRow(ctx, `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,experience,level,status,abilities,current_location_id)SELECT campaign_id,user_id,$2,stats,hp,max_hp,experience,level,status,abilities,current_location_id FROM player_characters WHERE id=$1 RETURNING id`, f.actor, name).Scan(&id))
		return id
	}
	designated, outsider := reader("Designated reader"), reader("Other reader")
	item := func(name, id string, q int, extra map[string]any) uuid.UUID {
		props := map[string]any{"srd521_id": id}
		for k, v := range extra {
			props[k] = v
		}
		var key uuid.UUID
		f.must(testPool.QueryRow(ctx, "INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties) VALUES($1,$2,$3,'misc','common',$4,$5::jsonb) RETURNING id", f.campaign, f.actor, name, q, encodeJSON(t, props)).Scan(&key))
		return key
	}
	parchment := item("First parchment", "parchment", 1, nil)
	paper := item("Second writing surface", "paper", 1, nil)
	stacked := item("Stack of parchment", "parchment", 2, nil)
	yes, no := true, false
	d := srd521.ScriptDeclaration{Profile: "illusory-script-declaration-v1", Location: f.location(), Material: parchment, TouchSeconds: 60, Suitable: &yes, Original: "PRIVATE ORIGINAL MESSAGE", Readers: []uuid.UUID{designated}, Mode: "alternate", Alternate: "Public alternate story", Handwriting: "Different careful handwriting", Language: "Common"}
	if en.SetScriptRuling(ctx, f.campaign, uuid.New(), f.actor, d) == nil {
		t.Fatal("foreign cast declaration")
	}
	bad := d
	bad.Language = "Elvish"
	if en.SetScriptRuling(ctx, f.campaign, testUserID, f.actor, bad) == nil {
		t.Fatal("unknown class language")
	}
	bad = d
	bad.Readers = []uuid.UUID{uuid.New()}
	if en.SetScriptRuling(ctx, f.campaign, testUserID, f.actor, bad) == nil {
		t.Fatal("foreign reader")
	}
	bad = d
	bad.Material = stacked
	if en.SetScriptRuling(ctx, f.campaign, testUserID, f.actor, bad) == nil {
		t.Fatal("stacked material")
	}
	routerFor := func(user uuid.UUID) http.Handler {
		q := statedb.New(testPool)
		logger := log.New(io.Discard)
		owner := &handlers.CampaignHandlers{Queries: q, Logger: logger}
		action := &handlers.ActionHandlers{Engine: en, Queries: q, Logger: logger}
		character := &handlers.CharacterHandlers{Queries: q, Logger: logger, Pool: testPool}
		router := chi.NewRouter()
		router.Use(auth.NewNoOpMiddleware(user).Authenticate)
		router.Route("/campaigns/{id}", func(r chi.Router) {
			routes := owner.CampaignRoutes(r)
			routes.Put("/character/illusory-script", handlers.AnyRulesWrite, action.SetScriptRuling)
			routes.Put("/character/illusory-script-read", handlers.AnyRulesWrite, action.SetScriptRead)
			routes.Get("/character", character.GetCharacter)
			routes.Get("/action", action.GetActionReceipt)
		})
		return router
	}
	owner, foreign := routerFor(testUserID), routerFor(uuid.New())
	call := func(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(method, "/campaigns/"+f.campaign.String()+path, strings.NewReader(body)))
		return rec
	}
	payload, _ := json.Marshal(map[string]any{"actor_id": f.actor, "ruling": d})
	if rec := call(foreign, "PUT", "/character/illusory-script", string(payload)); rec.Code < 400 {
		t.Fatal("foreign cast route")
	}
	if rec := call(owner, "PUT", "/character/illusory-script", string(payload)); rec.Code != 204 {
		t.Fatalf("cast route %d %s", rec.Code, rec.Body)
	}
	f.refused(cast, "ink worth 10+ GP")
	item("Used bottle", "ink", 1, map[string]any{game.InkUsageKey: 1})
	item("cheap ink", "ink", 1, map[string]any{"value_gp": 9})
	f.refused(cast, "ink worth 10+ GP")
	ink := item("Source ink", "ink", 1, nil)
	bad = d
	bad.TouchSeconds = 59
	f.must(en.SetScriptRuling(ctx, f.campaign, testUserID, f.actor, bad))
	f.refused(cast, "continuous touch")
	f.must(en.SetScriptRuling(ctx, f.campaign, testUserID, f.actor, d))
	f.refused(ritual, "continuous touch")
	f.exec("UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,verbal}','false') WHERE id=$1", f.actor)
	p := f.previewIntent(cast)
	if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != parchment {
		t.Fatalf("S/M cast %+v", p)
	}
	req := f.request(p, parchment)
	f.rollsBack(req, nil, actionStages...)
	req, turn := f.races(req)
	f.replays(req, turn)
	got := receiptAs[srd521.CohortCastReceipt](t, turn)
	if got.SlotsBefore != got.SlotsAfter+1 || got.TimeAfter-got.TimeBefore != 60 || f.number("SELECT quantity FROM items WHERE id=$1", ink) != 0 {
		t.Fatalf("normal cast %+v", got)
	}
	var raw []byte
	f.must(testPool.QueryRow(ctx, "SELECT properties FROM items WHERE id=$1", parchment).Scan(&raw))
	mark, e := srd521.DecodeScriptMark(raw)
	f.must(e)
	if mark == nil || mark.Expires-mark.Started != srd521.ScriptSeconds || game.PlayerItemProperties(raw)[srd521.ScriptItemKey] != nil {
		t.Fatalf("durable private mark %+v", mark)
	}
	view := func(id uuid.UUID) string {
		row, err := statedb.New(testPool).GetPlayerCharacterByID(ctx, dbutil.ToPgtype(id))
		f.must(err)
		sheet, err := game.ProjectCharacterSheet(ctx, testPool, row)
		f.must(err)
		for _, c := range sheet.Capabilities {
			if strings.HasPrefix(c.ID, "illusory-script-read:") {
				return c.Label
			}
		}
		return ""
	}
	for _, id := range []uuid.UUID{f.actor, designated, outsider} {
		if view(id) != "" {
			t.Fatal("read without physical authorization")
		}
	}
	allow := func(actor, item uuid.UUID, b *bool) {
		f.must(en.SetScriptRead(ctx, f.campaign, testUserID, actor, srd521.ScriptReadRuling{Profile: "illusory-script-read-v1", Location: f.location(), Item: item, Readable: b}))
	}
	if en.SetScriptRead(ctx, f.campaign, uuid.New(), outsider, srd521.ScriptReadRuling{Profile: "illusory-script-read-v1", Location: f.location(), Item: parchment, Readable: &yes}) == nil {
		t.Fatal("foreign reading authority")
	}
	allow(outsider, parchment, &no)
	if view(outsider) != "" {
		t.Fatal("unreadable authorized")
	}
	for _, id := range []uuid.UUID{f.actor, designated, outsider} {
		allow(id, parchment, &yes)
	}
	// The actual selected outsider's authenticated sheet projects only the
	// authorized alternate, never the raw mark, reader grant, or original.
	if rec := call(owner, "GET", "/character", ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), d.Alternate) || strings.Contains(rec.Body.String(), d.Original) || strings.Contains(rec.Body.String(), srd521.ScriptReadKey) {
		t.Fatalf("HTTP alternate view %d %s", rec.Code, rec.Body)
	}
	if rec := call(foreign, "GET", "/character", ""); rec.Code < 400 || strings.Contains(rec.Body.String(), d.Alternate) {
		t.Fatal("foreign character read")
	}
	if rec := call(owner, "GET", "/action?action_id="+req.ActionID.String(), ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), d.Original) {
		t.Fatalf("private writer receipt %d %s", rec.Code, rec.Body)
	}
	if rec := call(foreign, "GET", "/action?action_id="+req.ActionID.String(), ""); rec.Code < 400 || strings.Contains(rec.Body.String(), d.Original) {
		t.Fatal("foreign writer receipt")
	}
	if !strings.Contains(view(f.actor), d.Original) || !strings.Contains(view(designated), d.Original) || !strings.Contains(view(outsider), d.Alternate) || !strings.Contains(view(outsider), d.Handwriting) || strings.Contains(view(outsider), d.Original) {
		t.Fatalf("views %q %q %q", view(f.actor), view(designated), view(outsider))
	}
	changed := d
	changed.Readers = []uuid.UUID{outsider}
	changed.TouchSeconds = 660
	f.must(en.SetScriptRuling(ctx, f.campaign, testUserID, f.actor, changed))
	if !strings.Contains(view(outsider), d.Alternate) || !strings.Contains(view(designated), d.Original) {
		t.Fatal("later arbitrary designation changed actual mark")
	}
	f.refused(ritual, "continuous touch")
	f.must(en.SetScriptRuling(ctx, f.campaign, testUserID, f.actor, d))
	// Moving the actual reader breaks its physical authorization, without disclosing new location.
	var remote uuid.UUID
	f.must(testPool.QueryRow(ctx, "INSERT INTO locations(campaign_id,name,location_type) VALUES($1,'Remote','room') RETURNING id", f.campaign).Scan(&remote))
	f.exec("UPDATE player_characters SET current_location_id=$2 WHERE id=$1", outsider, remote)
	if view(outsider) != "" {
		t.Fatal("reader left physical scene")
	}
	f.exec("UPDATE player_characters SET current_location_id=$2 WHERE id=$1", outsider, f.location())
	allow(outsider, parchment, &yes)
	// At 10 days the original writing remains but the alternate illusion ends.
	setClock := func(at int) {
		f.exec("UPDATE campaign_time SET day=$2,hour=$3,minute=$4,second=$5 WHERE campaign_id=$1", f.campaign, at/86400+1, (at/3600)%24, (at/60)%60, at%60)
	}
	setClock(mark.Expires - 1)
	if !strings.Contains(view(outsider), d.Alternate) {
		t.Fatal("illusion ended early")
	}
	setClock(mark.Expires)
	if !strings.Contains(view(outsider), d.Original) {
		t.Fatal("original hidden after duration")
	}
	d.Material = paper
	d.TouchSeconds = 660
	d.Original = "OTHER PRIVATE ORIGINAL"
	d.Mode = "unintelligible"
	d.Readers = nil
	d.Alternate = ""
	d.Handwriting = ""
	d.Language = ""
	secondInk := item("Second ink", "ink", 1, map[string]any{"value_gp": 12})
	f.must(en.SetScriptRuling(ctx, f.campaign, testUserID, f.actor, d))
	req = f.request(f.previewIntent(ritual), paper)
	f.rollsBack(req, nil, actionStages...)
	req, turn = f.races(req)
	f.replays(req, turn)
	got = receiptAs[srd521.CohortCastReceipt](t, turn)
	if got.TimeAfter-got.TimeBefore != 660 || got.SlotsAfter != got.SlotsBefore || f.number("SELECT quantity FROM items WHERE id=$1", secondInk) != 0 {
		t.Fatalf("ritual %+v", got)
	}
	allow(outsider, paper, &yes)
	if !strings.Contains(view(outsider), "Unintelligible") || strings.Contains(view(outsider), d.Original) {
		t.Fatal("unknown script disclosed")
	}
	// Replacing a prepared spell does not remove the source's ongoing right
	// to dismiss its own actual mark.
	f.roll(f.request(f.previewIntent(warlockChoice("replace-spell/illusory-script/detect-magic")), uuid.Nil))
	row, err := statedb.New(testPool).GetPlayerCharacterByID(ctx, dbutil.ToPgtype(f.actor))
	f.must(err)
	sheet, err := game.ProjectCharacterSheet(ctx, testPool, row)
	f.must(err)
	available := false
	for _, sp := range sheet.Spellcasting.Spells {
		if sp.ID == srd521.IllusoryScriptSpell && !sp.Prepared && sp.ChoiceRequired {
			available = true
		}
	}
	if !available {
		t.Fatal("live original caster dismissal not projected after replacement")
	}
	dismiss := castIntent("illusory-script:"+srd521.ScriptDismiss, 0)
	p = f.previewIntent(dismiss)
	if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != paper || len(p.Costs) != 0 {
		t.Fatalf("dismiss preview %+v", p)
	}
	req = f.request(p, paper)
	req, turn = f.races(req)
	f.replays(req, turn)
	if !strings.Contains(view(outsider), d.Original) {
		t.Fatal("voluntary dismissal destroyed or hid original")
	}
	var history string
	f.must(testPool.QueryRow(ctx, "SELECT COALESCE(string_agg(llm_response||COALESCE(tool_calls::text,''),' '),'') FROM session_logs WHERE campaign_id=$1", f.campaign).Scan(&history))
	if strings.Contains(history, "PRIVATE ORIGINAL") || strings.Contains(history, "Public alternate story") {
		t.Fatal("public history leak")
	}
}
