//go:build integration

package handlers_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestIntegrationSummonDragonManifestation(t *testing.T) {
	f := newSorcererChoiceTable(t, 13, map[string]any{"subclass": srd521.DraconicSorcery})
	route := func(user uuid.UUID) http.Handler {
		q := statedb.New(testPool)
		logger := log.New(io.Discard)
		c := &handlers.CampaignHandlers{Queries: q, Logger: logger}
		a := &handlers.ActionHandlers{Queries: q, Engine: f.featureEngine(), Logger: logger}
		r := chi.NewRouter()
		r.Use(auth.NewNoOpMiddleware(user).Authenticate)
		r.Route("/campaigns/{id}", func(r chi.Router) {
			c.CampaignRoutes(r).Put("/character/summon-dragon", handlers.AnyRulesWrite, a.SummonDragonPlacement)
		})
		return r
	}
	owner, foreign := route(testUserID), route(uuid.New())
	yes, no, dist, far := true, false, 60, 61
	d := srd521.DragonPlacement{SanctumCube: srd521.SanctumCube{Location: f.location(), Point: uuid.New(), Corner: []int{5, 10, 15}, Side: 10}, Distance: &dist, ClearPath: &yes, Visible: &yes, Unoccupied: &yes}
	call := func(h http.Handler, p srd521.DragonPlacement) int {
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, httptest.NewRequest(http.MethodPut, "/campaigns/"+f.campaign.String()+"/character/summon-dragon", strings.NewReader(string(encodeJSON(t, map[string]any{"actor_id": f.actor, "placement": p})))))
		return rr.Code
	}
	if call(foreign, d) < 400 {
		t.Fatal("foreign accepted")
	}
	bad := []srd521.DragonPlacement{d, d, d, d}
	bad[0].Distance = &far
	bad[1].Unoccupied = &no
	bad[2].Visible = &no
	bad[3].Side = 5
	for i, b := range bad {
		if code := call(owner, b); code != 422 {
			t.Fatalf("invalid %d: %d", i, code)
		}
	}
	if code := call(owner, d); code != 204 {
		t.Fatalf("valid placement: %d", code)
	}
	spell := srd521.SummonDragonSpell + ":cold-fire"
	var item uuid.UUID
	f.must(testPool.QueryRow(t.Context(), `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties) VALUES($1,$2,'Dragon-engraved ornament','misc','common',1,'{"srd521_id":"dragon-engraved-object","value_gp":499}') RETURNING id`, f.campaign, f.actor).Scan(&item))
	f.refused(castIntent(spell, 6), "500 GP")
	f.exec(`UPDATE items SET properties=jsonb_set(properties,'{value_gp}','500') WHERE id=$1`, item)
	snapshot := campaignSnapshot(t, f.campaign)
	p := f.cast(spell, 6)
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "spell-slot-6", Amount: 1}) || len(p.Targets) != 1 || p.Targets[0].ID != d.Point || campaignSnapshot(t, f.campaign) != snapshot {
		t.Fatalf("preview %+v", p)
	}
	req := f.request(p, d.Point)
	f.rollsBack(req, nil, append(actionStages, [2]string{"npcs", "INSERT"})...)
	req, done := f.races(req)
	f.replays(req, done)
	r := receiptAs[srd521.CohortCastReceipt](t, done)
	if r.After == nil || r.After.ID != req.ActionID.String() || r.After.ExpiresAt-r.After.StartedAt != 3600 || r.SlotsBefore-r.SlotsAfter != 1 || r.SlotLevel != 6 || f.number(`SELECT quantity FROM items WHERE id=$1`, item) != 1 {
		t.Fatalf("cast %+v", r)
	}
	var raw []byte
	var id, loc uuid.UUID
	var hp int
	f.must(testPool.QueryRow(t.Context(), `SELECT id,location_id,hp,properties->'srd521_draconic_spirit' FROM npcs WHERE campaign_id=$1 AND alive AND properties ? 'srd521_draconic_spirit'`, f.campaign).Scan(&id, &loc, &hp, &raw))
	var m srd521.DraconicManifest
	f.must(json.Unmarshal(raw, &m))
	stat, err := m.Record()
	if err != nil || hp != 60 || loc != f.location() || stat.AC != 20 || stat.ProficiencyBonus != 5 || stat.Speeds["walk"] != 30 || stat.Speeds["fly"] != 60 || stat.Speeds["swim"] != 30 || len(stat.Sizes) != 1 || stat.Sizes[0] != "large" || stat.Type != "dragon" || stat.Alignment != "neutral" || stat.Abilities["strength"].Score != 19 || len(stat.Abilities) != 6 {
		t.Fatalf("manifest %+v %+v %v", m, stat, err)
	}
	if r.Results[0].TargetID != id.String() {
		t.Fatal("receipt not bound to NPC")
	}
	if code := call(owner, d); code != 204 {
		t.Fatalf("restage %d", code)
	}
	f.refused(castIntent(spell, 5), "occupied")
	f.act(srd521.EndConcentration, "", uuid.Nil)
	if f.number(`SELECT count(*) FROM npcs WHERE id=$1 AND alive`, id) != 0 {
		t.Fatal("ended concentration left manifested spirit")
	}
	if code := call(owner, d); code != 204 {
		t.Fatalf("restage %d", code)
	}
	five, err := f.featureEngine().ConfirmAction(t.Context(), f.campaign, f.request(f.cast(spell, 5), d.Point))
	f.must(err)
	rr := receiptAs[srd521.CohortCastReceipt](t, five)
	if rr.Results[0].HPAfter == nil || *rr.Results[0].HPAfter != 50 || !strings.Contains(rr.Results[0].Outcome, "AC 19") {
		t.Fatalf("L5 result %+v", rr)
	}
	f.act(srd521.ShortRest, "", uuid.Nil)
	if f.number(`SELECT count(*) FROM npcs WHERE campaign_id=$1 AND alive AND properties ? 'srd521_draconic_spirit'`, f.campaign) != 0 {
		t.Fatal("spirit survived exact one-hour Short Rest")
	}
	if code := call(owner, d); code != 204 {
		t.Fatalf("restage %d", code)
	}
	_, err = f.featureEngine().ConfirmAction(t.Context(), f.campaign, f.request(f.cast(spell, 5), d.Point))
	f.must(err)
	tx, err := testPool.Begin(t.Context())
	f.must(err)
	_, _, _, err = db.AdvanceCampaignTime(t.Context(), tx, f.campaign, 1, 0)
	f.must(err)
	f.must(tx.Commit(t.Context()))
	if f.number(`SELECT count(*) FROM npcs WHERE campaign_id=$1 AND alive AND properties ? 'srd521_draconic_spirit'`, f.campaign) != 0 {
		t.Fatal("spirit survived exact generic clock advance")
	}
}
