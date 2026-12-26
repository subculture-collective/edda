package srd521

import "slices"

// Dispel Evil and Good's special functions (SRD 5.2.1 PDF p. 124; adapted, see
// Attribution). Each is a Magic action that ends the spell, whatever comes of it.
const (
	// CohortBreak is Break Enchantment, on a creature the caster touches.
	CohortBreak = "break-enchantment"
	// CohortDismiss is Dismissal, on a creature the caster can see within
	// DispelEvilFeet.
	CohortDismiss = "dismissal"
	// DispelEvilFeet is how near the creature of either function is.
	DispelEvilFeet = 5
)

// The planes that Dismissal names.
const (
	Shadowfell = "Shadowfell"
	Feywild    = "Feywild"
)

// DispelEvilUse reports a later use that ends the spell.
func DispelEvilUse(choice string) bool { return choice == CohortBreak || choice == CohortDismiss }

// AtHome says whether plane is the home of a creature of kind, a type that Dispel
// Evil and Good lists. known is false where only the GM can tell: a Celestial, an
// Elemental or a Fiend on a plane that isn't one of those named here.
func AtHome(kind, plane string) (home, known bool) {
	switch kind {
	case "undead":
		return SamePlane(plane, Shadowfell), true
	case "fey":
		return SamePlane(plane, Feywild), true
	}
	return false, slices.ContainsFunc([]string{MaterialPlane, Shadowfell, Feywild, EtherealPlane, "Border Ethereal", "Astral Plane"}, func(p string) bool { return SamePlane(p, plane) })
}

// DismissedTo words where a creature of kind goes that Dismissal sends away.
func DismissedTo(kind string) string {
	switch kind {
	case "undead":
		return "to the " + Shadowfell
	case "fey":
		return "to the " + Feywild
	}
	return "back to its home plane"
}
