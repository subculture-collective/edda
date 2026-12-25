package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// Shapechange and Animal Shapes give creatures other shapes for as long as they last
// (SRD 5.2.1 PDF pp. 161 and 107; adapted, see Attribution). A shape is the marker that
// Polymorph saves (Polymorphed), and a later Magic action gives another one. Which
// shape each creature takes is asked in the scene's form.
const (
	ShapechangeSpell  = "shapechange"
	AnimalShapesSpell = "animal-shapes"

	// StoryShift is the Magic action that gives the creatures of a live spell other
	// shapes.
	StoryShift = "change-shape"

	JadeCircletID    = "jade-circlet"
	JadeCircletMinGP = 1500

	// AnimalShapesCR is the highest Challenge Rating of an Animal Shapes form.
	AnimalShapesCR = "4"
)

var shapeSpells = []StorySpell{
	{CohortSpell: CohortSpell{ID: ShapechangeSpell, Label: "Shapechange", Level: 9, Casting: CastingAction, Concentration: storyHour, Somatic: true, MaterialText: "a jade circlet worth 1,500+ GP", Costly: true}, Once: true, Shape: true,
		Asks:   "The creature you become, and whether your gear falls or changes with you",
		Effect: "The caster has the shape and the statistics of another creature, and can take another shape with a Magic action. They keep their creature type, Intelligence, Wisdom, Charisma, Hit Points, proficiencies and speech, and go on casting spells. The new shape can have a Challenge Rating up to the caster's level, but it can't be a Construct or an Undead, and the caster must have seen that sort of creature before."},
	{CohortSpell: CohortSpell{ID: AnimalShapesSpell, Label: "Animal Shapes", Level: 8, Casting: CastingAction, RangeFeet: 30, Somatic: true}, Seconds: storyDay, Once: true, Shape: true,
		Asks:   "Which willing creatures become which Beasts",
		Effect: "Willing creatures have the shapes and the statistics of Beasts, Large or smaller and of Challenge Rating 4 or lower, and the caster can give them others with a Magic action. They keep their creature type, Intelligence, Wisdom, Charisma, Hit Points and speech, but can't cast spells, and their gear melds into the Beast. Each of them can end the shape on itself with a Bonus Action."},
	{CohortSpell: CohortSpell{ID: TruePolymorphSpell, Label: "True Polymorph", Level: 9, Casting: CastingAction, Concentration: storyHour, RangeFeet: 30, Somatic: true, MaterialText: "a drop of mercury, gum arabic and a wisp of smoke"}, Once: true, Shape: true,
		Asks: "What becomes what"},
}

// GivesShape reports a story spell that gives creatures other shapes.
func GivesShape(spell string) bool {
	return spell == ShapechangeSpell || spell == AnimalShapesSpell || spell == TruePolymorphSpell
}

// ShapeReason names why a caster of this level can't give the shape with the spell, or "".
func ShapeReason(spell string, f CreatureForm, level int) string {
	m := f.Monster
	rating, _ := challengeEighths(m.CR)
	most, _ := challengeEighths(AnimalShapesCR)
	switch {
	case m.SwarmOf != "":
		return m.Name + " is many creatures, so it is no shape for one."
	case spell == ShapechangeSpell && (m.Type == "construct" || m.Type == "undead"):
		return fmt.Sprintf("%s is %s, and Shapechange can't give that shape.", m.Name, map[string]string{"construct": "a Construct", "undead": "an Undead"}[m.Type])
	case spell == ShapechangeSpell && rating > 8*level:
		return fmt.Sprintf("%s has Challenge Rating %s, and yours can be %d at most.", m.Name, m.CR, level)
	case spell == AnimalShapesSpell && m.Type != "beast":
		return m.Name + " is no Beast, and Animal Shapes gives only the shapes of Beasts."
	case spell == AnimalShapesSpell && slices.Index(creatureSizes, m.Sizes[0]) > slices.Index(creatureSizes, "large"):
		return m.Name + " is larger than Large, which is the most that Animal Shapes gives."
	case spell == AnimalShapesSpell && rating > most:
		return fmt.Sprintf("%s has Challenge Rating %s, and Animal Shapes gives %s at most.", m.Name, m.CR, AnimalShapesCR)
	}
	return ""
}

// ShapeNamed is the shape with this name or slug that a caster of this level can give
// with the spell, or an error for the player.
func ShapeNamed(spell, name string, level int) (CreatureForm, error) {
	b, err := StatBlockNamed(strings.TrimSpace(name))
	if err != nil {
		return CreatureForm{}, err
	}
	f, err := ShapeFormRecord(b.Slug)
	if err != nil {
		return CreatureForm{}, err
	}
	if reason := ShapeReason(spell, f, level); reason != "" {
		return CreatureForm{}, fmt.Errorf("%s", reason)
	}
	return f, nil
}

// ShapeNames are the shapes that a caster of this level can give with the spell, by
// name.
func ShapeNames(spell string, level int) []string {
	return shapeNames(func(f CreatureForm) bool { return ShapeReason(spell, f, level) == "" })
}

// shapeNames are the names of the shapes that fit.
func shapeNames(fits func(CreatureForm) bool) []string {
	blocks, err := StatBlocks()
	if err != nil {
		return nil
	}
	var out []string
	for _, b := range blocks {
		if f, err := ShapeFormRecord(b.Slug); err == nil && fits(f) {
			out = append(out, f.Monster.Name)
		}
	}
	slices.Sort(out)
	return out
}

// shapeUses are the later uses of a live shape spell.
func shapeUses(id string) []SpellChoice {
	label := "Take another shape (Magic action)"
	if id == AnimalShapesSpell {
		label = "Transform the creatures again (Magic action)"
	}
	return []SpellChoice{{ID: StoryShift, Label: label, Slotless: true}}
}
