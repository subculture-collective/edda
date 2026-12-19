package combat

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestDraconicSpiritSight(t *testing.T) {
	dragonDistance := func(n int) *int { return &n }
	truth := true
	for _, tc := range []struct {
		name             string
		facts            Space
		hidden, seen, ok bool
	}{
		{"missing facts", Space{}, false, false, false},
		{"blindsight near and hidden", Space{DistanceFeet: dragonDistance(30), LineOfSight: &truth, Cover: "none", Light: "dark", Obscurement: "heavy"}, true, true, true},
		{"blindsight too far", Space{DistanceFeet: dragonDistance(31), LineOfSight: &truth, Cover: "none", Light: "dark", Obscurement: "none"}, true, false, true},
		{"darkvision at edge", Space{DistanceFeet: dragonDistance(60), LineOfSight: &truth, Cover: "none", Light: "dark", Obscurement: "none"}, false, true, true},
		{"darkvision too far", Space{DistanceFeet: dragonDistance(61), LineOfSight: &truth, Cover: "none", Light: "dark", Obscurement: "none"}, false, false, true},
		{"total cover blocks blindsight", Space{DistanceFeet: dragonDistance(10), LineOfSight: &truth, Cover: "total", Light: "dark", Obscurement: "none"}, false, false, true},
	} {
		seen, ok := tc.facts.DragonPerceives(tc.hidden)
		if seen != tc.seen || ok != tc.ok {
			t.Errorf("%s: perceives = %t, %t; want %t, %t", tc.name, seen, ok, tc.seen, tc.ok)
		}
	}
}

func TestDragonInitiativeSwap(t *testing.T) {
	e := alertEncounter()
	player, ally := e.Actors[1].ID, e.Actors[2].ID
	spirit := EncounterActor{ID: uuid.New(), Ally: true, HP: 50, Foe: &FoeFacts{Dragon: &srd521.DraconicManifest{Caster: player}}}
	e.JoinDragon(spirit)
	e.OpenAlertSwap()
	if e.SwapInitiative(spirit.ID) == nil || e.SwapInitiative(ally) != nil {
		t.Fatal("wrong Alert eligibility")
	}
	if e.Actors[2].ID != player || e.Actors[3].ID != spirit.ID || e.Actors[2].Initiative != e.Actors[3].Initiative || e.Actors[3].InitiativeDie != 0 {
		t.Fatal("spirit lost its caster's initiative")
	}
	if e.Public().DragonSpirit() != nil || e.DragonSpirit() == nil {
		t.Fatal("private manifestation leaked or removed")
	}
}
