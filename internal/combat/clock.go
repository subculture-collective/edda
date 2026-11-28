package combat

// SetClock records the campaign time at the start of one confirmation, so that
// rolls made while it advances turns know the time they happen. It is never
// saved: the campaign clock stays the authority between actions.
func (e *Encounter) SetClock(now int) { e.clock, e.clockRound = now, e.Round }

// RollClock is the campaign time of a roll made now: six seconds for each
// complete round advanced since SetClock. It reports false before SetClock.
func (e *Encounter) RollClock() (int, bool) {
	if e == nil || e.clockRound == 0 {
		return 0, false
	}
	return e.clock + 6*(e.Round-e.clockRound), true
}
