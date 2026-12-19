package srd521

import (
	"testing"

	"github.com/google/uuid"
)

func TestMageHandMarkLivesAtSignedDistance(t *testing.T) {
	actor, scene, cast := uuid.New(), uuid.New(), uuid.New()
	m := MageHandMark{Cast: cast, Caster: actor, Location: scene, Start: 10, End: 10 + MageHandSeconds, Distance: -5}
	for name, distance := range map[string]int{"approached": -5, "moved away": 30, "too far": 31} {
		t.Run(name, func(t *testing.T) {
			if got, want := m.Live(actor, &scene, 11, distance), name != "too far"; got != want {
				t.Fatalf("Live() = %t, want %t", got, want)
			}
		})
	}
}
