package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// Circle of the Land (SRD 5.2.1 PDF p. 46; adapted, see Attribution) on the
// isolated Druid fixture. A Druid of level 3 or more that has the Circle of
// the Land chooses its current land as a Long Rest finishes (arid, polar,
// temperate or tropical). The chosen land's table gives spells at the Druid
// level and below, cumulative within that table only. They are always
// prepared and outside the prepared count, but they are Druid spells. A new
// land replaces the old one's spells; the spells the Druid prepared itself are
// not touched. The table lists spells; it casts nothing, and each spell's own
// effect is separate work. The chosen land is the Druid's choice, never the
// map's biome.
const (
	CircleOfTheLand = "circle-of-the-land"

	circleLandSource = prefix + "druid/circle-of-the-land/circle-of-the-land-spells"
)

// circleSpell is one row of a land's spell table.
type circleSpell struct {
	Level int
	Spell string
}

var circleLands = []string{"arid", "polar", "temperate", "tropical"}

var circleLandSpells = map[string][]circleSpell{
	"arid":      {{3, "blur"}, {3, "burning-hands"}, {3, "fire-bolt"}, {5, "fireball"}, {7, "blight"}, {9, "wall-of-stone"}},
	"polar":     {{3, "fog-cloud"}, {3, "hold-person"}, {3, "ray-of-frost"}, {5, "sleet-storm"}, {7, "ice-storm"}, {9, "cone-of-cold"}},
	"temperate": {{3, "misty-step"}, {3, "shocking-grasp"}, {3, "sleep"}, {5, "lightning-bolt"}, {7, "freedom-of-movement"}, {9, "tree-stride"}},
	"tropical":  {{3, "acid-splash"}, {3, "ray-of-sickness"}, {3, "web"}, {5, "stinking-cloud"}, {7, "polymorph"}, {9, "insect-plague"}},
}

// CircleLands lists the four lands.
func CircleLands() []string { return slices.Clone(circleLands) }

// CircleLandSpells returns the spells the land's table gives a Druid of
// level: the rows at that level and below, in table order. An unknown land
// gives none.
func CircleLandSpells(land string, level int) []string {
	var out []string
	for _, row := range circleLandSpells[land] {
		if row.Level <= level {
			out = append(out, row.Spell)
		}
	}
	return out
}

// validateCircleLand checks a saved land: it needs the Circle of the Land at
// level 3 or more and one of the four names.
func validateCircleLand(class string, level int, f *FeatureFixture) error {
	if f.Land == "" {
		return nil
	}
	if class != "druid" || f.Subclass != CircleOfTheLand || level < subclassLevel || !slices.Contains(circleLands, f.Land) {
		return fmt.Errorf("invalid Circle of the Land")
	}
	return nil
}

// projectCircleLand lists the chosen land and its spells as read-only
// capabilities.
func projectCircleLand(sheet *CharacterSheet, level int, f *FeatureFixture) {
	if f.Land == "" {
		return
	}
	spells := CircleLandSpells(f.Land, level)
	names := make([]string, len(spells))
	for i, id := range spells {
		names[i] = spellTitle(id)
	}
	sheet.Capabilities = append(sheet.Capabilities, Capability{"circle-land", fmt.Sprintf("Circle of the Land: %s land (always prepared Druid spells outside the prepared count: %s; casting is not played here)", f.Land, strings.Join(names, ", ")), circleLandSource, false})
	for _, id := range spells {
		sheet.Capabilities = append(sheet.Capabilities, Capability{"circle-spell:" + id, "Circle of the Land spell: " + spellTitle(id), prefix + "spells/" + id, false})
	}
}

// spellTitle is a spell slug as a name: "fire-bolt" is "Fire Bolt".
func spellTitle(id string) string {
	words := strings.Split(id, "-")
	for i, w := range words {
		words[i] = strings.ToUpper(w[:1]) + w[1:]
	}
	return strings.Join(words, " ")
}

// SelectLand records the land chosen as a Long Rest finishes. It replaces any
// earlier land.
func SelectLand(b *Build, level int, land string) error {
	if b == nil || b.Features == nil || b.Class != "druid" || b.Features.Subclass != CircleOfTheLand || level < subclassLevel {
		return fmt.Errorf("only a Druid of the Circle of the Land of level %d or more chooses a land", subclassLevel)
	}
	if !slices.Contains(circleLands, land) {
		return fmt.Errorf("the land is arid, polar, temperate or tropical")
	}
	b.Features.Land = land
	return nil
}

// ReplaceKnownForm replaces one known Wild Shape form with another as a Long
// Rest finishes (PDF p. 42). The new form must be a qualified Beast the
// Druid's level allows and not already known. A form in force that is the
// replaced one ends.
func ReplaceKnownForm(b *Build, level int, drop, add string) error {
	if b == nil || b.Features == nil || b.Class != "druid" || level < 2 {
		return fmt.Errorf("only a Druid of level 2 or more replaces a known Wild Shape form")
	}
	f := b.Features
	i := slices.Index(f.KnownForms, drop)
	switch {
	case i < 0:
		return fmt.Errorf("you don't know the form %s", drop)
	case slices.Contains(f.KnownForms, add):
		return fmt.Errorf("you already know the form %s", add)
	}
	if reason := wildShapeEligible(add, level); reason != "" {
		return fmt.Errorf("%s", reason)
	}
	if _, _, err := WildShapeRecord(add); err != nil {
		return err
	}
	f.KnownForms[i] = add
	if f.WildShape != nil && f.WildShape.Form == drop {
		f.WildShape = nil
	}
	return nil
}

// Nature's Ward (SRD 5.2.1 PDF p. 46; adapted, see Attribution): a Circle of
// the Land Druid of level 10 or more is immune to the Poisoned condition and
// has Resistance to the damage type its current land names: Fire for arid,
// Cold for polar, Lightning for temperate and Poison for tropical. The
// condition immunity and the damage Resistance are separate: no other
// condition is cleared, no other damage type resisted, and without a chosen
// land the Druid is immune to Poisoned and resists nothing.
const (
	FeatureNaturesWard = "natures-ward"
	NaturesWardLevel   = 10

	naturesWardSource = prefix + "druid/circle-of-the-land/natures-ward"
)

var naturesWardResistance = map[string]string{"arid": "fire", "polar": "cold", "temperate": "lightning", "tropical": "poison"}

// NaturesWardResistance is the damage type the land's Resistance covers, or ""
// for an unknown land.
func NaturesWardResistance(land string) string { return naturesWardResistance[land] }

// projectNaturesWard gives the level 10 Circle Druid its capability row and,
// with a chosen land, the land's Resistance.
func projectNaturesWard(sheet *CharacterSheet, level int, f *FeatureFixture) {
	if f.Subclass != CircleOfTheLand || level < NaturesWardLevel {
		return
	}
	label := "Nature's Ward (immune to the Poisoned condition; choose a land for its damage Resistance)"
	if damage := NaturesWardResistance(f.Land); damage != "" {
		label = fmt.Sprintf("Nature's Ward (immune to the Poisoned condition; Resistance to %s damage from the %s land)", damage, f.Land)
		sheet.Resistances = append(sheet.Resistances, ResistanceSource{ID: "natures-ward-" + damage, DamageType: damage, Name: "Nature's Ward", Origin: naturesWardSource, Ends: "when you finish a Long Rest and choose another land"})
	}
	sheet.Capabilities = append(sheet.Capabilities, Capability{FeatureNaturesWard, label, naturesWardSource, true})
}

// Natural Recovery's free cast (SRD 5.2.1 PDF p. 46; adapted, see
// Attribution): from level 6 a Circle of the Land Druid casts one of its
// prepared Circle spells of level 1 or higher without a spell slot, once
// until it finishes a Long Rest. The spell is cast at its own level with its
// own action, components and targets; a cantrip, a spell the Druid prepared
// itself and an upcast are not part of it. It is apart from the Short Rest
// slot recovery and shares no use with it.
const (
	NaturalRecoveryLevel    = 6
	ResourceNaturalRecovery = "natural-recovery-cast"

	naturalRecoverySource = prefix + "druid/circle-of-the-land/natural-recovery"
)

// NaturalRecoveryCastReason names why the caster can't cast spell through
// Natural Recovery at slot now, or "". level is the Druid level.
func NaturalRecoveryCastReason(b *Build, level int, spell CohortSpell, slot int) string {
	switch {
	case !isDruidCaster(b) || b.Features.Subclass != CircleOfTheLand || level < NaturalRecoveryLevel:
		return "Natural Recovery needs a Circle of the Land Druid of level 6 or higher."
	case !naturalRecoverySpell(b, level, spell):
		return spell.Label + " is not one of your prepared Circle spells of level 1 or higher."
	case slot != spell.Level:
		return fmt.Sprintf("Natural Recovery casts %s at level %d only; cast it at a higher level with a slot instead.", spell.Label, spell.Level)
	case b.Features.NaturalRecoverySpent > 0:
		return "You have cast a Circle spell without a slot since your last Long Rest."
	}
	return ""
}

// naturalRecoverySpell reports a Circle spell Natural Recovery can cast: one
// of the land's spells at this level, of level 1 or higher.
func naturalRecoverySpell(b *Build, level int, spell CohortSpell) bool {
	return isDruidCaster(b) && b.Features.Subclass == CircleOfTheLand && level >= NaturalRecoveryLevel && spell.Level >= 1 && slices.Contains(druidAlwaysPrepared(b, level), spell.ID)
}
