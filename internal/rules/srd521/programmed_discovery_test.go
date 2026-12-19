package srd521

import (
	"github.com/google/uuid"
	"testing"
)

func TestProgrammedDiscoverySource(t *testing.T) {
	yes, no := true, false
	dist := 120
	sound := "bell"
	scene, point, cast, caster, observer := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	d := ProgrammedDeclaration{Site: IllusionSite{Scene: scene, Point: point, Corner: []int{0, 0, 0}, Side: 30}, Known: &yes, ClearPath: &yes, Distance: &dist, Phenomenon: "creature", Appearance: "raven", Behavior: "walks", Sounds: &sound, Seconds: 300, Sense: "audible", Trigger: "bell"}
	m := ProgrammedMark{Cast: cast, Caster: caster, Since: 10, Declaration: d}
	if !m.Valid() || m.DiscoveryReady() {
		t.Fatal("legacy playback only")
	}
	m.DiscoveryDC = 12
	m.DiscoverySlot = 6
	if !m.Valid() || !m.DiscoveryReady() {
		t.Fatal("new source")
	}
	origin := m.OriginDigest()
	distance := 30
	o := ProgrammedObservation{Event: uuid.New(), Cast: cast, Point: point, Sense: "audible", Distance: &distance, Perceptible: &yes, Matches: &yes, WitnessSees: &yes, WitnessHears: &yes}
	next, _, err := m.Playback(o, 20)
	if err != nil {
		t.Fatal(err)
	}
	action := uuid.New()
	next.LastAction = &action
	a := ProgrammedAudience{Cast: cast, Point: point, Playback: action, Scene: scene, Witnesses: []ProgrammedWitness{{Actor: observer, Sees: &yes, Hears: &yes, Reachable: &no}}}
	if !next.Valid() || next.OriginDigest() != origin || !a.For(next, 319) || a.For(next, 320) {
		t.Fatal("exact cycle")
	}
	a.Playback = uuid.New()
	if a.For(next, 21) {
		t.Fatal("stale playback")
	}
}
