package srd521

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// The first Fighter record becomes a class record at level 2 with its scores,
// armor, masteries, Hit Points and spent uses unchanged.
func TestLegacyFighterMovesOntoTheClassRecord(t *testing.T) {
	made, err := NewSupportedMartialBuild("Human", "Fighter", "Soldier")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := made.Stats()
	if err != nil {
		t.Fatal(err)
	}
	if _, changed, err := UpgradeLegacyRecord(raw, 1); changed || err != nil {
		t.Fatalf("level 1 changed: %v %v", changed, err)
	}
	var stats map[string]map[string]any
	if err := json.Unmarshal(raw, &stats); err != nil {
		t.Fatal(err)
	}
	b := stats["srd521"]
	b["advancement"] = map[string]any{"choice": "roll", "die": 4, "hp_gain": 6}
	b["hit_dice"], b["second_wind"], b["action_surge_spent"], b["last_fighter_long_rest"] = 1, 1, true, 500
	b["note"] = "keep"
	raw, _ = json.Marshal(stats)
	before, err := Project(raw, 2, 9, 18, 900)
	if err != nil {
		t.Fatal(err)
	}
	upgraded, changed, err := UpgradeLegacyRecord(raw, 2)
	if err != nil || !changed || !strings.Contains(string(upgraded), `"note":"keep"`) {
		t.Fatalf("%v %v %s", changed, err, upgraded)
	}
	after, err := Project(upgraded, 2, 9, 18, 900)
	if err != nil {
		t.Fatal(err)
	}
	if after.Scope != "fighter-2-features-isolated-fixture" || after.Defenses["armor-class"].Value != before.Defenses["armor-class"].Value || after.MaxHP.Value != 18 || after.HP.Value != 9 || !HasFeat(after, "defense") || !HasFeat(after, "savage-attacker") || !strings.Contains(string(upgraded), `"feats":[{"grant":"background","feat":"savage-attacker"}]`) {
		t.Fatalf("%s AC %d HP %d/%d", after.Scope, after.Defenses["armor-class"].Value, after.HP.Value, after.MaxHP.Value)
	}
	left := map[string]int{}
	for _, r := range after.Resources {
		left[r.ID] = r.Current
	}
	if left["second-wind"] != 1 || left["action-surge"] != 0 || left["hit-dice"] != 1 {
		t.Fatalf("resources %v", left)
	}
	if kinds, err := MasteryChoices(upgraded); err != nil || !slices.Equal(kinds, made.WeaponMastery) {
		t.Fatalf("masteries %v %v", kinds, err)
	}
	var envelope struct {
		Build Build `json:"srd521"`
	}
	if err := json.Unmarshal(upgraded, &envelope); err != nil {
		t.Fatal(err)
	}
	hp, err := BindAdvancementChoice(&envelope.Build, 2, "fixed+keep+champion")
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := Advance(&envelope.Build, after, 2, hp, nil)
	if err != nil || receipt.LevelAfter != 3 || receipt.MaxHPAfter != 26 || len(envelope.Build.PriorAdvancements) != 1 {
		t.Fatalf("%+v %v", receipt, err)
	}
}

// The first Cleric record offers its level 2 choices, and becomes a class
// record when it advances.
func TestLegacyClericMovesOntoTheClassRecord(t *testing.T) {
	for _, pack := range []string{EquipmentPackageA, EquipmentPackageB} {
		made, err := SupportedBuildForConcept("Human Cleric", "Acolyte")
		if err != nil {
			t.Fatal(err)
		}
		if err := made.ChooseEquipment(pack); err != nil {
			t.Fatal(err)
		}
		raw, err := made.Stats()
		if err != nil {
			t.Fatal(err)
		}
		raw = []byte(strings.Replace(string(raw), `"slots":2`, `"slots":1`, 1))
		before, err := Project(raw, 1, 9, 10, 300)
		if err != nil {
			t.Fatal(err)
		}
		if len(before.ClericLevelChoices) == 0 {
			t.Fatal("no level 2 choices")
		}
		upgraded, changed, err := UpgradeLegacyRecord(raw, 1)
		if err != nil || !changed {
			t.Fatalf("%v %v", changed, err)
		}
		after, err := Project(upgraded, 1, 9, 10, 300)
		if err != nil {
			t.Fatal(err)
		}
		if after.Scope != "cleric-1-features-isolated-fixture" || after.Defenses["armor-class"].Value != before.Defenses["armor-class"].Value {
			t.Fatalf("%s AC %d, was %d", after.Scope, after.Defenses["armor-class"].Value, before.Defenses["armor-class"].Value)
		}
		for _, r := range after.Resources {
			if r.ID == "spell-slot-1" && r.Current != 1 {
				t.Fatalf("slots %+v", r)
			}
		}
		// The Acolyte's Magic Initiate keeps its spells and its free cast.
		for _, uses := range []int{1, 0} {
			raw := []byte(strings.Replace(string(raw), `"magic_initiate_uses":1`, fmt.Sprintf(`"magic_initiate_uses":%d`, uses), 1))
			upgraded, _, err := UpgradeLegacyRecord(raw, 1)
			if err != nil {
				t.Fatal(err)
			}
			sheet, err := Project(upgraded, 1, 9, 10, 300)
			if err != nil {
				t.Fatal(err)
			}
			if current, maximum := resourceUses(sheet, ResourceInitiatePrefix+"cleric"); current != uses || maximum != 1 || len(sheet.CreationChoices) != 0 {
				t.Fatalf("free cast %d of %d, want %d; open %v", current, maximum, uses, sheet.CreationChoices)
			}
			for _, id := range []string{"light", "mending", "detect-magic"} {
				if !slices.ContainsFunc(sheet.Spellcasting.Spells, func(s Spell) bool { return s.ID == id && s.Prepared }) {
					t.Errorf("lost %s", id)
				}
			}
		}
	}
	pending := []byte(`{"srd521":{"class":"cleric","casting":{"choices":{},"light":{}}}}`)
	if _, _, err := UpgradeLegacyRecord(pending, 1); err == nil || !strings.Contains(err.Error(), "Light") {
		t.Fatalf("an active Light: %v", err)
	}
}
