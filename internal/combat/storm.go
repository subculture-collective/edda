package combat

import (
	"errors"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// errStormWind is why nobody shoots or throws a weapon in the wind of a Storm of Vengeance.
var errStormWind = errors.New("The storm's wind makes attacks with ranged and thrown weapons impossible there.")

// StormWind reports that the freezing wind of a Storm of Vengeance blows where one of the
// creatures is.
func (e *Encounter) StormWind(ids ...uuid.UUID) bool {
	z := e.Zone
	return z != nil && z.Spell == srd521.StormOfVengeanceSpell && z.Stage >= srd521.StormWindTurn &&
		slices.ContainsFunc(ids, func(id uuid.UUID) bool { return slices.Contains(z.Members, id) })
}

// Shoots is why the player can't make an attack with w at creature id in a storm's wind,
// or nil.
func (e *Encounter) Shoots(w srd521.Weapon, id uuid.UUID) error {
	if (w.Ranged() || w.Thrown) && e.StormWind(e.player().ID, id) {
		return errStormWind
	}
	if feet := e.DistanceTo(id); e.Underwater() && feet >= 0 {
		if reason := srd521.WaterOutOfRange(w, feet); reason != "" {
			return errors.New(reason)
		}
	}
	return nil
}

// blown reports that a storm's wind keeps the focus foe from making an attack.
func (e *Encounter) blown(a srd521.MonsterAction) bool {
	return a.Attack != nil && a.Attack.Kind != "melee" && srd521.WeaponDamage(a.Attack.DamageType) && e.StormWind(e.npc().ID, e.player().ID)
}

// foeReach is how close the focus roster foe comes to make its attacks. In a storm's wind
// its missiles don't count, and without another attack it stays where it is.
func (e *Encounter) foeReach() (int, error) {
	reach, err := e.Foe.FoeReach()
	if err != nil || !e.StormWind(e.npc().ID, e.player().ID) {
		return reach, err
	}
	near := 0
	for _, id := range e.Foe.Attacks() {
		if _, a, err := e.Foe.FoeAttack(id); err == nil && !e.blown(a) {
			near = max(near, a.Attack.Reach, a.Attack.Range)
		}
	}
	if near == 0 {
		near = *e.Space.DistanceFeet
	}
	return min(reach, near), nil
}

// Sweep is the turn of a creature in a Tsunami that can't swim against the wave: it moves
// no farther on that turn, not even with a Dash.
func (e *Encounter) Sweep() { e.Budget.SpeedZero, e.Budget.Movement = true, 0 }
