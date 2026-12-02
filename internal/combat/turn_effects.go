package combat

import (
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// Turn effects are effects registered on one creature, the player, a foe or
// an ally, that act when that creature's own turn starts or ends: a repeated
// save, damage, or a turn the creature must spend a certain way. The encounter
// keeps the record, finds the ones due and expires them; the engine resolves
// each one (engine/turn_effects.go). Older spells keep their own records
// (Hold, Sleep, Afflictions), so stored encounters load unchanged.
const (
	TurnStart = "start"
	TurnEnd   = "end"

	// TurnEffectSearing is Searing Smite's burn: at the start of each of the
	// target's turns it takes the spell's Fire dice, then makes a Constitution
	// saving throw that ends the spell on a success.
	TurnEffectSearing = "searing-smite"
	// TurnEffectCommand is Command's word: the target follows it on its next
	// turn (Budget.Commanded), and the record goes as that turn starts.
	TurnEffectCommand = "command"
	// TurnEffectShining is Shining Smite's light on the target: attack rolls
	// against it have Advantage and it can't benefit from the Invisible
	// condition. It acts on no turn and ends with the caster's Concentration.
	TurnEffectShining = "shining-smite"
	// TurnEffectHeroism is Heroism on a creature: Temporary Hit Points (Amount)
	// at the start of each of its turns and immunity to Frightened, while the
	// caster concentrates.
	TurnEffectHeroism = "heroism"
	// TurnEffectPhantasmal is Phantasmal Killer: a Wisdom save at the end of
	// each of the target's turns, its Psychic dice on a failure, the end of the
	// spell on a success. The target has Disadvantage on attack rolls
	// meanwhile. It ends with the caster's Concentration.
	TurnEffectPhantasmal = "phantasmal-killer"

	// TurnEffectEnsnaring is Ensnaring Strike on its Restrained target: at the
	// start of each of its turns it takes the spell's Piercing dice while the
	// Restrained instance of the same cast is on it, then it tries to break
	// free with a Strength (Athletics) check against the spell save DC. It
	// ends with the caster's Concentration.
	TurnEffectEnsnaring = "ensnaring-strike"
	// TurnEffectPoison and TurnEffectKnockOut are the Cunning Strike effects
	// that last: a Constitution save at the end of each of the target's turns
	// (Amount is its modifier, DC the Rogue's), whose success ends the effect
	// and the condition instance it gave (Choice is that instance's ID).
	// Knock Out also ends when the target takes damage.
	TurnEffectPoison   = "cunning-poison"
	TurnEffectKnockOut = "cunning-knock-out"
	// TurnEffectDaze is Cunning Strike's Daze on a creature that failed its
	// Constitution save: on its next turn it has only one of a move, an action
	// or a Bonus Action (Budget.Dazed), and the record goes as that turn starts.
	TurnEffectDaze = "cunning-daze"

	// ShiningAdvantage labels the Advantage Shining Smite gives attack rolls
	// against its target.
	ShiningAdvantage = "Shining Smite: the target sheds Bright Light, so attack rolls against it have Advantage"
)

// TurnEffect is one effect on one creature's turns.
type TurnEffect struct {
	// ID is the cast that made the effect.
	ID       string    `json:"id"`
	Kind     string    `json:"kind"`
	Spell    string    `json:"spell"`
	CasterID uuid.UUID `json:"caster_id"`
	TargetID uuid.UUID `json:"target_id"`
	// At is TurnStart or TurnEnd: which moment of the target's turn it acts.
	At string `json:"at"`
	// Ability and DC are a saving throw the effect forces; the DC is never
	// shown.
	Ability string `json:"ability,omitempty"`
	DC      int    `json:"dc,omitempty"`
	// Dice, Sides and DamageType are the damage it deals each time.
	Dice       int    `json:"dice,omitempty"`
	Sides      int    `json:"sides,omitempty"`
	DamageType string `json:"damage_type,omitempty"`
	// Amount is a fixed quantity, such as Heroism's Temporary Hit Points.
	Amount int `json:"amount,omitempty"`
	// Choice is the caster's choice, such as Command's word.
	Choice string `json:"choice,omitempty"`
	// Concentration marks an effect that ends when the caster's Concentration
	// on this cast ends.
	Concentration bool `json:"concentration,omitempty"`
	// EndsRound and EndsTurn name the turn at whose start the span has run
	// out.
	EndsRound int `json:"ends_round"`
	EndsTurn  int `json:"ends_turn"`
}

// AddTurnEffect records an effect that lasts rounds from now. A newer one from
// the same cast on the same creature replaces the older.
func (e *Encounter) AddTurnEffect(t TurnEffect, rounds int) {
	e.TurnEffects = slices.DeleteFunc(slices.Clone(e.TurnEffects), func(o TurnEffect) bool { return o.ID == t.ID && o.TargetID == t.TargetID })
	t.EndsRound, t.EndsTurn = e.Round+rounds, e.Turn
	e.TurnEffects = append(e.TurnEffects, t)
}

// TurnEffectsDue lists the effects on the active creature that act at this
// moment of its turn.
func (e *Encounter) TurnEffectsDue(at string) []TurnEffect {
	if e.Status != "active" {
		return nil
	}
	active := e.Active().ID
	var due []TurnEffect
	for _, t := range e.TurnEffects {
		if t.TargetID == active && t.At == at {
			due = append(due, t)
		}
	}
	return due
}

// TurnEffectsOn lists the effects on one creature.
func (e *Encounter) TurnEffectsOn(target uuid.UUID) []TurnEffect {
	var out []TurnEffect
	for _, t := range e.TurnEffects {
		if t.TargetID == target {
			out = append(out, t)
		}
	}
	return out
}

// EndTurnEffect ends one cast's effect on one creature and reports whether it
// was there.
func (e *Encounter) EndTurnEffect(id string, target uuid.UUID) bool {
	i := slices.IndexFunc(e.TurnEffects, func(t TurnEffect) bool { return t.ID == id && t.TargetID == target })
	if i < 0 {
		return false
	}
	e.TurnEffects = slices.Delete(slices.Clone(e.TurnEffects), i, i+1)
	return true
}

// ExpireTurnEffects ends the effects whose span has run out at the turn that
// has just started, and the ones on a creature that has fallen, and returns
// them.
func (e *Encounter) ExpireTurnEffects() []TurnEffect {
	var due []TurnEffect
	for _, t := range e.TurnEffects {
		a := e.actor(t.TargetID)
		if a == nil || (!a.Player && a.HP <= 0) || e.Round > t.EndsRound || (e.Round == t.EndsRound && e.Turn >= t.EndsTurn) {
			due = append(due, t)
		}
	}
	for _, t := range due {
		e.EndTurnEffect(t.ID, t.TargetID)
	}
	return due
}

// EndConcentrationEffects ends the effects bound to a Concentration other than
// the live cast (empty when none is live), and returns them.
func (e *Encounter) EndConcentrationEffects(live string) []TurnEffect {
	var ended []TurnEffect
	for _, t := range e.TurnEffects {
		if t.Concentration && t.ID != live {
			ended = append(ended, t)
		}
	}
	for _, t := range ended {
		e.EndTurnEffect(t.ID, t.TargetID)
	}
	return ended
}

// Shining reports a creature under Shining Smite.
func (e *Encounter) Shining(target uuid.UUID) bool {
	return e != nil && slices.ContainsFunc(e.TurnEffects, func(t TurnEffect) bool { return t.Kind == TurnEffectShining && t.TargetID == target })
}

// shiningView is a creature's conditions as attacks read them: under Shining
// Smite it can't benefit from the Invisible condition. Its instances are not
// deleted, so they apply again when the spell ends.
func (e *Encounter) shiningView(id uuid.UUID, c srd521.Conditions) srd521.Conditions {
	if !e.Shining(id) {
		return c
	}
	visible, _ := c.Clone().Without(func(i srd521.ConditionInstance) bool { return i.Condition == srd521.ConditionInvisible })
	return visible
}

// Heroic reports a creature under Heroism, which is immune to Frightened.
func (e *Encounter) Heroic(target uuid.UUID) bool {
	return e != nil && slices.ContainsFunc(e.TurnEffects, func(t TurnEffect) bool { return t.Kind == TurnEffectHeroism && t.TargetID == target })
}

// conditionsOf is a creature's conditions as the rules read them in this
// encounter: its own view (Aura of Courage, a spell's Invisible), Frightened
// suppressed under Heroism, and Invisible under Shining Smite. No instance is
// deleted.
func (e *Encounter) conditionsOf(a EncounterActor) srd521.Conditions {
	c := a.effectiveConditions()
	if e.Heroic(a.ID) {
		c = srd521.SuppressFrightened(c)
	}
	return e.shiningView(a.ID, c)
}

// Haunted reports a creature under Phantasmal Killer, whose attack rolls have
// Disadvantage.
func (e *Encounter) Haunted(id uuid.UUID) bool {
	return e != nil && slices.ContainsFunc(e.TurnEffects, func(t TurnEffect) bool { return t.Kind == TurnEffectPhantasmal && t.TargetID == id })
}

// KnockedOut reports a creature a Cunning Strike Knock Out holds Unconscious.
func (e *Encounter) KnockedOut(target uuid.UUID) bool {
	return e != nil && slices.ContainsFunc(e.TurnEffects, func(t TurnEffect) bool { return t.Kind == TurnEffectKnockOut && t.TargetID == target })
}

// EndKnockOutOnDamage ends Knock Out on a creature that took damage, with the
// Unconscious instance it gave and no other, and returns its record.
func (e *Encounter) EndKnockOutOnDamage(target uuid.UUID) *TurnEffect {
	if e == nil {
		return nil
	}
	for _, t := range slices.Clone(e.TurnEffects) {
		if t.Kind == TurnEffectKnockOut && t.TargetID == target {
			e.EndTurnEffect(t.ID, t.TargetID)
			e.EndAffliction(t.TargetID, t.ID)
			return &t
		}
	}
	return nil
}
