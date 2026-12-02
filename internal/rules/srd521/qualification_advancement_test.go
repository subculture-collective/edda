package srd521

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
)

// #1451 qualifies the #285 advancement table as a data operand for the
// Sorcerer level applications: XP and Proficiency Bonus come from the
// post-transition total of the admitted classes, never from a class row. It
// adds no XP or HP transaction; the fixtures below read the existing
// catalogue, projection and shared transition.
func TestQualifyAdvancementTableOperands(t *testing.T) {
	// The runtime operands are the catalogue's twenty PDF p. 23 rows.
	c := advancementCatalogue(t)
	if len(c.Records) != 20 {
		t.Fatalf("want 20 rows, got %d", len(c.Records))
	}
	for _, r := range c.Records {
		if *r.Advancement.ExperiencePoints != clericLevelXP[r.Level] || *r.Advancement.ProficiencyBonus != ProficiencyBonus(r.Level) {
			t.Fatalf("level %d: runtime XP %d PB %d, catalogue %+v", r.Level, clericLevelXP[r.Level], ProficiencyBonus(r.Level), r.Advancement)
		}
	}

	// Fighter 4 entering Sorcerer is character level 5: 6,500 XP and PB 3.
	b := multiclassBuild("sorcerer", ClassLevel{"fighter", 4})
	sheet, err := projectMulticlass(b, 4, 36, clericLevelXP[5])
	if err != nil {
		t.Fatal(err)
	}
	r, err := Advance(&b, sheet, 4, "fixed", nil)
	if err != nil {
		t.Fatal(err)
	}
	// A later class takes its fixed 4 HP (plus Constitution), never the
	// first character's maximum die.
	con := sheet.Abilities["constitution"].Modifier.Value
	if r.LevelBefore != 4 || r.LevelAfter != 5 || r.Entered != "sorcerer" || r.HPGain != 4+con {
		t.Fatalf("entry receipt %+v", r)
	}
	after, err := projectMulticlass(b, 5, 36+r.HPGain, clericLevelXP[5])
	if err != nil {
		t.Fatal(err)
	}
	if after.Progression.LevelXP != 6500 || after.Proficiency.Value != 3 {
		t.Fatalf("total 5: XP %d PB %d", after.Progression.LevelXP, after.Proficiency.Value)
	}

	// Fighter 4 / Sorcerer 2 is character level 6: 14,000 XP and PB 3.
	six := multiclassBuild("cleric", ClassLevel{"fighter", 4}, ClassLevel{"sorcerer", 2})
	sheet, err = projectMulticlass(six, 6, 36+2*(4+con), clericLevelXP[6])
	if err != nil {
		t.Fatal(err)
	}
	if sheet.Progression.LevelXP != 14000 || sheet.Proficiency.Value != 3 {
		t.Fatalf("total 6: XP %d PB %d", sheet.Progression.LevelXP, sheet.Proficiency.Value)
	}

	// Each operand violation is rejected on its own.
	for name, tc := range map[string]struct {
		classes []ClassLevel
		level   int
		want    string
	}{
		"zero class level":         {[]ClassLevel{{"fighter", 4}, {"sorcerer", 0}}, 4, "unsupported or repeated class level sorcerer 0"},
		"total 21":                 {[]ClassLevel{{"fighter", 20}, {"sorcerer", 1}}, 21, "must add up to the character level"},
		"levels not the total":     {[]ClassLevel{{"fighter", 4}, {"sorcerer", 1}}, 6, "must add up to the character level"},
		"unknown class":            {[]ClassLevel{{"fighter", 4}, {"artificer", 1}}, 5, "unsupported or repeated class level artificer 1"},
		"unadmitted warlock class": {[]ClassLevel{{"fighter", 4}, {"warlock", 1}}, 5, "unsupported or repeated class level warlock 1"},
	} {
		bad := multiclassBuild("cleric", tc.classes...)
		if _, err := projectMulticlass(bad, tc.level, 36, clericLevelXP[min(tc.level, 20)]); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// A boolean or decimal class level is not an integer level. The same
	// saved build with the integer level still projects.
	data, err := json.Marshal(map[string]any{"srd521": six})
	if err != nil {
		t.Fatal(err)
	}
	levelTwo := `{"class":"sorcerer","level":2}`
	if !strings.Contains(string(data), levelTwo) {
		t.Fatalf("fixture JSON %s", data)
	}
	for _, level := range []string{"2", "true", "2.0", "1.5"} {
		raw := strings.Replace(string(data), levelTwo, `{"class":"sorcerer","level":`+level+`}`, 1)
		_, err := Project([]byte(raw), 6, 36+2*(4+con), 36+2*(4+con), clericLevelXP[6])
		if (err == nil) != (level == "2") {
			t.Errorf("class level %s: %v", level, err)
		}
	}
	// A transition is always to the adjacent level; level 20 has none.
	twenty := multiclassBuild("sorcerer", ClassLevel{"fighter", 20})
	if _, ok := SupportedTransition(&twenty, &CharacterSheet{Scope: multiclassScopeHead + "20" + multiclassScopeTail}, 20); ok {
		t.Fatal("transition past level 20")
	}
}

// #2005 qualifies the same #285 table as the operand of the Wizard advancement
// consumers: slots, multiclass-slots and level-1 to level-20 read the XP and
// Proficiency Bonus of the total level, never a Wizard class row. The Wizard's
// HP, Hit Die and features stay with their own items; this adds no transaction.
func TestQualifyWizardAdvancementOutput(t *testing.T) {
	scope, err := loadWizardScope(os.DirFS("../../.."))
	if err != nil {
		t.Fatal(err)
	}
	roster := scope.Rosters["advancement"]
	if len(roster) != 22 || roster[0] != "slots" || roster[1] != "multiclass-slots" {
		t.Fatalf("roster %v", roster)
	}
	con := 2 // multiclassAbilities: Constitution 14
	// Wizard 1 / total 5 and Wizard 2 / total 6 both have PB +3.
	for _, tc := range []struct {
		name    string
		classes []ClassLevel
		level   int
		slots   []int
	}{
		{"wizard 1 of total 5", []ClassLevel{{"fighter", 4}, {"wizard", 1}}, 5, []int{2}},
		{"wizard 2 of total 6", []ClassLevel{{"fighter", 4}, {"wizard", 2}}, 6, []int{3}},
	} {
		b := multiclassBuild("cleric", tc.classes...)
		wizard := tc.classes[1].Level
		hp := 10 + con + 3*(6+con) + wizard*(4+con)
		if _, err := projectMulticlass(b, tc.level, hp+1, clericLevelXP[tc.level]); err == nil {
			t.Fatalf("%s: wrong HP accepted", tc.name)
		}
		sheet, err := projectMulticlass(b, tc.level, hp, clericLevelXP[tc.level])
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if sheet.Proficiency.Value != 3 || sheet.Progression.LevelXP != clericLevelXP[tc.level] || !slices.Equal(slotsOf(sheet), tc.slots) {
			t.Fatalf("%s: PB %d XP %d slots %v", tc.name, sheet.Proficiency.Value, sheet.Progression.LevelXP, slotsOf(sheet))
		}
	}
	// The level-N consumers: one integer level 1-20, XP and PB from the total.
	for level := 1; level <= 20; level++ {
		if roster[1+level] != "level-"+itoa(level) {
			t.Fatalf("roster[%d]=%q", 1+level, roster[1+level])
		}
		b := multiclassBuild("fighter", ClassLevel{"wizard", level})
		b.HitDice = level
		sheet, err := projectMulticlass(b, level, 6+con+(level-1)*(4+con), clericLevelXP[level])
		if err != nil {
			t.Fatalf("level %d: %v", level, err)
		}
		if sheet.Proficiency.Value != ProficiencyBonus(level) || sheet.Progression.LevelXP != clericLevelXP[level] || !slices.Equal(slotsOf(sheet), nonzero(FullCasterSlots(level))) {
			t.Fatalf("level %d: PB %d XP %d slots %v", level, sheet.Proficiency.Value, sheet.Progression.LevelXP, slotsOf(sheet))
		}
	}
	// Multiclass slots combine the Wizard's full levels with the other casters'.
	for _, tc := range []struct {
		levels []ClassLevel
		slots  []int
	}{
		{[]ClassLevel{{"cleric", 3}, {"wizard", 2}}, []int{4, 3, 2}},
		{[]ClassLevel{{"wizard", 5}, {"sorcerer", 5}}, []int{4, 3, 3, 3, 2}},
		{[]ClassLevel{{"fighter", 6}, {"wizard", 3}}, []int{4, 2}},
	} {
		got, err := MulticlassSpellSlots(tc.levels)
		if err != nil || !slices.Equal(nonzero(got), tc.slots) {
			t.Errorf("%v: %v %v", tc.levels, got, err)
		}
	}
	// Each operand violation is rejected on its own.
	for name, tc := range map[string]struct {
		classes []ClassLevel
		level   int
		want    string
	}{
		"zero Wizard level":    {[]ClassLevel{{"fighter", 4}, {"wizard", 0}}, 4, "unsupported or repeated class level wizard 0"},
		"Wizard level 21":      {[]ClassLevel{{"fighter", 1}, {"wizard", 21}}, 22, "unsupported or repeated class level wizard 21"},
		"total 21":             {[]ClassLevel{{"wizard", 20}, {"fighter", 1}}, 21, "must add up to the character level"},
		"not summing to total": {[]ClassLevel{{"fighter", 4}, {"wizard", 1}}, 6, "must add up to the character level"},
		"repeated Wizard":      {[]ClassLevel{{"fighter", 4}, {"wizard", 1}, {"wizard", 1}}, 6, "unsupported or repeated class level wizard 1"},
	} {
		bad := multiclassBuild("cleric", tc.classes...)
		if _, err := projectMulticlass(bad, tc.level, 40, clericLevelXP[min(tc.level, 20)]); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := MulticlassSpellSlots([]ClassLevel{{"wizard", 21}}); err == nil {
		t.Error("Wizard level 21 slots accepted")
	}
	// A boolean or decimal Wizard level is not an integer level; only 2 projects.
	six := multiclassBuild("cleric", ClassLevel{"fighter", 4}, ClassLevel{"wizard", 2})
	data, err := json.Marshal(map[string]any{"srd521": six})
	if err != nil {
		t.Fatal(err)
	}
	hp := 10 + con + 3*(6+con) + 2*(4+con)
	levelTwo := `{"class":"wizard","level":2}`
	if !strings.Contains(string(data), levelTwo) {
		t.Fatalf("fixture JSON %s", data)
	}
	for _, level := range []string{"2", "true", "2.0", "1.5"} {
		raw := strings.Replace(string(data), levelTwo, `{"class":"wizard","level":`+level+`}`, 1)
		_, err := Project([]byte(raw), 6, hp, hp, clericLevelXP[6])
		if (err == nil) != (level == "2") {
			t.Errorf("Wizard level %s: %v", level, err)
		}
	}
}

// nonzero lists the spell slot counts above zero in level order.
func nonzero(slots [9]int) []int {
	var out []int
	for _, n := range slots {
		if n > 0 {
			out = append(out, n)
		}
	}
	return out
}
