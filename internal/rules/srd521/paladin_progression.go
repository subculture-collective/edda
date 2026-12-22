package srd521

import (
	"fmt"
	"slices"
)

// The Paladin class table (SRD 5.2.1 PDF pp. 53-57; adapted, see Attribution)
// on the isolated class feature Paladin: the rows each level adds, the spells
// that are always prepared, Paladin's Smite and the level the oath's spells are
// gained at.
const (
	FeaturePaladinsSmite = "paladins-smite"
	FeatureFaithfulSteed = "faithful-steed"
	FeaturePaladinOath   = "paladin-subclass"

	// ResourcePaladinsSmite is the one slot-free Divine Smite of Paladin's
	// Smite and ResourceFaithfulSteed the one slot-free Find Steed of Faithful
	// Steed. A Long Rest restores each.
	ResourcePaladinsSmite = "paladins-smite-free-cast"
	ResourceFaithfulSteed = "faithful-steed-free-cast"

	// CohortPaladinSmite casts Divine Smite at level 1 with no spell slot.
	CohortPaladinSmite = "paladins-smite"

	ShieldOfFaithSpell = "shield-of-faith"

	PaladinsSmiteLevel = 2
	PaladinOathLevel   = 3
	FaithfulSteedLevel = 5
	// SmiteOfProtectionLevel is the Paladin level of the Oath of Devotion's
	// Smite of Protection.
	SmiteOfProtectionLevel = 15

	FeatureSmiteOfProtection = "smite-of-protection"
	SmiteOfProtectionSource  = subclassCatalogue + "feature/paladin/oath-of-devotion/smite-of-protection"

	paladinsSmiteSource = prefix + "paladin/paladins-smite"
	faithfulSteedSource = prefix + "paladin/faithful-steed"
)

// devotionSpells are the Oath of Devotion Spells table (PDF p. 56). Guardian of
// Faith is named here and becomes castable once the spell cohort holds it.
var devotionSpells = []struct {
	level  int
	spells []string
}{
	{3, []string{ProtectionFromEvilAndGoodSpell, ShieldOfFaithSpell}},
	{5, []string{AidSpell, ZoneOfTruthSpell}},
	{9, []string{BeaconOfHopeSpell, DispelMagicLow}},
	{13, []string{FreedomOfMovementSpell, "guardian-of-faith"}},
	{17, []string{CommuneSpell, FlameStrikeSpell}},
}

// DevotionSpells is every Oath of Devotion spell of a Paladin level.
func DevotionSpells(level int) []string {
	var out []string
	for _, row := range devotionSpells {
		if level >= row.level {
			out = append(out, row.spells...)
		}
	}
	return out
}

// paladinAlwaysPrepared are the spells the class and the oath keep prepared.
// They don't count against the Prepared Spells column. Find Steed is named here
// and becomes castable once the spell cohort holds it.
func paladinAlwaysPrepared(b *Build, level int) []string {
	if b == nil || b.Features == nil || b.Class != "paladin" {
		return nil
	}
	var out []string
	if level >= PaladinsSmiteLevel {
		out = append(out, DivineSmiteSpell)
	}
	if level >= FaithfulSteedLevel {
		out = append(out, "find-steed")
	}
	if b.Features.Subclass == OathOfDevotion && level >= PaladinOathLevel {
		out = append(out, DevotionSpells(level)...)
	}
	return out
}

// paladinDispel reports the Paladin that may cast Dispel Magic: the level 13
// fixture that prepared it, or an Oath of Devotion Paladin that always has it.
func paladinDispel(b *Build, level int) bool {
	return level == 13 || slices.Contains(paladinAlwaysPrepared(b, level), DispelMagicLow)
}

// paladinRows adds the class table's rows that no other projection lists.
func paladinRows(add func(min int, id, label, source string)) {
	add(PaladinsSmiteLevel, FeaturePaladinsSmite, "Paladin's Smite (Divine Smite is always prepared; one cast without a slot each Long Rest)", paladinsSmiteSource)
	add(PaladinOathLevel, FeaturePaladinOath, "Paladin subclass (Oath of Devotion)", prefix+"paladin/paladin-subclass")
	add(FaithfulSteedLevel, FeatureFaithfulSteed, "Faithful Steed (Find Steed is always prepared; one cast without a slot each Long Rest; Find Steed is not playable yet)", faithfulSteedSource)
	add(AbjureFoesLevel, "abjure-foes", "Abjure Foes (a Channel Divinity effect)", abjureFoesSource)
	for _, level := range []int{4, 8, 12, 16} {
		add(level, fmt.Sprintf("ability-score-improvement-%d", level), fmt.Sprintf("Ability Score Improvement or qualified feat (Paladin %d)", level), subclassCatalogue+"feature/paladin/ability-score-improvement")
	}
	add(19, "epic-boon", "Epic Boon or qualified feat", subclassCatalogue+"feature/paladin/epic-boon")
}

// projectPaladinOathChoice offers the class feature Paladin its subclass from
// level 3, until one is saved.
func projectPaladinOathChoice(sheet *CharacterSheet, class string, level int, f *FeatureFixture) {
	if class == "paladin" && level >= PaladinOathLevel && f.Subclass == "" {
		sheet.CreationChoices = append(sheet.CreationChoices, CreationChoice{Kind: ChooseSubclass, EntryID: OathOfDevotion, Label: "Oath of Devotion"})
	}
}

// PaladinSmiteReason names why the Paladin of class level can't cast spell with
// its slot-free Paladin's Smite at slot, or "".
func PaladinSmiteReason(b *Build, level int, spell CohortSpell, slot int) string {
	switch {
	case !isPaladinCaster(b) || level < PaladinsSmiteLevel:
		return "Paladin's Smite needs Paladin level 2."
	case spell.ID != DivineSmiteSpell:
		return "Paladin's Smite casts only Divine Smite without a slot."
	case slot != spell.Level:
		return fmt.Sprintf("Paladin's Smite casts %s at level %d only; cast it at a higher level with a slot instead.", spell.Label, spell.Level)
	case b.Features.PaladinSmiteSpent > 0:
		return "You have used Paladin's Smite since your last Long Rest."
	}
	return ""
}
