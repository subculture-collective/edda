package combat

import (
	"encoding/json"
	"fmt"
	"reflect"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// Gaze of Two Minds in a fight (docs/gaze-of-two-minds.md): the player perceives through a
// companion's senses and can cast spells from that companion's space.

const (
	// EncounterGaze is the Bonus Action that links to a companion or keeps the link.
	EncounterGaze = "combat-gaze"
	// GazeLink and GazeKeep are its two uses.
	GazeLink = "link"
	GazeKeep = "keep"
	// GazeFeet is how near the companion must be for a spell cast from its space.
	GazeFeet = 60
)

// Gaze is the player's live link to one companion.
type Gaze struct {
	Creature uuid.UUID `json:"creature_id"`
	// Turns counts the ends of the player's turns until the link ends.
	Turns int `json:"turns"`
}

// lookout keeps where everyone is measured from the player while a spell is cast from
// another creature's space.
type lookout struct {
	origin     uuid.UUID
	home, seen map[uuid.UUID]Space
}

// LinkedTo is the companion the player perceives through, or nil. A companion that
// fell, left or is on another plane ends the link.
func (e *Encounter) LinkedTo() *EncounterActor {
	if e == nil || e.Status != "active" || e.Gaze == nil || e.Gaze.Turns < 1 || !e.IsAlly(e.Gaze.Creature) || e.Away(e.Gaze.Creature) {
		return nil
	}
	return e.actor(e.Gaze.Creature)
}

// LinkReason is why the player can't link to this creature now, or "".
func (e *Encounter) LinkReason(id uuid.UUID) string {
	switch {
	case !e.IsAlly(id) || e.Away(id):
		return "Choose a companion in this fight."
	case !e.InReach(e.player().ID, id, 5):
		return "You must touch it: it isn't within 5 feet of you."
	}
	return ""
}

// KeepReason is why the player can't keep its link now, or "".
func (e *Encounter) KeepReason() string {
	switch {
	case e.LinkedTo() == nil:
		return "You aren't linked to a companion."
	case e.Gaze.Turns > 1:
		return "The link already lasts until the end of your next turn."
	}
	return ""
}

// Link starts the player's link to a companion, or keeps the one it has when id is
// uuid.Nil. It lasts until the end of the player's next turn.
func (e *Encounter) Link(id uuid.UUID) error {
	reason := ""
	if id == uuid.Nil {
		reason = e.KeepReason()
	} else {
		reason = e.LinkReason(id)
	}
	if reason != "" {
		return fmt.Errorf("%s", reason)
	}
	if id == uuid.Nil {
		id = e.Gaze.Creature
	}
	e.Gaze = &Gaze{Creature: id, Turns: 2}
	return nil
}

// fadeGaze counts the end of one of the player's turns.
func (e *Encounter) fadeGaze() {
	if e.Gaze == nil {
		return
	}
	g := *e.Gaze
	if e.Active().Player {
		g.Turns--
	}
	if e.Gaze = &g; e.LinkedTo() == nil {
		e.Gaze = nil
	}
}

// secondSight is the companion whose senses the player shares, or uuid.Nil when it
// senses nothing itself.
func (e *Encounter) secondSight() uuid.UUID {
	a := e.LinkedTo()
	if a == nil || a.Has(srd521.ConditionBlinded) || a.Has(srd521.ConditionUnconscious) {
		return uuid.Nil
	}
	return a.ID
}

// apart is how far two creatures other than the player are from each other: 5 feet when
// one is declared beside the other, otherwise what their distances from the player say,
// and never less than 10 feet. It is -1 when either has no distance.
func (e *Encounter) apart(a, b uuid.UUID) int {
	along := e.gap(a, b)
	switch {
	case along < 0:
		return -1
	case e.within5(a, b):
		return 5
	}
	return max(10, along, e.rise(a, b))
}

// CastFromReason is why the player can't cast a spell from this creature's space now,
// or "".
func (e *Encounter) CastFromReason(id uuid.UUID) string {
	a := e.LinkedTo()
	if a == nil || a.ID != id {
		return "You aren't linked to that creature."
	}
	switch feet := e.DistanceTo(id); {
	case feet < 0:
		return fmt.Sprintf("Nobody has said how far away %s is.", a.Name)
	case feet > GazeFeet:
		return fmt.Sprintf("%s is %d feet away. You can cast from its space only within %d feet.", a.Name, feet, GazeFeet)
	case e.Parted(e.player().ID, id) || e.shelled(e.player().ID, id):
		return fmt.Sprintf("Magic stands between you and %s.", a.Name)
	}
	return ""
}

// HomeSpace is where a creature is measured from the player, wherever the distances are
// measured from now, or nil.
func (e *Encounter) HomeSpace(id uuid.UUID) *Space {
	if e.from != nil {
		if home, ok := e.from.home[id]; ok {
			return &home
		}
	}
	return e.SpaceOf(id)
}

// HomeDistance is how far a creature is from the player, wherever the distances are
// measured from now. It is -1 when nobody ruled it.
func (e *Encounter) HomeDistance(id uuid.UUID) int {
	if e.from != nil {
		if home, ok := e.from.home[id]; ok {
			return *home.DistanceFeet
		}
	}
	return e.DistanceTo(id)
}

// CastsFrom is the creature whose space the distances are measured from now, or
// uuid.Nil when they are the player's own.
func (e *Encounter) CastsFrom() uuid.UUID {
	if e == nil || e.from == nil {
		return uuid.Nil
	}
	return e.from.origin
}

// LookFrom measures every creature from a linked companion's space, for a spell cast from
// there. LookBack undoes it; an encounter can't be saved before that. A creature beside
// the companion is 5 feet away and in the clear. For any other the fight knows only what
// stands between it and the player, so that stays.
func (e *Encounter) LookFrom(origin uuid.UUID) error {
	if reason := e.CastFromReason(origin); reason != "" {
		return fmt.Errorf("%s", reason)
	}
	if e.from != nil {
		return fmt.Errorf("the distances are already measured from another space")
	}
	l := &lookout{origin: origin, home: map[uuid.UUID]Space{}, seen: map[uuid.UUID]Space{}}
	clear := true
	for _, a := range e.Actors {
		space := e.SpaceOf(a.ID)
		if a.Player || space == nil || space.Validate() != nil {
			continue
		}
		view, feet := *space, e.apart(a.ID, origin)
		switch {
		case a.ID == origin:
			view.put(0, 0)
			view.LineOfSight, view.Cover, view.Behind = &clear, "none", nil
		case feet == 5:
			view.put(5, e.rise(a.ID, origin))
			view.LineOfSight, view.Cover, view.Behind = &clear, "none", nil
		default:
			view.put(max(10, e.gap(a.ID, origin)), e.rise(a.ID, origin))
		}
		l.home[a.ID], l.seen[a.ID] = *space, view
	}
	for id, view := range l.seen {
		e.give(id, view)
	}
	e.from = l
	return nil
}

// LookBack measures every creature from the player again. What the spell changed stays
// changed: a creature it moved is that much farther from the player, or nearer.
func (e *Encounter) LookBack() error {
	if e == nil || e.from == nil {
		return nil
	}
	l := e.from
	e.from = nil
	origin := l.home[l.origin]
	for id, home := range l.home {
		now := e.SpaceOf(id)
		if e.actor(id) == nil || now == nil {
			continue
		}
		space, err := home.changedLike(l.seen[id], *now, home.along() < origin.along())
		if err != nil {
			return err
		}
		if now.Rise != l.seen[id].Rise {
			space.put(space.along(), e.rise(id, e.player().ID))
		}
		e.give(id, space)
	}
	return nil
}

// changedLike is s with everything that differs between before and after changed too.
// nearer says that the creature stands between the player and the place that before and
// after are measured from, so what comes toward that place leaves the player, and what is
// pushed away from it comes nearer.
func (s Space) changedLike(before, after Space, nearer bool) (Space, error) {
	if reflect.DeepEqual(before, after) {
		return s, nil
	}
	var fields [3]map[string]json.RawMessage
	for i, space := range []Space{s, before, after} {
		raw, err := json.Marshal(space)
		if err != nil {
			return s, err
		}
		if err := json.Unmarshal(raw, &fields[i]); err != nil {
			return s, err
		}
	}
	out, old, now := fields[0], fields[1], fields[2]
	for key := range old {
		if _, kept := now[key]; !kept {
			delete(out, key)
		}
	}
	for key, value := range now {
		if string(old[key]) != string(value) {
			out[key] = value
		}
	}
	raw, err := json.Marshal(out)
	if err != nil {
		return s, err
	}
	var space Space
	if err := json.Unmarshal(raw, &space); err != nil {
		return s, err
	}
	feet := after.along() - before.along()
	if nearer {
		feet = -feet
	}
	space.put(max(0, s.along()+feet), s.Rise)
	return space, nil
}
