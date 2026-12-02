package combat

import "github.com/google/uuid"

// StudiedWindow is the Fighter's Studied Attacks window (SRD 5.2.1 PDF p. 48;
// adapted, see Attribution): Advantage on the next attack roll against
// TargetID. Round and Turn mark the turn it opened on; it ends with the end of
// the Fighter's next turn, and a roll against the target spends it first.
type StudiedWindow struct {
	TargetID uuid.UUID `json:"target_id"`
	Round    int       `json:"round"`
	Turn     int       `json:"turn"`
}

// StudyMiss opens the player's window on target after an attack roll against
// it missed, replacing any earlier one, so windows never stack.
func (e *Encounter) StudyMiss(target uuid.UUID) {
	if e.Status != "active" || e.actor(target) == nil || target == e.player().ID {
		return
	}
	e.player().Studied = &StudiedWindow{TargetID: target, Round: e.Round, Turn: e.Turn}
}

// StudiedTarget reports whether the player's attack against the other creature
// has Advantage from an open window.
func (e *Encounter) StudiedTarget() bool {
	w := e.player().Studied
	return w != nil && w.TargetID == e.npc().ID
}

// TakeStudied spends the window when an attack roll is made against target. A
// roll against another creature leaves it open.
func (e *Encounter) TakeStudied(target uuid.UUID) {
	if w := e.player().Studied; w != nil && w.TargetID == target {
		e.player().Studied = nil
	}
}

// expireStudied ends the window at the end of the player's next turn: the
// first of the player's turns to end after the one the window opened on.
func (e *Encounter) expireStudied() {
	a := e.Active()
	if w := a.Studied; a.Player && w != nil && (w.Round != e.Round || w.Turn != e.Turn) {
		a.Studied = nil
	}
}
