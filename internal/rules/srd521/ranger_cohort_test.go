package srd521

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// rangerCohortStats is the isolated Ranger spell caster: Wisdom 16,
// Constitution 14, Dexterity 14.
func rangerCohortStats(spells, slots string, druidic bool) []byte {
	return []byte(fmt.Sprintf(`{"srd521":{"class":"ranger","abilities":{"strength":10,"dexterity":14,"constitution":14,"intelligence":10,"wisdom":16,"charisma":10},"skills":["survival","stealth","perception"],"armor":"none","hit_dice":5,"casting":{"verbal":true,"somatic":true,"focus":true,"prepared":false,"shield_prepared":false,"slots":0,"spell_cohort":{"profile":"ranger-spell-cohort-isolated-v1","isolated_entitlement":true,"druidic_warrior":%t,"spells":%s,"slots":%s}}}}`, druidic, spells, slots))
}

func TestRangerCohortProjection(t *testing.T) {
	stats := rangerCohortStats(`["cure-wounds","aid","fog-cloud","detect-magic"]`, "[4,2,0,0,0,0,0,0,0]", false)
	// Level 5 Ranger: 4 first and 2 second-level slots, Wisdom casting, d10
	// first level and a fixed 6 + Constitution for each later one.
	sheet, err := Project(stats, 5, 44, 44, 6500)
	if err != nil {
		t.Fatal(err)
	}
	if !IsSpellCohortFixture(sheet) || CohortClass(sheet) != "ranger" || sheet.Proficiency.Value != 3 || sheet.Spellcasting.Ability != "wisdom" || sheet.Spellcasting.Modifier.Value != 3 {
		t.Fatalf("sheet: %+v", sheet)
	}
	if sheet.MaxHP.Value != 10+2+4*8 || sheet.Saves["strength"].Value != 3 || sheet.Saves["dexterity"].Value != 5 || sheet.Saves["wisdom"].Value != 3 {
		t.Fatalf("HP %d saves %+v", sheet.MaxHP.Value, sheet.Saves)
	}
	if got := sheet.Spellcasting.Spells[1].SlotLevels; !slices.Equal(got, []int{2}) {
		t.Fatalf("Aid slots: %v", got)
	}
	var slots []int
	for _, r := range sheet.Resources {
		if strings.HasPrefix(r.ID, "spell-slot-") {
			slots = append(slots, r.Maximum)
		}
	}
	if !slices.Equal(slots, []int{4, 2}) {
		t.Fatalf("slot maximums: %v", slots)
	}
	for name, bad := range map[string]struct {
		stats              []byte
		level, hp, max, xp int
	}{
		"Cleric slots":          {rangerCohortStats(`["aid"]`, "[4,3,2,0,0,0,0,0,0]", false), 5, 44, 44, 6500},
		"level 3 slot":          {rangerCohortStats(`["aid"]`, "[4,2,1,0,0,0,0,0,0]", false), 5, 44, 44, 6500},
		"Cleric-only spell":     {rangerCohortStats(`["sacred-flame"]`, "[4,2,0,0,0,0,0,0,0]", false), 5, 44, 44, 6500},
		"Poison Spray no style": {rangerCohortStats(`["poison-spray"]`, "[4,2,0,0,0,0,0,0,0]", false), 5, 44, 44, 6500},
		"style at level 1":      {rangerCohortStats(`["poison-spray"]`, "[2,0,0,0,0,0,0,0,0]", true), 1, 10, 10, 0},
		"duplicate":             {rangerCohortStats(`["aid","aid"]`, "[4,2,0,0,0,0,0,0,0]", false), 5, 44, 44, 6500},
		"level 21":              {stats, 21, 44, 44, 400000},
		"short on XP":           {stats, 5, 44, 44, 6499},
	} {
		if _, err := Project(bad.stats, bad.level, bad.hp, bad.max, bad.xp); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	// Wrong profile for the class.
	wrong := strings.Replace(string(stats), "ranger-spell-cohort", "cleric-spell-cohort", 1)
	if _, err := Project([]byte(wrong), 5, 44, 44, 6500); err == nil {
		t.Error("a Ranger with the Cleric profile accepted")
	}
}

func TestRangerCohortSlotsFollowTheRangerTable(t *testing.T) {
	for _, c := range []struct {
		level int
		want  []int
	}{{1, []int{2}}, {2, []int{2}}, {3, []int{3}}, {5, []int{4, 2}}, {9, []int{4, 3, 2}}, {17, []int{4, 3, 3, 3, 1}}, {20, []int{4, 3, 3, 3, 2}}} {
		got := RangerSlots(c.level)
		if !slices.Equal(got[:len(c.want)], c.want) {
			t.Errorf("level %d: %v", c.level, got)
		}
	}
}
