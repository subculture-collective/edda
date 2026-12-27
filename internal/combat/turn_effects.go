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
	// TurnBoth is an effect that acts at the start and at the end of its
	// target's turn.
	TurnBoth = "both"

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
	// TurnEffectWound is a Sword of Wounding's wound: the target can't regain Hit
	// Points (HealingBlocked) and makes a Constitution save at the end of each of
	// its turns (Amount is its modifier), whose success ends it.
	TurnEffectWound = "sword-of-wounding"
	// TurnEffectDaze is Cunning Strike's Daze on a creature that failed its
	// Constitution save: on its next turn it has only one of a move, an action
	// or a Bonus Action (Budget.Dazed), and the record goes as that turn starts.
	TurnEffectDaze = "cunning-daze"

	// TurnEffectBane is Bane on a creature that failed its Charisma save: it
	// subtracts 1d4 from each attack roll and saving throw it makes. It acts on
	// no turn and ends with the caster's Concentration.
	TurnEffectBane = "bane"
	// TurnEffectEnfeebled is Ray of Enfeeblement on a creature that failed its
	// Constitution save: Disadvantage on Strength-based D20 Tests, 1d8 off each
	// of its damage rolls, and a Constitution save at the end of each of its
	// turns that ends the spell on it. It ends with the caster's Concentration.
	TurnEffectEnfeebled = "ray-of-enfeeblement"
	// TurnEffectEnfeebledNext is Ray of Enfeeblement on a creature that
	// succeeded: Disadvantage on the next attack roll it makes before the start
	// of the caster's next turn. The roll spends it.
	TurnEffectEnfeebledNext = "ray-of-enfeeblement-next"
	// TurnEffectLaughter is Hideous Laughter on a creature that failed its
	// Wisdom save: its Incapacitated instance (Choice) and Prone, which it can't
	// end. It saves again at the end of each of its turns and, with Advantage,
	// each time it takes damage (Damaged marks one waiting). A success ends the
	// spell on it, with the Prone the spell gave (Amount 1). It ends with the
	// caster's Concentration.
	TurnEffectLaughter = "hideous-laughter"

	// TurnEffectFear is Fear on a creature that failed its Wisdom save: at the
	// start of each of its turns it must take the Dash action and move away from
	// the caster (Budget.Commanded), and at the end of a turn it ends in a space
	// without line of sight to the caster it saves again, a success ending the
	// spell on it. Choice is its Frightened instance. It ends with the caster's
	// Concentration.
	TurnEffectFear = "fear"
	// TurnEffectEyebitePanicked forces flight while this cast's Frightened
	// instance remains. A qualifying move ends it at that step.
	TurnEffectEyebitePanicked = "eyebite-panicked"

	// TurnEffectSlow is Slow on a creature that failed its Wisdom save: its
	// Speed is halved (EncounterActor.SlowSpell), it takes a -2 penalty to
	// Armor Class and Dexterity saving throws, it can't take Reactions and can
	// make only one attack with the Attack action, and it saves again at the end
	// of each of its turns, a success ending the spell on it. It ends with the
	// caster's Concentration.
	TurnEffectSlow = "slow"

	// TurnEffectWeird is Weird on a creature that failed its Wisdom save: its
	// Frightened instance (Choice), and a Wisdom save at the end of each of its
	// turns that takes 5d10 Psychic damage on a failure and ends the spell on it
	// on a success. It ends with the caster's Concentration.
	TurnEffectWeird = "weird"

	// TurnEffectFlameBlade is the caster's Flame Blade: Amount is the slot it was
	// cast with, Choice "released" a blade the caster let go of. It ends with
	// the caster's Concentration.
	TurnEffectFlameBlade = "flame-blade"
	// FlameBladeReleased marks a Flame Blade the caster let go of.
	FlameBladeReleased = "released"

	// TurnEffectOutlined is Starry Wisp's light on a creature it hit: it can't
	// benefit from the Invisible condition until the end of the caster's next
	// turn. It acts on no turn and gives no Advantage.
	TurnEffectOutlined = "starry-wisp"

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
	// Damaged marks a save the creature's damage triggered, which waits for
	// the engine (Hideous Laughter).
	Damaged bool `json:"damaged,omitempty"`
	// Unmask and Sighted belong to the Advantage rider (TurnEffectExposed):
	// the target can't benefit from the Invisible condition, and the Advantage
	// is for attackers that can see it.
	Unmask  bool `json:"unmask,omitempty"`
	Sighted bool `json:"sighted,omitempty"`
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
		if t.TargetID == active && (t.At == at || t.At == TurnBoth) && !e.suppressed(t) {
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
	t := e.TurnEffects[i]
	e.TurnEffects = slices.Delete(slices.Clone(e.TurnEffects), i, i+1)
	// Fear's Frightened instance goes with it, and only its own.
	if a := e.actor(target); a != nil && t.Kind == TurnEffectFear {
		a.Conditions, _ = a.Without(func(c srd521.ConditionInstance) bool {
			return c.ID == t.Choice && c.Source == srd521.FearSource
		})
	}
	if a := e.actor(target); a != nil && t.Kind == TurnEffectEyebitePanicked {
		a.Conditions, _ = a.Without(func(c srd521.ConditionInstance) bool {
			return t.panickedCondition(c)
		})
	}
	// Hideous Laughter's conditions go with it, and only its own.
	if a := e.actor(target); a != nil && t.Kind == TurnEffectLaughter {
		a.Conditions, _ = a.Without(func(c srd521.ConditionInstance) bool {
			return c.ID == t.Choice && c.Source == srd521.HideousLaughterSource
		})
		if t.Amount == 1 {
			a.Prone = false
		}
	}
	// Fell Glare's Frightened instance goes with it.
	if a := e.actor(target); a != nil && t.Kind == TurnEffectFellGlare {
		a.Conditions, _ = a.Without(func(c srd521.ConditionInstance) bool { return c.ID == t.Choice })
	}
	// Weird's Frightened condition goes with it, and only its own.
	if a := e.actor(target); a != nil && t.Kind == TurnEffectWeird {
		a.Conditions, _ = a.Without(func(c srd521.ConditionInstance) bool {
			return c.ID == t.Choice && c.Source == srd521.WeirdSource
		})
	}
	if a := e.actor(target); a != nil && t.Kind == TurnEffectSlow {
		a.SlowSpell = false
	}
	if a := e.actor(target); a != nil && t.Kind == TurnEffectDanceFailure {
		a.Conditions, _ = a.Without(func(c srd521.ConditionInstance) bool {
			return c.ID == t.Choice && c.Source == srd521.SourceID(srd521.IrresistibleDanceSpell)
		})
	}
	if a := e.actor(target); a != nil && t.Kind == TurnEffectDance {
		a.Dancing = false
	}
	if a := e.actor(target); a != nil && t.Kind == TurnEffectHaste {
		before := actorSpeed(*a)
		a.HasteSpell = false
		// Ending on the creature's own turn takes back the action and the
		// extra movement Haste gave that turn.
		if e.Status == "active" && e.Active().ID == target {
			e.Budget.HasteAction = false
			e.Budget.Movement = max(0, e.Budget.Movement-(before-actorSpeed(*a)))
		}
		// Whatever ends Haste washes lethargy over a creature still standing,
		// unless a potion gave it.
		if t.Choice != HasteFromPotion && a.HP > 0 && !slices.Contains(e.LethargyDue, target) {
			e.LethargyDue = append(slices.Clone(e.LethargyDue), target)
		}
	}
	if a := e.actor(target); a != nil && t.Kind == TurnEffectLethargy {
		a.Lethargic = false
		a.Conditions, _ = a.Without(func(c srd521.ConditionInstance) bool {
			return c.ID == t.Choice && c.Source == srd521.SourceID(srd521.HasteSpell)
		})
	}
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
	if c := e.minorElementalsGround; c != nil && c.ID != live {
		e.minorElementalsGround = nil
	}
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

// Shining reports a creature that can't benefit from the Invisible
// condition: under Shining Smite, or under an Advantage rider that unmasks it
// (Faerie Fire).
func (e *Encounter) Shining(target uuid.UUID) bool {
	return e != nil && slices.ContainsFunc(e.TurnEffects, func(t TurnEffect) bool {
		return t.TargetID == target && (t.Kind == TurnEffectShining || t.Kind == TurnEffectOutlined || t.Kind == TurnEffectExposed && t.Unmask) && !e.suppressed(t)
	})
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
// suppressed under Heroism, Charmed and Frightened under Calm Emotions or in the
// player's aura, and Invisible under Shining Smite. No instance is deleted.
func (e *Encounter) conditionsOf(a EncounterActor) srd521.Conditions {
	c := a.effectiveConditions()
	if e.VeilOf(a.ID) != nil {
		c.Instances = append(slices.Clone(c.Instances), srd521.NaturesVeilInstance())
	}
	if e.Heroic(a.ID) || e.Calmed(a.ID) || e.AuraWards(a.ID, srd521.ConditionFrightened) {
		c = srd521.SuppressFrightened(c)
	}
	if e.Calmed(a.ID) || e.AuraWards(a.ID, srd521.ConditionCharmed) {
		c = srd521.SuppressCharmed(c)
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

// turnEffectOn finds one kind of effect that works on a creature.
func (e *Encounter) turnEffectOn(id uuid.UUID, kind string) *TurnEffect {
	if e == nil {
		return nil
	}
	for i := range e.TurnEffects {
		if t := &e.TurnEffects[i]; t.Kind == kind && t.TargetID == id && !e.suppressed(*t) {
			return t
		}
	}
	return nil
}

// BaneOn names the live Bane cast on a creature, or "": its d4 comes off the
// creature's attack rolls and saving throws.
func (e *Encounter) BaneOn(id uuid.UUID) string {
	if t := e.turnEffectOn(id, TurnEffectBane); t != nil {
		return t.ID
	}
	return ""
}

// Enfeebled reports a creature that failed Ray of Enfeeblement's save.
func (e *Encounter) Enfeebled(id uuid.UUID) bool {
	return e.turnEffectOn(id, TurnEffectEnfeebled) != nil
}

// TakeEnfeebledNext spends Ray of Enfeeblement's Disadvantage on a creature's
// next attack roll and reports whether there was one.
func (e *Encounter) TakeEnfeebledNext(id uuid.UUID) bool {
	t := e.turnEffectOn(id, TurnEffectEnfeebledNext)
	if t == nil {
		return false
	}
	return e.EndTurnEffect(t.ID, id)
}

// MarkLaughterDamaged marks the Hideous Laughter on a creature that took
// damage: it saves again, with Advantage, when the engine next settles.
func (e *Encounter) MarkLaughterDamaged(id uuid.UUID) {
	if t := e.turnEffectOn(id, TurnEffectLaughter); t != nil {
		t.Damaged = true
	}
}

// LaughterDamaged lists the Hideous Laughter records whose damage save waits.
func (e *Encounter) LaughterDamaged() []TurnEffect {
	var out []TurnEffect
	for _, t := range e.TurnEffects {
		if t.Kind == TurnEffectLaughter && t.Damaged {
			out = append(out, t)
		}
	}
	return out
}

// ClearLaughterDamaged settles one waiting damage save.
func (e *Encounter) ClearLaughterDamaged(id string, target uuid.UUID) {
	for i := range e.TurnEffects {
		if t := &e.TurnEffects[i]; t.ID == id && t.TargetID == target {
			t.Damaged = false
		}
	}
}
