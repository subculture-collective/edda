//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"slices"
	"strings"
	"testing"
)

func TestIntegrationInstantSummonsMark(t *testing.T) {
	f := newWizardCastTable(t, srd521.InstantSummonsSpell, srd521.IdentifySpell)
	ctx := context.Background()
	en := f.featureEngine()
	normal := castIntent(srd521.InstantSummonsSpell, 6)
	ritual := castIntent("instant-summons:ritual", 0)
	f.refused(normal, "isn't linked to an object yet")
	item := func(name, id string, quantity, gp int) uuid.UUID {
		props := map[string]any{"srd521_id": id}
		if gp > 0 {
			props["value_gp"] = gp
		}
		var key uuid.UUID
		f.must(testPool.QueryRow(ctx, "INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties) VALUES($1,$2,$3,'misc','common',$4,$5::jsonb) RETURNING id", f.campaign, f.actor, name, quantity, encodeJSON(t, props)).Scan(&key))
		return key
	}
	chain := item("PRIVATE CHAIN NAME", "chain", 1, 0)
	ladder := item("Ladder", "ladder", 1, 0)
	tooLong := item("Too long", "longsword", 1, 0)
	stacked := item("Two swords", "longsword", 2, 0)
	unknown := item("Unknown object", "unknown-weight", 1, 0)
	low := item("Cheap sapphire", "sapphire", 1, 999)
	stackedGem := item("Several gems", "sapphire", 2, 1000)
	first := item("First distinct sapphire", "sapphire", 1, 1000)
	second := item("Second distinct sapphire", "sapphire", 1, 1250)
	pearl := item("Pearl", "pearl", 1, 100)
	_ = pearl
	yes, no := true, false
	short, long := 60, 660
	dim, over := 72, 73
	touch := func(id uuid.UUID, n *int, b *bool) srd521.IdentifyTouch {
		return srd521.IdentifyTouch{ItemID: id, Seconds: n, Continuous: b}
	}
	r := srd521.SummonsTouchRuling{Profile: "instant-summons-touch-v1", Location: f.location(), Sapphires: []srd521.IdentifyTouch{touch(low, &long, &yes), touch(first, &short, &yes)}, Objects: []srd521.SummonsObjectTouch{
		{Touch: touch(chain, &long, &yes), LongestInches: &dim}, {Touch: touch(ladder, &long, &yes), LongestInches: &dim}, {Touch: touch(tooLong, &long, &yes), LongestInches: &over}, {Touch: touch(unknown, &long, &yes), LongestInches: &dim},
	}}
	if err := en.SetInstantSummonsRuling(ctx, f.campaign, uuid.New(), f.actor, r); err == nil {
		t.Fatal("foreign GM ruling")
	}
	r.Sapphires[1].Continuous = &no
	f.must(en.SetInstantSummonsRuling(ctx, f.campaign, testUserID, f.actor, r))
	f.refused(normal, "unused sapphire worth 1,000+ GP that you touch")
	r.Sapphires[1].Continuous = &yes
	f.must(en.SetInstantSummonsRuling(ctx, f.campaign, testUserID, f.actor, r))
	f.refused(ritual, "unused sapphire worth 1,000+ GP that you touch")
	bad := r
	bad.Sapphires = append(bad.Sapphires, touch(chain, &long, &yes))
	if err := en.SetInstantSummonsRuling(ctx, f.campaign, testUserID, f.actor, bad); err == nil {
		t.Fatal("sapphire/object same identity")
	}
	bad = r
	bad.Objects = append(bad.Objects, srd521.SummonsObjectTouch{Touch: touch(stacked, &long, &yes), LongestInches: &dim})
	if err := en.SetInstantSummonsRuling(ctx, f.campaign, testUserID, f.actor, bad); err == nil {
		t.Fatal("stacked object accepted")
	}
	bad = r
	bad.Sapphires = append(bad.Sapphires, touch(stackedGem, &long, &yes))
	if err := en.SetInstantSummonsRuling(ctx, f.campaign, testUserID, f.actor, bad); err == nil {
		t.Fatal("stacked gem accepted")
	}
	p := f.previewIntent(normal)
	if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != chain || !strings.Contains(strings.Join(p.Options, " "), "First distinct sapphire") {
		t.Fatalf("preview %+v", p)
	}
	req := f.request(p, chain)
	f.rollsBack(req, nil, actionStages...)
	req, turn := f.races(req)
	f.replays(req, turn)
	got := receiptAs[srd521.CohortCastReceipt](t, turn)
	if got.InstantSummons == nil || got.InstantSummons.Object != chain || got.InstantSummons.Sapphire != first || got.InstantSummons.Weight != srd521.WholePounds(10) || got.InstantSummons.LongestInches != 72 || got.SlotsBefore != got.SlotsAfter+1 || got.TimeAfter-got.TimeBefore != 60 {
		t.Fatalf("mark %+v", got)
	}
	var objectRaw, gemRaw []byte
	f.must(testPool.QueryRow(ctx, "SELECT properties FROM items WHERE id=$1 AND quantity=1", chain).Scan(&objectRaw))
	f.must(testPool.QueryRow(ctx, "SELECT properties FROM items WHERE id=$1 AND quantity=1", first).Scan(&gemRaw))
	marks, e := srd521.DecodeSummonsMarks(objectRaw)
	f.must(e)
	var inscription srd521.InstantSummonsMark
	var props map[string]json.RawMessage
	f.must(json.Unmarshal(gemRaw, &props))
	f.must(json.Unmarshal(props[srd521.InstantSummonsGemKey], &inscription))
	if len(marks) != 1 || marks[0] != inscription || inscription != *got.InstantSummons {
		t.Fatalf("durable object and sapphire link %v %v", marks, inscription)
	}
	if game.PlayerItemProperties(objectRaw)[srd521.InstantSummonsObjectKey] != nil || game.PlayerItemProperties(gemRaw)[srd521.InstantSummonsGemKey] != nil {
		t.Fatal("invisible inscription leaked")
	}
	f.refused(ritual, "Choose which object of yours to mark")
	r.Sapphires = append(r.Sapphires, touch(second, &long, &yes))
	f.must(en.SetInstantSummonsRuling(ctx, f.campaign, testUserID, f.actor, r))
	req = f.request(f.previewIntent(ritual), chain)
	f.rollsBack(req, nil, actionStages...)
	req, turn = f.races(req)
	f.replays(req, turn)
	secondMark := receiptAs[srd521.CohortCastReceipt](t, turn)
	if secondMark.InstantSummons == nil || secondMark.InstantSummons.Sapphire != second || secondMark.TimeAfter-secondMark.TimeBefore != 660 || secondMark.SlotsBefore != secondMark.SlotsAfter {
		t.Fatalf("ritual %+v", secondMark)
	}
	f.refused(ritual, "isn't linked to an object yet")
	// The mark is permanent, not a short-lived timer; actual Identify notices
	// the ongoing spell without revealing the other linked item.
	at := secondMark.TimeAfter + 86400*10
	f.exec("UPDATE campaign_time SET day=$2,hour=$3,minute=$4,second=$5 WHERE campaign_id=$1", f.campaign, at/86400+1, (at/3600)%24, (at/60)%60, at%60)
	f.refused(ritual, "isn't linked to an object yet")
	f.must(en.SetIdentifyRuling(ctx, f.campaign, testUserID, f.actor, srd521.IdentifyRuling{Profile: srd521.IdentifyTouchProfile, Location: f.location().String(), Items: []srd521.IdentifyTouch{touch(chain, &long, &yes)}}))
	identified := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.previewIntent(castIntent("identify:ritual", 0)), chain)))
	if identified.Identified == nil || !slices.Contains(identified.Identified.Ongoing, "Instant Summons") {
		t.Fatalf("identify ongoing mark %+v", identified)
	}
	var history string
	f.must(testPool.QueryRow(ctx, "SELECT COALESCE(string_agg(llm_response||COALESCE(tool_calls::text,''),' '),'') FROM session_logs WHERE campaign_id=$1", f.campaign).Scan(&history))
	if strings.Contains(history, "PRIVATE CHAIN NAME") || strings.Contains(history, first.String()) || strings.Contains(history, second.String()) {
		t.Fatal("invisible link leaked to history")
	}
}
