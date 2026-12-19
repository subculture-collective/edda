package game

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"github.com/google/uuid"
)

func TestDancingLightsRulingBounds(t *testing.T) {
	yes := true
	r := DancingLightsRuling{Actor: uuid.New(), Location: uuid.New(), RulingID: uuid.New(), Revision: "live", Mode: "lights", Lights: []int{-20, 0, 20}, ClearPath: &yes}
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, points := range [][]int{nil, {-121}, {121}, {0, 21}, {-5, 0, 5, 10, 15}, {0, 0}, {20, 10}} {
		r.Lights = points
		if r.Validate() == nil {
			t.Errorf("accepted %v", points)
		}
	}
	r.Lights = []int{-120, -100, 100, 120}
	if err := r.Validate(); err != nil {
		t.Fatal("each light has a neighbor", err)
	}
	r.Mode = "form"
	if r.Validate() == nil {
		t.Fatal("accepted four humanlike forms")
	}
	r.Lights = []int{0}
	r.ClearPath = nil
	if r.Validate() == nil {
		t.Fatal("assumed a clear path")
	}
}

func TestApplyDancingLightsOffsetAndDimLight(t *testing.T) {
	id := uuid.New()
	mark := &DancingLightsMark{Lights: []int{-120, 0, 120}, Targets: []DancingLightTarget{{ID: id, Position: 10, Revision: "v"}}}
	live := ApplyDancingLightsOffset(mark, DancingLightsOffset{Current: 1, Min: 0, Max: 1})
	if len(live.Lights) != 2 || live.Lights[0] != -119 || live.Lights[1] != 1 {
		t.Fatalf("live lights=%+v", live.Lights)
	}
	live = ApplyDancingLightsOffset(mark, DancingLightsOffset{Current: 0, Min: 0, Max: 1})
	if len(live.Lights) != 2 {
		t.Fatalf("returned vanished light=%+v", live.Lights)
	}
	feet := 10
	base := combat.Space{DistanceFeet: &feet, Revision: "v", Light: combat.LightDark}
	out, lit := DancingLightsAt(live, MartialTarget{ID: id, Space: base}, base)
	if !lit || out.Light != combat.LightDim {
		t.Fatalf("light=%+v lit=%t", out, lit)
	}
}
