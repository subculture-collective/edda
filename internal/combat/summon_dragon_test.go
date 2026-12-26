package combat

import (
	"slices"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// dragonFight is closingFight with a Draconic Spirit as the ally, which flies 60 feet.
func dragonFight(t *testing.T, feet ...int) (*Encounter, uuid.UUID, []uuid.UUID) {
	t.Helper()
	summon, _, err := srd521.NewDraconicSpirit(srd521.DragonCast{Resistance: "cold", Breath: "fire"}, srd521.SpiritCaster{ID: uuid.NewString(), Cast: uuid.NewString(), Slot: 5, AttackBonus: 9, SaveDC: 17, ProficiencyBonus: 5}, 3600)
	if err != nil {
		t.Fatal(err)
	}
	e, ally, foes := closingFight(t, feet...)
	a := e.actor(ally)
	a.Foe.Summon, a.Speed, e.Budget.Movement = &summon, 60, 60
	return e, ally, foes
}

// It fights from 10 feet away, and doesn't Dash when its breath reaches a foe without.
func TestDraconicSpiritGoesToAFoe(t *testing.T) {
	e, ally, foes := dragonFight(t, 40)
	if !e.CanNear(ally, srd521.DraconicBreathFeet) {
		t.Fatal("it can't get near")
	}
	if went := e.CloseIn(true); went.Feet != 25 || !went.Beside || went.Dashed || !e.InReach(ally, foes[0], srd521.DraconicRendFeet) {
		t.Fatalf("%+v", went)
	}
	// 90 feet away: 80 to its reach, 60 to have the foe within 30 feet.
	if e, ally, _ := dragonFight(t, 95); !e.CanNear(ally, srd521.DraconicBreathFeet) || e.CanReach(ally) {
		t.Fatal("90 feet")
	}
	if e, ally, _ := dragonFight(t, 100); e.CanNear(ally, srd521.DraconicBreathFeet) {
		t.Fatal("95 feet")
	}
}

// The Cone covers the side of the spirit with more foes, within its length, and never reaches
// the player or an ally. A wall stops it.
func TestDraconicSpiritCone(t *testing.T) {
	e, ally, foes := dragonFight(t, 40, 55, 60, 65, 10)
	stands := func(feet int, want ...int) {
		t.Helper()
		e.setDistance(e.actor(ally), feet)
		var names []uuid.UUID
		for _, i := range want {
			names = append(names, foes[i])
		}
		if got := e.Cone(ally, srd521.DraconicBreathFeet); !slices.Equal(got, names) {
			t.Fatalf("from %d feet: %v, want %v of %v", feet, got, names, foes)
		}
	}
	stands(30, 0, 1, 2)
	stands(65, 0, 1, 2, 3)
	// A foe where the spirit is stands on both sides. With as many on each, it aims away from
	// the player.
	stands(40, 0, 1, 2, 3)
	stands(20, 0)
	e.SetHP(foes[1], 0)
	stands(30, 0, 2)
	stands(100)
	e.Walls = append(e.Walls, Wall{Shut: []uuid.UUID{foes[0], foes[2], foes[3]}})
	stands(30, 4)
}
