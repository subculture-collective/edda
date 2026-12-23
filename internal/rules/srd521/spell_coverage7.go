package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// The seventh spell-coverage wave (SRD 5.2.1 PDF pp. 125-126, 144-145 and
// 154-155; adapted, see Attribution): the Sorcerer spell items of tracker #2151
// whose bounded parts the existing models carry. Dominate Person and Dominate
// Monster are Concentration afflictions, Prismatic Spray an area spell whose
// rays are rolled for each creature, Dragon's Breath a grant the caster gives
// itself, and Levitate a set of rule functions with no caller.
const (
	// EyebiteSpell is a level 6 Action, Self, V/S, Concentration spell. A
	// choice names the one source effect applied after a failed Wisdom save.
	EyebiteSpell    = "eyebite"
	EyebiteAsleep   = "asleep"
	EyebitePanicked = "panicked"
	EyebiteSickened = "sickened"
	EyebiteRetarget = "retarget-"
	EyebiteSeconds  = 60
	EyebiteRange    = 60
	// DominatePersonSpell is a level 5 Action, Concentration, range 60 feet: a
	// Humanoid the caster sees makes a Wisdom saving throw, with Advantage while
	// the caster or its allies fight it. A failure leaves it Charmed by the
	// caster for the spell's duration (#1299). The telepathic command, the
	// Reaction and the save after damage are separate items (#1300, #1301).
	DominatePersonSpell  = "dominate-person"
	DominatePersonSource = prefix + "spells/dominate-person"

	// DominateBeastSpell is the same spell for a Beast, at level 4 (#1047). Each
	// time the Beast takes damage it repeats the save.
	DominateBeastSpell  = "dominate-beast"
	DominateBeastSource = prefix + "spells/dominate-beast"

	// The commands the caster may give a creature its Dominate Beast charmed
	// (#1048): words for the creature's next turn, and a blow it strikes at once
	// with its Reaction and the caster's.
	DominateApproach = "command-approach"
	DominateAway     = "command-away"
	DominateHalt     = "command-halt"
	DominateAttack   = "command-attack"
	DominateReaction = "command-reaction"

	// DominateMonsterSpell is the same spell for any creature, at level 8
	// (#1296); its commands and repeated saves are #1297 and #1298.
	DominateMonsterSpell  = "dominate-monster"
	DominateMonsterSource = prefix + "spells/dominate-monster"

	// DominateRangeFeet is the Dominate spells' range.
	DominateRangeFeet = 60

	// PrismaticSpraySpell is a level 7 Action, Self, instantaneous: each
	// creature in a 60-foot Cone makes a Dexterity saving throw and a d8 picks
	// its own ray (#1387). Rays 1 to 5 deal 12d6 of their type, half on a
	// success. Rays 6 and 7 impose conditions. Ray 8 selects two rays.
	PrismaticSpraySpell  = "prismatic-spray"
	PrismaticSpraySource = prefix + "spells/prismatic-spray"
	// PrismaticRaySides is the d8 each creature rolls for its ray, and
	// PrismaticRayDice the d6 count of each damaging ray.
	PrismaticRaySides = 8
	PrismaticRayDice  = 12
	PrismaticRayDie   = 6

	// DragonsBreathSpell is a level 2 Bonus Action, Touch, Concentration up to
	// 1 minute: a willing creature chooses Acid, Cold, Fire, Lightning or Poison
	// and, until the spell ends, can exhale a 15-foot Cone with a Magic action:
	// a Dexterity save, 3d6 of the chosen type, half on a success, 1d6 more for
	// each slot level above 2 (#1302). The recipient is the caster here.
	DragonsBreathSpell  = "dragons-breath"
	DragonsBreathSource = prefix + "spells/dragons-breath"
	DragonsBreathCone   = 15
	DragonsBreathDice   = 3
	DragonsBreathDie    = 6

	// LevitateSpell is a level 2 Action, Concentration up to 10 minutes, range
	// 60 feet (#1364). Nothing casts it: Edda keeps no altitude, no movement and
	// no object weights, so ResolveLevitate and LevitateEnds decide from facts
	// a caller states.
	LevitateSpell      = "levitate"
	LevitateRiseFeet   = 20
	LevitateMaxPounds  = 500
	LevitateRangeFeet  = 60
	LevitateSecondsMax = 600
)

// DragonsBreathTypes are the damage types the breath may take.
var DragonsBreathTypes = []string{"acid", "cold", "fire", "lightning", "poison"}

// PrismaticRays are the damaging rays by the d8 face that picks them.
var PrismaticRays = map[int]string{1: "fire", 2: "acid", 3: "lightning", 4: "poison", 5: "cold"}

// Eyebite resolves its target directly, outside the area spell dispatch.
var eyebiteSpells = []CohortSpell{
	{ID: EyebiteSpell, Label: "Eyebite", Level: 6, Casting: CastingAction, Concentration: EyebiteSeconds, RangeFeet: 0, Somatic: true},
}

// coverage7AreaSpells are this wave's spells that save creatures.
var coverage7AreaSpells = []CohortSpell{
	{ID: DominateBeastSpell, Label: "Dominate Beast", Level: 4, Casting: CastingAction, Concentration: 60, RangeFeet: DominateRangeFeet, Somatic: true},
	{ID: DominatePersonSpell, Label: "Dominate Person", Level: 5, Casting: CastingAction, Concentration: 60, RangeFeet: DominateRangeFeet, Somatic: true},
	{ID: DominateMonsterSpell, Label: "Dominate Monster", Level: 8, Casting: CastingAction, Concentration: 3600, RangeFeet: DominateRangeFeet, Somatic: true},
	{ID: PrismaticSpraySpell, Label: "Prismatic Spray", Level: 7, Casting: CastingAction, Somatic: true},
	{ID: DragonsBreathSpell, Label: "Dragon's Breath", Level: 2, Casting: CastingBonusAction, Concentration: 60, Somatic: true, MaterialText: "a hot pepper"},
}

func init() {
	// The cone has no fixed damage: each creature's ray is its own, so the
	// engine rolls it (confirmPrismaticSpray). A higher slot adds nothing.
	areaSpells[PrismaticSpraySpell] = AreaSpell{Shape: "cone", SizeFeet: 60, FromCaster: true, Ability: "dexterity", HalfOnSave: true, Fixed: true}
	// The breath is the recipient's Magic action while the spell lasts. Its
	// damage type is the one chosen at the cast, so the type here is a
	// placeholder the engine replaces.
	areaSpells[DragonsBreathSpell] = AreaSpell{Shape: "cone", SizeFeet: DragonsBreathCone, FromCaster: true, Ability: "dexterity", Damage: []DamageDice{{"fire", DragonsBreathDice, DragonsBreathDie}}, HalfOnSave: true}
	afflictions[DominateBeastSpell] = Affliction{Source: DominateBeastSource, Ability: "wisdom", Seconds: 60, Beast: true, Creator: true, Concentration: true, FightAdvantage: true, DamageSave: true}
	afflictions[DominatePersonSpell] = Affliction{Source: DominatePersonSource, Ability: "wisdom", Seconds: 60, Humanoid: true, Creator: true, Concentration: true, FightAdvantage: true}
	afflictions[DominateMonsterSpell] = Affliction{Source: DominateMonsterSource, Ability: "wisdom", Seconds: 3600, Creator: true, Concentration: true, FightAdvantage: true}
}

// DominateOrder reports a command to a charmed creature.
func DominateOrder(choice string) bool {
	return choice == DominateApproach || choice == DominateAway || choice == DominateHalt || choice == DominateAttack || choice == DominateReaction
}

func coverage7Choices(id string) []SpellChoice {
	if id == DominateBeastSpell {
		return []SpellChoice{
			{ID: DominateApproach, Label: "Command: come to you on its turn (no action)", Slotless: true},
			{ID: DominateAway, Label: "Command: move away from you on its turn (no action)", Slotless: true},
			{ID: DominateHalt, Label: "Command: stay where it is on its turn (no action)", Slotless: true},
			{ID: DominateAttack, Label: "Command: attack the chosen creature on its turn (no action)", Slotless: true},
			{ID: DominateReaction, Label: "Command: strike the chosen creature now (your Reaction and its Reaction)", Slotless: true},
		}
	}
	if id == EyebiteSpell {
		return []SpellChoice{
			{ID: EyebiteAsleep, Label: "Asleep"},
			{ID: EyebitePanicked, Label: "Panicked"},
			{ID: EyebiteSickened, Label: "Sickened"},
			{ID: CohortShake, Label: "Shake a sleeper awake (action)", Slotless: true},
			{ID: EyebiteRetarget + EyebiteAsleep, Label: "Target another creature with Asleep (Magic action; no slot)", Slotless: true},
			{ID: EyebiteRetarget + EyebitePanicked, Label: "Target another creature with Panicked (Magic action; no slot)", Slotless: true},
			{ID: EyebiteRetarget + EyebiteSickened, Label: "Target another creature with Sickened (Magic action; no slot)", Slotless: true},
		}
	}
	if id != DragonsBreathSpell {
		return nil
	}
	var out []SpellChoice
	for _, t := range DragonsBreathTypes {
		out = append(out, SpellChoice{ID: t, Label: damageLabel(t)})
	}
	return append(out, SpellChoice{ID: CohortRepeat, Label: "Exhale a 15-foot Cone of your chosen type (Magic action; no slot)", Slotless: true})
}

// EyebiteChoice accepts the three effects the spell prints. Retarget is a
// follow-up operation and does not itself select an effect.
func EyebiteChoice(choice string) bool {
	return choice == EyebiteAsleep || choice == EyebitePanicked || choice == EyebiteSickened
}

func EyebiteRetargetChoice(choice string) (string, bool) {
	mode, retarget := strings.CutPrefix(choice, EyebiteRetarget)
	return mode, retarget && EyebiteChoice(mode)
}

// EyebiteCondition is the source-bound condition a failed target receives.
// The stable cast and target IDs ensure an ending action removes only this
// Eyebite instance and never a separate condition of the same kind.
func EyebiteCondition(castID, targetID, choice string) (ConditionInstance, bool) {
	if castID == "" || targetID == "" || !EyebiteChoice(choice) {
		return ConditionInstance{}, false
	}
	condition := ConditionPoisoned
	switch choice {
	case EyebiteAsleep:
		condition = ConditionUnconscious
	case EyebitePanicked:
		condition = ConditionFrightened
	}
	return ConditionInstance{
		ID:        EyebiteSpell + ":" + castID + ":" + targetID + ":" + choice,
		Condition: condition,
		Source:    SourceID(EyebiteSpell),
	}, true
}

// IsCoverage7Spell reports a seventh-wave spell.
func IsCoverage7Spell(id string) bool {
	return slices.ContainsFunc(coverage7AreaSpells, func(s CohortSpell) bool { return s.ID == id })
}

// DominateSeconds is how long a Dominate spell lasts, and how long the caster
// concentrates, when cast with slot: Dominate Beast 1 minute (level 4), 10
// minutes (5), 1 hour (6) and 8 hours (7 or higher); Dominate Person 1 minute (level 5), 10
// minutes (6), 1 hour (7) and 8 hours (8 or higher); Dominate Monster 1 hour
// (8) and 8 hours (9). Anything else is no casting and says 0.
func DominateSeconds(spell string, slot int) int {
	switch spell {
	case DominateBeastSpell:
		switch {
		case slot == 4:
			return 60
		case slot == 5:
			return 600
		case slot == 6:
			return 3600
		case slot >= 7 && slot <= 9:
			return 8 * 3600
		}
	case DominatePersonSpell:
		switch {
		case slot == 5:
			return 60
		case slot == 6:
			return 600
		case slot == 7:
			return 3600
		case slot >= 8 && slot <= 9:
			return 8 * 3600
		}
	case DominateMonsterSpell:
		switch slot {
		case 8:
			return 3600
		case 9:
			return 8 * 3600
		}
	}
	return 0
}

// IsDominateSpell reports Dominate Beast, Dominate Person and Dominate Monster.
func IsDominateSpell(id string) bool {
	return id == DominateBeastSpell || id == DominatePersonSpell || id == DominateMonsterSpell
}

// PrismaticRay is the ray one d8 face picks: the damage type of rays 1 to 5,
// and false for 6, 7 and 8, which have no direct damage dice.
func PrismaticRay(face int) (string, bool) {
	t, ok := PrismaticRays[face]
	return t, ok
}

// PrismaticRayRoll is one creature's ray: the d8, and for a damaging ray its
// 12d6.
type PrismaticRayRoll struct {
	Face       int    `json:"face"`
	DamageType string `json:"damage_type,omitempty"`
	Dice       []int  `json:"dice,omitempty"`
	Total      int    `json:"total,omitempty"`
}

// RollPrismaticRay rolls the d8 that picks one creature's ray and, for rays 1
// to 5, its 12d6. Every creature rolls its own d8, and the caster chooses
// nothing. A ray of 6, 7 or 8 rolls no damage.
func RollPrismaticRay(dice Dice) (PrismaticRayRoll, error) {
	faces, _, err := RollCohortDice(1, PrismaticRaySides, dice)
	if err != nil {
		return PrismaticRayRoll{}, err
	}
	return rollRayDamage(faces[0], dice)
}

func rollRayDamage(face int, dice Dice) (PrismaticRayRoll, error) {
	r := PrismaticRayRoll{Face: face}
	t, ok := PrismaticRay(r.Face)
	if !ok {
		return r, nil
	}
	r.DamageType = t
	var err error
	if r.Dice, r.Total, _, err = RollSpellDamage(PrismaticRayDice, PrismaticRayDie, t, dice); err != nil {
		return PrismaticRayRoll{}, err
	}
	return r, nil
}

// PrismaticRoll preserves the selection stream (including rejected eights)
// and the individual damage rolls. Both rays share one Dexterity save.
type PrismaticRoll struct {
	Selections []int              `json:"selections"`
	Rays       []PrismaticRayRoll `json:"rays"`
	SaveDice   []int              `json:"save_dice,omitempty"`
}

func RollPrismaticSpray(dice Dice) (*PrismaticRoll, error) {
	first, err := RollPrismaticRay(dice)
	if err != nil {
		return nil, err
	}
	r := &PrismaticRoll{Selections: []int{first.Face}}
	if first.Face != 8 {
		r.Rays = []PrismaticRayRoll{first}
		return r, nil
	}
	// A broken provider that returns only eights must fail the entire
	// confirmation. Never turn an incomplete pair into a one-ray result.
	var faces []int
	for len(faces) < 2 {
		if len(r.Selections) >= 4096 {
			return nil, fmt.Errorf("prismatic ray dice source failed to produce two rays")
		}
		_, face, err := RollCohortDice(1, PrismaticRaySides, dice)
		if err != nil {
			return nil, err
		}
		r.Selections = append(r.Selections, face)
		if face != 8 {
			faces = append(faces, face)
		}
	}
	for _, face := range faces {
		ray, err := rollRayDamage(face, dice)
		if err != nil {
			return nil, err
		}
		r.Rays = append(r.Rays, ray)
	}
	return r, nil
}

// PrismaticRayDamage is what a creature takes of a ray after its Dexterity
// saving throw: the whole roll on a failure and half on a success.
func PrismaticRayDamage(total int, success bool) int {
	if success {
		return total / 2
	}
	return total
}

// DragonsBreathDiceFor is the d6 count of one exhalation of a Dragon's Breath
// cast with slot: 3, and 1 more for each slot level above 2.
func DragonsBreathDiceFor(slot int) int { return DragonsBreathDice + max(0, slot-2) }

// DragonsBreathLive is the chosen damage type of a recipient's live Dragon's
// Breath at campaign second now, or "". The type is saved in the
// Concentration's Choice, so a changed or forged record reads as no spell.
func DragonsBreathLive(c *Concentration, caster string, now int) string {
	if c == nil || c.Spell != DragonsBreathSpell || c.StartedAt > now || now >= c.ExpiresAt || len(c.RecipientIDs) != 1 || c.RecipientIDs[0] != caster || !slices.Contains(DragonsBreathTypes, c.Choice) {
		return ""
	}
	return c.Choice
}

// Levitate's rule functions (PDF pp. 144-145). A creature or loose object rises
// up to 20 feet and stays there; an unwilling creature's Constitution save
// stops it; the target moves sideways only by pushing or pulling against a
// fixed surface as if climbing; the caster changes altitude by up to 20 feet on
// its own turn, a creature's own as part of its move and another target's with
// a Magic action while within range; and when the spell ends the target floats
// gently to the ground.

// LevitateFacts are what a caller states about one casting.
type LevitateFacts struct {
	// Target is "creature" or "object".
	Target string
	// Pounds is a loose object's weight; it is read for an object only.
	Pounds int
	// Willing is whether a creature accepts the spell.
	Willing bool
	// SaveSucceeded is an unwilling creature's Constitution save result.
	SaveSucceeded bool
	// RiseFeet is how far the target rises as the spell takes hold.
	RiseFeet int
	// DistanceFeet is the target's distance from the caster.
	DistanceFeet int
}

// LevitateResult is what one casting does.
type LevitateResult struct {
	Affected bool
	RiseFeet int
	Reason   string
}

// ResolveLevitate decides whether a casting lifts its target and by how much.
// An unwilling creature that succeeds on its save is unaffected. An object
// heavier than 500 pounds, a target past 60 feet and a rise of more than 20
// feet or less than 0 are refused.
func ResolveLevitate(f LevitateFacts) (LevitateResult, error) {
	switch f.Target {
	case "creature":
	case "object":
		if f.Pounds < 0 || f.Pounds > LevitateMaxPounds {
			return LevitateResult{}, fmt.Errorf("Levitate lifts a loose object of %d pounds or less", LevitateMaxPounds)
		}
	default:
		return LevitateResult{}, fmt.Errorf("Levitate lifts one creature or loose object")
	}
	if f.DistanceFeet < 0 || f.DistanceFeet > LevitateRangeFeet {
		return LevitateResult{}, fmt.Errorf("Levitate's target is within %d feet", LevitateRangeFeet)
	}
	if f.RiseFeet < 0 || f.RiseFeet > LevitateRiseFeet {
		return LevitateResult{}, fmt.Errorf("Levitate raises its target up to %d feet", LevitateRiseFeet)
	}
	if f.Target == "creature" && !f.Willing && f.SaveSucceeded {
		return LevitateResult{Reason: "an unwilling creature that succeeds on its Constitution save is unaffected"}, nil
	}
	return LevitateResult{Affected: true, RiseFeet: f.RiseFeet, Reason: "the target rises and stays suspended while the caster concentrates"}, nil
}

// LevitateAltitudeChange decides one change of altitude on the caster's turn:
// up to 20 feet up or down. A creature levitating itself makes it part of its
// move; another target needs a Magic action and must stay within range. The
// result is the new height above the ground, never below it.
func LevitateAltitudeChange(heightFeet, changeFeet int, self bool, magicAction bool, distanceFeet int) (int, error) {
	if heightFeet < 0 || changeFeet < -LevitateRiseFeet || changeFeet > LevitateRiseFeet {
		return 0, fmt.Errorf("Levitate changes altitude by up to %d feet", LevitateRiseFeet)
	}
	if !self {
		if !magicAction {
			return 0, fmt.Errorf("changing another target's altitude takes a Magic action")
		}
		if distanceFeet < 0 || distanceFeet > LevitateRangeFeet {
			return 0, fmt.Errorf("the target must stay within %d feet", LevitateRangeFeet)
		}
	}
	return max(0, heightFeet+changeFeet), nil
}

// LevitateEnds is the height a target has after the spell ends: it floats
// gently to the ground, so it lands without falling damage and without a fall.
func LevitateEnds(heightFeet int) (landed int, fallDamage bool) { return 0, false }
