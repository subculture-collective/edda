package srd521

// Magic items that do their work without being worn, wielded or drunk (SRD 5.2.1
// "Magic Items A-Z"; adapted, see Attribution). The action that uses each is elsewhere:
// a lantern is lit like any other (internal/game/lamp.go).
const (
	LanternOfRevealingID = "lantern-of-revealing"

	// LanternRevealsFeet is the Bright Light in which Invisible creatures are visible.
	LanternRevealsFeet = 30
)

// carriedMagic is what one such item is.
type carriedMagic struct {
	attune bool
	// gives says what it does, for its owner.
	gives string
}

var carriedMagicItems = map[string]carriedMagic{
	LanternOfRevealingID: {gives: "lit, it burns for 6 hours on a flask of Oil and sheds Bright Light for 30 feet and Dim Light for 30 feet more; Invisible creatures and objects in its Bright Light are visible, and lowering its hood, a Utilize action, leaves Dim Light for 5 feet"},
}
