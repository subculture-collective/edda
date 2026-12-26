package srd521

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// The fifth spell-coverage wave (SRD 5.2.1 PDF pp. 123, 127-128, 133-134, 136-137
// and 163; adapted, see Attribution): the Sorcerer spell items of tracker #2151
// that the existing models could carry. Detect Thoughts and Enlarge are cohort
// spells. The Slow turn limits and Globe of Invulnerability's
// barrier are rule functions, named below, that no player action calls yet.
const (
	DetectThoughtsSpell     = "detect-thoughts"
	CohortReadThoughts      = "read"
	CohortReadThoughtsAgain = "read-again"
	CohortProbeThoughts     = "probe"
	EnlargeReduceSpell      = "enlarge-reduce"

	// Enlarge/Reduce changes a creature, which Edda plays by its rules, or an object
	// that nobody wears or carries, which the storyteller plays.
	EnlargeChoice = "enlarge"
	ReduceChoice  = "reduce"
	EnlargeObject = "enlarge-object"
	ReduceObject  = "reduce-object"
	// EnlargeSeconds is the spell's duration, 1 minute of Concentration.
	EnlargeSeconds = 60
	// EnlargeSides is the die of the extra damage an enlarged weapon or Unarmed
	// Strike deals on a hit (1d4).
	EnlargeSides = 4
	// EnlargeSource is the source of every Enlarge effect.
	EnlargeSource = prefix + "spells/enlarge-reduce"
	// EnlargeAdvantage labels the Advantage Enlarge gives Strength checks and
	// Strength saving throws.
	EnlargeAdvantage = "enlarge-strength"
	// SizeKey is the trusted size fact of a character: one of the creature sizes,
	// written by the server only. Without it a character's size is unknown and
	// Enlarge is not offered for it.
	SizeKey = "srd521_size"

	// ThoughtsRangeFeet is how far Sense Thoughts reaches.
	ThoughtsRangeFeet = 30
	// ThoughtsSense is the kind of sense record Detect Thoughts reads; its
	// subject says why the creature has thoughts to sense.
	ThoughtsSense     = "thoughts"
	ThoughtsLanguage  = "language"
	ThoughtsTelepathy = "telepathy"
)

// coverage5Spells are this wave's cohort spells.
var coverage5Spells = []CohortSpell{
	// Detect Thoughts: Sense Thoughts on the cast, again with a Magic action
	// while concentrating. Read Thoughts needs free text and stays unavailable.
	{ID: DetectThoughtsSpell, Label: "Detect Thoughts", Level: 2, Casting: CastingAction, Concentration: 60, Somatic: true, MaterialText: "1 Copper Piece", Costly: true},
	// Enlarge/Reduce: one creature or loose object the caster sees within 30 feet,
	// Concentration up to 1 minute. An unwilling creature makes a Constitution save.
	{ID: EnlargeReduceSpell, Label: "Enlarge/Reduce", Level: 2, Casting: CastingAction, Concentration: EnlargeSeconds, RangeFeet: 30, Somatic: true, MaterialText: "a pinch of powdered iron"},
}

// IsCoverage5Spell reports a fifth-wave spell.
func IsCoverage5Spell(id string) bool {
	return slices.ContainsFunc(coverage5Spells, func(s CohortSpell) bool { return s.ID == id })
}

func coverage5Choices(id string) []SpellChoice {
	switch id {
	case DetectThoughtsSpell:
		return []SpellChoice{{CohortSense, "Sense Thoughts again while concentrating (Magic action; no slot)", true}, {CohortReadThoughts, "Read a current surface thought as you cast", false}, {CohortReadThoughtsAgain, "Read a current surface thought while concentrating (Magic action; no slot)", true}, {CohortProbeThoughts, "Probe the same creature on your next turn (Magic action; no slot)", true}}
	case EnlargeReduceSpell:
		return []SpellChoice{
			{ID: EnlargeChoice, Label: "Enlarge: one size larger (Strength Advantage, +1d4 weapon and Unarmed Strike damage)"},
			{ID: ReduceChoice, Label: "Reduce: one size smaller (Strength Disadvantage, −1d4 weapon and Unarmed Strike damage, minimum 1)"},
			{ID: EnlargeObject, Label: "Enlarge an object that nobody wears or carries"},
			{ID: ReduceObject, Label: "Reduce an object that nobody wears or carries"},
		}
	}
	return nil
}

func init() {
	buffSpellIDs = append(buffSpellIDs, EnlargeReduceSpell)
}

// ThoughtsBlocked reads a Sense Thoughts barrier ruling: "none", or a material
// and a thickness in inches, "stone:12". One foot of stone, dirt or wood, one
// inch of metal and any thin sheet of lead block the sense; thinner stone, dirt,
// wood or metal does not. A ruling in another form is unreadable (ok is false)
// and the creature is not sensed.
func ThoughtsBlocked(barrier string) (blocked, ok bool) {
	if barrier == "none" {
		return false, true
	}
	material, inches, found := strings.Cut(barrier, ":")
	n, err := strconv.Atoi(inches)
	if !found || err != nil || n < 1 || strconv.Itoa(n) != inches {
		return false, false
	}
	switch material {
	case "stone", "dirt", "wood":
		return n >= 12, true
	case "metal":
		return n >= 1, true
	case "lead":
		return true, true
	}
	return false, false
}

// ThoughtsSensed reports whether a creature's thoughts are sensed: it knows a
// language or is telepathic, it is within 30 feet, and no barrier blocks it.
// The sense never reads their content.
func ThoughtsSensed(subject string, distanceFeet int, barrier string) bool {
	blocked, ok := ThoughtsBlocked(barrier)
	return ok && !blocked && distanceFeet >= 0 && distanceFeet <= ThoughtsRangeFeet && (subject == ThoughtsLanguage || subject == ThoughtsTelepathy)
}

// EnlargedSize is the size one category larger than size. A Gargantuan
// creature, and a size that is not one of the six, cannot grow.
func EnlargedSize(size string) (string, bool) {
	i := slices.Index(creatureSizes, size)
	if i < 0 || i+1 >= len(creatureSizes) {
		return "", false
	}
	return creatureSizes[i+1], true
}

// ResizedCreature applies exactly one category to the verified size fact.
func ResizedCreature(size, choice string) (string, bool) {
	if choice == EnlargeChoice {
		return EnlargedSize(size)
	}
	if i := slices.Index(creatureSizes, size); choice == ReduceChoice && i > 0 {
		return creatureSizes[i-1], true
	}
	return "", false
}

const LiveReduce = "spell-reduce"

// Resize is size with a live Enlarge or Reduce on it. An empty choice, an unknown size
// and one that has no next size stay as they are.
func Resize(size, choice string) string {
	if resized, ok := ResizedCreature(size, choice); ok {
		return resized
	}
	return size
}

// ResizesObject reports a casting of Enlarge/Reduce on an object.
func ResizesObject(choice string) bool { return choice == EnlargeObject || choice == ReduceObject }

// resizeStory is Enlarge/Reduce on an object: the storyteller says whether it can be
// done and plays what it does.
func resizeStory() (StorySpell, bool) {
	spell, ok := CohortSpellByID(EnlargeReduceSpell)
	return StorySpell{CohortSpell: spell, Asks: "The object that changes size",
		Check: "Is it within 30 feet, where the caster sees it, and is nobody wearing or carrying it?",
		Tells: "How big it is now"}, ok
}

func resizeEffect(choice string) string {
	if choice == ReduceObject {
		return "The object is one size smaller, from Medium to Small for example: half as long, wide and high."
	}
	return "The object is one size larger, from Medium to Large for example: twice as long, wide and high."
}

// ResizedDamage is the d4 that Enlarge adds to, or Reduce takes from, the hit of a
// creature that isn't the player's character. It is included in the hit's damage.
type ResizedDamage struct {
	Choice string `json:"choice"`
	Dice   []int  `json:"dice"`
	Before int    `json:"before"`
	After  int    `json:"after"`
}

// ApplyResize changes the damage of a hit by a creature that Enlarge or Reduce (choice)
// has a hold on. Edda counts what a stat block does with Bludgeoning, Piercing or
// Slashing damage as an attack with the creature's weapons.
func ApplyResize(r *AttackReceipt, choice string, dice Dice) error {
	physical := r != nil && slices.Contains([]string{"bludgeoning", "piercing", "slashing"}, strings.ToLower(r.DamageType))
	if !physical || r.Outcome != "hit" && r.Outcome != "critical-hit" || choice != EnlargeChoice && choice != ReduceChoice {
		return nil
	}
	change := &ResizedDamage{Choice: choice, Before: r.Damage}
	if choice == EnlargeChoice {
		extra, err := rollExtra(r, EnlargeSides, 1, dice)
		if err != nil {
			return err
		}
		change.Dice = extra.Dice
	} else {
		rolls, total, err := RollCohortDice(1, EnlargeSides, dice)
		if err != nil {
			return err
		}
		change.Dice, r.Damage = rolls, max(1, r.Damage-total)
	}
	change.After, r.Resized = r.Damage, change
	r.SourceIDs = append(r.SourceIDs, EnlargeSource)
	return nil
}

// ResizedGear is what a character wore and carried when Enlarge or Reduce took hold of
// it: those things changed size with it, and nothing it picks up later does. Items
// counts the pieces of each stack that still have the other size.
type ResizedGear struct {
	Cast  string         `json:"cast"`
	Items map[string]int `json:"items"`
}

// ResizedGearKey holds a character's ResizedGear.
const ResizedGearKey = "srd521_resized_gear"

// HasResized reports whether the item changed size with the character whose stats these
// are. Without a record of cast, everything did.
func HasResized(stats []byte, cast, item string) bool {
	var stored struct {
		Gear *ResizedGear `json:"srd521_resized_gear"`
	}
	if json.Unmarshal(stats, &stored) != nil || stored.Gear == nil || stored.Gear.Cast != cast {
		return true
	}
	return stored.Gear.Items[item] > 0
}

type ReduceDamageReceipt struct {
	Die    int `json:"die"`
	Before int `json:"before"`
	After  int `json:"after"`
}

func ReduceActive(sheet *CharacterSheet) bool {
	return sheet != nil && slices.ContainsFunc(sheet.Capabilities, func(c Capability) bool { return c.ID == LiveReduce && c.SourceID == EnlargeSource })
}

func ReduceAppliesToHit(sheet *CharacterSheet, outcome string) bool {
	return ReduceActive(sheet) && (outcome == "hit" || outcome == "critical-hit")
}

// ApplyReduceDamage subtracts one d4 from the successful physical strike
// before Resistance and separate damage riders. Critical Hits do not double
// this subtraction; it isn't one of the attack's damage dice.
func ApplyReduceDamage(sheet *CharacterSheet, r *AttackReceipt, dice Dice) error {
	if r == nil || !ReduceAppliesToHit(sheet, r.Outcome) || dice == nil {
		return fmt.Errorf("Reduce subtracts damage only from a physical hit")
	}
	die := dice.Intn(4)
	if die < 0 || die >= 4 {
		return fmt.Errorf("invalid Reduce d4")
	}
	after := max(1, r.Damage-die-1)
	r.Reduce = &ReduceDamageReceipt{Die: die + 1, Before: r.Damage, After: after}
	r.Damage = after
	r.SourceIDs = append(r.SourceIDs, EnlargeSource)
	return nil
}

// CharacterSize reads a character's trusted size fact (SizeKey), or the size of the
// Beast that Polymorph made of it. A missing, unreadable or unknown value is "": the
// size is not inferred.
func CharacterSize(stats []byte) string {
	if f := PolymorphShape(readBuild(stats)); f != nil {
		return f.Monster.Sizes[0]
	}
	var envelope map[string]json.RawMessage
	var size string
	if json.Unmarshal(stats, &envelope) != nil || json.Unmarshal(envelope[SizeKey], &size) != nil || !ValidSize(size) {
		return ""
	}
	return size
}

// ValidSize reports one of the six creature sizes.
func ValidSize(size string) bool { return slices.Contains(creatureSizes, size) }

// SizeRank orders the creature sizes from Tiny (0), or is -1 for an unknown size.
func SizeRank(size string) int { return slices.Index(creatureSizes, size) }

// Slight reports a size that is Small or smaller.
func Slight(size string) bool { return ValidSize(size) && SizeRank(size) <= SizeRank("small") }

// EnlargeStrengthAdvantage reports a Strength check or Strength saving throw of
// a sheet that lists a live Enlarge. Attack rolls and the other abilities get
// nothing.
func EnlargeStrengthAdvantage(sheet *CharacterSheet, check Check) bool {
	return sheet != nil && sheet.EnlargedBy != "" && check.Ability == "strength" && (check.Kind == AbilityCheck || check.Kind == SavingThrow)
}

// EnlargeAppliesToHit reports a weapon attack or Unarmed Strike hit by a sheet
// that lists a live Enlarge. A miss deals nothing, and a spell attack is not a
// weapon.
func EnlargeAppliesToHit(sheet *CharacterSheet, outcome string) bool {
	return sheet != nil && sheet.EnlargedBy != "" && (outcome == "hit" || outcome == "critical-hit")
}

// ApplyEnlargeDamage rolls the extra 1d4 an enlarged weapon or Unarmed Strike
// deals on a hit, in the damage type of the attack; a Critical Hit doubles the
// die. It records the extra apart from the weapon's own damage, which it leaves
// unchanged, so the target's Resistance applies to each part on its own.
func ApplyEnlargeDamage(sheet *CharacterSheet, r *AttackReceipt, dice Dice) error {
	if r == nil || !EnlargeAppliesToHit(sheet, r.Outcome) {
		return fmt.Errorf("Enlarge adds damage only to a hit by an enlarged weapon or an Unarmed Strike")
	}
	before := r.Damage
	extra, err := rollExtra(r, EnlargeSides, 1, dice)
	if err != nil {
		return err
	}
	r.Damage = before
	extra.DamageType = r.DamageType
	r.Enlarge = extra
	r.SourceIDs = append(r.SourceIDs, EnlargeSource)
	return nil
}

// ---- Slow's turn limits (#1402) ----

const (
	// SlowSomaticFailurePercent is the chance a Slowed creature's spell with a
	// Somatic component fails: its gestures are too slow.
	SlowSomaticFailurePercent = 25
	// SlowAttackLimit is the attacks the Attack action allows a Slowed creature.
	SlowAttackLimit = 1
	// SlowDexteritySavePenalty is the penalty to its Dexterity saving throws
	// (the Armor Class penalty is SlowArmorPenalty, the same 2).
	SlowDexteritySavePenalty = SlowArmorPenalty
)

// SlowTurnRefusal is why a Slowed creature's second action or Bonus Action of a
// turn is refused.
const SlowTurnRefusal = "A Slowed creature can take an action or a Bonus Action on its turn, not both."

// SlowTurnReason refuses the second of an action and a Bonus Action on one turn
// of a Slowed creature: it can take an action or a Bonus Action, not both. The
// next argument is "action" or "bonus-action"; anything else is refused.
func SlowTurnReason(actionTaken, bonusTaken bool, next string) string {
	switch next {
	case "action":
		if bonusTaken {
			return SlowTurnRefusal
		}
	case "bonus-action":
		if actionTaken {
			return SlowTurnRefusal
		}
	default:
		return "A Slowed creature's turn limit names an action or a Bonus Action."
	}
	return ""
}

// SlowAttacks is how many attacks a Slowed creature makes with the Attack
// action, however many it would otherwise make.
func SlowAttacks(requested int) int {
	return min(max(requested, 0), SlowAttackLimit)
}

// SlowCastReceipt is the Somatic-failure draw of one spell a Slowed creature
// casts. A failed cast still spends the casting's costs: nothing is refunded.
type SlowCastReceipt struct {
	Somatic bool `json:"somatic"`
	// Percent is the d100 drawn, 0 when the spell has no Somatic component and
	// nothing was drawn.
	Percent int  `json:"percent,omitempty"`
	Failed  bool `json:"failed"`
	// CostSpent is true: the slot, the action and the components are used up
	// whether the spell fails or not.
	CostSpent bool     `json:"cost_spent"`
	SourceIDs []string `json:"source_ids"`
}

// RollSlowCast draws the 25 percent chance a Slowed creature's spell fails. A
// spell with no Somatic component draws nothing and cannot fail this way. A
// draw of 25 or less fails: the creature's gestures are too slow.
func RollSlowCast(somatic bool, dice Dice) (SlowCastReceipt, error) {
	r := SlowCastReceipt{Somatic: somatic, CostSpent: true, SourceIDs: []string{prefix + "spells/slow"}}
	if !somatic {
		return r, nil
	}
	if dice == nil {
		return r, fmt.Errorf("dice source required")
	}
	v := dice.Intn(100)
	if v < 0 || v >= 100 {
		return r, fmt.Errorf("invalid d100")
	}
	r.Percent = v + 1
	r.Failed = r.Percent <= SlowSomaticFailurePercent
	return r, nil
}

// ---- Fly's ending fall (#1336) ----

// FlyEnd is the facts a ruling states when a Fly spell ends on a creature.
// The GM supplies the altitude. Movement alone never implies a height.
type FlyEnd struct {
	// AloftFeet is the stated height above the ground; nil means the height is
	// unknown. 0 is grounded.
	AloftFeet *int
	// OtherFlySources is the count of other live sources that keep the creature
	// aloft: another Fly cast, a Fly Speed it has of its own, Levitate.
	OtherFlySources int
	// CanStopFall says a ruled reaction or feature stops the fall, such as a
	// Feather Fall cast in time.
	CanStopFall bool
}

// FlyEndOutcome is what happens to the creature as its Fly ends.
type FlyEndOutcome struct {
	// Falls says the creature falls; HeightFeet is the fall.
	Falls      bool
	HeightFeet int
	Reason     string
}

// ResolveFlyEnd decides a Fly ending on one creature: it falls only if it is
// aloft, nothing else keeps it up and nothing stops the fall. An unknown height
// is not inferred: the outcome asks for a ruling. The spell ending removes only
// its own effect, so another Fly source is never deleted and the creature,
// still aloft, does not fall.
func ResolveFlyEnd(e FlyEnd) (FlyEndOutcome, error) {
	switch {
	case e.AloftFeet == nil:
		return FlyEndOutcome{Reason: "Clarify the creature's height above the ground before its Fly ends."}, fmt.Errorf("unknown height")
	case *e.AloftFeet < 0:
		return FlyEndOutcome{Reason: "A height below the ground is not a height."}, fmt.Errorf("negative height")
	case *e.AloftFeet == 0:
		return FlyEndOutcome{Reason: "The creature is on the ground: it does not fall."}, nil
	case e.OtherFlySources > 0:
		return FlyEndOutcome{Reason: "Another source keeps the creature aloft: it does not fall."}, nil
	case e.CanStopFall:
		return FlyEndOutcome{Reason: "The creature can stop the fall: it does not fall."}, nil
	}
	return FlyEndOutcome{Falls: true, HeightFeet: *e.AloftFeet, Reason: "The spell ends while the creature is aloft: it falls."}, nil
}

// ---- Globe of Invulnerability's barrier (#1345) ----

const (
	// GlobeRadiusFeet is the immobile Emanation's radius.
	GlobeRadiusFeet = 10
	// GlobeBaseSpellLevel is the highest spell level a slot 6 Globe stops; each
	// slot level above 6 adds one (GlobeStops).
	GlobeBaseSpellLevel = 5
)

// GlobeStops is the highest spell level a Globe of Invulnerability cast with
// slot stops.
func GlobeStops(slot int) int { return GlobeBaseSpellLevel + max(0, slot-6) }

// GlobeBlocks reports whether a Globe of Invulnerability cast with slot keeps
// a spell from affecting a creature. Only a spell of level 5 or less (more with
// a higher slot) that a caster standing outside the Emanation casts at a target
// inside it is stopped; a spell cast from inside, one of a higher level, an
// attack that is not a spell and a target outside are not. Targeting stays legal
// and the spell simply has no effect, and an area spell leaves the inside out.
func GlobeBlocks(slot, spellLevel int, isSpell, casterInside, targetInside bool) bool {
	return isSpell && !casterInside && targetInside && spellLevel <= GlobeStops(slot)
}
