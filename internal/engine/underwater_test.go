package engine

import (
	"slices"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestWaterResistsFireDuringTheFightOnly(t *testing.T) {
	player := uuid.New()
	fight := func(status, water string) *combat.Encounter {
		return &combat.Encounter{Status: status, Water: water, Actors: []combat.EncounterActor{{ID: player, Player: true, HP: 10}}}
	}
	for _, c := range []struct {
		e    *combat.Encounter
		want bool
	}{
		{fight("active", srd521.CalmWater), true},
		{fight("active", srd521.StrongCurrent), true},
		{fight("active", ""), false},
		{fight("completed", srd521.CalmWater), false},
		{nil, false},
	} {
		got := slices.ContainsFunc(encounterResistances(c.e, player), func(r srd521.ResistanceSource) bool {
			return r.DamageType == "fire" && r.Origin == srd521.UnderwaterSource
		})
		if got != c.want {
			t.Fatalf("%+v: Fire Resistance %v, want %v", c.e, got, c.want)
		}
	}
}
