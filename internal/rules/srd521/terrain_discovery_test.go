package srd521

import (
	"github.com/google/uuid"
	"strings"
	"testing"
)

func TestTerrainDiscoverySource(t *testing.T) {
	yes := true
	n := 300
	p := HallucinatoryPlacement{SanctumCube: SanctumCube{Location: uuid.New(), Point: uuid.New(), Corner: []int{0, 0, 0}, Side: 150}, Distance: &n, ClearPath: &yes, Natural: "field", Apparent: "pond"}
	m := HallucinatoryMark{Cast: uuid.New(), Caster: uuid.New(), Placement: p, DC: 15, StartedAt: 0}
	w := TerrainWitness{Cast: m.Cast, Point: p.Point, Creature: uuid.New(), Scene: p.Location, Position: []int{150, 150, 150}, Sees: &yes, Hears: &yes, Smells: &yes}
	r := TerrainDiscoveryRuling{Caster: m.Caster, Witness: w}
	if !r.Valid() || !w.Observes(m, 86399) || w.Observes(m, 86400) {
		t.Fatal("exact life/source")
	}
	if !strings.Contains(TerrainOverlay(w, m), "open pond superimposed on the real open field") {
		t.Fatal("discerned overlay")
	}
	no := false
	w.Sees = &no
	if strings.Contains(TerrainOverlay(w, m), "open field") {
		t.Fatal("blind visual leak")
	}
	if !IsTerrainDiscovery(AbilityCheck, TerrainStudy) || IsTerrainDiscovery(AbilityCheck, "perception") {
		t.Fatal("exact Study")
	}
}
