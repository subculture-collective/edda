package combat

import (
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// Emanation is the one Spirit Guardians an encounter tracks: the caster's live
// cast, the creatures designated as unaffected when it was cast, and which
// affected creatures are inside now. Revision changes when membership does.
// The caster's saved Concentration stays the authority for whether it exists.
type Emanation struct {
	CastID        string      `json:"cast_id"`
	CasterID      uuid.UUID   `json:"caster_id"`
	UnaffectedIDs []uuid.UUID `json:"unaffected_ids"`
	ExpiresAt     int         `json:"expires_at"`
	SaveDC        int         `json:"save_dc"`
	DamageType    string      `json:"damage_type"`
	DamageDice    int         `json:"damage_dice"`
	Inside        []uuid.UUID `json:"inside"`
	Revision      int         `json:"revision"`
}

// NewEmanation reads a saved Spirit Guardians Concentration. Membership starts
// empty at revision zero: SyncEmanationMembership records who is inside, and
// recording it is never an entry.
func NewEmanation(caster uuid.UUID, c *srd521.Concentration) (*Emanation, error) {
	if c == nil || c.Spell != srd521.SpiritGuardians || !c.SpiritGuardians.Valid() {
		return nil, fmt.Errorf("a saved Spirit Guardians cast is required")
	}
	effect := c.SpiritGuardians
	e := &Emanation{CastID: c.ID, CasterID: caster, UnaffectedIDs: []uuid.UUID{}, ExpiresAt: c.ExpiresAt, SaveDC: effect.SaveDC, DamageType: effect.DamageType, DamageDice: effect.DamageDice(), Inside: []uuid.UUID{}}
	for _, raw := range effect.UnaffectedIDs {
		id, err := uuid.Parse(raw)
		if err != nil {
			return nil, fmt.Errorf("unknown designated creature; the designation needs a GM ruling")
		}
		e.UnaffectedIDs = append(e.UnaffectedIDs, id)
	}
	return e, nil
}

// Clone detaches the Emanation so a preview can move creatures on a copy.
func (m *Emanation) Clone() *Emanation {
	if m == nil {
		return nil
	}
	c := *m
	c.UnaffectedIDs = slices.Clone(m.UnaffectedIDs)
	c.Inside = slices.Clone(m.Inside)
	return &c
}

// InEmanation reports whether the pair's trusted facts place the creature in
// the caster's Emanation. Unknown distance, sight or cover is an error.
func (s Space) InEmanation() (bool, error) {
	if err := s.Validate(); err != nil {
		return false, err
	}
	return srd521.EmanationContains(*s.DistanceFeet, s.Cover), nil
}

// Affects reports a creature the Emanation can touch: never its caster and
// never a creature designated at the cast.
func (e *Encounter) Affects(actor uuid.UUID) bool {
	m := e.Emanation
	// The caster leaves its allies unaffected.
	if a := e.actor(actor); a != nil && a.Ally {
		return false
	}
	return m != nil && !e.Blinked && actor != m.CasterID && !e.Shuts(actor, srd521.SpiritGuardiansSpell) && !slices.Contains(m.UnaffectedIDs, actor)
}

// InsideEmanation reports an affected creature that is in the area now. The
// two-actor encounter's one distance runs between the caster and the other.
func (e *Encounter) InsideEmanation(actor uuid.UUID) (bool, error) {
	if !e.Affects(actor) {
		return false, nil
	}
	space := e.SpaceOf(actor)
	if space == nil {
		return false, fmt.Errorf("Clarify the exact distance, line of sight and cover before this action.")
	}
	return space.InEmanation()
}

// EmanationMembers lists the affected creatures inside, in initiative order.
func (e *Encounter) EmanationMembers() ([]uuid.UUID, error) {
	members := []uuid.UUID{}
	for _, actor := range e.Actors {
		inside, err := e.InsideEmanation(actor.ID)
		if err != nil {
			return nil, err
		}
		if inside {
			members = append(members, actor.ID)
		}
	}
	return members, nil
}

// SyncEmanationMembership records who is inside and returns the creatures that
// were outside before this record. Unknown facts leave the record unchanged.
func (e *Encounter) SyncEmanationMembership() ([]uuid.UUID, error) {
	if e.Emanation == nil {
		return nil, nil
	}
	members, err := e.EmanationMembers()
	if err != nil {
		return nil, err
	}
	var entered []uuid.UUID
	for _, id := range members {
		if !slices.Contains(e.Emanation.Inside, id) {
			entered = append(entered, id)
		}
	}
	if !slices.Equal(members, e.Emanation.Inside) {
		// Copy before writing: previews advance shallow copies.
		next := e.Emanation.Clone()
		next.Inside, next.Revision = members, next.Revision+1
		e.Emanation = next
	}
	return entered, nil
}

// TurnIdentity names the turn in progress.
func (e *Encounter) TurnIdentity() srd521.TurnIdentity {
	return srd521.TurnIdentity{EncounterID: e.ID.String(), Round: e.Round, OwnerID: e.Active().ID.String(), Sequence: (e.Round-1)*len(e.Actors) + e.Turn + 1 + e.Extra}
}

// Halved reports whether Spirit Guardians, an isolated Cleric's or a class
// caster's zone, halves the creature's Speed where it is now. It is derived on
// every read and never saved, so it cannot apply twice or outlast the effect,
// and base Speed never changes.
func (e *Encounter) Halved(actor uuid.UUID) (bool, error) {
	if a := e.actor(actor); a != nil && !a.Ally && slices.ContainsFunc(e.Zones(), func(z *SpellZone) bool {
		return z.Rule().Halves && !e.Beyond(z) && actor != z.CasterID && slices.Contains(z.Members, actor) && !slices.Contains(z.Spared, actor)
	}) {
		return true, nil
	}
	return e.InsideEmanation(actor)
}

// BaseSpeed is the active actor's unprojected Speed.
func (e *Encounter) BaseSpeed() int { return actorSpeed(*e.Active()) }

// SetActiveSpeed sets the active actor's Speed, as Dragon Wings' Fly Speed
// does while they are out, and moves the turn's remaining movement by the
// change: more Speed gives more movement left, less takes it away down to 0.
func (e *Encounter) SetActiveSpeed(speed int) {
	a := e.Active()
	was, now := 30, 30
	if a.Speed > 0 {
		was = a.Speed
	}
	if speed > 0 {
		now = speed
	}
	a.WalkBeforeFlight = 0
	a.Speed = speed
	e.Budget.Movement = max(0, e.Budget.Movement+now-was)
}

// MovementLeft is the movement the Speed in force still allows the active
// actor this turn; it may be zero or negative inside the Emanation.
func (e *Encounter) MovementLeft() (int, error) {
	halved, err := e.Halved(e.Active().ID)
	if err != nil {
		return 0, err
	}
	return srd521.SwitchingMovementLeft(e.Budget.Movement, e.BaseSpeed(), halved), nil
}

// OnApproachStep observes each step of an approach before the next one, so an
// entry resolves where it happens. The observer is never saved.
func (e *Encounter) OnApproachStep(observe func() error) { e.onStep = observe }

// ExpireEmanation drops an Emanation whose duration has ended by the campaign
// time of this confirmation, which advances with each complete round.
func (e *Encounter) ExpireEmanation() {
	if e.Emanation == nil {
		return
	}
	if now, ok := e.RollClock(); ok && now >= e.Emanation.ExpiresAt {
		e.Emanation = nil
	}
}
