package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// The second wave of Sorcerer and Wizard spells (SRD 5.2.1 PDF pp. 124-171;
// adapted, see Attribution): Disintegrate, Finger of Death, Freezing Sphere,
// Hold Monster, Magic Missile, Power Word Stun, Scorching Ray, Shatter,
// Sorcerous Burst, Sunburst and Vitriolic Sphere. Like the first wave they are
// cohort spells: a Sorcerer or Wizard whose printed list names one casts it
// through the spell cohort path with no other change.
const (
	BlackTentaclesSpell  = "black-tentacles"
	DisintegrateSpell    = "disintegrate"
	EldritchBlastSpell   = "eldritch-blast"
	FingerOfDeathSpell   = "finger-of-death"
	FreezingSphereSpell  = "freezing-sphere"
	HoldMonsterSpell     = "hold-monster"
	MagicMissileSpell    = "magic-missile"
	PowerWordStunSpell   = "power-word-stun"
	ScorchingRaySpell    = "scorching-ray"
	ShatterSpell         = "shatter"
	SorcerousBurstSpell  = "sorcerous-burst"
	SunburstSpell        = "sunburst"
	VitriolicSphereSpell = "vitriolic-sphere"

	// Trusted sources of the conditions these spells give.
	BlackTentaclesSource = prefix + "spells/black-tentacles"
	HoldMonsterSource    = prefix + "spells/hold-monster"
	PowerWordStunSource  = prefix + "spells/power-word-stun"
	SunburstSource       = prefix + "spells/sunburst"

	// PowerWordStunHPLimit is the most Hit Points a creature can have and be
	// Stunned by Power Word Stun.
	PowerWordStunHPLimit = 150
	// VitriolicDelayedDice is the d4 count of Vitriolic Sphere's later damage.
	// A higher slot adds to the first damage only.
	VitriolicDelayedDice = 5
	// DisintegrateFlat and FingerOfDeathFlat are the fixed damage the two spells
	// add to their dice.
	DisintegrateFlat  = 40
	FingerOfDeathFlat = 30
)

// SorcerousBurstTypes are the damage types Sorcerous Burst offers.
var SorcerousBurstTypes = strings.Fields("acid cold fire lightning poison psychic thunder")

// IsHoldSpell reports a spell that holds creatures Paralyzed under one
// Concentration, with a Wisdom save at the end of each of their turns.
func IsHoldSpell(id string) bool { return id == HoldPersonSpell || id == HoldMonsterSpell }

// HoldMonsterTargets is how many creatures Hold Monster can hold with slot: one,
// and one more for each slot level above 5.
func HoldMonsterTargets(slot int) int { return max(1, slot-4) }

// HoldTargets is how many creatures a hold spell can hold with slot.
func HoldTargets(spell string, slot int) int {
	if spell == HoldMonsterSpell {
		return HoldMonsterTargets(slot)
	}
	return HoldPersonTargets(slot)
}

// HoldSource is the trusted source of the Paralyzed instance a hold spell gives.
func HoldSource(spell string) string {
	if spell == HoldMonsterSpell {
		return HoldMonsterSource
	}
	return HoldPersonSource
}

// CreatureSave reports a spell that saves one visible creature for damage:
// Blight, Disintegrate and Finger of Death.
func CreatureSave(id string) bool {
	area, ok := AreaSpellByID(id)
	return ok && area.Shape == "creature"
}

// IsStrikeSpell reports a spell whose casting is a number of separate strikes
// (darts, rays or beams), each at a creature the caster chooses.
func IsStrikeSpell(id string) bool {
	return id == MagicMissileSpell || id == ScorchingRaySpell || id == EldritchBlastSpell
}

// EldritchBlastBeams is how many beams Eldritch Blast makes for a caster of
// this character level: one, and one more at levels 5, 11 and 17 (PDF
// p. 127). Each beam is its own ranged spell attack dealing 1d10 Force.
func EldritchBlastBeams(level int) int { return CantripTier(level) }

// StrikeCount is how many darts or rays the spell makes with slot: three, and
// one more for each slot level above the spell's own.
func StrikeCount(id string, slot int) int {
	switch id {
	case MagicMissileSpell:
		return 3 + max(0, slot-1)
	case ScorchingRaySpell:
		return 3 + max(0, slot-2)
	}
	return 0
}

// RollMissiles rolls the d4 of each of count darts of Magic Missile, in order.
// A dart deals its face plus 1 Force damage (MissileDamage).
func RollMissiles(count int, dice Dice) ([]int, error) {
	if count < 1 || dice == nil {
		return nil, fmt.Errorf("unsupported magic missile")
	}
	out := make([]int, 0, count)
	for range count {
		_, total, err := RollCohortDice(1, 4, damageDice(dice))
		if err != nil {
			return nil, err
		}
		out = append(out, total)
	}
	return out, nil
}

// MissileDamage is the Force damage of a dart whose d4 shows face.
func MissileDamage(face int) int { return face + 1 }

// PowerWordStunStuns reports whether a creature with hp Hit Points is Stunned;
// a creature with more has its Speed reduced to 0 instead.
func PowerWordStunStuns(hp int) bool { return hp <= PowerWordStunHPLimit }

// ExplodingBurst is Sorcerous Burst's extra dice: each d8 that shows an 8 may
// be followed by one more d8, up to the casting modifier's worth of extra dice
// for the whole cast, and an extra die that shows an 8 counts too. It adds the
// extra dice to the rolled ones.
func ExplodingBurst(rolled []int, modifier int, dice Dice) ([]int, int, error) {
	extras := 0
	out := slices.Clone(rolled)
	for i := 0; i < len(out) && extras < max(0, modifier); i++ {
		if out[i] != 8 {
			continue
		}
		extra, _, err := RollCohortDice(1, 8, dice)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, extra...)
		extras++
	}
	total := 0
	for _, d := range out {
		total += d
	}
	return out, total, nil
}

// arcaneWave2Spells are the second wave's casting contracts.
var arcaneWave2Spells = []CohortSpell{
	{ID: BlackTentaclesSpell, Label: "Black Tentacles", Level: 4, Casting: CastingAction, Concentration: 60, RangeFeet: 90, Somatic: true, MaterialText: "a tentacle"},
	{ID: EldritchBlastSpell, Label: "Eldritch Blast", Casting: CastingAction, RangeFeet: 120, Somatic: true},
	{ID: DisintegrateSpell, Label: "Disintegrate", Level: 6, Casting: CastingAction, RangeFeet: 60, Somatic: true, MaterialText: "a lodestone and a pinch of dust"},
	{ID: FingerOfDeathSpell, Label: "Finger of Death", Level: 7, Casting: CastingAction, RangeFeet: 60, Somatic: true},
	{ID: FreezingSphereSpell, Label: "Freezing Sphere", Level: 6, Casting: CastingAction, RangeFeet: 300, Somatic: true, MaterialText: "a small crystal sphere"},
	{ID: HoldMonsterSpell, Label: "Hold Monster", Level: 5, Casting: CastingAction, Concentration: 60, RangeFeet: 90, Somatic: true, MaterialText: "a straight piece of iron"},
	{ID: MagicMissileSpell, Label: "Magic Missile", Level: 1, Casting: CastingAction, RangeFeet: 120, Somatic: true},
	{ID: PowerWordStunSpell, Label: "Power Word Stun", Level: 8, Casting: CastingAction, RangeFeet: 60},
	{ID: ScorchingRaySpell, Label: "Scorching Ray", Level: 2, Casting: CastingAction, RangeFeet: 120, Somatic: true},
	{ID: ShatterSpell, Label: "Shatter", Level: 2, Casting: CastingAction, RangeFeet: 60, Somatic: true, MaterialText: "a chip of mica"},
	{ID: SorcerousBurstSpell, Label: "Sorcerous Burst", Casting: CastingAction, RangeFeet: 120, Somatic: true},
	{ID: SunburstSpell, Label: "Sunburst", Level: 8, Casting: CastingAction, RangeFeet: 150, Somatic: true, MaterialText: "fire and a piece of sunstone"},
	{ID: VitriolicSphereSpell, Label: "Vitriolic Sphere", Level: 4, Casting: CastingAction, RangeFeet: 150, Somatic: true, MaterialText: "a drop of giant slug bile"},
}

// DisintegrateObject is the choice that aims Disintegrate at what the player names,
// when the storyteller says that it can be hit.
const DisintegrateObject = "object"

// AskedSpellByID returns the contract of a casting that asks the storyteller first,
// or of a spell with a lasting record: LastingSpellByID, the ray of Disintegrate at an
// object, or Enlarge/Reduce on one.
func AskedSpellByID(id, choice string) (StorySpell, bool) {
	if id == EnlargeReduceSpell && !ResizesObject(choice) {
		return StorySpell{}, false
	}
	if id != DisintegrateSpell {
		return LastingSpellByID(id)
	}
	spell, ok := CohortSpellByID(id)
	return StorySpell{CohortSpell: spell, Asks: "What the ray hits",
		Check:  "Is it within 60 feet, where the caster sees it, and is it a nonmagical object or a creation of magical force?",
		Tells:  "What of it is gone: all of something Large or smaller, or a 10-foot Cube of something bigger",
		Effect: "A thin green ray turns a nonmagical object or a creation of magical force to dust: all of one that is Large or smaller, or a 10-foot Cube of a bigger one."}, ok && choice == DisintegrateObject
}

// arcaneWave2Choices are the second wave's explicit options.
func arcaneWave2Choices(id string) []SpellChoice {
	if id == DisintegrateSpell {
		return []SpellChoice{{ID: DisintegrateObject, Label: "An object, or something else made of magical force"}}
	}
	if id != SorcerousBurstSpell {
		return arcaneWave3Choices(id)
	}
	var out []SpellChoice
	for _, damageType := range SorcerousBurstTypes {
		out = append(out, SpellChoice{ID: damageType, Label: damageLabel(damageType)})
	}
	return out
}
