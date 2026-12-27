package srd521

import "testing"

// #468-#486, #530-#548, #594-#612, #702-#720, #755-#773, #824-#842, #885-#903 and
// #1559-#1577 for a class taken after another: XP and Proficiency Bonus follow the
// total level, the Hit Die is the raised class's own, and level 20 is the last one.
func TestMulticlassEveryClassRaisesOneLevelAtATime(t *testing.T) {
	for class, gain := range map[string]int{"barbarian": 9, "bard": 7, "cleric": 7, "druid": 7, "fighter": 8, "monk": 7, "paladin": 8, "warlock": 7} {
		t.Run(class, func(t *testing.T) {
			first, base, firstGain := "fighter", 12, 8
			if class == "fighter" {
				first, base, firstGain = "barbarian", 14, 9
			}
			for held := 1; held < 19; held++ {
				before := 4
				if held > 15 {
					before = 1
				}
				level := before + held
				hp := base + firstGain*(before-1) + gain*held
				b := multiclassBuild(class, ClassLevel{first, before}, ClassLevel{class, held})
				if class == "bard" {
					b.Multiclass.Enter = MulticlassEntry{Class: class}
				}
				sheet, err := projectMulticlass(b, level, hp, clericLevelXP[level+1]-1)
				if err != nil {
					t.Fatalf("%s %d: %v", class, held, err)
				}
				if _, err := Advance(&b, sheet, level, "fixed", nil); err == nil {
					t.Fatalf("%s %d raised below %d XP", class, held, clericLevelXP[level+1])
				}
				sheet.Progression.CurrentXP = clericLevelXP[level+1]
				r, err := Advance(&b, sheet, level, "fixed", nil)
				if err != nil || r.Raised != class || r.Entered != "" || r.HPGain != gain || r.ClassLevel != held+1 || r.LevelAfter != level+1 {
					t.Fatalf("%s %d: %v %+v", class, held, err, r)
				}
				after, err := projectMulticlass(b, level+1, hp+gain, clericLevelXP[level+1])
				if err != nil || after.Proficiency.Value != 2+level/4 {
					t.Fatalf("%s %d saved: %v", class, held+1, err)
				}
				if _, err := Advance(&b, after, level+1, "fixed", nil); err == nil {
					t.Fatalf("%s %d advanced twice", class, held+1)
				}
			}
		})
	}
}
