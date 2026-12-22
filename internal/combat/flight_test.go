package combat

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// #2062, #2064: a change to Speed changes a Fly Speed by the same amount, and
// Speed 0 stays 0.
func TestFlySpeedFollowsSpeed(t *testing.T) {
	restrained := srd521.Conditions{Instances: []srd521.ConditionInstance{{ID: "r", Condition: srd521.ConditionRestrained, Source: "srd-5.2.1:test"}}}
	grappled := srd521.Conditions{Instances: []srd521.ConditionInstance{{ID: "g", Condition: srd521.ConditionGrappled, Source: "srd-5.2.1:test"}}}
	for _, tc := range []struct {
		name  string
		actor EncounterActor
		fly   int
		want  int
		cause string
	}{
		{name: "unchanged", fly: 60, want: 60},
		{name: "reduced by 20", actor: EncounterActor{SlowedFeet: 20}, fly: 20, want: 0, cause: "a Fly Speed of 0"},
		{name: "reduced by 15", actor: EncounterActor{SlowedFeet: 15}, fly: 20, want: 5},
		{name: "Exhaustion 4", actor: EncounterActor{Exhaustion: 4}, fly: 20, want: 0, cause: "a Fly Speed of 0"},
		{name: "Exhaustion 4 with 30", actor: EncounterActor{Exhaustion: 4}, fly: 30, want: 10},
		{name: "Grappled", actor: EncounterActor{Conditions: grappled}, fly: 60, want: 0, cause: "a Fly Speed of 0"},
		{name: "Restrained", actor: EncounterActor{Conditions: restrained}, fly: 60, want: 0, cause: "a Fly Speed of 0"},
	} {
		got := FlySpeed(tc.actor, tc.fly)
		flight := srd521.Flight{FlySpeed: tc.fly}
		if cause := flight.Grounds(tc.actor.Conditions, got); got != tc.want || cause != tc.cause {
			t.Errorf("%s: fly %d cause %q", tc.name, got, cause)
		}
		flight.Hover = true
		if cause := flight.Grounds(tc.actor.Conditions, got); cause != "" {
			t.Errorf("%s hovering: %q", tc.name, cause)
		}
	}
}
