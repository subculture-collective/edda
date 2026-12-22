package engine

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// While its caster is Incapacitated, the steed strikes a foe beside them
// (#920); otherwise it keeps the foe it is engaged with.
func TestSteedQuarryProtectsAnIncapacitatedCaster(t *testing.T) {
	summon, _, err := srd521.NewSteed("celestial", uuid.NewString(), "cast", 2, 5, 13)
	if err != nil {
		t.Fatal(err)
	}
	five, far := 5, 30
	player, steed, near, away := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	e := &combat.Encounter{Status: "active", Actors: []combat.EncounterActor{
		{ID: player, Player: true, HP: 10},
		{ID: steed, Ally: true, HP: 25, Foe: &combat.FoeFacts{Summon: &summon, Space: &combat.Space{DistanceFeet: &five, Near: []uuid.UUID{near, away}}}},
		{ID: near, HP: 5, Foe: &combat.FoeFacts{Space: &combat.Space{DistanceFeet: &five}}},
		{ID: away, HP: 5, Foe: &combat.FoeFacts{Space: &combat.Space{DistanceFeet: &far}}},
	}}
	ally, engaged := &e.Actors[1], &e.Actors[3]
	if got := steedQuarry(e, ally, engaged); got.ID != away {
		t.Fatal("changed quarry while the caster is fine")
	}
	e.Actors[0].Incapacitated = true
	if got := steedQuarry(e, ally, engaged); got.ID != near {
		t.Fatal("did not protect the caster")
	}
}
