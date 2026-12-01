package srd521

import "testing"

func TestArchdruidBodyAgesOneYearPerTenElapsed(t *testing.T) {
	start := BodyAge{ActualYears: 100, BodyYears: 40}
	got, err := AdvanceBodyAge(20, start, 10)
	if err != nil || got != (BodyAge{ActualYears: 110, BodyYears: 41}) {
		t.Fatalf("ten years: %+v %v", got, err)
	}
	// Parts of a span add up the same as the whole, with no year lost.
	part, _ := AdvanceBodyAge(20, start, 4)
	part, _ = AdvanceBodyAge(20, part, 13)
	whole, _ := AdvanceBodyAge(20, start, 17)
	if part != whole || whole != (BodyAge{ActualYears: 117, BodyYears: 41, CarriedYears: 7}) {
		t.Fatalf("parts %+v whole %+v", part, whole)
	}
	// Under ten years the body does not age yet, and the actual years still count.
	if got, _ := AdvanceBodyAge(20, start, 9); got.BodyYears != 40 || got.ActualYears != 109 || got.CarriedYears != 9 {
		t.Fatalf("nine years: %+v", got)
	}
	if got, _ := AdvanceBodyAge(20, start, 0); got != start {
		t.Fatalf("no time: %+v", got)
	}
}

func TestOnlyDruidLevelTwentyAgesSlowly(t *testing.T) {
	start := BodyAge{ActualYears: 30, BodyYears: 30}
	for _, level := range []int{0, 1, 19} {
		got, err := AdvanceBodyAge(level, start, 10)
		if err != nil || got.BodyYears != 40 || got.ActualYears != 40 {
			t.Errorf("Druid level %d: %+v %v", level, got, err)
		}
	}
	for name, call := range map[string]func() (BodyAge, error){
		"level 21":         func() (BodyAge, error) { return AdvanceBodyAge(21, start, 10) },
		"negative years":   func() (BodyAge, error) { return AdvanceBodyAge(20, start, -1) },
		"a negative age":   func() (BodyAge, error) { return AdvanceBodyAge(20, BodyAge{ActualYears: -1}, 1) },
		"a carry of ten":   func() (BodyAge, error) { return AdvanceBodyAge(20, BodyAge{CarriedYears: 10}, 1) },
		"a carry below 20": func() (BodyAge, error) { return AdvanceBodyAge(19, BodyAge{CarriedYears: 3}, 1) },
	} {
		if got, err := call(); err == nil {
			t.Errorf("%s: %+v", name, got)
		}
	}
}
