package combat

import (
	"encoding/json"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// Blink and Time Stop on the encounter (SRD 5.2.1 pp. 113 and 170; adapted, see
// Attribution).

// Blink takes the player to the Ethereal Plane as their turn ends. Nobody holds,
// carries or reaches them there, and they take no Reaction.
func (e *Encounter) Blink() {
	e.Blinked, e.Mount = true, nil
	if e.Reaction != nil {
		e.Reaction.Available = false
	}
	e.EndGrapples()
}

// Beyond reports a zone around a player who is on the Ethereal Plane now: it
// reaches nobody here.
func (e *Encounter) Beyond(z *SpellZone) bool {
	area, ok := srd521.AreaSpellByID(z.Spell)
	return e.Blinked && ok && area.FromCaster
}

// TimeStop is the player's extra turns while time stands still for everyone
// else.
type TimeStop struct {
	// Left is how many turns the player still takes in a row after this one.
	Left int `json:"left"`
	// Running says the turn in progress is one of them.
	Running bool `json:"running,omitempty"`
}

// StopTime gives the player turns in a row after the turn in progress.
func (e *Encounter) StopTime(turns int) {
	t := TimeStop{Left: turns}
	if e.TimeStop != nil {
		t.Left, t.Running = t.Left+e.TimeStop.Left, e.TimeStop.Running
	}
	e.TimeStop = &t
}

// TimeStopped reports that the turn in progress is one that Time Stop gave.
func (e *Encounter) TimeStopped() bool { return e.TimeStop != nil && e.TimeStop.Running }

// extraTurn starts the player's next turn under Time Stop, or ends the spell. The
// round and the turn order stand still meanwhile.
func (e *Encounter) extraTurn() bool {
	if e.TimeStop == nil || !e.Active().Player {
		return false
	}
	if e.TimeStop.Left == 0 {
		e.TimeStop = nil
		return false
	}
	e.TimeStop = &TimeStop{Left: e.TimeStop.Left - 1, Running: true}
	e.Extra++
	e.HitYou, e.Defense = nil, nil
	return true
}

// Untouched is what everyone but the player is while time stands still, by their
// ID, or nil in an ordinary turn. Where they are doesn't count: the player's own
// steps change that.
func (e *Encounter) Untouched() map[uuid.UUID]string {
	if e.Status != "active" || !e.TimeStopped() {
		return nil
	}
	out := map[uuid.UUID]string{}
	for _, a := range e.Actors {
		if a.Player {
			continue
		}
		id := a.ID
		a.Foe = nil
		on := []any{a, slices.Contains(e.Mocked, id), slices.Contains(e.PrivateMocked, id), e.Sapped != nil && *e.Sapped == id,
			e.Sleep != nil && e.Sleep.TargetID == id, e.Hold != nil && slices.Contains(e.Hold.Targets, id)}
		for _, x := range e.Afflictions {
			if x.TargetID == id {
				on = append(on, x)
			}
		}
		for _, x := range e.TurnEffects {
			if x.TargetID == id {
				on = append(on, x)
			}
		}
		for _, x := range e.Timed {
			if x.HolderID == id {
				on = append(on, x)
			}
		}
		raw, err := json.Marshal(on)
		if err != nil {
			return nil
		}
		out[id] = string(raw)
	}
	return out
}

// TimeResumes ends Time Stop when what the player did in one of its turns
// affected somebody else. The turn in progress goes on. It names whom, or "".
func (e *Encounter) TimeResumes(before map[uuid.UUID]string) string {
	if before == nil || e.TimeStop == nil {
		return ""
	}
	now := map[uuid.UUID]string{}
	if e.Status == "active" {
		now = e.Untouched()
	}
	for _, a := range e.Actors {
		if was, ok := before[a.ID]; ok && now[a.ID] != was {
			e.TimeStop = nil
			return a.Name
		}
	}
	return ""
}
