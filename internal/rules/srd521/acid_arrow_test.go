package srd521

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

func wizardSheet(t *testing.T, edit func(map[string]any)) (*CharacterSheet, error) {
	t.Helper()
	raw, err := os.ReadFile("testdata/wizard3_acid_arrow.json")
	if err != nil {
		t.Fatal(err)
	}
	var stats map[string]any
	if err := json.Unmarshal(raw, &stats); err != nil {
		t.Fatal(err)
	}
	if edit != nil {
		edit(stats["srd521"].(map[string]any))
	}
	if raw, err = json.Marshal(stats); err != nil {
		t.Fatal(err)
	}
	return Project(raw, 3, 20, 20, 900)
}

func TestWizardFixtureProjectionIsExactAndEntitled(t *testing.T) {
	sheet, err := wizardSheet(t, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !IsWizardFixture(sheet) || sheet.MaxHP.Value != 20 || sheet.Defenses["armor-class"].Value != 12 || sheet.Saves["intelligence"].Value != 5 || sheet.Saves["constitution"].Value != 2 || AcidArrowModifier(sheet).Value != 5 || sheet.Resources[0].ID != "spell-slot-2" || sheet.Resources[0].Current != 2 || len(sheet.Spellcasting.Spells) != 1 || !reflect.DeepEqual(sheet.Spellcasting.Spells[0].SlotLevels, []int{2}) {
		t.Fatalf("sheet: %+v", sheet)
	}
	wizard := func(field string, value any) func(map[string]any) {
		return func(b map[string]any) { b["wizard"].(map[string]any)[field] = value }
	}
	for name, edit := range map[string]func(map[string]any){
		"no entitlement": wizard("isolated_entitlement", false),
		"other profile":  wizard("profile", "wizard-3"),
		"three slots":    wizard("level_2_slots", 3),
		"no fixture":     func(b map[string]any) { delete(b, "wizard") },
		"armored":        func(b map[string]any) { b["armor"] = "chain-mail" },
		"shield":         func(b map[string]any) { b["shield"] = true },
		"casting":        func(b map[string]any) { b["casting"] = map[string]any{"slots": 2} },
		"fighter field":  func(b map[string]any) { b["second_wind"] = 1 },
	} {
		if _, err := wizardSheet(t, edit); err == nil {
			t.Fatalf("%s accepted", name)
		}
	}
	// A Cure Wounds resolver never accepts the Wizard.
	if _, err := ResolveCureWounds(sheet, &spellDice{}); err == nil {
		t.Fatal("Wizard cast Cure Wounds")
	}
}

func TestResolveAcidArrow(t *testing.T) {
	for _, tc := range []struct {
		name          string
		values, sides []int
		facts         IncomingAttack
		outcome       string
		damage, dice  int
	}{
		{"hit", []int{6, 0, 1, 2, 3}, []int{20, 4, 4, 4, 4}, IncomingAttack{}, "hit", 10, 4},
		// A miss splashes half of one 4d4 roll, rounded down.
		{"miss", []int{5, 3, 3, 3, 2}, []int{20, 4, 4, 4, 4}, IncomingAttack{}, "miss", 7, 4},
		{"natural 1", []int{0, 0, 0, 0, 0}, []int{20, 4, 4, 4, 4}, IncomingAttack{}, "miss", 2, 4},
		{"critical", []int{19, 0, 0, 0, 0, 1, 1, 1, 1}, []int{20, 4, 4, 4, 4, 4, 4, 4, 4}, IncomingAttack{}, "critical-hit", 12, 8},
		{"disadvantage", []int{19, 5, 0, 0, 0, 0}, []int{20, 20, 4, 4, 4, 4}, IncomingAttack{Disadvantage: []string{"close"}}, "miss", 2, 4},
		{"blessed", []int{5, 0, 0, 0, 0, 0}, []int{20, 4, 4, 4, 4, 4}, IncomingAttack{AttackerBless: "bless"}, "hit", 4, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sheet, err := wizardSheet(t, nil)
			if err != nil {
				t.Fatal(err)
			}
			dice := &blessDice{t: t, values: tc.values, sides: tc.sides}
			r, err := ResolveAcidArrow(sheet, 2, 12, tc.facts, dice)
			if err != nil {
				t.Fatal(err)
			}
			if r.Attack.Outcome != tc.outcome || r.Attack.Damage != tc.damage || len(r.Attack.DamageDice) != tc.dice || r.Hit() != (tc.outcome != "miss") || r.SlotsBefore != 2 || r.SlotsAfter != 1 || r.Delayed != nil || r.Attack.DamageType != "acid" || len(dice.values) != 0 {
				t.Fatalf("receipt: %+v queued=%v", r, dice.values)
			}
		})
	}
}

func TestResolveAcidArrowRefusals(t *testing.T) {
	for name, tc := range map[string]struct {
		edit  func(map[string]any)
		level int
	}{
		"level 1 slot": {nil, 1},
		"level 3 slot": {nil, 3},
		"unprepared":   {func(b map[string]any) { b["wizard"].(map[string]any)["acid_arrow_prepared"] = false }, 2},
		"no material":  {func(b map[string]any) { b["wizard"].(map[string]any)["material"] = false }, 2},
		"no slot":      {func(b map[string]any) { b["wizard"].(map[string]any)["level_2_slots"] = 0 }, 2},
	} {
		sheet, err := wizardSheet(t, tc.edit)
		if err != nil {
			t.Fatal(err)
		}
		dice := &spellDice{}
		if _, err := ResolveAcidArrow(sheet, tc.level, 10, IncomingAttack{}, dice); err == nil || dice.calls != 0 {
			t.Fatalf("%s: err=%v calls=%d", name, err, dice.calls)
		}
	}
}

func TestResolveDelayedAcidOnlyWhenDue(t *testing.T) {
	event := DelayedDamage{CastID: "cast", Spell: AcidArrowSpell, TargetID: "foe", Target: "Foe", Phase: DelayedTargetTurnEnd, Status: DelayedDue, DamageType: "acid"}
	r, err := ResolveDelayedAcid(event, &blessDice{t: t, values: []int{3, 2}, sides: []int{4, 4}})
	if err != nil || r.Status != DelayedResolved || r.Damage != 7 || !reflect.DeepEqual(r.Dice, []int{4, 3}) {
		t.Fatalf("tick: %+v %v", r, err)
	}
	for _, status := range []string{DelayedPending, DelayedResolved, DelayedUnavailable} {
		event.Status = status
		dice := &spellDice{}
		if _, err := ResolveDelayedAcid(event, dice); err == nil || dice.calls != 0 {
			t.Fatalf("%s resolved", status)
		}
	}
}
