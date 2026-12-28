package combat

import (
	"errors"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// Affliction is one creature's condition from a spell, such as Hold Person,
// Sleep, Blindness/Deafness or Charm Person. The condition instance itself is on
// the actor; this record says what ends it.
// EndsRound and EndsTurn name the turn at which a fixed span runs out.
// Power Word Stun has no round deadline; its repeating save can end it.
type Affliction struct {
	CastID     string    `json:"cast_id"`
	Spell      string    `json:"spell"`
	CasterID   uuid.UUID `json:"caster_id"`
	TargetID   uuid.UUID `json:"target_id"`
	InstanceID string    `json:"instance_id"`
	Source     string    `json:"source"`
	// Ability is the save at the end of each of the target's turns, or empty
	// for none; DC is the caster's spell save DC and is never shown.
	Ability string `json:"ability,omitempty"`
	DC      int    `json:"dc,omitempty"`
	// DamageSave is the save the target repeats when it takes damage, and
	// Damaged says one is owed.
	DamageSave string `json:"damage_save,omitempty"`
	Damaged    bool   `json:"damaged,omitempty"`
	// Order is the command a dominated creature follows on its next turn, and
	// OrderTarget the creature it names.
	Order       string    `json:"order,omitempty"`
	OrderTarget uuid.UUID `json:"order_target,omitzero"`
	// Heightened gives the target Disadvantage on every save against this cast.
	Heightened bool `json:"heightened,omitempty"`
	// DamageEnds marks a spell the caster's damage ends on this target.
	DamageEnds bool `json:"damage_ends,omitempty"`
	// Concentration marks a spell that lasts only while the caster concentrates
	// on this cast.
	Concentration bool `json:"concentration,omitempty"`
	// Persistent keeps an instantaneous effect active until its own save or
	// ending rule resolves it. It has no spell-duration deadline.
	Persistent bool `json:"persistent,omitempty"`
	// FoeCast marks a spell a roster foe cast on the player: it lasts while
	// the foe concentrates, so its defeat ends it. It is not the player's
	// Concentration, which never ends it.
	FoeCast   bool `json:"foe_cast,omitempty"`
	EndsRound int  `json:"ends_round"`
	EndsTurn  int  `json:"ends_turn"`
	// Successes and Failures count Flesh to Stone's repeated saves; Petrified
	// names the Petrified instance three failures gave.
	Successes int    `json:"successes,omitempty"`
	Failures  int    `json:"failures,omitempty"`
	Petrified string `json:"petrified,omitempty"`
	// Choice is the caster's choice, such as Contagion's ability.
	Choice string `json:"choice,omitempty"`
	// What are the caster's own words, such as a suggestion, and SaveModifier
	// the target's Wisdom saving throw modifier. A spell that outlasts the fight
	// takes them with it.
	What         string `json:"what,omitempty"`
	SaveModifier int    `json:"save_modifier,omitempty"`
	// Slot is the level the spell was cast at, or 0 for its own level.
	Slot int `json:"slot,omitempty"`
	// Gone is how many feet the creature has moved since a phantasm that stands in
	// its place took hold.
	Gone int `json:"gone,omitempty"`
	// Exile marks an extraplanar creature under Banishment: it doesn't return
	// when the spell lasts its whole span.
	Exile bool `json:"exile,omitempty"`
}

// OfCast reports whether the record belongs to the cast. A spell with two
// conditions keeps one record for each, named "<cast>:<condition>".
func (a Affliction) OfCast(cast string) bool {
	return a.CastID == cast || strings.HasPrefix(a.CastID, cast+":")
}

// powerWordStunSaveOnly matches the live Stunned branch of the native spell.
// The high-HP Speed reduction uses a different owner and does not make this
// record. Exact older records had an artificial deadline; ignore that
// deadline without interpreting a different effect as an untimed affliction.
func (a Affliction) powerWordStunSaveOnly() bool {
	if a.Spell != srd521.PowerWordStunSpell || a.Source != srd521.PowerWordStunSource ||
		a.Ability != "constitution" || a.DC <= 0 || a.CasterID == uuid.Nil || a.TargetID == uuid.Nil ||
		a.DamageEnds || a.Concentration || a.FoeCast || a.Petrified != "" || a.Successes != 0 || a.Failures != 0 {
		return false
	}
	id, err := uuid.Parse(a.CastID)
	return err == nil && id != uuid.Nil && id.String() == a.CastID &&
		a.InstanceID == srd521.PowerWordStunSpell+":"+a.CastID
}

// orphan reports a Power Word Stun or hold spell whose condition is gone. It
// checks the condition itself, not whether the target happens to be Stunned or
// Paralyzed by another effect. A separate ending may already have removed this
// instance without touching the encounter's repeat-save records.
func (e *Encounter) orphan(a Affliction) bool {
	condition := srd521.ConditionStunned
	if srd521.IsHoldSpell(a.Spell) {
		condition = srd521.ConditionParalyzed
	} else if !a.powerWordStunSaveOnly() {
		return false
	}
	actor := e.actor(a.TargetID)
	return actor == nil || !slices.ContainsFunc(actor.Instances, func(c srd521.ConditionInstance) bool {
		return c.ID == a.InstanceID && c.Source == a.Source && c.Condition == condition
	})
}

// StartAffliction records one affliction the engine has applied, which lasts
// rounds from now. A newer one for the same cast and creature replaces the older.
func (e *Encounter) StartAffliction(a Affliction, rounds int) {
	e.Afflictions = slices.DeleteFunc(e.Afflictions, func(o Affliction) bool { return o.CastID == a.CastID && o.TargetID == a.TargetID })
	if a.powerWordStunSaveOnly() {
		a.EndsRound, a.EndsTurn = 0, 0
	} else {
		a.EndsRound, a.EndsTurn = e.Round+rounds, e.Turn
	}
	e.Afflictions = append(e.Afflictions, a)
}

// CastAt records the level the spell of these afflictions was cast at.
func (e *Encounter) CastAt(castID string, slot int) {
	for i := range e.Afflictions {
		if e.Afflictions[i].OfCast(castID) {
			e.Afflictions[i].Slot = slot
		}
	}
}

// EndAffliction ends one creature's affliction from one cast and only it: its
// own instance goes, and any other source of the condition stays. It returns
// the record, or nil when the spell was not on the creature.
func (e *Encounter) EndAffliction(target uuid.UUID, castID string) *Affliction {
	i := slices.IndexFunc(e.Afflictions, func(a Affliction) bool { return a.TargetID == target && a.CastID == castID })
	if i < 0 {
		return nil
	}
	a := e.Afflictions[i]
	e.Afflictions = slices.Delete(slices.Clone(e.Afflictions), i, i+1)
	if actor := e.actor(target); actor != nil {
		actor.Conditions, _ = actor.Without(func(c srd521.ConditionInstance) bool {
			return (c.ID == a.InstanceID || (a.Petrified != "" && c.ID == a.Petrified)) && c.Source == a.Source
		})
		if actor.Banished == a.CastID {
			actor.Banished = ""
		}
	}
	return &a
}

// TallyStone counts one Flesh to Stone repeated save on target and returns the
// record and the outcome (srd521.FleshToStoneTally). After three failures the
// record stops saving; the caller gives the Petrified instance and calls
// Petrify.
func (e *Encounter) TallyStone(target uuid.UUID, castID string, success bool) (*Affliction, string) {
	i := slices.IndexFunc(e.Afflictions, func(a Affliction) bool { return a.TargetID == target && a.CastID == castID })
	if i < 0 {
		return nil, ""
	}
	a := &e.Afflictions[i]
	var outcome string
	a.Successes, a.Failures, outcome = srd521.FleshToStoneTally(a.Successes, a.Failures, success)
	return a, outcome
}

// Petrify records the Petrified instance on target's Flesh to Stone record and
// stops its repeated saves. The instance goes when the record ends.
func (e *Encounter) Petrify(target uuid.UUID, castID, instanceID string) {
	for i := range e.Afflictions {
		if a := &e.Afflictions[i]; a.TargetID == target && a.CastID == castID {
			a.Petrified, a.Ability = instanceID, ""
		}
	}
}

// PetrifyForever ends the Flesh to Stone record and its Restrained instance
// but keeps the Petrified instance: the caster kept Concentration for the
// whole duration, so only an effect such as Greater Restoration ends it. It
// reports whether the record was there.
func (e *Encounter) PetrifyForever(target uuid.UUID, castID string) bool {
	i := slices.IndexFunc(e.Afflictions, func(a Affliction) bool { return a.TargetID == target && a.CastID == castID && a.Petrified != "" })
	if i < 0 {
		return false
	}
	a := e.Afflictions[i]
	a.Petrified = ""
	e.Afflictions[i] = a
	e.EndAffliction(target, castID)
	return true
}

// ExpireAfflictions ends the afflictions whose span has run out at the turn that
// has just started, and returns them. Already-ended Power Word Stun and hold records
// are retired silently, without reporting expiration or removing any condition.
func (e *Encounter) ExpireAfflictions() []Affliction {
	e.Afflictions = slices.DeleteFunc(e.Afflictions, e.orphan)
	var due []Affliction
	for _, a := range e.Afflictions {
		if a.powerWordStunSaveOnly() || a.Persistent {
			continue
		}
		if e.Round > a.EndsRound || (e.Round == a.EndsRound && e.Turn >= a.EndsTurn) {
			due = append(due, a)
		}
	}
	for _, a := range due {
		if !e.PetrifyForever(a.TargetID, a.CastID) {
			e.EndAffliction(a.TargetID, a.CastID)
		}
	}
	return due
}

// AfflictionsOn lists the repeating-save afflictions on a creature.
func (e *Encounter) AfflictionsOn(target uuid.UUID) []Affliction {
	var out []Affliction
	for _, a := range e.Afflictions {
		if a.TargetID == target && a.Ability != "" && !e.orphan(a) {
			out = append(out, a)
		}
	}
	return out
}

// EndConcentrationAfflictions ends every affliction that needs the caster's
// concentration, except those of the cast keep (empty keeps none), and returns
// them. Only each spell's own instance goes.
func (e *Encounter) EndConcentrationAfflictions(keep string) []Affliction {
	if e == nil {
		return nil
	}
	var ended []Affliction
	for _, a := range slices.Clone(e.Afflictions) {
		if a.Concentration && (keep == "" || !a.OfCast(keep)) {
			if gone := e.EndAffliction(a.TargetID, a.CastID); gone != nil {
				ended = append(ended, *gone)
			}
		}
	}
	return ended
}

// EndOnDamage ends, on a creature the caster's damage hurt, every spell that
// damage ends, and on its allies the spell that seeing it ends, and returns
// them. Only the spell's own instance goes.
func (e *Encounter) EndOnDamage(target uuid.UUID) []Affliction {
	if e == nil || e.Status != "active" {
		return nil
	}
	var ended []Affliction
	for _, a := range slices.Clone(e.Afflictions) {
		if a.TargetID == target && a.DamageEnds {
			if gone := e.EndAffliction(a.TargetID, a.CastID); gone != nil {
				ended = append(ended, *gone)
			}
		}
	}
	return append(ended, e.Witnessed(target)...)
}

// MarkDamageSave owes the repeated save of every spell that damage to target
// calls for one. Damage from one settled action owes one save.
func (e *Encounter) MarkDamageSave(target uuid.UUID) {
	if e == nil || e.Status != "active" {
		return
	}
	for i := range e.Afflictions {
		if a := &e.Afflictions[i]; a.TargetID == target && a.DamageSave != "" {
			a.Damaged = true
		}
	}
}

// TakeDamageSaves returns the records that owe a save for damage and settles
// the debt.
func (e *Encounter) TakeDamageSaves() []Affliction {
	var owed []Affliction
	for i := range e.Afflictions {
		if a := &e.Afflictions[i]; a.Damaged {
			a.Damaged = false
			owed = append(owed, *a)
		}
	}
	return owed
}

// OrderSelfDefense is what a dominated creature does once an order is done and
// no other was given: it looks after itself.
const OrderSelfDefense = "protect"

// TakeOrder returns the order the dominated creature id follows as its turn
// starts, with the creature it names. A command is followed once; after it the
// creature protects itself until it is commanded again.
func (e *Encounter) TakeOrder(id uuid.UUID) (string, uuid.UUID) {
	for i := range e.Afflictions {
		if a := &e.Afflictions[i]; a.TargetID == id && a.Order != "" && a.Order != srd521.PhantasmStudied {
			order, target := a.Order, a.OrderTarget
			// A Suggestion, Indifference and a ward's fear are followed on every
			// turn while the spell lasts.
			if srd521.Suggested(order) || order == srd521.CalmIndifferent || order == srd521.WardAway {
				return order, target
			}
			// Compulsion's direction is for one turn, and the creature is
			// otherwise its own master.
			if srd521.Compels(order) {
				a.Order = ""
				return order, target
			}
			a.Order, a.OrderTarget = OrderSelfDefense, uuid.Nil
			return order, target
		}
	}
	return "", uuid.Nil
}

// healBlock is the Timed record of a Chill Touch hit: its holder can't regain
// Hit Points until the end of the caster's next turn.
const healBlock = "chill-touch-no-healing"

// BlockHealing stops target regaining Hit Points until the end of caster's next
// turn. hit says that the current turn is the one that the spell was cast on.
func (e *Encounter) BlockHealing(target, caster uuid.UUID, hit bool) {
	e.AddTimed(TimedCondition{HolderID: target, InstanceID: healBlock, Source: srd521.ChillTouchSource, EndsOn: caster, SkipApplied: hit})
}

// HealingBlocked reports a creature a Chill Touch, a Sword of Wounding or a Mummy
// keeps from regaining Hit Points, or a simulacrum.
func (e *Encounter) HealingBlocked(target uuid.UUID) bool {
	return e != nil && e.Status == "active" && (e.actor(target).simulacrum() || e.turnEffectOn(target, TurnEffectWound) != nil || e.Rots(target) || slices.ContainsFunc(e.Timed, func(t TimedCondition) bool {
		return t.HolderID == target && t.InstanceID == healBlock && t.Source == srd521.ChillTouchSource
	}))
}

// FallAsleep makes a creature that failed Sleep's second save Unconscious in
// place of Incapacitated, which also makes it Prone. It saves no more: damage or
// somebody who shakes it awake ends the spell on it.
func (e *Encounter) FallAsleep(target uuid.UUID, castID string) error {
	i := slices.IndexFunc(e.Afflictions, func(a Affliction) bool {
		return a.TargetID == target && a.CastID == castID && a.Spell == srd521.SleepSpell && a.Ability != ""
	})
	actor := e.actor(target)
	if i < 0 || actor == nil {
		return errors.New("no Sleep is waiting for its second save on that creature")
	}
	a := &e.Afflictions[i]
	after, _ := actor.Without(func(c srd521.ConditionInstance) bool { return c.ID == a.InstanceID && c.Source == a.Source })
	after.Prone = true
	asleep := srd521.SleepUnconscious(castID)
	after, err := after.WithInstance(asleep)
	if err != nil {
		return err
	}
	actor.Conditions, a.InstanceID, a.Ability = after, asleep.ID, ""
	return nil
}

// SleepersWithin lists the creatures under Sleep within feet of the player: the
// ones the player can shake awake.
func (e *Encounter) SleepersWithin(feet int) []Affliction {
	var out []Affliction
	for _, a := range e.Afflictions {
		if d := e.DistanceTo(a.TargetID); a.Spell == srd521.SleepSpell && d >= 0 && d <= feet {
			out = append(out, a)
		}
	}
	return out
}

// EndFoeCasts ends the spells a foe cast on the player that need its
// Concentration, such as the Cultist Fanatic's Hold Person, once it is
// defeated or Incapacitated, and returns them.
func (e *Encounter) EndFoeCasts(caster uuid.UUID) []Affliction {
	if e == nil {
		return nil
	}
	var ended []Affliction
	for _, a := range slices.Clone(e.Afflictions) {
		if a.FoeCast && a.CasterID == caster {
			if gone := e.EndAffliction(a.TargetID, a.CastID); gone != nil {
				ended = append(ended, *gone)
			}
		}
	}
	return ended
}

// EyebiteSleeper returns the exact Unconscious instance the active player
// can shake awake. Shake requires another creature within reach.
func (e *Encounter) EyebiteSleeper(cast string, target uuid.UUID) *Affliction {
	if e == nil || e.Status != "active" || cast == "" || e.Active().ID == target || !e.Active().Player {
		return nil
	}
	actor := e.actor(target)
	if actor == nil || actor.HP <= 0 || e.DistanceTo(target) < 0 || e.DistanceTo(target) > 5 {
		return nil
	}
	instance, _ := srd521.EyebiteCondition(cast, target.String(), srd521.EyebiteAsleep)
	for i, a := range e.Afflictions {
		if a.TargetID == target && a.CasterID == e.Active().ID && a.Spell == srd521.EyebiteSpell && a.CastID == cast+":asleep" &&
			a.InstanceID == instance.ID && a.Source == instance.Source && slices.Contains(actor.Instances, instance) {
			return &e.Afflictions[i]
		}
	}
	return nil
}

// Phantasm is the Phantasmal Force that creature id is under, or nil.
func (e *Encounter) Phantasm(id uuid.UUID) *Affliction {
	for i := range e.Afflictions {
		if a := &e.Afflictions[i]; a.TargetID == id && a.Spell == srd521.PhantasmalForceSpell {
			return a
		}
	}
	return nil
}

// LeavesPhantasm notes that creature id moved feet by itself. It reports whether
// that took it out of the reach of a phantasm that stands in its place, which
// then hurts it no longer.
func (e *Encounter) LeavesPhantasm(id uuid.UUID, feet int) bool {
	a := e.Phantasm(id)
	if a == nil || a.Choice != srd521.PhantasmStands || feet <= 0 {
		return false
	}
	if a.Gone += feet; a.Gone <= srd521.PhantasmReach {
		return false
	}
	a.Choice, a.Gone = "", 0
	return true
}

// FailAffliction counts one more failed save against a casting on its target.
func (e *Encounter) FailAffliction(target uuid.UUID, cast string) {
	for i := range e.Afflictions {
		if a := &e.Afflictions[i]; a.TargetID == target && a.CastID == cast {
			a.Failures++
		}
	}
}
