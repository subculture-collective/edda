//go:build integration

package handlers_test

import (
	"encoding/json"
	"errors"
	"io"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/config"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/internal/server"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/charmbracelet/log"
	"github.com/google/uuid"
)

func TestIntegrationDispelKnownMajorImageOnly(t *testing.T) {
	ctx := t.Context()
	f := newSorcererTable(t, 13)
	f.entitleCasting([]string{srd521.MajorImageSpell, "fire-bolt"}, nil)
	src := f.actor
	scene := f.location()
	cleric := newClericEnv(t, "Known image dispeller", clericOptions{level: 5, wisdom: 16}, srd521.DispelMagicLow, "cure-wounds")
	var dispeller uuid.UUID
	f.must(testPool.QueryRow(ctx, `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,experience,level,status,abilities,current_location_id)
        SELECT $2,user_id,'Observer',stats,hp,max_hp,experience,level,status,abilities,$3 FROM player_characters WHERE id=$1 RETURNING id`, cleric.mira, f.campaign, scene).Scan(&dispeller))
	yes, no := true, false
	dist := 15
	en := f.featureEngine()
	image := func(actor uuid.UUID, description string, observers []uuid.UUID) uuid.UUID {
		f.actor = actor
		r := srd521.MajorImageRuling{Scene: scene, Point: "Measured known point", Distance: &dist, ClearPath: &yes, Visible: &yes, Kind: "phenomenon", Dimensions: []int{10, 10, 10}, Appearance: description, Sound: "Crackling", Smell: "Cedar", Temperature: "warm", Observers: observers, TouchObservers: observers}
		f.must(en.SetMajorImageRuling(ctx, f.campaign, testUserID, actor, r))
		p := f.request(f.previewIntent(castIntent(srd521.MajorImageSpell, 3)), actor)
		f.roll(p)
		return p.ActionID
	}
	cast := image(src, "Private golden image", []uuid.UUID{dispeller})
	var other uuid.UUID
	f.must(testPool.QueryRow(ctx, `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,experience,level,status,abilities,current_location_id)
        SELECT campaign_id,user_id,'Other Image',(stats #- ARRAY['srd521','casting','concentration']) - ARRAY[$2::text,$3::text],hp,max_hp,experience,level,status,abilities,current_location_id FROM player_characters WHERE id=$1 RETURNING id`, src, srd521.MajorImageMarkKey, srd521.MajorImageRulingKey).Scan(&other))
	sibling := image(other, "Private second image", []uuid.UUID{src})
	f.actor = dispeller
	f.exec(`UPDATE player_characters SET hp=max_hp-8 WHERE id=$1`, dispeller)
	damaged := f.hp()
	healedCast := f.request(f.previewIntent(castIntent("cure-wounds", 1)), dispeller)
	f.roll(healedCast, 4, 4)
	healed := f.hp()
	if healed <= damaged {
		t.Fatal("instantaneous healing did not actually apply")
	}
	var wand uuid.UUID
	f.must(testPool.QueryRow(ctx, `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties)VALUES($1,$2,'Wand of Magic Missiles','misc','uncommon',1,'{"srd521_id":"wand-of-magic-missiles","srd521_charges":7}'::jsonb) RETURNING id`, f.campaign, dispeller).Scan(&wand))
	feet := 120
	d := game.DispelDepictionRuling{Actor: dispeller, Source: src, Cast: cast, Scene: scene, Feet: &feet, Clear: &yes}
	if err := en.DeclareDispelDepiction(ctx, f.campaign, testUserID, d); err == nil {
		t.Fatal("mere authorized observer inferred an illusion")
	}
	touch := game.ActionIntent{Kind: srd521.MajorImageTouch}
	f.roll(f.request(f.previewIntent(touch), uuid.Nil))
	cfg := config.Config{}
	cfg.Server.JWTSecret = "dispel-effect-test"
	router := server.NewRouterWithProvider(log.New(io.Discard), en, statedb.New(testPool), nil, testPool, testUserID, cfg, nil)
	call := func(user uuid.UUID, method, path, body string) *httptest.ResponseRecorder {
		token, err := auth.GenerateToken(user, cfg.Server.JWTSecret, time.Hour)
		f.must(err)
		req := httptest.NewRequest(method, "/api/v1/campaigns/"+f.campaign.String()+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	put := func(user uuid.UUID, r game.DispelDepictionRuling) *httptest.ResponseRecorder {
		return call(user, "PUT", "/character/dispel-depiction", encodeJSON(t, r))
	}
	before := campaignSnapshot(t, f.campaign)
	for _, bad := range []game.DispelDepictionRuling{
		{Actor: dispeller, Source: src, Cast: cast, Scene: scene, Feet: new(int), Clear: &no},
		{Actor: dispeller, Source: src, Cast: uuid.New(), Scene: scene, Feet: &feet, Clear: &yes},
		{Actor: dispeller, Source: other, Cast: sibling, Scene: scene, Feet: &feet, Clear: &yes},
		{Actor: dispeller, Source: src, Cast: cast, Scene: uuid.New(), Feet: &feet, Clear: &yes},
	} {
		if rec := put(testUserID, bad); rec.Code < 400 || strings.Contains(rec.Body.String(), "Private") {
			t.Fatalf("unqualified %d %s", rec.Code, rec.Body)
		}
	}
	feet = 121
	if rec := put(testUserID, d); rec.Code < 400 {
		t.Fatal("121 feet")
	}
	feet = 120
	if rec := put(uuid.New(), d); rec.Code < 400 || campaignSnapshot(t, f.campaign) != before {
		t.Fatal("foreign or refusal mutated")
	}
	if rec := put(testUserID, d); rec.Code != 204 {
		t.Fatalf("ruling %d %s", rec.Code, rec.Body)
	}
	intent := castIntent(srd521.DispelMagicLow, 3)
	path := "/character/action-preview?actor_id=" + dispeller.String() + "&kind=spell-cast&entry_id=dispel-magic&slot_level=3"
	rec := call(testUserID, "GET", path, "")
	var web game.ActionPreview
	f.must(json.Unmarshal(rec.Body.Bytes(), &web))
	term, err := en.PreviewSpellCohort(engine.WithActor(ctx, dispeller), f.campaign, srd521.DispelMagicLow, 3)
	f.must(err)
	if rec.Code != 200 || !web.Available || !term.Available || term.ExpectedRevision != web.ExpectedRevision ||
		!slices.ContainsFunc(web.Targets, func(x game.ActionTarget) bool { return x.ID == cast && x.DistanceFeet != nil && *x.DistanceFeet == 120 }) ||
		strings.Contains(rec.Body.String(), "Private golden image") || strings.Contains(rec.Body.String(), sibling.String()) || strings.Contains(rec.Body.String(), wand.String()) || strings.Contains(rec.Body.String(), healedCast.ActionID.String()) {
		t.Fatalf("preview web=%+v TUI=%+v", web, term)
	}
	req := f.request(f.previewIntent(intent), cast)
	f.exec(`UPDATE player_characters SET updated_at=clock_timestamp() WHERE id=$1`, dispeller)
	if _, err = en.ConfirmAction(ctx, f.campaign, req); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatalf("stale confirmation %v", err)
	}
	if rec := put(testUserID, d); rec.Code != 204 {
		t.Fatalf("fresh %d %s", rec.Code, rec.Body)
	}
	req = f.request(f.previewIntent(intent), cast)
	f.rollsBack(req, nil, actionStages...)
	req, res := f.races(req)
	f.replays(req, res)
	receipt := receiptAs[srd521.CohortCastReceipt](t, res)
	var history, private string
	f.must(testPool.QueryRow(ctx, `SELECT to_jsonb(s)::text FROM session_logs s WHERE campaign_id=$1 AND turn_number=$2`, f.campaign, res.TurnNumber).Scan(&history))
	f.must(testPool.QueryRow(ctx, `SELECT final_result::text FROM turn_attempts WHERE campaign_id=$1 AND id=$2`, f.campaign, req.ActionID).Scan(&private))
	for _, forbidden := range []string{cast.String(), src.String(), "Major Image", "Private golden image", "Known Major Image effect"} {
		if strings.Contains(history, forbidden) {
			t.Fatalf("public selected-image history exposed %q: %s", forbidden, history)
		}
	}
	if !strings.Contains(history, "Dispel Magic confirmed") || !strings.Contains(private, cast.String()) || !strings.Contains(private, "Known Major Image effect") ||
		len(receipt.Results) != 1 || receipt.Results[0].TargetID != cast.String() {
		t.Fatal("private result or public generic outcome lost")
	}

	if f.hp() != healed || f.number(`SELECT count(*) FROM items WHERE id=$1 AND quantity=1 AND properties->>'srd521_charges'='7'`, wand) != 1 || len(receipt.Dispelled) != 1 || receipt.Dispelled[0].CastID != cast.String() ||
		f.number(`SELECT count(*) FROM player_characters WHERE id=$1 AND stats ? $2::text`, src, srd521.MajorImageMarkKey) != 0 ||
		f.number(`SELECT count(*) FROM player_characters WHERE id=$1 AND stats#>>'{srd521,casting,concentration,id}'=$2`, other, sibling.String()) != 1 {
		t.Fatalf("specific source/failure %+v", receipt)
	}
}
