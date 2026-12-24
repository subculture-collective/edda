package combat

import (
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// Hand is where the player's Arcane Hand is in the fight and what it does. Its Hit
// Points are in the caster's record of the spell. The fight keeps distances to the
// player only, so the hand is on the line from the player to the foe it last went
// to. Against any other foe it does nothing until the player sends it there.
type Hand struct {
	CastID uuid.UUID `json:"cast_id"`
	// By is the foe that the hand last went to, or nobody yet.
	By uuid.UUID `json:"by,omitzero"`
	// At is how far the nearer half of the hand is from the player, on the line to
	// By. The hand is Large: it covers At and the 5 feet beyond.
	At int `json:"at"`
	// Does is what the hand last did, and Round when.
	Does  string `json:"does,omitempty"`
	Round int    `json:"round,omitempty"`
}

// handBeside is where the hand is when it is beside a creature feet away, on the
// player's side of it.
func handBeside(feet int) int { return max(5, feet-10) }

// covers reports a point on the line to By that is in the hand's space.
func (h *Hand) covers(feet int) bool { return feet == h.At || feet == h.At+5 }

// gap is how far the hand is from a creature feet away on its line.
func (h *Hand) gap(feet int) int { return max(0, feet-h.At-5, h.At-feet) }

// SetHand keeps the hand of cast in the fight, or takes away the one of a spell that
// is over. A hand that was there before the fight waits beside the player.
func (e *Encounter) SetHand(cast uuid.UUID) {
	switch {
	case e.Hand != nil && e.Hand.CastID == cast:
		return
	case e.Hand != nil:
		e.releaseHand()
	}
	e.Hand = nil
	if cast != uuid.Nil {
		e.Hand = &Hand{CastID: cast, At: 5}
	}
}

// releaseHand ends the grapple of the hand and no other.
func (e *Encounter) releaseHand() {
	for i := range e.Actors {
		e.Actors[i].Conditions, _ = e.Actors[i].Without(func(c srd521.ConditionInstance) bool {
			return c.Condition == srd521.ConditionGrappled && c.Creator == e.Hand.CastID.String()
		})
	}
}

// HandHolds is the foe that the hand has Grappled, or nobody.
func (e *Encounter) HandHolds() uuid.UUID {
	if e == nil || e.Hand == nil {
		return uuid.Nil
	}
	for _, a := range e.Actors {
		if a.HasFrom(srd521.ConditionGrappled, e.Hand.CastID.String()) {
			return a.ID
		}
	}
	return uuid.Nil
}

// handGoal is where the hand goes to do something to a foe, and whether it gets there:
// beside the foe, or beside the player when it is to shield them. A new hand first
// appears anywhere within the spell's range.
func (e *Encounter) handGoal(foe uuid.UUID, does string, cast bool) (int, bool) {
	feet := e.DistanceTo(foe)
	if feet < 0 || !cast && e.Hand == nil {
		return 0, false
	}
	least, most := 5, srd521.ArcaneHandRangeFeet+srd521.ArcaneHandMoveFeet
	if !cast {
		least, most = e.Hand.At-srd521.ArcaneHandMoveFeet, e.Hand.At+srd521.ArcaneHandMoveFeet
	}
	if does == srd521.HandInterpose {
		at := max(5, least)
		return at, at <= min(most, feet)
	}
	at := handBeside(feet)
	return at, least <= at && at <= most
}

// HandReaches reports a foe that the hand can do something to: with the cast, or from
// where it is now.
func (e *Encounter) HandReaches(foe uuid.UUID, does string, cast bool) bool {
	_, ok := e.handGoal(foe, does, cast)
	return ok
}

// MoveHand takes the hand to a foe. It lets go of whom it held.
func (e *Encounter) MoveHand(cast, foe uuid.UUID, does string, again bool) bool {
	at, ok := e.handGoal(foe, does, !again)
	if !ok || again && (e.Hand == nil || e.Hand.CastID != cast) {
		return false
	}
	if e.Hand != nil {
		e.releaseHand()
	}
	e.Hand = &Hand{CastID: cast, By: foe, At: at, Does: does, Round: e.Round}
	return true
}

// HandPushes pushes the focus foe up to feet away from the player, and the hand goes
// with it. It returns the feet moved.
func (e *Encounter) HandPushes(feet int) int {
	moved := e.MasteryPush(feet)
	if e.Hand != nil {
		hand := *e.Hand
		hand.At = handBeside(e.DistanceTo(hand.By))
		e.Hand = &hand
	}
	return moved
}

// followHand keeps the hand where it is while the player's distance to the foe on its
// line changes.
func (e *Encounter) followHand(foe uuid.UUID, by int) {
	if e.Hand == nil || e.Hand.By != foe || by == 0 {
		return
	}
	hand := *e.Hand
	hand.At += by
	e.Hand = &hand
}

// CoverFrom is the player's cover against an attack or another effect of attacker: the
// cover it has anyway, or Half Cover from an Interposing Hand between the two.
func (e *Encounter) CoverFrom(attacker, target uuid.UUID, declared string) string {
	cover := e.CoverOf(target, declared)
	if (cover == "none" || cover == "") && e != nil && target == e.player().ID && e.handBetween(attacker) {
		return "half"
	}
	return cover
}

// handBetween reports an Interposing Hand that a line from foe to the player starts in
// or goes through.
func (e *Encounter) handBetween(foe uuid.UUID) bool {
	return e.Hand != nil && e.Hand.By == foe && e.Hand.Does == srd521.HandInterpose && e.Hand.At >= 0 && e.Hand.At <= e.DistanceTo(foe)
}

// handGround is what a foe's next step to feet from the player costs more: the space
// of an Interposing Hand is Difficult Terrain for the player's enemies.
func (e *Encounter) handGround(foe *EncounterActor, feet int) int {
	if e.Hand == nil || foe.Player || foe.Ally || foe.ID != e.Hand.By || e.Hand.Does != srd521.HandInterpose ||
		foe.FreeMovement || foe.WalkBeforeFlight > 0 || !e.Hand.covers(feet) {
		return 0
	}
	return 5
}

// handGroundFeet is handGround for the active creature's step of kind.
func (e *Encounter) handGroundFeet(kind string) int {
	if e.Status != "active" || kind != EncounterApproach && kind != EncounterRetreat || e.Multi() && e.Focus != e.Active().ID {
		return 0
	}
	feet := e.DistanceTo(e.Active().ID)
	if feet < 0 {
		return 0
	}
	if kind == EncounterRetreat {
		return e.handGround(e.Active(), feet+5)
	}
	return e.handGround(e.Active(), feet-5)
}

// handGrip is how far the hand is from a foe that it grapples, for EndGrapples. It
// holds nobody but the foe it is with.
func (e *Encounter) handGrip(held uuid.UUID) (srd521.Conditions, int, bool) {
	if e.Hand.By != held || !e.Living(held) {
		return srd521.Conditions{}, 0, false
	}
	return srd521.Conditions{}, e.Hand.gap(e.DistanceTo(held)), true
}

// HandStops reports that the hand keeps the active foe where it is and that the foe
// can attack nobody from there.
func (e *Encounter) HandStops() bool {
	foe := e.Active()
	if foe.Player || foe.Ally || e.HandHolds() != foe.ID || !e.Budget.Action || e.Space == nil || e.Space.Validate() != nil {
		return false
	}
	switch {
	case e.Foe != nil:
		return e.FoeAttackNow() == ""
	case e.Bandit != nil:
		return e.banditWeapon() == nil
	}
	return e.Space.Melee() != nil
}
