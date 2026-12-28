package srd521

// Magic items that do their work without being worn, wielded or drunk (SRD 5.2.1
// "Magic Items A-Z"; adapted, see Attribution). The action that uses each is elsewhere:
// a lantern is lit like any other (internal/game/lamp.go).
const (
	LanternOfRevealingID = "lantern-of-revealing"
	// BeadOfNourishmentID is eaten instead of a day's Rations (internal/game/nutrition.go).
	BeadOfNourishmentID = "bead-of-nourishment"

	// LanternRevealsFeet is the Bright Light in which Invisible creatures are visible.
	LanternRevealsFeet = 30
)

// carriedMagic is what one such item is.
type carriedMagic struct {
	attune bool
	// gives says what it does, for its owner.
	gives string
}

var carriedMagicItems = merge(containerItems, map[string]carriedMagic{
	BeadOfNourishmentID:  {gives: "it dissolves on the tongue, tastes of nothing and feeds as well as 1 day of Rations; it is eaten as the food of a day"},
	LanternOfRevealingID: {gives: "lit, it burns for 6 hours on a flask of Oil and sheds Bright Light for 30 feet and Dim Light for 30 feet more; Invisible creatures and objects in its Bright Light are visible, and lowering its hood, a Utilize action, leaves Dim Light for 5 feet"},
})
