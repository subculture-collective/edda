package srd521

import (
	"os"
	"slices"
	"testing"
)

type wishDice struct {
	values []int
	calls  int
}

func (d *wishDice) Intn(int) int { v := d.values[d.calls]; d.calls++; return v }

// #591: the stress follows the printed numbers: 2d4 days, 33 percent, 1d10 per
// spell level, 2 days off per day of light rest, Strength 3.
func TestWishStressNumbers(t *testing.T) {
	// 2d4 showing 3 and 4 is 7 days; a d100 of 33 is lost, 34 is not.
	for loss, lost := range map[int]bool{1: true, 33: true, 34: false, 100: false} {
		s, err := RollWishStress("cast", 100, &wishDice{values: []int{2, 3, loss - 1}})
		if err != nil || s.StrengthDays != 7 || s.DaysLeft != 7 || !slices.Equal(s.StrengthRolls, []int{3, 4}) || s.LossRoll != loss || s.Lost != lost {
			t.Fatalf("loss %d: %+v %v", loss, s, err)
		}
	}
	if _, err := RollWishStress("", 0, &wishDice{values: []int{0, 0, 0}}); err == nil {
		t.Error("a stress without a cast")
	}
	if _, err := RollWishStress("cast", -1, &wishDice{values: []int{0, 0, 0}}); err == nil {
		t.Error("a stress before the clock")
	}
	if _, err := RollWishStress("cast", 0, nil); err == nil {
		t.Error("a stress without dice")
	}
}

func TestWishStressDamagePerSpellLevel(t *testing.T) {
	for level := 0; level <= 9; level++ {
		faces := make([]int, level)
		for i := range faces {
			faces[i] = 9
		}
		rolls, total, err := WishStressDamage(level, &wishDice{values: faces})
		if err != nil || len(rolls) != level || total != 10*level {
			t.Errorf("level %d: %v %d %v", level, rolls, total, err)
		}
	}
	for _, level := range []int{-1, 10} {
		if _, _, err := WishStressDamage(level, &wishDice{}); err == nil {
			t.Errorf("level %d rolled", level)
		}
	}
}

func TestWishStressLightRestAndStrength(t *testing.T) {
	s := WishStress{DaysLeft: 7}
	if got := s.AfterLightRest(1).DaysLeft; got != 5 {
		t.Errorf("one day: %d", got)
	}
	if got := s.AfterLightRest(3).DaysLeft; got != 1 {
		t.Errorf("three days: %d", got)
	}
	if got := s.AfterLightRest(4); got.DaysLeft != 0 || got.Weakened() {
		t.Errorf("four days: %+v", got)
	}
	if s.AfterLightRest(0).DaysLeft != 7 || s.AfterLightRest(-2).DaysLeft != 7 || s.DaysLeft != 7 {
		t.Error("a rest of no days, or the original, changed")
	}
	if WishStrength(18, &s) != 3 || WishStrength(2, &s) != 2 || WishStrength(18, nil) != 18 || WishStrength(18, &WishStress{}) != 18 {
		t.Error("Strength under the stress")
	}
	// Duplicating another spell causes no stress; every other use does.
	if WishStressApplies(true) || !WishStressApplies(false) {
		t.Error("which uses cause stress")
	}
}

// The numbers match the typed facts of the Wish record.
func TestWishStressMatchesTheSourceRecord(t *testing.T) {
	file, err := os.Open("testdata/spells_224.json")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	records, err := DecodeSpellRecords(file)
	if err != nil {
		t.Fatal(err)
	}
	var found *SpellWishStress
	for _, r := range records.Records {
		if r.ID == prefix+"spells/wish" && r.SourceDetails != nil && r.SourceDetails.Wish != nil {
			found = &r.SourceDetails.Wish.Stress
		}
	}
	if found == nil {
		t.Fatal("the Wish record carries no stress facts")
	}
	if found.DamageDieSides != WishStressDamageSides || found.DamageDiceCount != 1 || found.StrengthScore != WishStressStrength || found.StrengthDaysDiceCount != WishStressDaysDice || found.StrengthDaysDieSides != WishStressDaysSides || found.LightActivityRecoveryDecreaseDays != WishStressRestDays || found.NeverCastAgainPercent != WishLossPercent {
		t.Fatalf("source %+v", found)
	}
}
