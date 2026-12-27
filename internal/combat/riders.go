package combat

import (
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// The Advantage rider is one rule for every effect that gives attack rolls
// against a creature Advantage until a stated end: Guiding Bolt's glow, Faerie
// Fire's outline, Shining Smite's light and a successful Stunning Strike save. The Help
// action's opening (TurnEffectHelped) is read in the same places.
// The creature may be a foe, an ally or the player. Each effect is a turn
// effect on its target (TurnEffectExposed, or Shining Smite's own kind), and
// the three attack rolls Edda makes against a creature read it in one place:
// the player's (PlayerAttack), a foe's (IncomingAttack) and an NPC's against an
// NPC (AdvantageAgainst). A rider that lasts for one attack roll (Amount 1) is
// spent by the first roll that took its Advantage; the others last until the
// span, the caster's Concentration or the target ends them.
const (
	// TurnEffectExposed is the shared Advantage rider. Spell names the spell
	// or feature, Choice the label an attack receipt shows, Amount 1 a rider
	// for the next attack roll only, Unmask a creature that can't benefit from
	// the Invisible condition and Sighted an Advantage only for an attacker that
	// can see the creature.
	TurnEffectExposed = "exposed"
)

// ExposedBy is what an attack roll reads from the riders on its target.
type ExposedBy struct {
	Labels  []string
	Sources []string
}

// turnAfter is the first turn start of actor after the current turn: its round
// and its index in the turn order.
func (e *Encounter) turnAfter(actor uuid.UUID) (round, turn int) {
	i := slices.IndexFunc(e.Actors, func(a EncounterActor) bool { return a.ID == actor })
	if i < 0 {
		return e.Round + 1, e.Turn
	}
	if i > e.Turn {
		return e.Round, i
	}
	return e.Round + 1, i
}

// AddRiderUntil records an effect that ends at the start of the turn with the
// given index in round, replacing an older one from the same cast on the same
// creature.
func (e *Encounter) AddRiderUntil(t TurnEffect, round, turn int) {
	e.AddTurnEffect(t, 0)
	for i := range e.TurnEffects {
		if x := &e.TurnEffects[i]; x.ID == t.ID && x.TargetID == t.TargetID {
			x.EndsRound, x.EndsTurn = round, turn
		}
	}
}

// UntilTurnStartOf is the moment an effect "until the start of actor's next
// turn" ends: the round and turn index at whose start it has run out.
func (e *Encounter) UntilTurnStartOf(actor uuid.UUID) (round, turn int) { return e.turnAfter(actor) }

// UntilTurnEndOf is the moment an effect "until the end of actor's next turn"
// ends: it has run out as the turn after that one starts.
func (e *Encounter) UntilTurnEndOf(actor uuid.UUID) (round, turn int) {
	i := slices.IndexFunc(e.Actors, func(a EncounterActor) bool { return a.ID == actor })
	if i < 0 {
		i = e.Turn
	}
	return e.nextTurnEnds(i)
}

// AddAdvantageRider gives attack rolls against target Advantage until the
// given moment (round and turn index) or, when concentration is set, until the
// caster's Concentration on cast ends. Spell is the spell or feature's source,
// label the text an attack receipt shows.
func (e *Encounter) AddAdvantageRider(t TurnEffect, round, turn int) {
	t.Kind = TurnEffectExposed
	e.AddRiderUntil(t, round, turn)
}

// AdvantageAgainst lists the Advantage the riders on target give an attack roll
// by attacker: Shining Smite's, a rider's whose attacker can see the creature
// when it says so, and a Stunning Strike left by an earlier save.
func (e *Encounter) AdvantageAgainst(target, attacker uuid.UUID) ExposedBy {
	var out ExposedBy
	if e == nil {
		return out
	}
	for _, t := range e.TurnEffects {
		if t.TargetID != target || e.suppressed(t) {
			continue
		}
		switch {
		case t.Kind == TurnEffectShining:
			out.Labels = append(out.Labels, ShiningAdvantage)
			out.Sources = append(out.Sources, srd521.SourceID(srd521.ShiningSmiteSpell))
		case t.Kind == TurnEffectExposed && (!t.Sighted || e.CanSee(attacker, target)):
			out.Labels = append(out.Labels, t.Choice)
			out.Sources = append(out.Sources, riderSource(t.Spell))
		case t.Kind == TurnEffectHelped && e.helps(t, attacker):
			out.Labels = append(out.Labels, t.Choice)
			out.Sources = append(out.Sources, HelpSource)
		}
	}
	if a := e.actor(target); a != nil && a.StunAdvantageBy != uuid.Nil {
		out.Labels = append(out.Labels, StunAdvantage)
		out.Sources = append(out.Sources, srd521.StunningStrikeSource)
	}
	return out
}

// riderSource is a rider's source ID: a spell's ID names its spell entry, and
// a feature gives its full source ID.
func riderSource(spell string) string {
	if strings.Contains(spell, ":") {
		return spell
	}
	return srd521.SourceID(spell)
}

// SpendAdvantageAgainst spends the riders on target that last for one attack
// roll and gave attacker's roll its Advantage: the roll was made.
func (e *Encounter) SpendAdvantageAgainst(target, attacker uuid.UUID) {
	if e == nil || e.Status != "active" {
		return
	}
	for _, t := range slices.Clone(e.TurnEffects) {
		if t.TargetID == target && t.Kind == TurnEffectHelped && !e.suppressed(t) && e.helps(t, attacker) {
			e.EndTurnEffect(t.ID, t.TargetID)
		}
		if t.TargetID == target && t.Kind == TurnEffectExposed && t.Amount == 1 && !e.suppressed(t) && (!t.Sighted || e.CanSee(attacker, target)) {
			e.EndTurnEffect(t.ID, t.TargetID)
		}
	}
	if a := e.actor(target); a != nil {
		a.StunAdvantageBy = uuid.Nil
	}
}

// CanSee reports whether observer can see target: for a pair with the player,
// the declared line of sight, conditions, obscurement and light; between two
// NPCs Edda keeps no sight ruling, so their conditions decide.
func (e *Encounter) CanSee(observer, target uuid.UUID) bool {
	o, t := e.actor(observer), e.actor(target)
	if o == nil || t == nil {
		return false
	}
	if p := e.player(); p != nil && (observer == p.ID || target == p.ID) {
		seen, known := e.Sees(observer.String(), target.String())
		return known && seen && srd521.CanSee(e.seenBy(*o, *t), e.seenBy(*t, *o))
	}
	return !e.inkHides(observer, target) && srd521.CanSee(e.combatant(*o), e.combatant(*t))
}

// HypnotizedWithin lists the foes held by Hypnotic Pattern that stand within
// feet of the player, by their declared distance: the creatures someone can
// shake out of the stupor.
func (e *Encounter) HypnotizedWithin(feet int) []uuid.UUID {
	var out []uuid.UUID
	for _, a := range e.Afflictions {
		if a.Spell != srd521.HypnoticPatternSpell || slices.Contains(out, a.TargetID) {
			continue
		}
		if d := e.DistanceTo(a.TargetID); d >= 0 && d <= feet {
			out = append(out, a.TargetID)
		}
	}
	return out
}

// EndHypnotic ends Hypnotic Pattern on one creature, both its Charmed and its
// Incapacitated instance, and returns the records.
func (e *Encounter) EndHypnotic(target uuid.UUID) []Affliction {
	var ended []Affliction
	for _, a := range slices.Clone(e.Afflictions) {
		if a.TargetID == target && a.Spell == srd521.HypnoticPatternSpell {
			if gone := e.EndAffliction(a.TargetID, a.CastID); gone != nil {
				ended = append(ended, *gone)
			}
		}
	}
	return ended
}

// Slowed reports a creature that failed a live Slow save.
func (e *Encounter) Slowed(id uuid.UUID) bool {
	return e != nil && e.turnEffectOn(id, TurnEffectSlow) != nil
}

// ArmorPenalty is what a live Slow takes off the creature's Armor Class (and
// off its Dexterity saving throws): 2, or 0.
func (e *Encounter) ArmorPenalty(id uuid.UUID) int {
	if e.Slowed(id) {
		return srd521.SlowArmorPenalty
	}
	return 0
}
