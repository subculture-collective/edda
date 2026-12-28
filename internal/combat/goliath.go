package combat

import (
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

const (
	// EncounterGiantBoon spends a use of Fire's Burn, Frost's Chill or Hill's
	// Tumble on a creature the Goliath just hit. It takes no action.
	EncounterGiantBoon = "combat-giant-boon"
	// EncounterCloudsJaunt is Cloud's Jaunt: a Bonus Action teleport.
	EncounterCloudsJaunt = "combat-clouds-jaunt"
	// EncounterStonesEndurance takes the Stone's Endurance Reaction against a
	// hit that waits.
	EncounterStonesEndurance = "combat-stones-endurance"
	// EncounterStormsThunder takes the Storm's Thunder Reaction to a foe's hit
	// that has damaged the player.
	EncounterStormsThunder = "combat-storms-thunder"
	// EncounterLargeForm is Large Form: a Bonus Action to start it, in or out
	// of an encounter. Ending it early spends EncounterLargeFormFree, which is
	// never an intent's kind.
	EncounterLargeForm     = "combat-large-form"
	EncounterLargeFormFree = "large-form-free"
)

// GiantHitWindow holds the hits a Goliath can still add its benefit to. The
// next action closes it.
type GiantHitWindow struct {
	ActionID uuid.UUID  `json:"action_id"`
	Hits     []GiantHit `json:"hits"`
	// Paused keeps the foe's turn waiting while the player decides after a hit
	// it made as a Reaction. The spent Reaction's trigger stays pending.
	Paused bool `json:"paused,omitempty"`
}

// GiantHit is one hit that dealt damage to a creature still up.
type GiantHit struct {
	TargetID uuid.UUID `json:"target_id"`
	Critical bool      `json:"critical,omitempty"`
}

// OpenGiantHit records a hit by actionID that dealt damage. Every hit of one
// action can take its own use.
func (e *Encounter) OpenGiantHit(actionID, target uuid.UUID, critical bool) {
	next := &GiantHitWindow{ActionID: actionID, Paused: e.AsReaction()}
	// A new value, never a change through the pointer: previews copy encounters.
	if e.GiantHits != nil && e.GiantHits.ActionID == actionID {
		next.Hits = slices.Clone(e.GiantHits.Hits)
	}
	next.Hits = append(next.Hits, GiantHit{TargetID: target, Critical: critical})
	e.GiantHits = next
}

// GiantHit is the hit on target that a benefit would be used on, a Critical
// Hit first, or nil.
func (e *Encounter) GiantHit(target uuid.UUID) *GiantHit {
	if e == nil || e.Status != "active" || e.GiantHits == nil {
		return nil
	}
	var found *GiantHit
	for i, hit := range e.GiantHits.Hits {
		if hit.TargetID == target && (found == nil || hit.Critical && !found.Critical) {
			found = &e.GiantHits.Hits[i]
		}
	}
	return found
}

// TakeGiantHit consumes the hit GiantHit reports.
func (e *Encounter) TakeGiantHit(target uuid.UUID) (GiantHit, error) {
	hit := e.GiantHit(target)
	if hit == nil {
		return GiantHit{}, fmt.Errorf("no hit waits for the benefit")
	}
	taken, next := *hit, *e.GiantHits
	i := slices.Index(next.Hits, taken)
	next.Hits = slices.Delete(slices.Clone(next.Hits), i, i+1)
	e.GiantHits = &next
	if len(next.Hits) == 0 {
		e.GiantHits = nil
	}
	return taken, nil
}

// ClearGiantHits closes the window when another action commits.
func (e *Encounter) ClearGiantHits(actionID uuid.UUID) {
	if e.GiantHits != nil && e.GiantHits.ActionID != actionID && !e.GiantHits.Paused {
		e.GiantHits = nil
	}
}

// GiantPaused reports a foe's turn that waits while the player decides on its
// benefit after a hit made as a Reaction.
func (e *Encounter) GiantPaused() bool {
	return e != nil && e.Status == "active" && e.GiantHits != nil && e.GiantHits.Paused
}

// HitPaused reports a foe's turn that waits for any choice after a hit the
// player made as a Reaction.
func (e *Encounter) HitPaused() bool {
	return e.GiantPaused() || e != nil && e.CriticalMove != nil && e.CriticalMove.Withdrawal
}

// Chill takes srd521.ChillSpeedFeet of target's Speed until the start of by's
// next turn. A second Chill replaces the first.
func (e *Encounter) Chill(target, by uuid.UUID) {
	e.changeSpeed(target, func(a *EncounterActor) { a.ChilledBy = by })
}

// Web takes all of target's Speed until the start of the giant spider by's next turn.
func (e *Encounter) Web(target, by uuid.UUID) {
	e.changeSpeed(target, func(a *EncounterActor) { a.WebbedBy = by })
}

// changeSpeed changes the actor and, on its own turn, the movement it has left
// by the change to its Speed.
func (e *Encounter) changeSpeed(id uuid.UUID, change func(*EncounterActor)) {
	a := e.actor(id)
	if a == nil {
		return
	}
	before := actorSpeed(*a)
	change(a)
	if e.Active().ID == id && !e.Budget.SpeedZero {
		e.Budget.Movement = max(0, e.Budget.Movement+actorSpeed(*a)-before)
	}
}

// SetFlight gives the actor a movement budget of speed feet, with the walking
// allowance it keeps under a higher Fly Speed, or 0.
func (e *Encounter) SetFlight(id uuid.UUID, speed, walkBeforeFlight int) {
	e.changeSpeed(id, func(a *EncounterActor) { a.Speed, a.WalkBeforeFlight = speed, walkBeforeFlight })
}

// SetLargeForm starts or ends the player's Large Form. A Wild Shape form keeps
// its own Speed.
func (e *Encounter) SetLargeForm(on, wildShaped bool) {
	player := e.player()
	if player == nil || player.LargeForm == on {
		return
	}
	feet := srd521.LargeFormSpeedFeet
	player.LargeForm, player.Size = on, "large"
	if !on {
		feet, player.Size = -feet, "medium"
	}
	if wildShaped {
		return
	}
	e.changeSpeed(player.ID, func(a *EncounterActor) {
		if a.Speed == 0 {
			a.Speed = 30
		}
		a.Speed += feet
		if a.WalkBeforeFlight > 0 {
			a.WalkBeforeFlight += feet
		}
	})
}

// WaitingHit is the foe's hit that waits, before any damage, for a Reaction
// that changes it, and its place in the foe's action.
func (e *Encounter) WaitingHit() (*srd521.AttackReceipt, int) {
	if e == nil || e.Reaction == nil || e.Reaction.Pending == nil {
		return nil, 0
	}
	switch p := e.Reaction.Pending; {
	case p.Deflect != nil:
		return p.Deflect.Attack, p.Deflect.Index
	case p.CuttingWords != nil:
		return p.CuttingWords.Attack, p.CuttingWords.Index
	case p.Shield != nil:
		return p.Shield.Attack, p.Shield.Index
	}
	return nil, 0
}

// StonesEndurancePending reports a hit that waits only for Stone's Endurance.
func (e *Encounter) StonesEndurancePending() bool {
	return e.DeflectPending() && e.Reaction.Pending.Deflect.Feature == srd521.TraitStonesEndurance
}

// SpendStonesEndurance spends the player's Reaction on the waiting hit.
func (e *Encounter) SpendStonesEndurance() error {
	attack, _ := e.WaitingHit()
	return e.spendGiantReaction(attack != nil)
}

// SpendStormsThunder spends the player's Reaction on the hit that damaged it.
func (e *Encounter) SpendStormsThunder() error {
	return e.spendGiantReaction(e.DamagedPending() && e.Reaction.Pending.Damaged.Thunder)
}

// SnarePending reports a hit that waits only for Gloves of Missile Snaring.
func (e *Encounter) SnarePending() bool {
	return e.DeflectPending() && e.Reaction.Pending.Deflect.Feature == srd521.GlovesOfSnaringID
}

// SpendSnare spends the player's Reaction on the missile that waits.
func (e *Encounter) SpendSnare() error {
	attack, _ := e.WaitingHit()
	return e.spendGiantReaction(attack != nil && e.Reaction.Pending.Snare)
}

func (e *Encounter) spendGiantReaction(waiting bool) error {
	if !waiting || !e.answerable() {
		return fmt.Errorf("no eligible reaction is pending")
	}
	e.Reaction.Available = false
	e.EndMergedShadows()
	return nil
}
