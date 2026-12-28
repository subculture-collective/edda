package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// The first wave of Sorcerer and Wizard spells (SRD 5.2.1 PDF pp. 113-116;
// adapted, see Attribution): Blindness/Deafness, Chain Lightning, Charm
// Monster, Charm Person, Chill Touch, Chromatic Orb, Circle of Death and Color
// Spray. They are cohort spells: a Sorcerer or Wizard whose printed list names
// one casts it through the spell cohort path with no other change.
const (
	BlindnessDeafnessSpell = "blindness-deafness"
	ChainLightningSpell    = "chain-lightning"
	CharmMonsterSpell      = "charm-monster"
	CharmPersonSpell       = "charm-person"
	ChillTouchSpell        = "chill-touch"
	ChromaticOrbSpell      = "chromatic-orb"
	CircleOfDeathSpell     = "circle-of-death"
	ColorSpraySpell        = "color-spray"

	// Trusted sources of the conditions and effects these spells give.
	BlindnessDeafnessSource = prefix + "spells/blindness-deafness"
	CharmMonsterSource      = prefix + "spells/charm-monster"
	CharmPersonSource       = prefix + "spells/charm-person"
	ChillTouchSource        = prefix + "spells/chill-touch"
	ColorSpraySource        = prefix + "spells/color-spray"

	// ChainLinkFeet is how far from the first target Chain Lightning, and from
	// the prior target Chromatic Orb, reaches the next one.
	ChainLinkFeet = 30
	// ChainFirstRangeFeet is how far away Chain Lightning's first target can be.
	ChainFirstRangeFeet = 150
	// ChainLightningOthers is how many other targets the first bolt reaches.
	ChainLightningOthers = 3

	// BlackPearlPowderID is the 500+ GP powder Circle of Death needs. It is
	// not consumed.
	BlackPearlPowderID    = "black-pearl-powder"
	BlackPearlPowderMinGP = 500
	// ChromaticDiamondMinGP is the price of Chromatic Orb's diamond, which the
	// cast does not consume.
	ChromaticDiamondMinGP = 50

	// EncounterRoundsPerMinute is how many 6-second rounds make a minute.
	EncounterRoundsPerMinute = 10
)

// ChromaticOrbTypes are the damage types Chromatic Orb offers.
var ChromaticOrbTypes = strings.Fields("acid cold fire lightning poison thunder")

// OwnedComponent is a priced Material component a cast needs and does not use
// up. The server finds it among the caster's recorded items.
type OwnedComponent struct {
	ItemID string
	MinGP  int
	Text   string
}

// OwnedComponentOf returns the priced, unconsumed component a spell needs.
func OwnedComponentOf(spell string) (OwnedComponent, bool) {
	switch spell {
	case CircleOfDeathSpell:
		return OwnedComponent{BlackPearlPowderID, BlackPearlPowderMinGP, "powder of crushed black pearl"}, true
	case ChromaticOrbSpell:
		return OwnedComponent{RevivifyDiamondID, ChromaticDiamondMinGP, "a diamond"}, true
	case ArcaneSwordSpell:
		return OwnedComponent{ArcaneSwordFocusID, ArcaneSwordFocusGP, "a miniature sword"}, true
	}
	return OwnedComponent{}, false
}

// Affliction is one spell that gives a condition to chosen creatures for a
// fixed span, without Concentration. The save is Wisdom or Constitution.
type Affliction struct {
	// Source is the trusted source of the condition instance.
	Source  string
	Ability string
	// Seconds is the duration.
	Seconds int
	// Repeat marks a save at the end of each of the creature's turns that ends
	// the spell on it.
	Repeat bool
	// Beast restricts the spell to Beasts, like Humanoid.
	Beast bool
	// DamageSave marks a spell whose target repeats the save each time it
	// takes damage.
	DamageSave bool
	// DamageEnds marks a spell the caster's damage ends.
	DamageEnds bool
	// Humanoid marks a spell that affects Humanoids only.
	Humanoid bool
	// Creator marks a condition tied to the caster (Charmed).
	Creator bool
	// NoSave marks a spell whose first effect needs no saving throw; Ability is
	// then only the repeated save (Power Word Stun).
	NoSave bool
	// Concentration marks a condition that lasts only while the caster
	// concentrates (Flesh to Stone).
	Concentration bool
	// SlowOnSave marks a spell whose successful save still takes the creature's
	// Speed until the start of the caster's next turn (Flesh to Stone).
	SlowOnSave bool
	// ConstructSucceeds marks a spell a Construct passes without rolling; the
	// creature's ruling must state whether it is one.
	ConstructSucceeds bool
	// FightAdvantage marks a save made with Advantage while the caster or its
	// allies fight the creature, which an active encounter means, though the
	// caster's damage doesn't end the spell (Dominate Person and Monster).
	FightAdvantage bool
	// PlainSave marks a spell the caster's damage ends whose save a fight gives
	// no Advantage on (Suggestion).
	PlainSave bool
	// Spares is how many seconds a creature that succeeds is immune to it.
	Spares int
	// Flees marks a Frightened creature that spends its turns fleeing.
	Flees bool
}

var afflictions = map[string]Affliction{
	BlindnessDeafnessSpell: {Source: BlindnessDeafnessSource, Ability: "constitution", Seconds: 60, Repeat: true},
	CharmPersonSpell:       {Source: CharmPersonSource, Ability: "wisdom", Seconds: 3600, DamageEnds: true, Humanoid: true, Creator: true},
	CharmMonsterSpell:      {Source: CharmMonsterSource, Ability: "wisdom", Seconds: 3600, DamageEnds: true, Creator: true},
	// Power Word Stun's condition has no fixed duration; it saves each turn.
	PowerWordStunSpell: {Source: PowerWordStunSource, Ability: "constitution", Repeat: true, NoSave: true},
	// Flesh to Stone: Restrained for up to a minute of concentration; a creature
	// that saves has its Speed taken until the start of the caster's next turn.
	// The Restrained creature saves at the end of each of its turns; see
	// FleshToStoneTally.
	FleshToStoneSpell: {Source: FleshToStoneSource, Ability: "constitution", Seconds: 60, Repeat: true, Concentration: true, SlowOnSave: true, ConstructSucceeds: true},
	HoldPersonSpell:   {Source: HoldPersonSource, Ability: "wisdom", Seconds: 60, Repeat: true, Humanoid: true, Concentration: true},
	HoldMonsterSpell:  {Source: HoldMonsterSource, Ability: "wisdom", Seconds: 60, Repeat: true, Concentration: true},
	// Sleep repeats its save once: a creature that fails it falls Unconscious
	// (SleepUnconscious) and makes no more.
	SleepSpell: {Source: SleepSource, Ability: "wisdom", Seconds: 60, Repeat: true, DamageEnds: true, PlainSave: true, Concentration: true},
	// A creature under Irresistible Dance repeats the save with its action.
	IrresistibleDanceSpell: {Source: IrresistibleDanceSource, Ability: "wisdom", Seconds: 60, Repeat: true, Creator: true, Concentration: true},
}

// AfflictionByID returns an affliction spell's contract.
func AfflictionByID(id string) (Affliction, bool) {
	a, ok := afflictions[id]
	return a, ok
}

// AfflictionSeconds is how long an affliction cast with slot lasts: the
// spell's own span, or for the Dominate spells the span their slot gives.
// Zero means no fixed duration for Power Word Stun.
func AfflictionSeconds(spell string, slot int) int {
	if IsDominateSpell(spell) {
		return DominateSeconds(spell, slot)
	}
	if spell == MassSuggestionSpell {
		return MassSuggestionSeconds(slot)
	}
	a, _ := AfflictionByID(spell)
	return a.Seconds
}

// AfflictionTargets is how many creatures an affliction spell takes with slot.
func AfflictionTargets(spell string, slot int) int {
	switch spell {
	case BlindnessDeafnessSpell:
		return max(1, slot-1)
	case HoldPersonSpell, HoldMonsterSpell:
		return HoldTargets(spell, slot)
	case CharmPersonSpell:
		return max(1, slot)
	case CharmMonsterSpell:
		return max(1, slot-3)
	case MassSuggestionSpell:
		return MassSuggestionTargets
	case BanishmentSpell:
		return BanishmentTargets(slot)
	}
	return 1
}

// AfflictionCondition is the condition the cast gives: Charmed for a charm, and
// the chosen Blinded or Deafened for Blindness/Deafness.
func AfflictionCondition(spell, choice string) string {
	switch spell {
	case CharmPersonSpell, CharmMonsterSpell, DominateBeastSpell, DominatePersonSpell, DominateMonsterSpell, SuggestionSpell, MassSuggestionSpell, CompulsionSpell, ModifyMemorySpell, IrresistibleDanceSpell:
		return ConditionCharmed
	case BanishmentSpell, SleepSpell:
		return ConditionIncapacitated
	case ContagionSpell:
		return ConditionPoisoned
	case WandOfParalysisID, HoldPersonSpell, HoldMonsterSpell:
		return ConditionParalyzed
	case PowerWordStunSpell:
		return ConditionStunned
	case FleshToStoneSpell:
		return ConditionRestrained
	case BlindnessDeafnessSpell:
		if choice == ConditionBlinded || choice == ConditionDeafened {
			return choice
		}
	case ImprisonmentSpell:
		switch choice {
		case PrisonChains:
			return ConditionRestrained
		case PrisonSlumber:
			return ConditionUnconscious
		}
	}
	return itemStrikes[spell].condition
}

// AfflictionInstance is the source-bound condition instance one creature gets.
func AfflictionInstance(spell, choice, castID, caster string) (ConditionInstance, bool) {
	a, ok := AfflictionByID(spell)
	condition := AfflictionCondition(spell, choice)
	if !ok || condition == "" || castID == "" {
		return ConditionInstance{}, false
	}
	i := ConditionInstance{ID: spell + ":" + castID, Condition: condition, Source: a.Source}
	if a.Creator {
		if caster == "" {
			return ConditionInstance{}, false
		}
		i.Creator = caster
	}
	return i, true
}

// SleepUnconscious is the instance a creature gets that fails Sleep's second
// save, in place of the Incapacitated one.
func SleepUnconscious(castID string) ConditionInstance {
	return ConditionInstance{ID: SleepSpell + ":" + castID + ":" + ConditionUnconscious, Condition: ConditionUnconscious, Source: SleepSource}
}

// AfflictionLine words what a failed save did.
func AfflictionLine(spell, choice string) string {
	if line := heldLine(spell, choice); line != "" {
		return line
	}
	switch spell {
	case BlindnessDeafnessSpell:
		return fmt.Sprintf("is %s for up to 1 minute and saves again at the end of each of its turns", choice)
	case PowerWordStunSpell:
		return "is Stunned and saves again at the end of each of its turns"
	case HoldPersonSpell, HoldMonsterSpell:
		return "has the Paralyzed condition, and saves again at the end of each of its turns"
	case SleepSpell:
		return "is Incapacitated until the end of its next turn, then saves again"
	case WandOfParalysisID:
		return "is Paralyzed for up to 1 minute and saves again at the end of each of its turns"
	case FleshToStoneSpell:
		return "is Restrained while you concentrate, for up to 1 minute, and saves again at the end of each of its turns: three failures turn it to stone, three successes end the spell"
	case CharmPersonSpell, CharmMonsterSpell:
		return "is Charmed by you and regards you as a friendly acquaintance for up to 1 hour; it can't attack you, and your or your allies' damage ends it"
	case SuggestionSpell, MassSuggestionSpell:
		line := "is Charmed and follows your suggestion: "
		if choice == SuggestLeave {
			line += "it goes away from you on each of its turns"
		} else {
			line += "it stays where it is and does nothing on its turns"
		}
		return line + "; your or your allies' damage ends it"
	case DominateBeastSpell, DominatePersonSpell, DominateMonsterSpell:
		return "is Charmed by you while you concentrate, for the span your slot gives, and saves again each time it takes damage"
	}
	if line := itemStrikes[spell].line; line != "" {
		return line
	}
	return saveLine(spell, choice)
}

// Flesh to Stone's repeated saves (SRD 5.2.1 PDF p. 133). The successes and
// failures need not be consecutive.
const (
	FleshToStoneSaves = 3
	// StoneEnds is three successes: the spell ends on the creature.
	StoneEnds = "ends"
	// StonePetrifies is three failures: the creature is Petrified for the
	// spell's duration.
	StonePetrifies = "petrified"
)

// FleshToStoneTally counts one repeated save and returns the new counts and
// StoneEnds, StonePetrifies or "" when the spell goes on.
func FleshToStoneTally(successes, failures int, success bool) (int, int, string) {
	if success {
		successes++
	} else {
		failures++
	}
	switch {
	case successes >= FleshToStoneSaves:
		return successes, failures, StoneEnds
	case failures >= FleshToStoneSaves:
		return successes, failures, StonePetrifies
	}
	return successes, failures, ""
}

// FleshToStonePetrified is the Petrified instance three failed saves give, tied
// to the cast.
func FleshToStonePetrified(castID string) ConditionInstance {
	return ConditionInstance{ID: FleshToStoneSpell + ":petrified:" + castID, Condition: ConditionPetrified, Source: FleshToStoneSource}
}

// ChillTouchBlocksHealing is the rider text of a Chill Touch hit.
const ChillTouchBlocksHealing = "it can't regain Hit Points until the end of your next turn"

// ChromaticBounces reports whether a hit's damage dice let the orb leap: at
// least two of the dice show the same number.
func ChromaticBounces(dice []int) bool {
	for i, d := range dice {
		if slices.Contains(dice[i+1:], d) {
			return true
		}
	}
	return false
}

// ChromaticLeaps is how many times the orb can leap after its first target:
// one for a level 1 slot, and one more for each slot level above it.
func ChromaticLeaps(slot int) int { return max(0, slot) }

// ChromaticTargets is how many creatures a Chromatic Orb cast can name in all.
func ChromaticTargets(slot int) int { return 1 + ChromaticLeaps(slot) }

// ChainLightningTargets is how many creatures Chain Lightning names with slot:
// the first, up to three others, and one more for each slot level above 6.
func ChainLightningTargets(slot int) int {
	return 1 + ChainLightningOthers + max(0, slot-6)
}

// ChainDamage is Chain Lightning's damage: 10d8 Lightning, rolled once for every
// target. A higher slot adds a leaping bolt, not damage.
func ChainDamage(spell CohortSpell, slot int, dice Dice) (DamageRoll, error) {
	if spell.ID != ChainLightningSpell || slot < spell.Level || slot > 9 {
		return DamageRoll{}, fmt.Errorf("unsupported chain damage")
	}
	rolls, total, _, err := RollSpellDamage(10, 8, "lightning", dice)
	return DamageRoll{Type: "lightning", Dice: rolls, Total: total}, err
}

// ChainSave is Chain Lightning's Dexterity save damage: all on a failure, half
// on a success.
func ChainSave(total int, success bool) int {
	if success {
		return total / 2
	}
	return total
}

// CharmAwareKey holds, in a creature's properties, what it knows after a charm
// on it ended: who charmed it. Nothing else reads it back into a receipt.
const CharmAwareKey = "srd521_charm_aware"

// CharmAwareness is a creature's knowledge that the caster charmed it. From is
// the campaign second it knows it from, when the charm runs out by itself, or 0
// for a charm that is over.
type CharmAwareness struct {
	CastID   string `json:"cast_id"`
	CasterID string `json:"caster_id"`
	Spell    string `json:"spell"`
	From     int    `json:"from,omitempty"`
}
