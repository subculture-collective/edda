package srd521

import "slices"

// Studied Attacks (SRD 5.2.1 PDF p. 48; adapted, see Attribution): from Fighter
// level 13, an attack roll that misses a creature gives Advantage on the next
// attack roll against that same creature before the end of the Fighter's next
// turn. The window is not an automatic miss or a skipped roll, it names one
// creature, it is spent by the next attack roll against that creature, hit or
// miss, and a new miss replaces it, so windows never stack. combat.Encounter
// stores and expires the window.
const (
	FeatureStudiedAttacks = "studied-attacks"
	studiedAttacksLevel   = 13
	studiedAttacksSource  = prefix + "fighter/studied-attacks"
	// StudiedAdvantage labels the Advantage the window gives.
	StudiedAdvantage = "Studied Attacks: an earlier attack roll against this creature missed"
	// StudiedSource names the feature on the attack's sources.
	StudiedSource = studiedAttacksSource
)

// StudiedAttacksOpens reports whether an attack with outcome opens a window on
// its target: the sheet has Studied Attacks and the roll missed. An unknown
// outcome opens nothing.
func StudiedAttacksOpens(sheet *CharacterSheet, outcome string) bool {
	return outcome == "miss" && HasFeature(sheet, FeatureStudiedAttacks) && fixtureClassLevel(sheet, "fighter") >= studiedAttacksLevel &&
		slices.ContainsFunc(sheet.Capabilities, func(c Capability) bool { return c.ID == FeatureStudiedAttacks && c.Playable })
}
