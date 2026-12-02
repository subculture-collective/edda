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
