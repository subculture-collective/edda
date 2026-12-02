//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

var classLevelXP = [21]int{0, 0, 300, 900, 2700, 6500, 14000, 23000, 34000, 48000, 64000, 85000, 100000, 120000, 140000, 165000, 195000, 225000, 265000, 305000, 355000}

// newResourceTable is the spatial campaign with its Fighter replaced by an
// isolated Fighter, Bard, Cleric or Druid fixture of level with Charisma
// charisma and Constitution 14. Maximum HP is the first-level Hit Die plus 2,
// then the fixed value plus 2 for each later level.
func newResourceTable(t *testing.T, class string, level, charisma int) *featureTable {
	t.Helper()
	f := &featureTable{spatialFixture: newSpatialFixture(t), faces: &fallFaces{}}
	die, fixed := 8, 5
	switch class {
	case "fighter", "ranger", "paladin":
		die, fixed = 10, 6
	case "wizard", "sorcerer":
		die, fixed = 6, 4
	}
	hp := die + 2 + (level-1)*(fixed+2)
	features := map[string]any{"profile": srd521.FeatureFixtureProfile, "isolated_entitlement": true, "armor_class": 14}
	if class == "wizard" {
		// The table's cantrips and a book of level 1 spells.
		cantrips := []string{"acid-splash", "chill-touch", "dancing-lights"}
		if level >= 4 {
			cantrips = append(cantrips, "fire-bolt")
		}
		if level >= 10 {
			cantrips = append(cantrips, "light")
		}
		features["spellbook"] = map[string]any{"cantrips": cantrips, "book": []string{"magic-missile", "shield", "sleep"}, "prepared": []string{"magic-missile", "shield"}}
	}
	stats, err := json.Marshal(map[string]any{"srd521": map[string]any{
		"class": class, "fighting_style": "", "skills": []string{"athletics", "arcana"}, "armor": "none", "shield": false, "second_wind": 0, "hit_dice": level,
		"abilities": map[string]int{"strength": 16, "dexterity": 14, "constitution": 14, "intelligence": 10, "wisdom": 12, "charisma": charisma},
		"features":  features,
	}, "custom": map[string]int{"keep": 7}})
	f.must(err)
	f.exec(`UPDATE player_characters SET stats=$2::jsonb,hp=$3,max_hp=$3,level=$4,experience=$5 WHERE id=$1`, f.actor, string(stats), hp, level, classLevelXP[level])
	// A saved clock makes the rest's clock write an update, which the rollback
	// check injects a failure into.
	f.exec(`INSERT INTO campaign_time(campaign_id,day,hour,minute,second) VALUES($1,1,8,0,0) ON CONFLICT(campaign_id) DO NOTHING`, f.campaign)
	return f
}

// spend saves the fixture's spent counters.
func (f *featureTable) spend(spent map[string]any) {
	f.t.Helper()
	raw, err := json.Marshal(spent)
	f.must(err)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features}',(stats->'srd521'->'features')||$2::jsonb) WHERE id=$1`, f.actor, string(raw))
}

// ledger is the fixture's saved features object.
func (f *featureTable) ledger() srd521.FeatureFixture {
	f.t.Helper()
	var raw string
	f.must(testPool.QueryRow(context.Background(), `SELECT (stats->'srd521'->'features')::text FROM player_characters WHERE id=$1`, f.actor).Scan(&raw))
	var features srd521.FeatureFixture
	f.must(json.Unmarshal([]byte(raw), &features))
	return features
}

// restOnce previews rest, then confirms it under rollback, race and replay,
// and returns its receipt.
func (f *featureTable) restOnce(intent game.ActionIntent) srd521.EffectReceipt {
	f.t.Helper()
	before := campaignSnapshot(f.t, f.campaign)
	p := f.previewIntent(intent)
	if !p.Available || campaignSnapshot(f.t, f.campaign) != before {
		f.t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, append(actionStages, [2]string{"campaign_time", "UPDATE"})...)
	request, result := f.races(request)
	f.replays(request, result)
	return receiptAs[srd521.EffectReceipt](f.t, result)
}

func TestIntegrationFighterRestsRecoverItsUses(t *testing.T) {
	f := newResourceTable(t, "fighter", 17, 10)
	f.spend(map[string]any{"second_wind_spent": 3, "action_surge_spent": 2, "indomitable_spent": 3})
	sheet := f.sheet()
	if got := f.resources(sheet); got["second-wind"] != "1/4" || got["action-surge"] != "0/2" || got["indomitable"] != "0/3" {
		t.Fatalf("sheet: %v", got)
	}
	p := f.previewIntent(game.ActionIntent{Kind: srd521.ShortRest})
	notes := strings.Join(p.Options, " ")
	if !strings.Contains(notes, "Second Wind: regain 1") || !strings.Contains(notes, "Action Surge: regain 2") || strings.Contains(notes, "Indomitable") || strings.Contains(notes, "recovers no feature use") {
		t.Fatalf("short rest preview: %v", p.Options)
	}

	short := f.restOnce(game.ActionIntent{Kind: srd521.ShortRest})
	if short.Recharge == nil || short.Recharge.Event != srd521.RestCompleted || !slices.Equal(short.Recovered, []srd521.ResourceChange{{ID: "second-wind", Label: "Second Wind", Before: 1, After: 2}, {ID: "action-surge", Label: "Action Surge", Before: 0, After: 2}}) {
		t.Fatalf("short rest: %+v", short)
	}
	if got := f.ledger(); got.SecondWindSpent != 2 || got.ActionSurgeSpent != 0 || got.IndomitableSpent != 3 {
		t.Fatalf("short rest ledger: %+v", got)
	}

	long := f.restOnce(game.ActionIntent{Kind: srd521.LongRest})
	if long.Recharge == nil || long.Recharge.Event != srd521.LongRestCompleted || len(long.Recovered) != 2 || long.Recovered[1] != (srd521.ResourceChange{ID: "indomitable", Label: "Indomitable", Before: 0, After: 3}) {
		t.Fatalf("long rest: %+v", long)
	}
	if got := f.ledger(); got.SecondWindSpent != 0 || got.IndomitableSpent != 0 || got.LastLongRest == nil || *got.LastLongRest != long.TimeAfter {
		t.Fatalf("long rest ledger: %+v", got)
	}
	if f.number(`SELECT (stats->'custom'->>'keep')::int FROM player_characters WHERE id=$1`, f.actor) != 7 {
		t.Fatal("unrelated stats changed")
	}
	// The next Long Rest waits 16 hours.
	if p := f.previewIntent(game.ActionIntent{Kind: srd521.LongRest}); p.Available || !strings.Contains(p.Reason, "16 hours") {
		t.Fatalf("again: %+v", p)
	}
}

func TestIntegrationBardRestsRecoverInspirationAndSlots(t *testing.T) {
	f := newResourceTable(t, "bard", 5, 16)
	f.spend(map[string]any{"inspiration_spent": 3, "slots_spent": []int{4, 2, 1}})
	if got := f.resources(f.sheet()); got["bardic-inspiration"] != "0/3" || got["spell-slot-1"] != "0/4" || got["spell-slot-2"] != "1/3" || got["spell-slot-3"] != "1/2" {
		t.Fatalf("sheet: %v", got)
	}
	// Font of Inspiration: a Short Rest recovers every use but no slot.
	short := f.restOnce(game.ActionIntent{Kind: srd521.ShortRest})
	if !slices.Equal(short.Recovered, []srd521.ResourceChange{{ID: "bardic-inspiration", Label: "Bardic Inspiration (d8)", Before: 0, After: 3}}) {
		t.Fatalf("short rest: %+v", short)
	}
	if got := f.ledger(); got.InspirationSpent != 0 || !slices.Equal(got.SlotsSpent, []int{4, 2, 1}) {
		t.Fatalf("short rest ledger: %+v", got)
	}
	// A Long Rest stopped after two hours is a Short Rest: no slot returns.
	if stopped := f.restOnce(game.ActionIntent{Kind: srd521.LongRest, EntryID: "stopped-after-2"}); len(stopped.Recovered) != 0 || stopped.Recharge.Event != srd521.RestCompleted {
		t.Fatalf("stopped: %+v", stopped)
	}
	long := f.restOnce(game.ActionIntent{Kind: srd521.LongRest})
	if len(long.Recovered) != 3 || long.Recovered[0].ID != "spell-slot-1" || long.Recovered[0].After != 4 {
		t.Fatalf("long rest: %+v", long.Recovered)
	}
	if got := f.ledger(); len(got.SlotsSpent) != 0 {
		t.Fatalf("long rest ledger: %+v", got)
	}
}

func TestIntegrationClericLongRestRecoversEverySlot(t *testing.T) {
	f := newResourceTable(t, "cleric", 20, 10)
	f.spend(map[string]any{"slots_spent": []int{4, 3, 3, 3, 3, 2, 2, 1, 1}})
	if got := f.resources(f.sheet()); got["spell-slot-9"] != "0/1" || got["spell-slot-7"] != "0/2" {
		t.Fatalf("sheet: %v", got)
	}
	// A Short Rest recovers none, and previews that it does.
	if p := f.previewIntent(game.ActionIntent{Kind: srd521.ShortRest}); !p.Available || strings.Contains(strings.Join(p.Options, " "), "spell slots: regain") {
		t.Fatalf("short preview: %+v", p)
	}
	if short := f.restOnce(game.ActionIntent{Kind: srd521.ShortRest}); len(short.Recovered) != 0 {
		t.Fatalf("short rest: %+v", short)
	}
	if got := f.ledger(); !slices.Equal(got.SlotsSpent, []int{4, 3, 3, 3, 3, 2, 2, 1, 1}) {
		t.Fatalf("short rest ledger: %+v", got)
	}
	long := f.restOnce(game.ActionIntent{Kind: srd521.LongRest})
	if len(long.Recovered) != 9 || long.Recharge.Event != srd521.LongRestCompleted {
		t.Fatalf("long rest: %+v", long)
	}
	for i, c := range long.Recovered {
		if c.ID != fmt.Sprintf("spell-slot-%d", i+1) || c.Before != 0 {
			t.Fatalf("slot %d: %+v", i+1, c)
		}
	}
	if got := f.resources(f.sheet()); got["spell-slot-1"] != "4/4" || got["spell-slot-9"] != "1/1" {
		t.Fatalf("recovered: %v", got)
	}
}

func TestIntegrationDruidRestsRecoverWildShape(t *testing.T) {
	f := newResourceTable(t, "druid", 6, 10)
	f.spend(map[string]any{"wild_shape_spent": 3})
	if short := f.restOnce(game.ActionIntent{Kind: srd521.ShortRest}); !slices.Equal(short.Recovered, []srd521.ResourceChange{{ID: "wild-shape", Label: "Wild Shape", Before: 0, After: 1}}) || f.ledger().WildShapeSpent != 2 {
		t.Fatalf("short rest: %+v", short)
	}
	if long := f.restOnce(game.ActionIntent{Kind: srd521.LongRest}); !slices.Equal(long.Recovered, []srd521.ResourceChange{{ID: "wild-shape", Label: "Wild Shape", Before: 1, After: 3}}) || f.ledger().WildShapeSpent != 0 {
		t.Fatalf("long rest: %+v", long)
	}
}

func TestIntegrationClassFixtureRestNeedsItsEntitlement(t *testing.T) {
	f := newResourceTable(t, "druid", 6, 10)
	f.spend(map[string]any{"wild_shape_spent": 3})
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,isolated_entitlement}','false') WHERE id=$1`, f.actor)
	before := campaignSnapshot(t, f.campaign)
	for _, kind := range []string{srd521.ShortRest, srd521.LongRest} {
		if p := f.previewIntent(game.ActionIntent{Kind: kind}); p.Available {
			t.Fatalf("%s: %+v", kind, p)
		}
	}
	if campaignSnapshot(t, f.campaign) != before {
		t.Fatal("changed")
	}
}

// resources is the sheet's resources as "id" to "current/maximum".
func (f *featureTable) resources(sheet *srd521.CharacterSheet) map[string]string {
	out := map[string]string{}
	for _, r := range sheet.Resources {
		out[r.ID] = fmt.Sprintf("%d/%d", r.Current, r.Maximum)
	}
	return out
}
