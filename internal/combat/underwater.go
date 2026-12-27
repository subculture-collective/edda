package combat

import (
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// Fights underwater (docs/underwater-combat.md). The water is the whole scene's: every
// creature of the fight is in it from the first turn to the last.

// Submerge puts a fight that just started underwater. Nobody flies there.
func (e *Encounter) Submerge(water string) {
	if !slices.Contains(srd521.Water(), water) {
		return
	}
	e.Water = water
	for i := range e.Actors {
		e.sink(&e.Actors[i])
	}
	e.ResetBudget()
}

// Underwater reports a fight that takes place underwater.
func (e *Encounter) Underwater() bool { return e != nil && e.Water != "" }

// sink gives a creature the Speed it has underwater: its Swim Speed, or else its
// walking Speed, with which each foot costs 1 extra foot. The player's Swim Speed comes
// from Swim.
func (e *Encounter) sink(a *EncounterActor) {
	if !e.Underwater() {
		return
	}
	if a.WalkBeforeFlight > 0 && a.Speed > a.WalkBeforeFlight {
		a.Speed, a.WalkBeforeFlight = a.WalkBeforeFlight, 0
	}
	facts, ok := e.FactsOf(a.ID)
	if !ok {
		return
	}
	speeds := facts.speeds()
	a.Swims = speeds["swim"]
	if walk := speeds["walk"]; walk > 0 && a.Speed > walk {
		a.Speed = walk
	}
}

// Swim gives the player the Swim Speed of its sheet, or 0. Only a fight underwater
// keeps it.
func (e *Encounter) Swim(id uuid.UUID, feet int) {
	if a := e.actor(id); e.Underwater() && a != nil && a.Swims != feet {
		e.changeSpeed(id, func(a *EncounterActor) { a.Swims = feet })
	}
}

// Swims reports a creature with a Swim Speed. Freedom of Movement gives one equal to
// its Speed; a Ring of Free Action doesn't.
func (e *Encounter) Swims(id uuid.UUID) bool {
	a := e.actor(id)
	return a != nil && (a.Swims > 0 || a.FreeMovement && !a.RingFree)
}

// wades reports a creature that pays 1 extra foot for each foot it swims. A movement
// ruling that asks for it already counts.
func (e *Encounter) wades(id uuid.UUID) bool {
	return e.Underwater() && !e.Swims(id) && e.ruledStepExtra == 0
}

// stride is how far a creature gets with its Speed.
func (e *Encounter) stride(a *EncounterActor) int {
	feet := actorSpeed(*a)
	if e.wades(a.ID) {
		feet /= 2
	}
	return feet
}

// speeds are the Speeds of the stat block a creature fights with. One that shifted its
// shape swims as well as it walks in it.
func (f FoeFacts) speeds() map[string]int {
	if f.Foe != nil {
		if _, _, shifted := srd521.ShiftFormSpeed(f.Foe.Slug, f.Foe.Form); shifted {
			return nil
		}
	}
	m, _ := f.record()
	return m.Speeds
}

// record is the stat block a creature fights with.
func (f FoeFacts) record() (m srd521.Monster, ok bool) {
	var err error
	switch {
	case f.Horse != nil:
		m, err = f.Horse.Record()
	case f.Bandit != nil:
		m, _, err = f.Bandit.Record()
	case f.Beast != nil:
		m, err = f.Beast.Pinned()
	case f.Summon != nil:
		m, err = f.Summon.Record()
	case f.Foe != nil:
		m, err = f.Foe.Record()
	default:
		return m, false
	}
	return m, err == nil
}

// WaterHinders is the Disadvantage that water gives a creature's attack, or "".
func (e *Encounter) WaterHinders(attacker uuid.UUID, a srd521.MonsterAction) string {
	if !e.Underwater() {
		return ""
	}
	return a.WaterHinders(e.Swims(attacker))
}

// drowned reports a ranged attack with a weapon that always misses, because the player
// is beyond its normal range underwater.
func (e *Encounter) drowned(a srd521.MonsterAction) bool {
	return e.Underwater() && a.ByWeapon() && a.Attack.Kind != "melee" && e.Space != nil && e.Space.DistanceFeet != nil && *e.Space.DistanceFeet > a.Attack.Range
}
