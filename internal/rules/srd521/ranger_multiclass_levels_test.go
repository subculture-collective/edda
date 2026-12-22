package srd521

import "testing"

// #1015-#1034 for a later-class Ranger: the entry gives level 1 and every
// later row is raised through the multiclass fixture. XP follows the total
// character level; the d10 Hit Die (fixed 6 + 2) and Favored Enemy follow the
// Ranger level. Ranger 20 leaves no room for another class, so that row is
// only the first-class one.
func TestMulticlassRangerLevelRows(t *testing.T) {
	entry := multiclassBuild("ranger", ClassLevel{"fighter", 4})
	sheet, err := projectMulticlass(entry, 4, 36, clericLevelXP[5]-1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Advance(&entry, sheet, 4, "fixed", nil); err == nil {
		t.Fatal("Ranger 1 entered below its XP")
	}
	sheet.Progression.CurrentXP = clericLevelXP[5]
	if r, err := Advance(&entry, sheet, 4, "fixed", nil); err != nil || r.Entered != "ranger" || r.HPGain != 8 || r.LevelAfter != 5 {
		t.Fatalf("entry: %v %+v", err, r)
	}
	for ranger := 1; ranger < 19; ranger++ {
		fighter := 4
		if ranger > 15 {
			fighter = 1
		}
		level := fighter + ranger
		hp := 12 + 8*(fighter-1) + 8*ranger
		b := multiclassBuild("ranger", ClassLevel{"fighter", fighter}, ClassLevel{"ranger", ranger})
		b.Multiclass.Enter.Skill = ""
		sheet, err := projectMulticlass(b, level, hp, clericLevelXP[level+1]-1)
		if err != nil {
			t.Fatalf("Ranger %d: %v", ranger, err)
		}
		if got := resourceMax(sheet, FeatureFavoredEnemy); got != FavoredEnemyUses(ranger) {
			t.Fatalf("Ranger %d: %d Favored Enemy uses", ranger, got)
		}
		if _, err := Advance(&b, sheet, level, "fixed", nil); err == nil {
			t.Fatalf("Ranger %d raised below %d XP", ranger, clericLevelXP[level+1])
		}
		sheet.Progression.CurrentXP = clericLevelXP[level+1]
		r, err := Advance(&b, sheet, level, "fixed", nil)
		if err != nil || r.Raised != "ranger" || r.Entered != "" || r.HPGain != 8 || r.ClassLevel != ranger+1 || r.LevelAfter != level+1 {
			t.Fatalf("Ranger %d: %v %+v", ranger, err, r)
		}
		after, err := projectMulticlass(b, level+1, hp+8, clericLevelXP[level+1])
		if err != nil {
			t.Fatalf("Ranger %d saved: %v", ranger+1, err)
		}
		if resourceMax(after, FeatureFavoredEnemy) != FavoredEnemyUses(ranger+1) || after.Proficiency.Value != 2+level/4 {
			t.Fatalf("Ranger %d saved: PB %d %+v", ranger+1, after.Proficiency.Value, after.Resources)
		}
	}
}
