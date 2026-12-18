package game

import (
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"github.com/google/uuid"
	"testing"
)

func TestFlamingSpherePointLight(t *testing.T) {
	id := uuid.New()
	casterDistance := 60
	base := combat.Space{DistanceFeet: &casterDistance, Light: combat.LightDark, Revision: "known"}
	target := MartialTarget{ID: id, Space: base}
	for _, tc := range []struct {
		feet int
		want string
		lit  bool
	}{{20, combat.LightBright, true}, {21, combat.LightDim, true}, {40, combat.LightDim, true}, {41, combat.LightDark, false}} {
		m := &FlamingSphereMark{Lights: []SphereLiveLight{{ID: id, Revision: "known", Distance: tc.feet}}}
		out, lit := SphereLightAt(m, target, base)
		if out.Light != tc.want || lit != tc.lit || out.DistanceFeet == nil || *out.DistanceFeet != 60 {
			t.Fatal(tc, out, lit)
		}
		target.Space.Revision = "changed"
		out, lit = SphereLightAt(m, target, base)
		if lit || out.Light != combat.LightDark {
			t.Fatal("stale point")
		}
		target.Space.Revision = "known"
	}
}
