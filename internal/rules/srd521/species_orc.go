package srd521

import (
	"fmt"
	"slices"
)

// Orc traits (SRD 5.2.1 PDF p. 86; adapted, see Attribution). Adrenaline Rush
// is a Dash taken as a Bonus Action that gives Temporary Hit Points equal to
// the Proficiency Bonus. Relentless Endurance turns a drop to 0 Hit Points that
// doesn't kill outright into 1 Hit Point, once per Long Rest.
const (
	// AdrenalineRushEntry is the Dash entry that uses Adrenaline Rush.
	AdrenalineRushEntry = TraitAdrenalineRush
	// ZeroHPEndurance is the 0 HP event Relentless Endurance replaces a drop with.
	ZeroHPEndurance = TraitRelentlessEndurance
	// OrcSource is the species' source ID.
	OrcSource = speciesSource + "orc"
)

// AdrenalineRushReason names why an Orc can't use Adrenaline Rush now, or "".
// The caller checks the turn and the Bonus Action.
func AdrenalineRushReason(b *Build, sheet *CharacterSheet, now int) string {
	return SpeciesTraitReason(b, sheet, TraitAdrenalineRush, "Adrenaline Rush", "an Orc", now)
}

// AdrenalineRushReceipt is the public account of one Adrenaline Rush.
type AdrenalineRushReceipt struct {
	RulesVersion string        `json:"rules_version"`
	Kind         string        `json:"kind"`
	UsesBefore   int           `json:"uses_before"`
	UsesAfter    int           `json:"uses_after"`
	TempHP       TempHPReceipt `json:"temp_hp"`
	SourceIDs    []string      `json:"source_ids"`
}

// SpendRelentlessEndurance spends the use when it answers this drop to 0 Hit
// Points, and reports whether it did. The caller decides that the drop did not
// kill the character outright and that nothing else keeps it up.
func SpendRelentlessEndurance(b *Build, sheet *CharacterSheet, level, now int) bool {
	return SpeciesTraitReason(b, sheet, TraitRelentlessEndurance, "Relentless Endurance", "an Orc", now) == "" && SpendSpecies(b, level, TraitRelentlessEndurance) == nil
}

// EnduranceDrop is the 0 HP receipt Relentless Endurance replaces a drop with.
func EnduranceDrop(zero *ZeroHPReceipt) *ZeroHPReceipt {
	out := *zero
	out.Event, out.Outcome, out.HPAfter, out.After = ZeroHPEndurance, "endured", 1, zero.Before
	out.SourceIDs = append(slices.Clone(zero.SourceIDs), OrcSource)
	out.Reason = "Relentless Endurance: instead of dropping to 0 HP you drop to 1 HP. You can't use it again until you finish a Long Rest."
	if r := zero.Relentless; r != nil {
		out.Reason = fmt.Sprintf("Relentless Rage: Constitution save %d against DC %d fails. ", r.Check.Total, r.DC) + out.Reason
	}
	return &out
}
