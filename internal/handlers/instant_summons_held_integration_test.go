//go:build integration

package handlers_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestIntegrationInstantSummonsHeldCarrierPrivateAndAtomic(t *testing.T) {
	f := newWizardCastTable(t, srd521.InstantSummonsSpell)
	tctx := t.Context()
	item := func(name, props string) uuid.UUID {
		var id uuid.UUID
		f.must(testPool.QueryRow(tctx, `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties) VALUES($1,$2,$3,'misc','common',1,$4::jsonb) RETURNING id`, f.campaign, f.actor, name, props).Scan(&id))
		return id
	}
	object := item("PRIVATE CHAIN", `{"srd521_id":"chain"}`)
	gem := item("Sapphire", `{"srd521_id":"sapphire","value_gp":1000}`)
	y, seconds, dimension := true, 60, 30
	r := srd521.SummonsTouchRuling{Profile: "instant-summons-touch-v1", Location: f.location(), Sapphires: []srd521.SummonsItemTouch{{ItemID: gem, Continuous: &y, Seconds: &seconds}}, Objects: []srd521.SummonsObjectTouch{{Touch: srd521.SummonsItemTouch{ItemID: object, Continuous: &y, Seconds: &seconds}, LongestInches: &dimension}}}
	en := f.featureEngine()
	f.must(en.SetInstantSummonsRuling(tctx, f.campaign, testUserID, f.actor, r))
	cast := f.request(f.cast(srd521.InstantSummonsSpell, 6), object)
	original := receiptAs[srd521.CohortCastReceipt](t, f.roll(cast))
	if original.InstantSummons == nil {
		t.Fatal("missing original mark")
	}
	intent := game.ActionIntent{Kind: srd521.ItemUse, EntryID: gem.String() + game.InstantSummonsCrushSuffix}
	if p := f.previewIntent(intent); !p.Available {
		t.Fatalf("an object in the caster's own pack: %+v", p)
	}
	var carrier, location, newLocation uuid.UUID
	f.must(testPool.QueryRow(tctx, `INSERT INTO locations(campaign_id,name,location_type) VALUES($1,'PRIVATE OLD ROOM','room') RETURNING id`, f.campaign).Scan(&location))
	f.must(testPool.QueryRow(tctx, `INSERT INTO locations(campaign_id,name,location_type) VALUES($1,'PRIVATE NEW ROOM','room') RETURNING id`, f.campaign).Scan(&newLocation))
	f.must(testPool.QueryRow(tctx, `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,experience,level,status,abilities,current_location_id) SELECT campaign_id,user_id,'PRIVATE CARRIER',stats,hp,max_hp,experience,level,'active',abilities,$2 FROM player_characters WHERE id=$1 RETURNING id`, f.actor, f.location()).Scan(&carrier))
	handoff := game.SummonsHandoff{From: f.actor, To: carrier, Location: f.location(), Object: object, Accepted: true}
	if err := en.DeclareSummonsHandoff(tctx, f.campaign, uuid.New(), handoff); err == nil {
		t.Fatal("foreign handoff")
	}
	f.must(en.DeclareSummonsHandoff(tctx, f.campaign, testUserID, handoff))
	f.exec("UPDATE player_characters SET current_location_id=$2 WHERE id=$1", carrier, location)
	p := f.previewIntent(intent)
	raw, err := json.Marshal(p)
	f.must(err)
	for _, private := range []string{"PRIVATE CARRIER", "PRIVATE OLD ROOM", carrier.String(), location.String(), object.String()} {
		if strings.Contains(string(raw), private) {
			t.Fatalf("preview leaks %q", private)
		}
	}
	req := f.request(p, uuid.Nil)
	f.exec("UPDATE player_characters SET current_location_id=$2 WHERE id=$1", carrier, newLocation)
	if _, err := en.ConfirmAction(tctx, f.campaign, req); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatalf("stale carrier location: %v", err)
	}
	req = f.request(f.previewIntent(intent), uuid.Nil)
	f.rollsBack(req, nil, [2]string{"items", "DELETE"}, [2]string{"items", "UPDATE"}, [2]string{"session_logs", "INSERT"})
	req, turn := f.races(req)
	result := receiptAs[srd521.ItemReceipt](t, turn)
	if result.HeldSummons == nil || result.HeldSummons.Carrier != "PRIVATE CARRIER" || result.HeldSummons.Location != "PRIVATE NEW ROOM" || result.Action != "magic" {
		t.Fatalf("wrong private receipt %+v", result)
	}
	var gemCount int
	var owner uuid.UUID
	var props []byte
	f.must(testPool.QueryRow(tctx, `SELECT count(*) FROM items WHERE id=$1`, gem).Scan(&gemCount))
	f.must(testPool.QueryRow(tctx, `SELECT player_character_id,properties FROM items WHERE id=$1`, object).Scan(&owner, &props))
	marks, err := srd521.DecodeSummonsMarks(props)
	f.must(err)
	if gemCount != 0 || owner != carrier || len(marks) != 0 {
		t.Fatalf("consumption/mark/carrier incorrect")
	}
	var history string
	f.must(testPool.QueryRow(tctx, `SELECT llm_response||COALESCE(tool_calls::text,'') FROM session_logs WHERE campaign_id=$1 AND turn_number=$2`, f.campaign, turn.TurnNumber).Scan(&history))
	for _, secret := range []string{"PRIVATE CARRIER", "PRIVATE NEW ROOM", "PRIVATE CHAIN", gem.String(), object.String(), carrier.String(), newLocation.String()} {
		if strings.Contains(history, secret) {
			t.Fatalf("public history leaked %q", secret)
		}
	}
	f.replays(req, turn)
	if lost, err := en.GetActionReceipt(engine.WithActor(tctx, carrier), f.campaign, req.ActionID); err != nil || lost != nil {
		t.Fatalf("foreign actor receipt: %v %+v", err, lost)
	}
	saved, err := en.GetActionReceipt(engine.WithActor(tctx, f.actor), f.campaign, req.ActionID)
	f.must(err)
	if saved == nil || saved.Result == nil || !strings.Contains(saved.Result.Narrative, "PRIVATE CARRIER") {
		t.Fatalf("private actor reconnect %+v", saved)
	}
}
