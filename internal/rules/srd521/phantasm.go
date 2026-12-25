package srd521

// Phantasmal Force (SRD 5.2.1 PDF p. 151; adapted, see Attribution) holds a
// creature that takes an illusion only it perceives for real.
const (
	PhantasmalForceSpell = "phantasmal-force"

	// PhantasmStands hurts the creature until it has moved away, and
	// PhantasmHunts for as long as the spell lasts. A harmless phantasm has
	// neither.
	PhantasmStands = "phantasm-stands"
	PhantasmHunts  = "phantasm-hunts"

	// PhantasmStudied is the order of a creature that examines the phantasm on
	// each of its turns in a fight.
	PhantasmStudied = "phantasm-studied"

	// PhantasmReach is how far a creature can move and still be in a 10-foot
	// Cube it stood in the middle of, or within 5 feet of it.
	PhantasmReach = 10

	phantasmDice = 2
)

const phantasmEffect = "Who is held perceives an illusion that nobody else does, no larger than a 10-foot Cube, with its sound, its temperature and whatever else belongs to it. It takes the phantasm for real and explains away what doesn't fit. It can take a Study action to examine the phantasm, an Intelligence (Investigation) check against the caster's spell save DC. If it succeeds, it knows the illusion for what it is and the spell ends."

// phantasmalForceEntry puts the spell on the lists of the Bard, the Sorcerer and
// the Wizard. The printed lists leave it out, but its own entry names the three,
// and that says which lists a spell is on (SRD 5.2.1 PDF p. 105).
var phantasmalForceEntry = WizardSpell{ID: PhantasmalForceSpell, Name: "Phantasmal Force", Level: 2, School: "illusion", CastingTime: "action", Concentration: true, Page: 151}

func init() {
	heldEffects[PhantasmalForceSpell] = phantasmEffect
	afflictions[PhantasmalForceSpell] = Affliction{Source: SourceID(PhantasmalForceSpell), Ability: "intelligence", Seconds: 60, Concentration: true}
}

// PhantasmHurts reports what a dangerous phantasm does.
func PhantasmHurts(harm string) bool { return harm == PhantasmStands || harm == PhantasmHunts }

// phantasmStory is what Phantasmal Force does, as the storyteller reads it.
func phantasmStory(harm string) string {
	if !PhantasmHurts(harm) {
		return phantasmEffect
	}
	out := phantasmEffect + " The phantasm is dangerous: on each of the caster's turns it deals 2d8 Psychic damage to the creature, which feels it as the kind of damage such a thing would deal."
	if harm == PhantasmStands {
		return out + " That stops once the creature is more than 5 feet away from it."
	}
	return out + " The creature can't get away from it."
}

// phantasmLine words a failed save.
func phantasmLine(harm string) string {
	line := "takes the phantasm for real while you concentrate, up to 1 minute"
	switch harm {
	case PhantasmStands:
		line += "; until it gets away from it, the phantasm deals 2d8 psychic damage to it on each of your turns"
	case PhantasmHunts:
		line += "; the phantasm deals 2d8 psychic damage to it on each of your turns"
	}
	return line
}

// RollPhantasm rolls the 2d8 Psychic damage of a dangerous phantasm.
func RollPhantasm(dice Dice) ([]int, int, error) { return RollCohortDice(phantasmDice, 8, dice) }
