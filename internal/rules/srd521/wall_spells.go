package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// The wall spells shut creatures in or off: Wall of Force, Forcecage, Wall of
// Stone, Wall of Ice and Resilient Sphere (SRD 5.2.1 PDF pp. 134, 158, 172 and 173;
// adapted, see Attribution). Prismatic Wall is in prismatic_wall.go. The caster says whom the wall keeps apart from
// everybody else, and the storyteller whether it can.
const (
	WallOfForceSpell = "wall-of-force"
	ForcecageSpell   = "forcecage"
	WallOfStoneSpell = "wall-of-stone"
	WallOfIceSpell   = "wall-of-ice"

	ForcecageDustMinGP = 1500

	// The shapes of Wall of Force and Wall of Ice.
	WallDome = "dome"
	WallFlat = "flat"
	// The two prisons of Forcecage.
	CageBars = "cage"
	CageBox  = "box"
	// The two thicknesses of Wall of Stone.
	StoneThick = "thick"
	StoneThin  = "thin"

	// StoryRoll rolls the Resilient Sphere that its caster is inside.
	StoryRoll = "roll-sphere"
)

var wallSpells = []StorySpell{
	{CohortSpell: CohortSpell{ID: WallOfForceSpell, Label: "Wall of Force", Level: 5, Casting: CastingAction, Concentration: 600, RangeFeet: 120, Somatic: true, MaterialText: "a shard of glass"}, Wall: true,
		Asks: "Where the wall stands and how it runs"},
	{CohortSpell: CohortSpell{ID: ForcecageSpell, Label: "Forcecage", Level: 7, Casting: CastingAction, Concentration: storyHour, RangeFeet: 100, Somatic: true, MaterialText: "ruby dust worth 1,500+ GP, consumed", Costly: true}, Wall: true,
		Asks: "Where the prison stands"},
	{CohortSpell: CohortSpell{ID: WallOfStoneSpell, Label: "Wall of Stone", Level: 5, Casting: CastingAction, Concentration: 600, RangeFeet: 120, Somatic: true, MaterialText: "a cube of granite"}, Wall: true,
		Asks: "Where the wall stands, its shape, and the stone it joins"},
	{CohortSpell: CohortSpell{ID: WallOfIceSpell, Label: "Wall of Ice", Level: 6, Casting: CastingAction, Concentration: 600, RangeFeet: 120, Somatic: true, MaterialText: "a piece of quartz"}, Wall: true,
		Asks: "Where the wall stands and how it runs"},
	{CohortSpell: CohortSpell{ID: PrismaticWallSpell, Label: "Prismatic Wall", Level: 9, Casting: CastingAction, RangeFeet: 60, Somatic: true}, Seconds: 600, Wall: true,
		Asks: "Where the wall stands and how it runs"},
}

const sphereEffect = "A shimmering sphere encloses one creature or object. Nothing passes through it, in or out: no object, no energy and no other spell's effect, though a creature inside can breathe. Nothing outside can damage what is inside, and a creature inside can't damage anything outside. The sphere weighs nothing. The creature inside can take an action to roll it at up to half its Speed, and others can pick it up and carry it. Disintegrate destroys it and harms nothing inside."

// sphereWall is Resilient Sphere as a lasting spell. Its casting has targets and a
// saving throw, so the cohort path resolves it.
func sphereWall() (StorySpell, bool) {
	spell, ok := CohortSpellByID(ResilientSphereSpell)
	return StorySpell{CohortSpell: spell, Wall: true, Effect: sphereEffect}, ok
}

// forceSphere is the sphere that a Bead of Force leaves around whoever it caught.
func forceSphere() (StorySpell, bool) {
	return StorySpell{CohortSpell: CohortSpell{ID: beadBursts, Label: "Sphere of Force", Casting: CastingAction, RangeFeet: 60}, Seconds: 60, Wall: true,
		Effect: "A sphere of transparent force holds whoever it caught. Only breathable air passes through it: no attack and no other effect does. A creature inside can take the Utilize action to push against its wall and move it up to half the creature's Speed. Others can pick the sphere up: it weighs 1 pound, whatever is inside."}, true
}

// wallChoices are the ways to cast a wall.
func wallChoices(id string) []SpellChoice {
	switch id {
	case WallOfForceSpell, WallOfIceSpell:
		return []SpellChoice{{ID: WallDome, Label: "A dome or globe, with a radius of up to 10 feet"}, {ID: WallFlat, Label: "A flat wall of ten 10-foot panels"}}
	case ForcecageSpell:
		return []SpellChoice{{ID: CageBars, Label: "A cage of bars, up to 20 feet on a side"}, {ID: CageBox, Label: "A solid box, up to 10 feet on a side"}}
	case WallOfStoneSpell:
		return []SpellChoice{{ID: StoneThick, Label: "Ten panels of 10 by 10 feet, 6 inches thick"}, {ID: StoneThin, Label: "Ten panels of 10 by 20 feet, 3 inches thick"}}
	case PrismaticWallSpell:
		return []SpellChoice{{ID: WallFlat, Label: "A flat wall, up to 90 feet long and 30 feet high"}, {ID: WallGlobe, Label: "A globe, up to 30 feet across"}}
	}
	return nil
}

// WallFacts are what the wall of a spell is, in a fight and outside one.
type WallFacts struct {
	// Around closes around whom it shuts in. Any other wall stands between them and
	// everybody else.
	Around bool
	// Bars let attacks at range and spells through, and keep the creatures apart.
	Bars bool
	// Rolls marks the sphere, which moves with the creature inside it.
	Rolls bool
	// Opaque hides what is behind the wall.
	Opaque bool
	// Room is how many feet a creature shut in can move across it.
	Room int
	// AC and HP are one section's. A wall without Hit Points can't be damaged.
	AC, HP int
	// Immune are the damage types that do nothing to it, and Vulnerable the one that
	// does double.
	Immune     []string
	Vulnerable string
	// Force marks a creation of magical force, which Disintegrate can target, and Lasts
	// a wall that Dispel Magic can't end.
	Force, Lasts bool
	// Huge says that Disintegrate destroys only a 10-foot Cube of it.
	Huge bool
	// Layered marks a Prismatic Wall. A creature can go through it, and pays for it.
	Layered bool
	// Stays leaves the wall standing for good once its caster has concentrated on it
	// for the whole duration.
	Stays bool
}

// WallByID returns what the wall that a spell makes with choice is.
func WallByID(spell, choice string) (WallFacts, bool) {
	var w WallFacts
	switch spell {
	case ResilientSphereSpell, beadBursts:
		return WallFacts{Around: true, Rolls: true, Force: true}, true
	case WallOfForceSpell:
		w = WallFacts{Around: choice == WallDome, Room: 20, Force: true, Lasts: true}
	case ForcecageSpell:
		w = WallFacts{Around: true, Bars: choice == CageBars, Room: 10, Force: true, Lasts: true}
		if w.Bars {
			w.Room, w.Huge = 20, true
		}
	case WallOfStoneSpell:
		w = WallFacts{Opaque: true, Huge: true, Room: 20, AC: 15, HP: 180, Immune: []string{"poison", "psychic"}, Stays: true}
		if choice == StoneThin {
			w.HP = 90
		}
	case WallOfIceSpell:
		w = WallFacts{Around: choice == WallDome, Opaque: true, Room: 20, AC: 12, HP: 30, Immune: []string{"cold", "poison", "psychic"}, Vulnerable: "fire"}
	case PrismaticWallSpell:
		w = WallFacts{Around: choice == WallGlobe, Opaque: true, Layered: true, Room: 30, AC: 10}
	}
	return w, slices.ContainsFunc(wallChoices(spell), func(c SpellChoice) bool { return c.ID == choice })
}

// Takes is how much damage a section takes from amount of damage of a type.
func (w WallFacts) Takes(amount int, damage string) int {
	switch damage = strings.ToLower(damage); {
	case w.HP == 0 || slices.Contains(w.Immune, damage):
		return 0
	case damage == w.Vulnerable:
		return 2 * amount
	}
	return amount
}

// MakesWall reports a spell that leaves a wall: the wall spells and Resilient
// Sphere.
func MakesWall(id string) bool {
	return id == ResilientSphereSpell || id == beadBursts || slices.ContainsFunc(wallSpells, func(s StorySpell) bool { return s.ID == id })
}

// WallCheck is the question that decides a casting of a wall with choice.
func (s StorySpell) WallCheck(choice string) string {
	switch s.ID {
	case ForcecageSpell:
		if choice == CageBox {
			return "Is that place within 100 feet, and does a box of at most 10 feet on a side hold each of those creatures completely? A creature that is only partly inside or too large is pushed out of it instead."
		}
		return "Is that place within 100 feet, and does a cage of at most 20 feet on a side hold each of those creatures completely? A creature that is only partly inside or too large is pushed out of it instead."
	case WallOfStoneSpell:
		return "Is that place within 120 feet, and does the wall join existing stone that holds it up? Do ten panels, each touching another, reach so far that the creatures named have no other way around them? A span of more than 20 feet needs supports, which halve the size of each panel."
	case PrismaticWallSpell:
		where := "Is the middle of the wall within 60 feet, and is the wall in no creature's space? If it is, the spell ends at once without effect."
		if choice == WallGlobe {
			return where + " Does a globe of up to 30 feet across hold the creatures named, and nobody else?"
		}
		return where + " Does a flat wall of up to 90 feet leave the creatures named no way around it?"
	}
	where := "Is that place within 120 feet?"
	if s.ID == WallOfIceSpell {
		where = "Is that place on a solid surface within 120 feet?"
	}
	if choice == WallDome {
		where += " Does a dome or globe with a radius of up to 10 feet hold the creatures named, and nobody else?"
	} else {
		where += " Does a flat wall of ten 10-foot panels, each touching another, leave the creatures named no way around it?"
	}
	if s.ID == WallOfIceSpell {
		where += " Does it cut through the spaces of the creatures named for that?"
	}
	return where
}

// wallEffect is what a casting of a wall with choice at slot does.
func wallEffect(id, choice string, slot int) string {
	switch id {
	case WallOfForceSpell:
		shape := "a dome or globe with a radius of up to 10 feet, or a flat wall of ten 10-foot panels"
		switch choice {
		case WallDome:
			shape = "a dome or globe with a radius of up to 10 feet"
		case WallFlat:
			shape = "a flat wall of ten 10-foot panels, at any angle"
		}
		return "An Invisible wall of force, 1/4 inch thick, springs up: " + shape + ". Nothing physical passes through it. It takes no damage, and Dispel Magic can't end it, but Disintegrate destroys it. It reaches into the Ethereal Plane too. A creature whose space it cuts through is pushed to the side that the caster chooses."
	case ForcecageSpell:
		shape := "An immobile, Invisible prison of magical force springs up: a cage of bars up to 20 feet on a side, or a solid box up to 10 feet on a side."
		switch choice {
		case CageBars:
			shape = "An immobile, Invisible cage of magical force springs up, up to 20 feet on a side. Its bars are half an inch thick and half an inch apart."
		case CageBox:
			shape = "An immobile, Invisible box of magical force springs up, up to 10 feet on a side. No matter passes through it, and no spell can be cast into or out of it."
		}
		return shape + " Any creature completely inside is trapped and can't leave by nonmagical means. One that is only partly inside, or too large, is pushed out. A creature that uses teleportation or interplanar travel to leave makes a Charisma saving throw first. On a failure it stays, and the spell or effect is wasted. The prison reaches into the Ethereal Plane too, and Dispel Magic can't end it."
	case PrismaticWallSpell:
		return prismaticEffect(choice)
	case WallOfStoneSpell:
		panel := "ten panels of 10 by 10 feet and 6 inches, or of 10 by 20 feet and 3 inches"
		if w, ok := WallByID(id, choice); ok {
			panel = map[string]string{StoneThick: "ten panels of 10 by 10 feet, 6 inches thick", StoneThin: "ten panels of 10 by 20 feet, 3 inches thick"}[choice]
			panel += fmt.Sprintf(". Each has AC 15 and %d Hit Points, and Immunity to Poison and Psychic damage. One at 0 Hit Points is destroyed, and the panels it holds up can fall with it", w.HP)
		}
		return "A nonmagical wall of solid stone springs up, in any shape: " + panel + ". It joins existing stone, which has to hold it up. A creature that it would surround on all sides makes a Dexterity saving throw. On a success it uses its Reaction to get out, up to its Speed. If the caster concentrates on the spell for its whole duration, the wall stays for good, and nothing can dispel it. Otherwise it disappears when the spell ends."
	case WallOfIceSpell:
		shape := "a dome or globe with a radius of up to 10 feet, or a flat wall of ten 10-foot panels"
		switch choice {
		case WallDome:
			shape = "a dome or globe with a radius of up to 10 feet"
		case WallFlat:
			shape = "a flat wall of ten 10-foot panels"
		}
		first, air := WallCuts(slot), FrigidAir(slot)
		return fmt.Sprintf("A wall of ice, 1 foot thick, rises on a solid surface: %s. A creature whose space it cuts through is pushed to the side that the caster chooses and makes a Dexterity saving throw. It takes %dd6 Cold damage, or half as much on a success. Each 10-foot section has AC 12 and 30 Hit Points, Immunity to Cold, Poison and Psychic damage, and Vulnerability to Fire damage. One at 0 Hit Points is destroyed and leaves frigid air. A creature that goes through that air for the first time on a turn makes a Constitution saving throw and takes %dd6 Cold damage, or half as much on a success.", shape, first.Damage[0].Count, air.Damage[0].Count)
	}
	return ""
}

// WallCuts is what a Wall of Ice cast at slot does to a creature whose space it
// cuts through.
func WallCuts(slot int) WardStrike {
	return WardStrike{Name: "the Wall of Ice", Source: WallOfIceSpell, Ability: "dexterity", Damage: []DamageDice{{"cold", 10 + 2*max(0, slot-6), 6}}, Half: true}
}

// FrigidAir is what the air where a section of a Wall of Ice stood does to a
// creature that goes through it.
func FrigidAir(slot int) WardStrike {
	return WardStrike{Name: "the frigid air", Source: WallOfIceSpell, Ability: "constitution", Damage: []DamageDice{{"cold", 5 + max(0, slot-6), 6}}, Half: true}
}

// DamageTypeIDs are the damage types of the SRD, in order.
func DamageTypeIDs() []string {
	i := slices.Index(resilienceTypes, "lightning")
	return slices.Insert(slices.Clone(resilienceTypes), i, "force")
}
