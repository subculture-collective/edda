//go:build integration

package handlers_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// A Fighter 4 enters Druid: one d8 level with the level 1 choices, at total
// level 5's XP (#721).
func TestIntegrationLaterClassDruidEntry(t *testing.T) {
	f := newResourceTable(t, "fighter", 1, 13)
	b := srd521.Build{Class: "fighter", Skills: []string{"athletics", "insight"}, Armor: "none", HitDice: 4, Abilities: map[string]int{"strength": 16, "dexterity": 14, "constitution": 14, "intelligence": 10, "wisdom": 14, "charisma": 12},
		Multiclass: &srd521.MulticlassFixture{Profile: srd521.MulticlassProfile, Entitled: true, Classes: []srd521.ClassLevel{{Class: "fighter", Level: 4}}, Enter: srd521.MulticlassEntry{Class: "druid", PrimalOrder: srd521.PrimalOrderMagician, DruidSpells: []string{"druidcraft", "guidance", "produce-flame", "cure-wounds", "entangle", "faerie-fire", "goodberry"}}}}
	stats, err := json.Marshal(map[string]any{"srd521": b})
	f.must(err)
	f.exec(`UPDATE player_characters SET stats=$2::jsonb,hp=36,max_hp=36,level=4,experience=6499 WHERE id=$1`, f.actor, string(stats))
	intent := game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: "fixed"}
	if f.previewIntent(intent).Available {
		t.Fatal("entered below 6,500 XP")
	}
	f.exec(`UPDATE player_characters SET experience=6500 WHERE id=$1`, f.actor)
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(intent)
	request := f.request(p, uuid.Nil)
	if !p.Available || before != campaignSnapshot(t, f.campaign) || f.faces.calls != 0 || !strings.Contains(strings.Join(p.Options, " "), "Druidic (Speak with Animals always prepared)") {
		t.Fatalf("preview: %+v", p)
	}
	f.rollsBack(request, nil, actionStages...)
	winner, result := f.races(request)
	f.replays(winner, result)
	receipt := receiptAs[srd521.AdvancementReceipt](t, result)
	if receipt.Class != "druid" || receipt.ClassLevel != 1 || receipt.LevelAfter != 5 || receipt.HPGain != 7 || !strings.Contains(result.Narrative, "Primal Order (magician)") {
		t.Fatalf("receipt: %+v %s", receipt, result.Narrative)
	}
	sheet := f.sheet()
	var ids []string
	for _, c := range sheet.Capabilities {
		ids = append(ids, c.ID)
	}
	for _, id := range []string{"druidic", "magician", "prepared-spell-druid-goodberry", "multiclass-proficiencies-druid"} {
		if !slices.Contains(ids, id) {
			t.Fatalf("missing %s: %v", id, ids)
		}
	}
	// No starting equipment or saving throw comes with the class, and it
	// cannot be entered again.
	if sheet.Saves["intelligence"].Value != 0 || f.number(`SELECT COUNT(*) FROM items WHERE player_character_id=$1 AND name='Sickle'`, f.actor) != 0 || f.previewIntent(intent).Available {
		t.Fatalf("entry gave too much: %+v", sheet.Saves)
	}
	// A refused choice set projects nothing and changes nothing.
	f.exec(`UPDATE player_characters SET stats=jsonb_set(jsonb_set(stats #- '{srd521,advancement}','{srd521,multiclass,enter,primal_order}','"warden"'),'{srd521,hit_dice}','4'),level=4,hp=36,max_hp=36 WHERE id=$1`, f.actor)
	if p := f.previewIntent(intent); p.Available {
		t.Fatalf("a Warden with three cantrips: %+v", p)
	}
}
