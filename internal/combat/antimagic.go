package combat

import (
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// An Antimagic Field stands in the fight like a barrier that stops nobody and moves with
// the player. Whoever is inside casts nothing, no spell reaches them, and what ongoing
// spells do to them is suppressed for as long as they are there.

// antimagic is the player's Antimagic Field, or nil.
func (e *Encounter) antimagic() *Barrier {
	i := slices.IndexFunc(e.Barriers, func(b Barrier) bool { return b.Spell == srd521.AntimagicFieldSpell })
	if i < 0 {
		return nil
	}
	return &e.Barriers[i]
}

// Quelled reports a creature inside the Antimagic Field.
func (e *Encounter) Quelled(id uuid.UUID) bool {
	a := e.actor(id)
	return a != nil && a.Quelled
}

// winked reports an ally that an ongoing spell keeps in being and that is inside the
// field: it is gone until the field leaves it.
func (a EncounterActor) winked() bool {
	return a.Quelled && a.Ally && a.Foe != nil && a.Foe.Summon != nil && (a.Foe.Summon.Phantom() || a.Foe.Summon.Copied())
}

// Winked reports a creature that the Antimagic Field keeps out of being.
func (e *Encounter) Winked(id uuid.UUID) bool {
	a := e.actor(id)
	return a != nil && a.winked()
}

// settleQuelled says who is inside the Antimagic Field now, and suppresses the conditions
// that ongoing spells give them, or lets them work again. The barrier follows the foes. An
// ally is where the ruling has it.
func (e *Encounter) settleQuelled() {
	field := e.antimagic()
	for i := range e.Actors {
		a := &e.Actors[i]
		in := false
		switch {
		case field == nil:
		case a.Player:
			in = true
		case a.Ally:
			feet := e.GroundTo(a.ID)
			in = feet >= 0 && field.reaches(feet) && field.reaches(e.HeightOf(a.ID)-e.HeightOf(e.player().ID))
		default:
			in = field.has(a.ID) && field.reaches(e.HeightOf(a.ID)-e.HeightOf(e.player().ID))
		}
		if a.Quelled == in && (in || !a.AnyQuelled()) {
			continue
		}
		was := a.winked()
		a.Quelled = in
		a.Conditions = a.Quell(in, a.Wards)
		switch is := a.winked(); {
		case is && !was:
			e.winks = append(e.winks, a.Name+" vanishes: it is inside the Antimagic Field.")
		case was && !is:
			e.winks = append(e.winks, a.Name+" is back: the Antimagic Field no longer reaches it.")
		}
	}
	if m := e.Mount; m != nil && e.Winked(m.Horse) {
		e.unseat(m.Horse)
	}
}

// ongoingEffects are the turn effects that a spell without Concentration keeps up.
var ongoingEffects = []string{TurnEffectMirrorImage, TurnEffectFireShield, TurnEffectShield, TurnEffectHaste, TurnEffectBestowCurse}

// suppressed reports an effect that the Antimagic Field suppresses: that of an ongoing
// spell, or of a potion, on a creature inside it. A Spell Immunity suppresses all that its
// spell does to a creature.
func (e *Encounter) suppressed(t TurnEffect) bool {
	return e.Shuts(t.TargetID, t.Spell) || (t.Concentration || slices.Contains(ongoingEffects, t.Kind) || t.Kind == TurnEffectExposed && t.Spell == srd521.GuidingBoltSpell) && e.Quelled(t.TargetID)
}

// Suppressible names the spells whose effects the fight keeps on the player, and that an
// Antimagic Field would suppress.
func (e *Encounter) Suppressible() []string {
	var out []string
	if e == nil || e.Status != "active" {
		return nil
	}
	for _, t := range e.TurnEffectsOn(e.player().ID) {
		if t.Choice == HasteFromPotion {
			out = append(out, "Potion of Speed")
		} else if !t.Concentration && slices.Contains(ongoingEffects, t.Kind) {
			out = append(out, srd521.ConcentrationLabel(t.Spell))
		}
	}
	return out
}

// TakeWinks says once who the Antimagic Field made vanish or come back.
func (e *Encounter) TakeWinks() []string {
	out := e.winks
	e.winks = nil
	return out
}
