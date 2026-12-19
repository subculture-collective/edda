package combat

import (
	"slices"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

func TestEyebiteFlight(t *testing.T) {
	visible, occluded := true, false
	for _, tc := range []struct {
		name             string
		destination      int
		sight            *bool
		safest, shortest bool
		move, end        bool
	}{
		{"60 and occluded", 60, &occluded, true, true, true, true},
		{"59 and occluded", 59, &occluded, true, true, true, false},
		{"60 and visible", 60, &visible, true, true, true, false},
		{"unknown sight", 60, nil, true, true, false, false},
		{"unsafe", 60, &occluded, false, true, false, false},
		{"not shortest", 60, &occluded, true, false, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, caster, foe := meleeEncounter(t, 30)
			from := tc.destination - 5
			e.Space.DistanceFeet = &from
			e.Space.EyebiteFlight = &EyebiteFlightRoute{Safest: tc.safest, Shortest: tc.shortest, Steps: []EyebiteFlightStep{
				{DistanceFeet: tc.destination, LineOfSight: tc.sight, Cover: "none"},
			}}
			instance, _ := srd521.EyebiteCondition("cast", foe.String(), srd521.EyebitePanicked)
			instance.Creator = caster.String()
			addInstance(t, npcActor(e), instance)
			other := srd521.ConditionInstance{ID: "unrelated-fear", Source: srd521.FearSource, Creator: caster.String(), Condition: srd521.ConditionFrightened}
			addInstance(t, npcActor(e), other)
			e.AddTurnEffect(TurnEffect{ID: "cast", Kind: TurnEffectEyebitePanicked, Spell: srd521.EyebiteSpell, CasterID: caster, TargetID: foe, Choice: instance.ID, Concentration: true}, 10)

			if e.EyebiteFlightReady() {
				t.Fatal("foe could act on the caster's turn")
			}
			e.Advance()
			if err := e.Spend(foe, EncounterDash); err != nil {
				t.Fatal(err)
			}
			before := e.Budget.Movement
			ended, err := e.StepEyebiteFlight()
			if (err == nil) != tc.move || ended != tc.end {
				t.Fatalf("flight: ended=%v err=%v", ended, err)
			}
			wantDistance, wantMovement := from, before
			if tc.move {
				wantDistance, wantMovement = tc.destination, before-5
			}
			if e.FoeDistance() != wantDistance || e.Budget.Movement != wantMovement || e.Budget.Action {
				t.Fatalf("distance=%d budget=%+v", e.FoeDistance(), e.Budget)
			}
			remaining := npcActor(e).Instances
			if _, active := e.EyebitePanicked(); active == tc.end || !slices.Contains(remaining, other) || slices.Contains(remaining, instance) == tc.end {
				t.Fatalf("wrong source ended: %+v", npcActor(e).Instances)
			}
		})
	}
}

func TestEyebiteFlightRouteEndsWhenCasterMoves(t *testing.T) {
	for _, tc := range []struct {
		name string
		move func(*Encounter) error
	}{
		{"ordinary move", func(e *Encounter) error { return e.Spend(e.Active().ID, EncounterMove) }},
		{"free move", func(e *Encounter) error { return e.FreeMove(EncounterRetreat, 5, "fixture") }},
		{"teleport", func(e *Encounter) error { return e.Teleport(15) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, _, _ := meleeEncounter(t, 30)
			e.Space.EyebiteFlight = &EyebiteFlightRoute{Safest: true, Shortest: true}
			if err := tc.move(e); err != nil || e.Space.EyebiteFlight != nil {
				t.Fatalf("movement kept stale route: %v", err)
			}
		})
	}
}
