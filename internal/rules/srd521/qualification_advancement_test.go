package srd521

import (
	"encoding/json"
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
		"zero class level":        {[]ClassLevel{{"fighter", 4}, {"sorcerer", 0}}, 4, "unsupported or repeated class level sorcerer 0"},
		"total 21":                {[]ClassLevel{{"fighter", 20}, {"sorcerer", 1}}, 21, "must add up to the character level"},
		"levels not the total":    {[]ClassLevel{{"fighter", 4}, {"sorcerer", 1}}, 6, "must add up to the character level"},
		"unknown class":           {[]ClassLevel{{"fighter", 4}, {"artificer", 1}}, 5, "unsupported or repeated class level artificer 1"},
		"unadmitted wizard class": {[]ClassLevel{{"fighter", 4}, {"wizard", 1}}, 5, "unsupported or repeated class level wizard 1"},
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
