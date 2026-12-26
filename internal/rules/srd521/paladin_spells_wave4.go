package srd521

import "slices"

// Locate Creature (SRD 5.2.1 PDF p. 145; adapted). A Magic action, V S M (fur
// from a bloodhound), Concentration up to 1 hour. The caster names a creature
// familiar to it, or the nearest creature of a kind it has seen up close
// (within 30 feet) at least once, and senses the direction to it within 1,000
// feet and the direction of its movement. A creature in a different form, such
// as one under Polymorph, is not located; any thickness of lead in a direct
// path blocks the spell. The kinds Edda offers are the creature types, so no
// free text is read. Where the creature is, whether it moves, whether lead
// lies between and whether it wears another form are the GM's trusted ruling
// on the creature (game.readLocatedCreatures), never the client's.
const (
	LocateCreatureSpell     = "locate-creature"
	LocateCreatureRangeFeet = 1000
	LocateCreatureSeconds   = 3600
	// LocateCreatureCloseFeet is how near the caster must have seen a creature
	// of a kind for the kind to be searched.
	LocateCreatureCloseFeet = 30
)

// LocateCreatureKinds are the kinds a "nearest of a kind" search can name.
var LocateCreatureKinds = []string{"aberration", "beast", "celestial", "construct", "dragon", "elemental", "fey", "fiend", "giant", "humanoid", "monstrosity", "ooze", "plant", "undead"}

// LocateCreatureKind reports a listed creature kind.
func LocateCreatureKind(kind string) bool { return slices.Contains(LocateCreatureKinds, kind) }

func init() {
	paladinWave3Spells = append(paladinWave3Spells, CohortSpell{ID: LocateCreatureSpell, Label: "Locate Creature", Level: 4, Casting: CastingAction, Concentration: LocateCreatureSeconds, RangeFeet: LocateCreatureRangeFeet, Somatic: true, MaterialText: "fur from a bloodhound"})
}

// Dispel Evil and Good's Break Enchantment (SRD 5.2.1 PDF p. 124; adapted). As a
// Magic action the caster touches a creature within reach that is possessed by,
// or has the Charmed or Frightened condition from, a Celestial, Elemental, Fey,
// Fiend or Undead. Those conditions end, and then the spell ends. A condition
// from any other creature stays, whatever its source. The only possession Edda
// plays is Magic Jar's by a player's character, which this spell doesn't end. A
// creature type it does not know is never guessed: only the creature types the
// encounter's stat blocks state.
const DispelBreakSource = prefix + "spells/dispel-evil-and-good"

// DispelBreakInstances lists the Charmed and Frightened instances on c whose
// creator is of a type the spell dismisses. typeOf names a creator's lowercase
// creature type, or "" when it is unknown.
func DispelBreakInstances(c Conditions, typeOf func(creator string) string) []ConditionInstance {
	var out []ConditionInstance
	for _, i := range c.Instances {
		if (i.Condition == ConditionCharmed || i.Condition == ConditionFrightened) && i.Creator != "" && EvilWardApplies(DispelEvilAndGoodSpell, typeOf(i.Creator)) {
			out = append(out, i)
		}
	}
	return out
}
