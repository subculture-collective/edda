package combat

import "slices"

// SharesInitiative reports an ally that acts on the player's Initiative count,
// right after the player: a Draconic Spirit, a steed or an animated object.
func (a EncounterActor) SharesInitiative() bool {
	return a.Ally && a.Foe != nil && a.Foe.Summon != nil && a.Foe.Summon.SharesInitiative()
}

// JoinAlly inserts a summoned ally, a Draconic Spirit, a steed or an animated
// object, right after the player on the player's Initiative, without a roll. The
// original focus must be parked when this changes a duel into a group.
func (e *Encounter) JoinAlly(a EncounterActor) {
	if !e.Multi() {
		e.Focus = e.Foes()[0].ID
		e.Target = e.Focus
	}
	i := slices.IndexFunc(e.Actors, func(p EncounterActor) bool { return p.Player })
	a.Initiative = e.Actors[i].Initiative
	e.Actors = slices.Insert(e.Actors, i+1, a)
	e.sink(&e.Actors[i+1])
	e.renumberTurns(i+1, 1)
}

// renumberTurns keeps everything that waits for a creature's turn with that
// creature, once by creatures joined or left the turn order: each turn from place
// from on moves by as many. It copies before it writes, because previews share
// what a stored encounter points to.
func (e *Encounter) renumberTurns(from, by int) {
	move := func(turn *int) {
		if *turn >= from {
			*turn += by
		}
	}
	e.TurnEffects, e.Afflictions, e.Delayed, e.Ground = slices.Clone(e.TurnEffects), slices.Clone(e.Afflictions), slices.Clone(e.Delayed), slices.Clone(e.Ground)
	for i := range e.TurnEffects {
		move(&e.TurnEffects[i].EndsTurn)
	}
	for i := range e.Afflictions {
		move(&e.Afflictions[i].EndsTurn)
	}
	for i := range e.Delayed {
		move(&e.Delayed[i].DueTurn)
	}
	for i, z := range e.Ground {
		moved := *z
		move(&moved.EndsTurn)
		e.Ground[i] = &moved
	}
	if e.Zone != nil && len(e.Zone.Fires) > 0 {
		zone := *e.Zone
		zone.Fires = slices.Clone(zone.Fires)
		for i := range zone.Fires {
			move(&zone.Fires[i].EndsTurn)
		}
		e.Zone = &zone
	}
}
