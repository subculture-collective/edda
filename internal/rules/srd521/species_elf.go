package srd521

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// Trance and the High Elf's cantrip (SRD 5.2.1 PDF p. 84). An Elf finishes a
// Long Rest in 4 hours, awake, and magic can't put it to sleep. A High Elf that
// finishes a Long Rest can replace its lineage cantrip with another Wizard
// cantrip.

const (
	longRestHours   = 8
	tranceRestHours = 4

	// restLineageCantrip ends a Long Rest entry that changes the lineage
	// cantrip; it comes after every class's own choice.
	restLineageCantrip = "+lineage-cantrip="
)

// LongRestHours is how long the character's Long Rest takes without an
// interruption.
func LongRestHours(sheet *CharacterSheet) int {
	if HasSpeciesTrait(sheet, TraitTrance) {
		return tranceRestHours
	}
	return longRestHours
}

// LongRestStopReason is why a Long Rest can't have stopped after this many
// hours, or "": by then the rest is finished.
func LongRestStopReason(sheet *CharacterSheet, stopped int) string {
	if hours := LongRestHours(sheet); stopped >= hours {
		return fmt.Sprintf("Your Long Rest takes %d hours, so it can only stop after fewer.", hours)
	}
	return ""
}

// MagicSleep reports a condition that is magic putting a creature to sleep.
func MagicSleep(i ConditionInstance) bool {
	return i.Source == SleepSource || i.Condition == ConditionUnconscious && (i.Source == SourceID(EyebiteSpell) || i.Source == SourceID(SymbolSpell))
}

// MagicCantSleep reports a character with Trance at campaign second now. A Wild
// Shape form doesn't have it.
func MagicCantSleep(stats []byte, now int) bool {
	var saved struct {
		Build *Build `json:"srd521"`
	}
	return SpeciesNamed(stats) == "elf" && json.Unmarshal(stats, &saved) == nil && ActiveWildShape(saved.Build, now) == nil
}

// SplitRestCantrip splits the lineage cantrip choice from a rest entry; "" is
// no choice.
func SplitRestCantrip(entry string) (rest, cantrip string, ok bool) {
	rest, cantrip, found := strings.Cut(entry, restLineageCantrip)
	return rest, cantrip, !found || spellIDPattern.MatchString(cantrip)
}

// RestCantripReason names why a rest entry's lineage cantrip choice would be
// refused, or "". It changes nothing.
func RestCantripReason(sheet *CharacterSheet, kind, entry string) string {
	rest, cantrip, ok := SplitRestCantrip(entry)
	switch {
	case !ok:
		return "Choose one Wizard cantrip for your lineage."
	case cantrip == "":
		return ""
	case kind != LongRest || strings.HasPrefix(rest, longRestStopped):
		return "Your lineage cantrip changes only when you finish a Long Rest."
	case sheet.species == nil || sheet.species.Lineage != "high-elf":
		return "Only a High Elf changes its lineage cantrip."
	case !slices.ContainsFunc(sheet.LineageCantrips, func(o CreationOption) bool { return o.ID == cantrip }):
		return "Choose a Wizard cantrip you don't already know and that Edda can cast for you."
	}
	return ""
}

// applyRestCantrip replaces the High Elf's lineage cantrip as a Long Rest
// finishes and notes it on the receipt.
func applyRestCantrip(b *Build, sheet *CharacterSheet, cantrip string, r *EffectReceipt) error {
	if cantrip == "" {
		return nil
	}
	next := *b.Species
	before := lineageCantrip(next)
	if next.Cantrip = cantrip; cantrip == PrestidigitationSpell {
		next.Cantrip = ""
	}
	if err := next.validate(hitDiceLevel(sheet)); err != nil {
		return err
	}
	b.Species = &next
	r.Reason += fmt.Sprintf(" Your High Elf cantrip %s is replaced by %s.", LineageCantripName(before), LineageCantripName(cantrip))
	r.SourceIDs = append(r.SourceIDs, next.source())
	return nil
}

// lineageCantrip is the cantrip a High Elf has from its lineage now.
func lineageCantrip(r SpeciesRecord) string {
	if r.Cantrip != "" {
		return r.Cantrip
	}
	return PrestidigitationSpell
}

// LineageCantripName is the name of a cantrip the High Elf can change to.
func LineageCantripName(id string) string {
	if s, ok := WizardListSpell(id); ok {
		return s.Name
	}
	return id
}

// lineageCantrips are the Wizard cantrips a High Elf can change its own to:
// those Edda casts for its class that it doesn't have already.
func lineageCantrips(sheet *CharacterSheet, stats []byte, level int) []CreationOption {
	var saved struct {
		Build Build `json:"srd521"`
	}
	lists, err := magicInitiateSpells()
	if err != nil || json.Unmarshal(stats, &saved) != nil || sheet.Spellcasting == nil {
		return nil
	}
	var out []CreationOption
	for _, s := range lists["wizard"]["0"] {
		known := slices.ContainsFunc(sheet.Spellcasting.Spells, func(k Spell) bool { return k.ID == s.ID && (k.Known || k.Prepared) })
		if !known && initiateUncastable(&saved.Build, level, s.ID) == "" {
			out = append(out, CreationOption{ID: s.ID, Name: s.Name})
		}
	}
	return out
}
