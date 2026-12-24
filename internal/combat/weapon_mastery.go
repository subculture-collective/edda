package combat

import (
	"fmt"

	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// VexState is the player's open Vex: Advantage on its next attack roll against
// Target before the end of its next turn. PlayerTurnsLeft counts the ends of
// the player's turns until it lapses: 2 when set on the player's own turn, 1
// when set on another's.
type VexState struct {
	Target          uuid.UUID `json:"target"`
	PlayerTurnsLeft int       `json:"player_turns_left"`
}

// MasteryPush moves the other actor up to feet straight away from the active
// player in 5-foot steps, stopping where the declared path is blocked. It
// returns the feet moved.
func (e *Encounter) MasteryPush(feet int) int {
	if e.Space == nil {
		return 0
	}
	space := *e.Space
	moved := 0
	for ; moved < feet; moved += 5 {
		from := space.DistanceFeet
		if e.penned(e.other().ID, e.Active().ID, EncounterRetreat, &space) != nil || space.Move(EncounterRetreat) != nil {
			break
		}
		if e.step(e.other().ID, e.npc().ID, from, space.DistanceFeet, true) != nil {
			space.DistanceFeet = from
			break
		}
	}
	e.Space = &space
	if moved > 0 {
		e.noteGhastStenchMove(e.other().ID, true)
	}
	e.EndGrapples()
	return moved
}

// MasterySlow takes srd521.SlowFeet of target's Speed until the start of by's
// next turn. A second Slow replaces the first, so the reduction never exceeds
// 10 feet.
func (e *Encounter) MasterySlow(target, by uuid.UUID) {
	if a := e.actor(target); a != nil {
		a.MasterySlowedBy = by
	}
}

// Vex opens the player's Vex against target.
func (e *Encounter) Vex(target uuid.UUID) {
	turns := 1
	if e.Active().Player {
		turns = 2
	}
	e.Vexed = &VexState{Target: target, PlayerTurnsLeft: turns}
}

// TakeVex consumes an open Vex on target and reports whether it gave the roll
// Advantage.
func (e *Encounter) TakeVex(target uuid.UUID) bool {
	if e.Vexed == nil || e.Vexed.Target != target {
		return false
	}
	e.Vexed = nil
	return true
}

// expireVex ends an unused Vex at the end of the player's next turn.
func (e *Encounter) expireVex() {
	if e.Vexed == nil || !e.Active().Player {
		return
	}
	// A new value, never a change through the pointer: previews advance
	// shallow copies of the encounter.
	if left := e.Vexed.PlayerTurnsLeft - 1; left > 0 {
		e.Vexed = &VexState{Target: e.Vexed.Target, PlayerTurnsLeft: left}
	} else {
		e.Vexed = nil
	}
}

// vexAdvantage is the Advantage label an open Vex gives the player's attack on
// target, or "".
func (e *Encounter) vexAdvantage(target uuid.UUID) string {
	if e.Vexed != nil && e.Vexed.Target == target {
		return srd521.VexAdvantage
	}
	return ""
}

// PlayerWeaponAttack is PlayerAttack for an attack with w: it adds w's range
// Disadvantage at the declared distance (a Ranged weapon beyond its normal
// range, or within 5 feet of the foe while the foe is not Incapacitated) and
// extra, such as the Heavy property's reason. It fails when w can't reach.
func (e *Encounter) PlayerWeaponAttack(w srd521.Weapon, extra ...string) (srd521.IncomingAttack, []string, error) {
	facts, sources, err := e.PlayerAttack()
	if err != nil {
		return facts, sources, err
	}
	r := srd521.WeaponRangeAt(w, *e.Space.DistanceFeet, !e.npc().IsIncapacitated())
	if r.Reason != "" {
		return facts, sources, fmt.Errorf("%s", r.Reason)
	}
	for _, reason := range extra {
		if reason != "" {
			facts.Disadvantage = append(facts.Disadvantage, reason)
		}
	}
	facts.Disadvantage = append(facts.Disadvantage, r.Disadvantage...)
	return facts, append(sources, r.SourceIDs...), nil
}

// HalfSpeedFeet is half the active actor's Speed, in whole 5-foot steps. After
// Steady Aim the Speed is 0 for the rest of the turn.
func (e *Encounter) HalfSpeedFeet() int {
	if e.Budget.SpeedZero {
		return 0
	}
	return actorSpeed(*e.Active()) / 2 / 5 * 5
}
