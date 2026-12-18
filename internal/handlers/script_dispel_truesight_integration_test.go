//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"slices"
	"strings"
	"testing"
)

func TestIntegrationScriptTruesightAndDirectDispel(t *testing.T) {
	ctx := context.Background()
	f := newWarlockTable(t, 1, map[string]any{}, srd521.IllusoryScriptSpell)
	writer := f.actor
	origin := f.location()
	e := newClericEnv(t, "Source reader", clericOptions{level: 11, wisdom: 16}, srd521.TrueSeeingSpell)
	var reader uuid.UUID
	f.must(testPool.QueryRow(ctx, `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,experience,level,status,abilities,current_location_id)SELECT $2,user_id,'Reader',stats,hp,max_hp,experience,level,status,abilities,$3 FROM player_characters WHERE id=$1 RETURNING id`, e.mira, f.campaign, origin).Scan(&reader))
	dispellerEnv := newClericEnv(t, "Source dispeller", clericOptions{level: 5, wisdom: 16}, srd521.DispelMagicLow)
	var dispeller uuid.UUID
	f.must(testPool.QueryRow(ctx, `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,experience,level,status,abilities,current_location_id)SELECT $2,user_id,'Dispeller',stats,hp,max_hp,experience,level,status,abilities,$3 FROM player_characters WHERE id=$1 RETURNING id`, dispellerEnv.mira, f.campaign, origin).Scan(&dispeller))
	var other uuid.UUID
	f.must(testPool.QueryRow(ctx, `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,experience,level,status,abilities,current_location_id)SELECT campaign_id,user_id,'Other reader',stats,hp,max_hp,experience,level,status,abilities,current_location_id FROM player_characters WHERE id=$1 RETURNING id`, writer).Scan(&other))
	insert := func(owner uuid.UUID, name, id string, extra map[string]any) uuid.UUID {
		props := map[string]any{"srd521_id": id}
		for k, v := range extra {
			props[k] = v
		}
		var key uuid.UUID
		f.must(testPool.QueryRow(ctx, `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties)VALUES($1,$2,$3,'misc','common',1,$4::jsonb)RETURNING id`, f.campaign, owner, name, encodeJSON(t, props)).Scan(&key))
		return key
	}
	paper := insert(writer, "Known written parchment", "parchment", map[string]any{"unrelated": "retained"})
	insert(writer, "Actual ink", "ink", nil)
	powder := insert(reader, "Mushroom powder", "mushroom-powder", map[string]any{"value_gp": 25})
	yes, no := true, false
	d := srd521.ScriptDeclaration{Profile: "illusory-script-declaration-v1", Location: origin, Material: paper, TouchSeconds: 60, Suitable: &yes, Original: "SECRET TRUE SCRIPT 1616", Mode: "alternate", Alternate: "FALSE SCRIPT 1616", Handwriting: "Other handwriting", Language: "Common"}
	en := f.featureEngine()
	f.must(en.SetScriptRuling(ctx, f.campaign, testUserID, writer, d))
	f.roll(f.request(f.previewIntent(castIntent(srd521.IllusoryScriptSpell, 1)), paper))
	view := func(actor uuid.UUID) string {
		row, err := statedb.New(testPool).GetPlayerCharacterByID(ctx, dbutil.ToPgtype(actor))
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
	allow := func(actor uuid.UUID, feet int, readable, clear *bool) {
		known := actor == dispeller
		f.must(en.SetScriptRead(ctx, f.campaign, testUserID, actor, srd521.ScriptReadRuling{Profile: "illusory-script-read-v1", Location: origin, Item: paper, Readable: readable, Distance: &feet, ClearPath: clear, EffectKnown: &known}))
	}
	for _, actor := range []uuid.UUID{writer, reader, other, dispeller} {
		allow(actor, 5, &yes, &yes)
	}
	if strings.Contains(view(reader), d.Original) || !strings.Contains(view(reader), d.Alternate) {
		t.Fatal("non-Truesight reader found original")
	}
	f.actor = reader
	trueCast := f.request(f.previewIntent(castIntent(srd521.TrueSeeingSpell, 6)), reader)
	trueResult := receiptAs[srd521.CohortCastReceipt](t, f.roll(trueCast))
	if view(reader) != "" {
		t.Fatal("changed actor inherited measured grant")
	}
	allow(reader, 5, &yes, &yes)
	if f.number("SELECT quantity FROM items WHERE id=$1", powder) != 0 || !strings.Contains(view(reader), d.Original) {
		t.Fatalf("actual Truesight did not reveal original: %q", view(reader))
	}
	if strings.Contains(view(other), d.Original) || !strings.Contains(view(other), d.Alternate) {
		t.Fatal("Truesight spread to other reader")
	}
	// A different actual reader cannot inherit the saved source by copying
	// the effect row: the completed True Seeing receipt names its recipient.
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],(SELECT stats->$3 FROM player_characters WHERE id=$2)) WHERE id=$1`, other, reader, srd521.RangerEffectsKey)
	if !strings.Contains(view(other), d.Alternate) {
		t.Fatal("forged recipient got Truesight")
	}
	f.exec(`UPDATE player_characters SET stats=stats-$2::text WHERE id=$1`, other, srd521.RangerEffectsKey)
	allow(reader, 121, &yes, &yes)
	if !strings.Contains(view(reader), d.Alternate) {
		t.Fatal("out-of-range Truesight")
	}
	allow(reader, 120, &yes, &no)
	if !strings.Contains(view(reader), d.Alternate) {
		t.Fatal("blocked Truesight")
	}
	allow(reader, 120, &no, &yes)
	if view(reader) != "" {
		t.Fatal("unreadable item")
	}
	f.actor = dispeller
	allow(dispeller, 120, &no, &yes)
	p := f.previewIntent(castIntent(srd521.DispelMagicLow, 3))
	has := func(p *game.ActionPreview) bool {
		return slices.ContainsFunc(p.Targets, func(t game.ActionTarget) bool { return t.ID == paper })
	}
	if has(p) {
		t.Fatal("unreadable effect offered")
	}
	// Physically readable is not knowledge of an undisclosed magical effect.
	feet := 120
	f.must(en.SetScriptRead(ctx, f.campaign, testUserID, dispeller, srd521.ScriptReadRuling{Profile: "illusory-script-read-v1", Location: origin, Item: paper, Readable: &yes, Distance: &feet, ClearPath: &yes, EffectKnown: &no}))
	if has(f.previewIntent(castIntent(srd521.DispelMagicLow, 3))) {
		t.Fatal("unknown magical effect exposed in preview")
	}
	allow(reader, 120, &yes, &yes)
	allow(dispeller, 120, &yes, &yes)
	if !strings.Contains(view(reader), d.Original) {
		t.Fatal("120 feet not included")
	}
	// At the exact real True Seeing expiry, the original is hidden again.
	at := trueResult.TimeAfter + 3600
	f.exec("UPDATE campaign_time SET day=$2,hour=$3,minute=$4,second=$5 WHERE campaign_id=$1", f.campaign, at/86400+1, (at/3600)%24, (at/60)%60, at%60)
	if !strings.Contains(view(reader), d.Alternate) {
		t.Fatal("expired Truesight still revealed original")
	}
	p = f.previewIntent(castIntent(srd521.DispelMagicLow, 3))
	if !p.Available || !has(p) {
		t.Fatalf("effect missing: %+v", p)
	}
	req := f.request(p, paper)
	allow(dispeller, 121, &yes, &yes)
	before := campaignSnapshot(t, f.campaign)
	if _, err := f.featureEngine().ConfirmAction(ctx, f.campaign, req); err == nil || campaignSnapshot(t, f.campaign) != before {
		t.Fatal("stale access committed")
	}
	if has(f.previewIntent(castIntent(srd521.DispelMagicLow, 3))) {
		t.Fatal("out-of-range effect offered")
	}
	allow(dispeller, 120, &yes, &yes)
	var remote uuid.UUID
	f.must(testPool.QueryRow(ctx, "INSERT INTO locations(campaign_id,name,location_type)VALUES($1,'Other chamber','room')RETURNING id", f.campaign).Scan(&remote))
	f.exec("UPDATE player_characters SET current_location_id=$2,updated_at=clock_timestamp() WHERE id=$1", dispeller, remote)
	f.exec("UPDATE player_characters SET current_location_id=$2,updated_at=clock_timestamp() WHERE id=$1", dispeller, origin)
	if has(f.previewIntent(castIntent(srd521.DispelMagicLow, 3))) {
		t.Fatal("old measurement revived after returning")
	}
	allow(dispeller, 120, &yes, &yes)
	req = f.request(f.previewIntent(castIntent(srd521.DispelMagicLow, 3)), paper)
	foreign := req
	foreign.ActionID, foreign.TargetID = uuid.New(), uuid.New()
	if _, err := f.featureEngine().ConfirmAction(ctx, f.campaign, foreign); err == nil {
		t.Fatal("foreign target")
	}
	f.rollsBack(req, nil, append(actionStages, [2]string{"items", "UPDATE"})...)
	req, turn := f.races(req)
	f.replays(req, turn)
	receipt := receiptAs[srd521.CohortCastReceipt](t, turn)
	if receipt.SlotsBefore != receipt.SlotsAfter+1 || len(receipt.Dispelled) != 1 || len(receipt.DispelChecks) != 0 || !strings.Contains(receipt.Reason, "Both original and illusory writing disappear") {
		t.Fatalf("dispel receipt %+v", receipt)
	}
	for _, actor := range []uuid.UUID{writer, reader, other, dispeller} {
		if view(actor) != "" {
			t.Fatalf("writing survived: %q", view(actor))
		}
	}
	var raw []byte
	f.must(testPool.QueryRow(ctx, `SELECT properties FROM items WHERE id=$1 AND quantity=1`, paper).Scan(&raw))
	if strings.Contains(string(raw), d.Original) || strings.Contains(string(raw), d.Alternate) || !strings.Contains(string(raw), "retained") {
		t.Fatalf("item erase incorrect: %s", raw)
	}
	if has(f.previewIntent(castIntent(srd521.DispelMagicLow, 3))) {
		t.Fatal("dispelled mark offered again")
	}
	var history string
	f.must(testPool.QueryRow(ctx, `SELECT COALESCE(string_agg(llm_response||COALESCE(tool_calls::text,''),' '),'') FROM session_logs WHERE campaign_id=$1`, f.campaign).Scan(&history))
	if strings.Contains(history, d.Original) || strings.Contains(history, d.Alternate) {
		t.Fatal("public history leaked writing")
	}
	encoded, _ := json.Marshal(receipt)
	if strings.Contains(string(encoded), d.Original) || strings.Contains(string(encoded), d.Alternate) {
		t.Fatal("dispel receipt leaked writing")
	}
}

func TestIntegrationScriptDispelReadsActualHigherCastSlot(t *testing.T) {
	ctx := context.Background()
	f := newWarlockTable(t, 9, map[string]any{}, srd521.IllusoryScriptSpell)
	writer := f.actor
	h := newResourceTable(t, "paladin", 13, 16)
	h.entitlePaladinCasting(srd521.DispelMagicLow)
	var dispeller uuid.UUID
	f.must(testPool.QueryRow(ctx, `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,experience,level,status,abilities,current_location_id)SELECT $2,user_id,'Higher source dispeller',stats,hp,max_hp,experience,level,status,abilities,$3 FROM player_characters WHERE id=$1 RETURNING id`, h.actor, f.campaign, f.location()).Scan(&dispeller))
	var paper uuid.UUID
	f.must(testPool.QueryRow(ctx, `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties)VALUES($1,$2,'Paper','misc','common',1,'{"srd521_id":"paper"}')RETURNING id`, f.campaign, writer).Scan(&paper))
	f.exec(`INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties)VALUES($1,$2,'Actual ink','misc','common',1,'{"srd521_id":"ink"}')`, f.campaign, writer)
	yes := true
	feet := 5
	d := srd521.ScriptDeclaration{Profile: "illusory-script-declaration-v1", Location: f.location(), Material: paper, TouchSeconds: 60, Suitable: &yes, Original: "PRIVATE HIGHER ORIGINAL", Mode: "unintelligible"}
	en := f.featureEngine()
	f.must(en.SetScriptRuling(ctx, f.campaign, testUserID, writer, d))
	cast := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.previewIntent(castIntent(srd521.IllusoryScriptSpell, 5)), paper)))
	if cast.SlotLevel != 5 {
		t.Fatal("wrong source paid slot")
	}
	f.must(en.SetScriptRead(ctx, f.campaign, testUserID, dispeller, srd521.ScriptReadRuling{Profile: "illusory-script-read-v1", Location: f.location(), Item: paper, Readable: &yes, Distance: &feet, ClearPath: &yes, EffectKnown: &yes}))
	f.actor = dispeller
	req := f.request(f.previewIntent(castIntent(srd521.DispelMagicLow, 3)), paper)
	miss := receiptAs[srd521.CohortCastReceipt](t, f.roll(req, 11))
	if len(miss.Dispelled) != 0 || len(miss.DispelChecks) != 1 || miss.DispelChecks[0].Check.Total != 14 || miss.DispelChecks[0].Check.Outcome != "failure" {
		t.Fatalf("DC15 source failure: %+v", miss)
	}
	if f.number(`SELECT (properties ? 'srd521_illusory_script')::int FROM items WHERE id=$1`, paper) != 1 {
		t.Fatal("failed check erased writing")
	}
	f.must(en.SetScriptRead(ctx, f.campaign, testUserID, dispeller, srd521.ScriptReadRuling{Profile: "illusory-script-read-v1", Location: f.location(), Item: paper, Readable: &yes, Distance: &feet, ClearPath: &yes, EffectKnown: &yes}))
	req = f.request(f.previewIntent(castIntent(srd521.DispelMagicLow, 4)), paper)
	f.rollsBack(req, []int{12}, append(actionStages, [2]string{"items", "UPDATE"})...)
	req, result := f.races(req, 12)
	f.replays(req, result)
	success := receiptAs[srd521.CohortCastReceipt](t, result)
	if len(success.Dispelled) != 1 || len(success.DispelChecks) != 1 || success.DispelChecks[0].Check.Total != 15 || success.DispelChecks[0].Check.Outcome != "success" || f.number(`SELECT (properties ? 'srd521_illusory_script')::int FROM items WHERE id=$1`, paper) != 0 {
		t.Fatalf("DC15 source success: %+v", success)
	}
}
