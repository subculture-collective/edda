package srd521

import (
	"fmt"
	"strings"
	"testing"
)

// #968 uses the admitted vector as the XP/PB operand and the destination
// class row for prepared spells. No class is admitted by this test.
func TestTransitionProtocolVectors(t *testing.T) {
	rows := advancementCatalogue(t).Records
	if len(rows) != 20 {
		t.Fatal("incomplete advancement catalogue")
	}
	for _, tc := range []struct{ from, hp, xp, prepared int }{{4, 36, 6500, 2}, {5, 44, 14000, 3}} {
		b := multiclassBuild("ranger", ClassLevel{"fighter", 4})
		if tc.from == 5 {
			b.Multiclass.Classes = append(b.Multiclass.Classes, ClassLevel{"ranger", 1})
			b.HitDice++
			b.Multiclass.Enter = MulticlassEntry{Class: "ranger"}
		}
		sheet, err := projectMulticlass(b, tc.from, tc.hp, tc.xp)
		if err != nil {
			t.Fatal(err)
		}
		tr, ok := SupportedTransition(&b, sheet, tc.from)
		if !ok || tr.XP() != tc.xp || tr.ClassLevel != tc.from-3 {
			t.Fatalf("transition %+v", tr)
		}
		sheet.Progression.CurrentXP = 300
		if _, err := Advance(&b, sheet, tc.from, "fixed", nil); err == nil || b.Advancement != nil {
			t.Fatal("class row XP accepted")
		}
		sheet.Progression.CurrentXP = tc.xp
		if _, err := Advance(&b, sheet, tc.from, "roll", nil); err == nil {
			t.Fatal("missing dice accepted")
		}
		r, err := Advance(&b, sheet, tc.from, "fixed", nil)
		if err != nil {
			t.Fatal(err)
		}
		levels := multiclassLevels(&b)
		if len(levels) != 2 || levels[0] != (ClassLevel{"fighter", 4}) || levels[1] != (ClassLevel{"ranger", tc.from - 3}) {
			t.Fatalf("admitted vector %+v", levels)
		}
		total := levels[0].Level + levels[1].Level
		after, err := projectMulticlass(b, total, tc.hp+8, tc.xp)
		if err != nil {
			t.Fatal(err)
		}
		cap, ok := capability(after, "prepared-spells-ranger")
		if !ok || !strings.Contains(cap.Label, fmt.Sprintf("Ranger prepares %d spells", tc.prepared)) || r.LevelAfter != total || r.HPGain != 8 || after.Proficiency.Value != 3 {
			t.Fatalf("projection %+v receipt %+v", cap, r)
		}
		found := false
		for _, row := range rows {
			if row.Level == total {
				found = *row.Advancement.ExperiencePoints == tc.xp && *row.Advancement.ProficiencyBonus == after.Proficiency.Value
			}
		}
		if !found {
			t.Fatal("no matching canonical row")
		}
	}
	for _, bad := range []string{"unentitled", "unknown", "mismatch", "duplicate", "over-cap"} {
		b := multiclassBuild("ranger", ClassLevel{"fighter", 4})
		switch bad {
		case "unentitled":
			b.Multiclass.Entitled = false
		case "unknown":
			b.Multiclass.Enter.Class = "unknown"
		case "mismatch":
			b.Multiclass.Classes[0].Level = 3
		case "duplicate":
			b.Multiclass.Classes = []ClassLevel{{"fighter", 2}, {"fighter", 2}}
		case "over-cap":
			b.HitDice = 20
			b.Multiclass.Classes[0].Level = 20
			sheet, err := projectMulticlass(b, 20, 164, 355000)
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := SupportedTransition(&b, sheet, 20); ok {
				t.Fatal("offered level 21")
			}
			continue
		}
		if _, err := projectMulticlass(b, 4, 36, 6500); err == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
}
