package combat

import (
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// LaidGear is gear of the player's that lies on the ground of the fight: Ball Bearings,
// Caltrops, a Hunting Trap or poured Oil. Everyone in a fight stands on one line that
// starts at the player, so it has a place on that line too. A creature that comes
// along the line has to go through it. The player and its companions know where it lies
// and step around it.
type LaidGear struct {
	// ID is the gear in the character's record (srd521.LeftGear).
	ID   string `json:"id"`
	Slug string `json:"slug"`
	// At is how far its nearest square is from the player on the line to the creatures
	// that the player fights: 5 is the space in front of the player, -5 the one behind.
	At int `json:"at"`
	// Struck are the turns on which it last did something to a creature.
	Struck map[uuid.UUID]string `json:"struck,omitempty"`
	// Spent says that a Hunting Trap has snapped shut.
	Spent bool `json:"spent,omitempty"`
	// LitRound and LitBy are the round in which the player lit poured Oil, and who did.
	LitRound int       `json:"lit_round,omitempty"`
	LitBy    uuid.UUID `json:"lit_by,omitzero"`
}

// Tread is a creature that came into laid gear.
type Tread struct {
	Creature uuid.UUID
	Gear     string
}

// Rule is what it does.
func (g LaidGear) Rule() srd521.GroundGear {
	rule, _ := srd521.GroundGearOf(g.Slug)
	return rule
}

// covers reports the space feet from the player as one of its squares.
func (g LaidGear) covers(feet int) bool { return feet >= g.At && feet < g.At+g.Rule().Feet }

// Burns reports burning Oil.
func (g LaidGear) Burns() bool { return g.LitRound > 0 }

// live reports gear that still does something to whoever comes into it.
func (g LaidGear) live() bool {
	switch g.Slug {
	case "oil":
		return g.Burns()
	case "hunting-trap":
		return !g.Spent
	}
	return true
}

// LayGear puts gear of the player's on the ground in front of it.
func (e *Encounter) LayGear(id, slug string) {
	e.Laid = append(slices.Clone(e.Laid), LaidGear{ID: id, Slug: slug, At: 5})
}

// TakeGear takes gear off the ground.
func (e *Encounter) TakeGear(id string) {
	e.Laid = slices.DeleteFunc(slices.Clone(e.Laid), func(g LaidGear) bool { return g.ID == id })
}

// LaidGearOf is the gear on the ground with ID id, or nil.
func (e *Encounter) LaidGearOf(id string) *LaidGear {
	if i := slices.IndexFunc(e.Laid, func(g LaidGear) bool { return g.ID == id }); i >= 0 {
		return &e.Laid[i]
	}
	return nil
}

// Treads reports a creature that stands in the gear, on the ground.
func (e *Encounter) Treads(g LaidGear, id uuid.UUID) bool {
	a := e.actor(id)
	if a == nil || a.Height > 0 || e.Away(id) {
		return false
	}
	if a.Player {
		return g.covers(0)
	}
	at := e.GroundTo(id)
	return at >= 0 && g.covers(at)
}

// treads follows one move along the line through the gear on the ground. mover goes, and
// foe is the creature whose distance from the player it changes. forced marks a creature
// that something else moves.
func (e *Encounter) treads(mover, foe uuid.UUID, from, to int, forced bool) {
	if len(e.Laid) == 0 || from == to {
		return
	}
	player := mover == e.player().ID
	// Whoever knows where the gear is walks around it, and nothing on the ground
	// touches what is in the air.
	a := e.actor(mover)
	minds := (forced || e.IsFoe(mover)) && a != nil && a.Height <= 0
	way := 5
	if to < from {
		way = -5
	}
	laid := slices.Clone(e.Laid)
	for i := range laid {
		g := &laid[i]
		for at := from; at != to && (to-at)*way > 0; at += way {
			var enters bool
			if player {
				was := g.covers(0)
				g.At += way
				enters = !was && g.covers(0)
			} else {
				enters = !g.covers(at) && g.covers(at+way)
			}
			if enters && minds && g.live() {
				e.trodden = append(slices.Clone(e.trodden), Tread{Creature: mover, Gear: g.ID})
			}
		}
	}
	e.Laid = laid
}

// shiftGear follows the player's teleport of feet along the line.
func (e *Encounter) shiftGear(feet int) {
	laid := slices.Clone(e.Laid)
	for i := range laid {
		laid[i].At += feet
	}
	e.Laid = laid
}

// TakeTreads returns who came into laid gear since the last time.
func (e *Encounter) TakeTreads() []Tread {
	out := e.trodden
	e.trodden = nil
	return out
}

// Strikes reports whether the gear does something to the creature now, which it does at
// most once a turn, and notes that it did.
func (e *Encounter) Strikes(g *LaidGear, id uuid.UUID) bool {
	turn := e.TurnIdentity()
	key := fmt.Sprintf("%d:%s", turn.Sequence, turn.OwnerID)
	if !g.live() || g.Struck[id] == key {
		return false
	}
	struck := map[uuid.UUID]string{id: key}
	for other, when := range g.Struck {
		if other != id {
			struck[other] = when
		}
	}
	g.Struck = struck
	return true
}

// BurnedOut reports burning Oil that goes out as the active creature's turn ends: the
// turn, 2 rounds later, of whoever lit it.
func (e *Encounter) BurnedOut(g LaidGear) bool {
	return g.Burns() && e.Active().ID == g.LitBy && e.Round >= g.LitRound+srd521.BurningOilRounds
}

// Anchor is where the player's Climber's Kit holds it: Feet is how far it went from there
// along the line.
type Anchor struct {
	Feet int `json:"feet"`
}

// tethered is the player's anchor after a step from one distance to another, or why the
// anchor stops the step.
func (e *Encounter) tethered(mover uuid.UUID, from, to int) (*Anchor, error) {
	if e.Anchor == nil || mover != e.player().ID {
		return e.Anchor, nil
	}
	feet := e.Anchor.Feet + to - from
	if max(feet, -feet) > srd521.AnchorFeet {
		return nil, fmt.Errorf("Your Climber's Kit holds you within %d feet of its anchor. Undo the anchor as a Bonus Action first.", srd521.AnchorFeet)
	}
	return &Anchor{Feet: feet}, nil
}

// chained says why nothing moves a creature: the chain of a Hunting Trap holds it.
func (e *Encounter) chained(id uuid.UUID) error {
	if a := e.actor(id); a != nil && a.Has(srd521.ConditionTrapped) {
		return fmt.Errorf("The chain of a Hunting Trap holds %s.", a.Name)
	}
	return nil
}

// PlayerAloft reports that the player is off the ground.
func (e *Encounter) PlayerAloft() bool { return e.player().Height > 0 }

// TurnEffectBurning is the fire on a creature that Alchemist's Fire hit. It burns at the
// start of each of its turns until it is put out.
const TurnEffectBurning = "burning"

// Burn sets a creature on fire. The effect outlasts any fight.
func (e *Encounter) Burn(id string, by, target uuid.UUID) {
	e.TurnEffects = slices.DeleteFunc(slices.Clone(e.TurnEffects), func(t TurnEffect) bool { return t.Kind == TurnEffectBurning && t.TargetID == target })
	e.AddTurnEffect(TurnEffect{ID: id, Kind: TurnEffectBurning, CasterID: by, TargetID: target, At: TurnStart, Dice: 1, Sides: srd521.BurningHazardSides, DamageType: "fire"}, 1000)
}

// FreeOfGear takes every condition off a creature that the piece of gear with ID gear gives.
func (e *Encounter) FreeOfGear(creature uuid.UUID, gear string) {
	if a := e.actor(creature); a != nil {
		e.loosens(a, func(i srd521.ConditionInstance) bool { return srd521.HeldGear(i) == gear })
	}
}
