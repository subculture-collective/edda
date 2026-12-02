package srd521

import (
	"fmt"
	"slices"
)

// The Grappler feat (SRD 5.2.1 PDF p. 88; adapted, see Attribution). Its
// ability increase is in feats.go; its benefits play in the encounter:
//
//   - Punch and Grab: once per turn, when an Unarmed Strike hits as part of the
//     Attack action on your turn, it also uses the Grapple option ("+grab").
//   - Attack Advantage: Advantage on attack rolls against a creature Grappled
//     by you.
//   - Fast Wrestler: no extra movement to move a creature Grappled by you that
//     is your size or smaller.

const (
	// FeatGrappler is the Grappler feat's ID.
	FeatGrappler   = "grappler"
	grapplerSource = prefix + "feats/grappler"
	// GrapplerSource is the feat's source ID.
	GrapplerSource = grapplerSource
	// GrapplerAdvantage labels Attack Advantage.
	GrapplerAdvantage = "Grappler: the target is Grappled by you"
)

// GrapplerDragExtra is the extra feet per foot a grappler with the feat pays
// to move the creature it grapples: none when that creature is its size or
// smaller, otherwise the ordinary rule. Unknown sizes are refused.
func GrapplerDragExtra(grapplerSize, grappledSize string) (int, error) {
	g, t := slices.Index(creatureSizes, grapplerSize), slices.Index(creatureSizes, grappledSize)
	if g < 0 || t < 0 {
		return 0, fmt.Errorf("Clarify both creatures' sizes before moving a grappled creature.")
	}
	if t <= g {
		return 0, nil
	}
	return GrappleDragExtra(grapplerSize, grappledSize)
}
