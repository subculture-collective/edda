package srd521

import "slices"

// Areas that force no save as they appear (SRD 5.2.1 PDF pp. 117-119 and 122;
// adapted, see Attribution): a spectral pack (conjure_animals.go), a spirit that
// seizes whoever comes near it, and a bead that explodes when its spell ends.
const (
	// ConjureElementalSpell is a level 5 Action, range 60 feet, Concentration up
	// to 10 minutes. Its Large spirit fills a space 10 feet across.
	ConjureElementalSpell = "conjure-elemental"
	// ElementalReach is how near a creature starts its turn to risk the spirit.
	ElementalReach = 5
	// ElementalSource is the trusted source of the spirit's Restrained instance.
	ElementalSource = prefix + "spells/" + ConjureElementalSpell

	elementalSpace  = 10
	elementalDice   = 8
	elementalRepeat = 4

	// DelayedBlastSpell is a level 7 Action, range 150 feet, Concentration up to
	// 1 minute.
	DelayedBlastSpell = "delayed-blast-fireball"
	// BeadExplode ends the spell, which makes the bead explode, and BeadTouch
	// plays a creature that touches it.
	BeadExplode = "detonate"
	BeadTouch   = "touch-bead"
	// BeadThrowFeet is how far a creature can throw the bead.
	BeadThrowFeet = 40
	// BeadExplodes and BeadIgnites are the AreaSaveReceipt triggers of a bead whose
	// spell ended in a fight: a creature it hurts, and an object it sets burning.
	BeadExplodes = "explodes"
	BeadIgnites  = "ignites"

	beadSeconds = 60
)

// waitingSpells are the spells of this file, and Conjure Animals.
var waitingSpells = []CohortSpell{
	{ID: ConjureAnimalsSpell, Label: "Conjure Animals", Level: 3, Casting: CastingAction, Concentration: 600, RangeFeet: 60, Somatic: true},
	{ID: ConjureElementalSpell, Label: "Conjure Elemental", Level: 5, Casting: CastingAction, Concentration: 600, RangeFeet: 60, Somatic: true},
	{ID: DelayedBlastSpell, Label: "Delayed Blast Fireball", Level: 7, Casting: CastingAction, Concentration: beadSeconds, RangeFeet: 150, Somatic: true, MaterialText: "a ball of bat guano and sulfur"},
}

// elements are the spirit's elements with the damage each one deals.
var elements = []struct{ choice, label, damage string }{
	{"elemental-air", "An air spirit (Lightning damage)", "lightning"},
	{"elemental-earth", "An earth spirit (Thunder damage)", "thunder"},
	{"elemental-fire", "A fire spirit (Fire damage)", "fire"},
	{"elemental-water", "A water spirit (Cold damage)", "cold"},
}

func init() {
	areaSpells[ConjureElementalSpell] = AreaSpell{Shape: "spirit", SizeFeet: elementalSpace, Ability: "dexterity", Damage: []DamageDice{{"", elementalDice, 8}}, Waits: true}
	areaSpells[DelayedBlastSpell] = AreaSpell{Shape: "sphere", SizeFeet: 20, Ability: "dexterity", Damage: []DamageDice{{"fire", 12, 6}}, HalfOnSave: true, Ignites: true, Waits: true}
	zoneRules[ConjureElementalSpell] = ZoneRule{Triggers: []string{ZoneEnters, ZoneTurnStart}}
	zoneRules[DelayedBlastSpell] = ZoneRule{}
}

// WaitingArea reports an area that forces no save as it appears.
func WaitingArea(id string) bool { return areaSpells[id].Waits }

// ElementalDamage is the damage type of the spirit a choice names, or "".
func ElementalDamage(choice string) string {
	for _, e := range elements {
		if e.choice == choice {
			return e.damage
		}
	}
	return ""
}

// ElementalDice is how many d8 the spirit deals: when it seizes a creature, and
// when the creature it holds fails to break free.
func ElementalDice(slot int, held bool) int {
	higher := max(0, slot-5)
	if held {
		return elementalRepeat + higher
	}
	return elementalDice + higher
}

// BeadChoice reports a later use of a live bead.
func BeadChoice(choice string) bool { return choice == BeadExplode || choice == BeadTouch }

// BeadDice is how many d6 the bead deals after its caster ended turns turns
// with the spell live.
func BeadDice(slot, turns int) int { return 12 + max(0, slot-7) + turns }

// BeadGrowth is how many turns the caster of a live bead has ended by campaign
// second now, where no fight counts them: one each 6 seconds.
func BeadGrowth(c *Concentration, now int) int {
	if c == nil || c.Spell != DelayedBlastSpell {
		return 0
	}
	return max(0, min(now, c.ExpiresAt)-c.StartedAt) / 6
}

// BeadType is the damage type of a live bead: Fire, unless Transmuted Spell
// changed it.
func BeadType(a *AreaCast) string {
	if a != nil && a.Type != "" {
		return a.Type
	}
	return "fire"
}

// Spares are the creatures protected from the cast's area, and by what.
func (a *AreaCast) Spares() ([]string, string) {
	if a == nil {
		return nil, ""
	}
	if len(a.Careful) > 0 {
		return a.Careful, "Careful Spell"
	}
	return a.Sculpted, "Sculpt Spells"
}

// EndBead ends the caster's live bead: its Concentration and its saved cast.
func (b *Build) EndBead() {
	if b.Casting == nil || b.Casting.Concentration == nil || b.Casting.Concentration.Spell != DelayedBlastSpell {
		return
	}
	b.Casting.Concentration = nil
	if b.Casting.SpellCohort != nil {
		b.Casting.SpellCohort.Area = nil
	}
}

// waitingChoices are the spells' explicit options.
func waitingChoices(id string) []SpellChoice {
	var out []SpellChoice
	switch id {
	case ConjureElementalSpell:
		for _, e := range elements {
			out = append(out, SpellChoice{ID: e.choice, Label: e.label})
		}
		return slices.Concat(out, conjuredChoices())
	case ConjureAnimalsSpell:
		return conjuredChoices()
	case DelayedBlastSpell:
		return []SpellChoice{
			{ID: BeadExplode, Label: "End the spell: the bead explodes (no action)", Slotless: true},
			{ID: BeadTouch, Label: "A creature touches the bead (no action)", Slotless: true},
		}
	}
	return nil
}
