package srd521

import (
	"fmt"
	"strings"
)

// Stonecunning (SRD 5.2.1 PDF p. 84): a Dwarf's Bonus Action gives Tremorsense
// out to 60 feet for 10 minutes while the Dwarf is on or touching stone.

const (
	// SpeciesAction is an action a species trait gives. Its EntryID names what
	// it does: StonecunningEntry or a clockwork device entry.
	SpeciesAction     = "species-action"
	StonecunningEntry = "stonecunning"

	TremorsenseSense    = "tremorsense"
	tremorsenseFeet     = 60
	tremorsenseSeconds  = 10 * 60
	TremorsenseSourceID = prefix + "rules-glossary/tremorsense"

	// GroundStone and GroundOther are the campaign owner's rulings on what the
	// ground of a whole scene is made of.
	GroundStone = "stone"
	GroundOther = "other"

	// TremorsenseUnseen is why an attack on a creature that only Tremorsense
	// locates has Disadvantage.
	TremorsenseUnseen = "you feel the target through the stone but can't see it"
)

// Tremorsense is the range in feet of the character's live Stonecunning at
// campaign second now, and the seconds left; both are 0 when it isn't running.
func (r SpeciesRecord) Tremorsense(now int) (feet, left int) {
	if r.ID != "dwarf" || r.TremorsenseUntil <= now {
		return 0, 0
	}
	return tremorsenseFeet, r.TremorsenseUntil - now
}

// StonecunningReason is why a Dwarf can't use Stonecunning now, or "". ground
// is the owner's ruling on the scene, "" while there is none.
func StonecunningReason(sheet *CharacterSheet, ground string) string {
	switch {
	case !HasSpeciesTrait(sheet, TraitStonecunning):
		return "Stonecunning needs a Dwarf."
	case ground == "":
		return "Stonecunning works only on stone. The GM hasn't said what the ground here is made of."
	case ground != GroundStone:
		return "Stonecunning works only on stone, and the ground here isn't stone."
	case SpeciesUsesLeft(sheet, TraitStonecunning) < 1:
		return "Every use of Stonecunning is spent. A Long Rest restores them."
	}
	return ""
}

// SpeciesSource is the source ID of the sheet's species, or "".
func (s *CharacterSheet) SpeciesSource() string {
	if s.species == nil {
		return ""
	}
	return s.species.source()
}

// UseStonecunning spends one use and starts the Tremorsense at second now. A
// use while one runs starts the 10 minutes again.
func UseStonecunning(b *Build, level, now int) error {
	if err := SpendSpecies(b, level, TraitStonecunning); err != nil {
		return err
	}
	b.Species.TremorsenseUntil = now + tremorsenseSeconds
	return nil
}

// ApplyTremorsense lists a live Tremorsense and its remaining time on a sheet.
// onStone says the owner ruled this scene's ground to be stone; elsewhere the
// time runs on but the sense gives nothing.
func ApplyTremorsense(r SpeciesRecord, sheet *CharacterSheet, onStone bool, now int) {
	feet, left := r.Tremorsense(now)
	if feet == 0 {
		return
	}
	label := "Tremorsense through stone, " + timeLeft(left) + " left"
	if !onStone {
		label = "Tremorsense, " + timeLeft(left) + " left (it works only on ground the GM ruled to be stone)"
	}
	sheet.Senses = append(sheet.Senses, SheetSense{ID: TremorsenseSense, Label: label, Feet: feet, Source: TremorsenseSourceID})
}

// timeLeft says seconds in hours and minutes, or in seconds under a minute.
func timeLeft(seconds int) string {
	count := func(n int, unit string) string {
		if n == 1 {
			return "1 " + unit
		}
		return fmt.Sprintf("%d %ss", n, unit)
	}
	var parts []string
	if h := seconds / 3600; h > 0 {
		parts = append(parts, count(h, "hour"))
	}
	if m := seconds % 3600 / 60; m > 0 {
		parts = append(parts, count(m, "minute"))
	}
	if len(parts) == 0 {
		parts = append(parts, count(seconds, "second"))
	}
	return strings.Join(parts, " ")
}

// SpeciesActionReceipt records what a SpeciesAction did.
type SpeciesActionReceipt struct {
	RulesVersion string           `json:"rules_version"`
	Kind         string           `json:"kind"`
	EntryID      string           `json:"entry_id"`
	Device       *ClockworkDevice `json:"device,omitempty"`
	TimeBefore   int              `json:"time_before"`
	TimeAfter    int              `json:"time_after"`
	ExpiresAt    int              `json:"expires_at,omitempty"`
	UsesAfter    *int             `json:"uses_after,omitempty"`
	Recharges    []ItemRecharge   `json:"recharges,omitempty"`
	SourceIDs    []string         `json:"source_ids"`
	Reason       string           `json:"reason"`
}
