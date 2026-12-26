package combat

import (
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// RecentRoll is a die roll of the last round that went against the player's side: a foe's
// hit, or a saving throw that failed. It holds what the roll did, so that a Wish for Roll
// Redo can take it back.
type RecentRoll struct {
	ID uuid.UUID `json:"id"`
	// Turn is how many of the player's turns had begun.
	Turn int `json:"turn"`
	// By is the foe, and Of the creature on the player's side.
	By     uuid.UUID `json:"by"`
	ByName string    `json:"by_name"`
	Of     uuid.UUID `json:"of"`
	OfName string    `json:"of_name"`
	// What is the attack, or what forced the save. Save is the save's ability, "" for a hit.
	What string `json:"what"`
	Save string `json:"save,omitempty"`
	// Die is the d20 that counted, Total what the roll came to, and Needs the Armor Class
	// or the DC.
	Die      int  `json:"die"`
	Total    int  `json:"total"`
	Needs    int  `json:"needs"`
	Critical bool `json:"critical,omitempty"`
	// Lost is how many Hit Points the creature lost, and Normal how many of them a hit
	// that isn't critical would have taken.
	Lost   int `json:"lost,omitempty"`
	Normal int `json:"normal,omitempty"`
	// Instances are the conditions it gave, Prone whether it knocked the creature down,
	// Lowered the reduction of its Hit Point maximum, and Curse the curse.
	Instances []string `json:"instances,omitempty"`
	Prone     bool     `json:"prone,omitempty"`
	Lowered   string   `json:"lowered,omitempty"`
	Curse     string   `json:"curse,omitempty"`
	// Felled says that the creature died of it.
	Felled bool `json:"felled,omitempty"`
	// Within is the hit that forced this save.
	Within uuid.UUID `json:"within,omitzero"`
}

// turnsBegun is how many turns the player has begun in this fight.
func (e *Encounter) turnsBegun() int {
	if e.Turn < slices.IndexFunc(e.Actors, func(a EncounterActor) bool { return a.Player }) {
		return e.Round - 1
	}
	return e.Round
}

// NoteRoll remembers a roll against the player's side, and forgets the ones from before
// the player's last turn.
func (e *Encounter) NoteRoll(r RecentRoll) uuid.UUID {
	a := e.actor(r.Of)
	if a == nil || !a.Player && !a.Ally {
		return uuid.Nil
	}
	r.ID, r.Turn, r.OfName = uuid.New(), e.turnsBegun(), a.Name
	if by := e.actor(r.By); by != nil {
		r.ByName = by.Name
	}
	e.Rolls = append(e.lastRound(), r)
	return r.ID
}

// lastRound are the rolls made since the player's last turn began.
func (e *Encounter) lastRound() []RecentRoll {
	return slices.DeleteFunc(slices.Clone(e.Rolls), func(r RecentRoll) bool { return r.Turn < e.turnsBegun()-1 })
}

// RollsToRedo are the rolls of the last round that still weigh on the player's side. For a
// creature that died that is only the roll it died of.
func (e *Encounter) RollsToRedo() []RecentRoll {
	return slices.DeleteFunc(e.lastRound(), func(r RecentRoll) bool {
		a := e.actor(r.Of)
		return a == nil || r.Felled != (!a.Player && a.HP <= 0) || r.Lost == 0 && r.Lowered == "" && r.Curse == "" && (!r.Prone || !a.Prone) &&
			!slices.ContainsFunc(a.Instances, func(i srd521.ConditionInstance) bool { return slices.Contains(r.Instances, i.ID) })
	})
}

// RollToRedo is one of those rolls, or nil.
func (e *Encounter) RollToRedo(id uuid.UUID) *RecentRoll {
	for _, r := range e.RollsToRedo() {
		if r.ID == id {
			return &r
		}
	}
	return nil
}

// ForgetRoll drops a roll that no longer stands, with the saves that its hit forced.
func (e *Encounter) ForgetRoll(id uuid.UUID) {
	e.Rolls = slices.DeleteFunc(slices.Clone(e.Rolls), func(r RecentRoll) bool { return r.ID == id || r.Within == id })
}

// ChangeRoll replaces a roll with what it is now.
func (e *Encounter) ChangeRoll(r RecentRoll) {
	e.Rolls = slices.Clone(e.Rolls)
	for i := range e.Rolls {
		if e.Rolls[i].ID == r.ID {
			e.Rolls[i] = r
		}
	}
}

// DropInstances ends these condition instances on a creature, with what keeps time for
// them, and returns the ones that it had.
func (e *Encounter) DropInstances(id uuid.UUID, instances []string) []srd521.ConditionInstance {
	a := e.actor(id)
	if a == nil || len(instances) == 0 {
		return nil
	}
	after, gone := a.Without(func(i srd521.ConditionInstance) bool { return slices.Contains(instances, i.ID) })
	a.Conditions = after
	e.Timed = slices.DeleteFunc(slices.Clone(e.Timed), func(t TimedCondition) bool { return t.HolderID == id && slices.Contains(instances, t.InstanceID) })
	e.Afflictions = slices.DeleteFunc(slices.Clone(e.Afflictions), func(f Affliction) bool { return f.TargetID == id && slices.Contains(instances, f.InstanceID) })
	return gone
}
