package combat

// Gathering is the player and the creatures around it outside a fight, in the form of a
// fight on the player's own turn, so that a class feature reads the same thing in both. No
// turns pass in it, it has no foes, and it is never saved.
func Gathering(player EncounterActor, company []EncounterActor, now int) *Encounter {
	player.Player = true
	e := &Encounter{Status: "active", Round: 1, Budget: TurnBudget{Action: true, BonusAction: true}, gathered: true}
	e.Actors = append([]EncounterActor{player}, company...)
	e.SetClock(now)
	return e
}

// Gathered says that this is a Gathering and no fight.
func (e *Encounter) Gathered() bool { return e != nil && e.gathered }

// CanHeal says whether a class feature can restore Hit Points to one of the player's
// companions. An ally that falls in a fight is dead; a character at 0 Hit Points outside
// one is dying.
func (e *Encounter) CanHeal(a EncounterActor) bool {
	return a.Ally && (a.HP > 0 || e.Gathered())
}
