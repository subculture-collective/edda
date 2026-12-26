package srd521

import (
	"os"
	"slices"
	"strings"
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
		if err != nil || s.StrengthDays != 7 || s.RecoversAt != 100+7*86400 || !s.Strained || !slices.Equal(s.StrengthRolls, []int{3, 4}) || s.LossRoll != loss || s.Lost != lost {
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
		cost, err := WishStressDamage([]int{level}, &wishDice{values: faces})
		if level == 0 {
			if cost != nil || err != nil {
				t.Errorf("a cantrip costs %+v %v", cost, err)
			}
			continue
		}
		if err != nil || cost == nil || len(cost.Dice) != level || cost.Level != level || cost.Total != 10*level {
			t.Errorf("level %d: %+v %v", level, cost, err)
		}
	}
	// A Contingency casts the spell that it holds as well.
	if cost, err := WishStressDamage([]int{6, 1}, &wishDice{values: make([]int, 7)}); err != nil || cost.Level != 7 || cost.Total != 7 {
		t.Errorf("two spells: %+v %v", cost, err)
	}
	for _, level := range []int{-1, 10} {
		if _, err := WishStressDamage([]int{level}, &wishDice{}); err == nil {
			t.Errorf("level %d rolled", level)
		}
	}
}

func TestWishStressRestAndStrength(t *testing.T) {
	const day = 86400
	s := WishStress{CastID: "cast", RecoversAt: 7 * day, Strained: true}
	// A day of rest passes and takes another one off the time left.
	if got := s.AfterLightRest(0); got.RecoversAt != 6*day || !got.Weakened() {
		t.Errorf("one day: %+v", got)
	}
	left, now := s, 0
	for range 3 {
		left, now = left.AfterLightRest(now), now+day
	}
	if left.RecoversAt != 4*day {
		t.Errorf("three days: %+v", left)
	}
	if left = left.AfterLightRest(now); left.Weakened() {
		t.Errorf("four days: %+v", left)
	}
	if got := (WishStress{Lost: true}).AfterLightRest(0); got.Weakened() || !got.Lost {
		t.Errorf("a day without a weakness: %+v", got)
	}
	// A second use keeps the longer weakness and an earlier loss.
	if got := (WishStress{CastID: "b", RecoversAt: 3 * day}).On(&WishStress{RecoversAt: 5 * day, Lost: true}); got.CastID != "b" || got.RecoversAt != 5*day || !got.Lost {
		t.Errorf("a second use: %+v", got)
	}
	if got := s.On(nil); got.RecoversAt != 7*day || got.Lost {
		t.Errorf("a first use: %+v", got)
	}
	// A Long Rest ends the pain and nothing else.
	if got := s.AfterLongRest(); got == nil || got.Strained || !got.Weakened() {
		t.Errorf("a Long Rest: %+v", got)
	}
	if got := (WishStress{Strained: true}).AfterLongRest(); got != nil {
		t.Errorf("nothing left after a Long Rest: %+v", got)
	}
	if got := (WishStress{Strained: true, Lost: true}).AfterLongRest(); got == nil || !got.Lost {
		t.Errorf("a lost Wish after a Long Rest: %+v", got)
	}
	if WishStrength(18, &s) != 3 || WishStrength(2, &s) != 2 || WishStrength(18, nil) != 18 || WishStrength(18, &WishStress{}) != 18 {
		t.Error("Strength under the stress")
	}
}

func TestWishStressIsReadFromStats(t *testing.T) {
	if s, err := DecodeWishStress([]byte(`{}`)); s != nil || err != nil {
		t.Fatalf("no stress: %+v %v", s, err)
	}
	for name, stats := range map[string]string{
		"no cast":       `{"srd521_wish_stress":{"started_at":1}}`,
		"unknown field": `{"srd521_wish_stress":{"cast_id":"a","more":1}}`,
		"a past end":    `{"srd521_wish_stress":{"cast_id":"a","recovers_at":-1}}`,
	} {
		if s, err := DecodeWishStress([]byte(stats)); s != nil || err == nil {
			t.Errorf("%s: %+v %v", name, s, err)
		}
	}
	s, err := DecodeWishStress([]byte(`{"srd521_wish_stress":{"cast_id":"a","started_at":10,"strength_rolls":[1,1],"strength_days":2,"recovers_at":172810,"strained":true,"loss_roll":5,"lost":true,"source_ids":[]}}`))
	if err != nil || s == nil {
		t.Fatal(s, err)
	}
	if got, want := s.Text(10), "Until you finish a Long Rest, each spell you cast deals you 1d10 Necrotic damage for each of its levels, and nothing reduces it. Your Strength is at most 3 for 2 more days. A day of rest and light activity takes 2 days off. You can never cast Wish again."; got != want {
		t.Errorf("%q", got)
	}
	if got := s.Text(100000); !strings.Contains(got, "for 1 more day.") {
		t.Errorf("%q", got)
	}
	if (*WishStress)(nil).Text(0) != "" || (&WishStress{}).Text(0) != "" {
		t.Error("nothing to say")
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
