package game

import (
	"encoding/json"
	"slices"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestWaterThatFreezes(t *testing.T) {
	a, b := CohortTarget{ID: uuid.New(), Name: "Ana"}, CohortTarget{ID: uuid.New(), Name: "Bo"}
	area := &CohortArea{Creatures: []CohortTarget{a, b}}
	if got := area.waterOption(); got != "" {
		t.Fatalf("no water: %q", got)
	}
	area.Ruling.Water = true
	const ice = "The globe strikes water, which freezes 6 inches deep over a 30-foot square for 1 minute."
	if got := area.waterOption(); got != ice {
		t.Fatalf("nobody swims: %q", got)
	}
	area.Ruling.Swimming = []uuid.UUID{b.ID}
	if got := area.waterOption(); got != ice+" The ice traps Bo." {
		t.Fatalf("%q", got)
	}
}

func TestWhoIsNearTheGlobe(t *testing.T) {
	here, near := uuid.New(), uuid.New()
	stats := func(profile, cast string) []byte {
		raw, _ := json.Marshal(map[string]any{globeNearKey: map[string]any{"profile": profile, "location_id": here, "cast_id": cast, "creature_ids": []uuid.UUID{near}}})
		return raw
	}
	if ids, ok := readGlobeNear(stats(globeNearProfile, "cast"), &here, "cast"); !ok || !slices.Equal(ids, []uuid.UUID{near}) {
		t.Fatalf("%v %t", ids, ok)
	}
	elsewhere := uuid.New()
	for what, got := range map[string]func() ([]uuid.UUID, bool){
		"another globe":   func() ([]uuid.UUID, bool) { return readGlobeNear(stats(globeNearProfile, "old"), &here, "cast") },
		"another place":   func() ([]uuid.UUID, bool) { return readGlobeNear(stats(globeNearProfile, "cast"), &elsewhere, "cast") },
		"another profile": func() ([]uuid.UUID, bool) { return readGlobeNear(stats("v2", "cast"), &here, "cast") },
		"nowhere":         func() ([]uuid.UUID, bool) { return readGlobeNear(stats(globeNearProfile, "cast"), nil, "cast") },
		"nothing ruled":   func() ([]uuid.UUID, bool) { return readGlobeNear([]byte(`{}`), &here, "cast") },
	} {
		if ids, ok := got(); ok {
			t.Errorf("%s: %v", what, ids)
		}
	}
}

// The caster's side is itself and its living allies in reach. A foe never is.
func TestFightSideHasTheAllies(t *testing.T) {
	space := func(feet int) *combat.FoeFacts {
		sight := true
		return &combat.FoeFacts{Space: &combat.Space{DistanceFeet: &feet, LineOfSight: &sight, Cover: "none"}}
	}
	me, near, far, down, foe := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	e := &combat.Encounter{Status: "active", Actors: []combat.EncounterActor{
		{ID: me, Player: true, HP: 10},
		{ID: near, Name: "Near", Ally: true, HP: 5, Foe: space(5)},
		{ID: far, Name: "Far", Ally: true, HP: 5, Foe: space(35)},
		{ID: down, Name: "Down", Ally: true, Foe: space(5)},
		{ID: foe, Name: "Foe", HP: 5, Foe: space(5)},
	}}
	var got []uuid.UUID
	for _, c := range fightSide(e, CohortTarget{ID: me}, srd521.HolyAuraFeet) {
		got = append(got, c.ID)
	}
	if !slices.Equal(got, []uuid.UUID{me, near}) {
		t.Fatalf("%v", got)
	}
}
