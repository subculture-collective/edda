package combat

import (
	"slices"

	"github.com/google/uuid"
)

// IsSteed reports the caster's Find Steed steed, which shares its caster's
// Initiative (docs/summons.md).
func (a EncounterActor) IsSteed() bool {
	return a.Ally && a.Foe != nil && a.Foe.Summon != nil && a.Foe.Summon.Steed()
}

// Steed is the steed in the encounter, or nil.
func (e *Encounter) Steed() *EncounterActor {
	for i := range e.Actors {
		if e.Actors[i].IsSteed() {
			return &e.Actors[i]
		}
	}
	return nil
}

// Leave removes an ally, keeping the current turn and focus. A rider of it is
// no longer mounted.
func (e *Encounter) Leave(id uuid.UUID) {
	i := slices.IndexFunc(e.Actors, func(a EncounterActor) bool { return a.ID == id && a.Ally })
	if i < 0 {
		return
	}
	if i < e.Turn {
		e.Turn--
	}
	e.Actors = slices.Delete(slices.Clone(e.Actors), i, i+1)
	e.renumberTurns(i+1, -1)
	if e.Mount != nil && e.Mount.Horse == id {
		e.Mount = nil
	}
	if !e.Multi() {
		e.Focus, e.Target = uuid.Nil, uuid.Nil
	}
}

// TurnEffectFellGlare is a steed's Fell Glare on a creature: its Frightened
// instance (Choice) lasts until the end of the caster's next turn.
const TurnEffectFellGlare = "fell-glare"

// AddFellGlare records the span of a Fell Glare the caster's steed used on
// the caster's turn.
func (e *Encounter) AddFellGlare(instance string, caster, target uuid.UUID) {
	e.AddTurnEffect(TurnEffect{ID: instance, Kind: TurnEffectFellGlare, CasterID: caster, TargetID: target, Choice: instance}, 1)
	// It runs out as the turn after yours starts, a round later.
	t := &e.TurnEffects[len(e.TurnEffects)-1]
	if p := slices.IndexFunc(e.Actors, func(a EncounterActor) bool { return a.ID == caster }); p >= 0 {
		t.EndsTurn = p + 1
		if t.EndsTurn >= len(e.Actors) {
			t.EndsRound, t.EndsTurn = t.EndsRound+1, 0
		}
	}
}
