package srd521

import "testing"

func TestTravelExactScalesAndIndependentChecks(t *testing.T) {
	dc := 15
	expected := map[string][]int{PaceFast: {400, 4 * 5280, 30 * 5280}, PaceNormal: {300, 3 * 5280, 24 * 5280}, PaceSlow: {200, 2 * 5280, 18 * 5280}}
	scales := []string{TravelScaleMinute, TravelScaleHour, TravelScaleDay}
	seconds := []int{60, 3600, 28800}
	sheet := checkSheet(t)
	for _, pace := range TravelPaces {
		for i, scale := range scales {
			for _, skill := range []string{"perception", "survival", "stealth"} {
				r := route(expected[pace][i], "grassland", true)
				r.Scale = scale
				r.PaceCheck = &TravelPaceCheck{Skill: skill, DC: dc}
				p, err := PlanTravel(r, pace)
				if err != nil || p.DistanceFeet != expected[pace][i] || p.Seconds != seconds[i] || p.Scale != scale {
					t.Fatalf("%s %s %+v %v", pace, scale, p, err)
				}
				check := p.TravelRoll()
				mode := "ordinary"
				// The sheet's Chain Mail gives Stealth Disadvantage at any pace.
				if pace == PaceFast || skill == "stealth" {
					mode = "disadvantage"
				}
				if pace == PaceSlow && skill != "stealth" {
					mode = "advantage"
				}
				faces := []int{8}
				if mode != "ordinary" {
					faces = append(faces, 13)
				}
				dice := &sequenceDice{values: faces}
				result, err := ResolveCheck(sheet, check, Difficulty{Value: dc, PlayerKnown: true, OutcomeKnown: true}, dice)
				if err != nil || result.PlayerReceipt().Mode != mode || dice.calls != len(faces) {
					t.Fatalf("%s %s %s %+v %v", pace, scale, skill, result, err)
				}
				ability, _ := AbilityForSkill(skill)
				if result.PlayerReceipt().Ability != ability {
					t.Fatal("wrong ability")
				}
				for _, other := range TravelPaces {
					if other != pace {
						if _, err := PlanTravel(r, other); err == nil {
							t.Fatal("wrong pace matched exact distance")
						}
					}
				}
			}
		}
	}
	// Existing shared Advantage source cancels Fast's Disadvantage and never
	// adds another die to Slow's Advantage.
	for _, pace := range []string{PaceFast, PaceSlow} {
		r := route(expected[pace][0], "grassland", true)
		r.Scale = TravelScaleMinute
		r.PaceCheck = &TravelPaceCheck{Skill: "survival", DC: 15}
		p, err := PlanTravel(r, pace)
		if err != nil {
			t.Fatal(err)
		}
		check := p.TravelRoll()
		check.Enhanced = "trusted-live-enhance"
		faces := []int{8}
		mode := "ordinary"
		if pace == PaceSlow {
			faces = append(faces, 13)
			mode = "advantage"
		}
		dice := &sequenceDice{values: faces}
		result, err := ResolveCheck(sheet, check, Difficulty{Value: 15}, dice)
		if err != nil || result.PlayerReceipt().Mode != mode || dice.calls != len(faces) {
			t.Fatal("stacked/cancelled Advantage invalid", err)
		}
	}
	near := route(401, "grassland", true)
	near.Scale = TravelScaleMinute
	if _, err := PlanTravel(near, PaceFast); err == nil {
		t.Fatal("invented minute distance")
	}
	invalid := route(400, "forest", true)
	invalid.Scale = TravelScaleMinute
	invalid.ForestCheck = "navigation"
	invalid.PaceCheck = &TravelPaceCheck{Skill: "stealth", DC: 15}
	if _, err := PlanTravel(invalid, PaceFast); err == nil {
		t.Fatal("two checks")
	}
	invalid.ForestCheck = ""
	invalid.Scale = ""
	if _, err := PlanTravel(invalid, PaceFast); err == nil {
		t.Fatal("check outside scaled window")
	}
	invalid.Scale = TravelScaleMinute
	invalid.PaceCheck.Skill = "arcana"
	if _, err := PlanTravel(invalid, PaceFast); err == nil {
		t.Fatal("unsupported skill")
	}
}
