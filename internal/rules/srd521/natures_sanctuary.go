package srd521

// Nature's Sanctuary (Circle of the Land level 14, SRD 5.2.1 p. 46; #674,
// #675): a Magic action and one Wild Shape use make a 15-foot Cube of spectral
// trees and vines on the ground within 120 feet for 1 minute. The Druid and
// its allies in the Cube have Half Cover, and the allies the Druid's current
// Nature's Ward Resistance. A Bonus Action moves the Cube up to 60 feet.
const (
	FeatureNaturesSanctuary = "natures-sanctuary"
	NaturesSanctuarySource  = prefix + "druid/circle-of-the-land/natures-sanctuary"

	NaturesSanctuaryRangeFeet = 120
	NaturesSanctuaryMoveFeet  = 60
	NaturesSanctuaryCubeFeet  = 15
	NaturesSanctuaryRounds    = 10
	// NaturesSanctuaryMove is the receipt mode of a moved Cube.
	NaturesSanctuaryMove = "move"
)

// SanctuaryReceipt is one confirmed raising or moving of the Cube. It names
// only the Druid and its allies.
type SanctuaryReceipt struct {
	RulesVersion string   `json:"rules_version"`
	Kind         string   `json:"kind"`
	Mode         string   `json:"mode"`
	Resistance   string   `json:"resistance"`
	UsesBefore   int      `json:"uses_before"`
	UsesAfter    int      `json:"uses_after"`
	Inside       []string `json:"inside"`
	SourceIDs    []string `json:"source_ids"`
}

// NaturesSanctuaryReason names why the sheet can't raise or move the Cube, or
// "": it needs the level 14 feature and a current Nature's Ward Resistance.
func NaturesSanctuaryReason(sheet *CharacterSheet, b *Build) string {
	switch {
	case !HasFeature(sheet, FeatureNaturesSanctuary):
		return "Nature's Sanctuary needs a Circle of the Land Druid of level 14."
	case b == nil || b.Features == nil || !HasFeature(sheet, FeatureNaturesWard) || NaturesWardResistance(b.Features.Land) == "":
		return "Nature's Sanctuary needs your current Nature's Ward: choose a land on a Long Rest."
	}
	return ""
}
