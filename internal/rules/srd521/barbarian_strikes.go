package srd521

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Brutal Strike, Primal Knowledge and the Path of the Berserker's Frenzy
// (SRD 5.2.1 PDF pp. 29-30; adapted, see Attribution) on the isolated
// Barbarian.
const (
	// FeaturePrimalKnowledge is the level 3 Barbarian feature.
	FeaturePrimalKnowledge = "primal-knowledge"
	// FeatureBrutalStrike is the level 9 Barbarian feature.
	FeatureBrutalStrike = "brutal-strike"
	// FeatureFrenzy is the level 3 Path of the Berserker feature.
	FeatureFrenzy = "frenzy"
	// FeatureRetaliation is the level 10 Path of the Berserker feature: when a
	// creature within 5 feet damages the Barbarian, its Reaction makes one
	// melee attack against that creature.
	FeatureRetaliation = "retaliation"
	// RetaliationLevel is the Barbarian level that has it.
	RetaliationLevel = 10
	// Berserker is the one Barbarian subclass in the pinned source.
	Berserker = "berserker"

	primalKnowledgeSource = prefix + "barbarian/primal-knowledge"
	brutalStrikeSource    = prefix + "barbarian/brutal-strike"
	frenzySource          = subclassCatalogue + "feature/barbarian/berserker/frenzy"
	// RetaliationSource is Retaliation's source key.
	RetaliationSource = subclassCatalogue + "feature/barbarian/berserker/retaliation"

	// PrimalKnowledgeStrength labels the Strength a check uses in place of
	// the skill's ability.
	PrimalKnowledgeStrength = "Strength (Primal Knowledge)"
	brutalStrikeSides       = 10
	frenzySides             = 6
)

// The Brutal Strike effects: Forceful Blow and Hamstring Blow from level 9,
// Staggering Blow and Sundering Blow from level 13 (Improved Brutal Strike).
// The encounter applies all four (#452, #455, #456).
const (
	BrutalForcefulBlow   = "forceful-blow"
	BrutalHamstringBlow  = "hamstring-blow"
	BrutalStaggeringBlow = "staggering-blow"
	BrutalSunderingBlow  = "sundering-blow"

	// ForcefulBlowFeet is how far Forceful Blow pushes the target, and
	// HamstringFeet how much Speed Hamstring Blow takes.
	ForcefulBlowFeet = 15
	HamstringFeet    = 15

	improvedBrutalStrikeSource = prefix + "barbarian/improved-brutal-strike"
	// followPrefix starts the Forceful Blow entry part that moves the
	// Barbarian toward the pushed target: "follow-10".
	followPrefix = "follow-"
)

// BrutalStrikeEffects lists every Brutal Strike effect an entry may name.
var BrutalStrikeEffects = []string{BrutalForcefulBlow, BrutalHamstringBlow, BrutalStaggeringBlow, BrutalSunderingBlow}

// BrutalEffectNames are the effects' display names.
var BrutalEffectNames = map[string]string{BrutalForcefulBlow: "Forceful Blow", BrutalHamstringBlow: "Hamstring Blow", BrutalStaggeringBlow: "Staggering Blow", BrutalSunderingBlow: "Sundering Blow"}

// BrutalEffectReason names why the sheet can't choose effect, or "".
func BrutalEffectReason(sheet *CharacterSheet, effect string) string {
	switch effect {
	case BrutalForcefulBlow, BrutalHamstringBlow:
		return ""
	case BrutalStaggeringBlow, BrutalSunderingBlow:
		if !HasFeature(sheet, FeatureImprovedBrutalStrike) {
			return BrutalEffectNames[effect] + " needs a Barbarian of level 13."
		}
		return ""
	}
	return "Unsupported Brutal Strike effect."
}

// FollowEntry is the Forceful Blow entry part that moves feet toward the target.
func FollowEntry(feet int) string { return followPrefix + strconv.Itoa(feet) }

// parseFollow reads a "follow-N" entry part: N is a positive multiple of 5.
func parseFollow(part string) (int, bool) {
	n, err := strconv.Atoi(strings.TrimPrefix(part, followPrefix))
	return n, err == nil && n >= 5 && n%5 == 0 && FollowEntry(n) == part
}

// PrimalKnowledgeSkills are the skills whose checks may use Strength while
// the Barbarian rages.
var PrimalKnowledgeSkills = []string{"acrobatics", "intimidation", "perception", "stealth", "survival"}

// ExtraDamage is a feature's extra damage dice on one hit.
type ExtraDamage struct {
	Dice   []int `json:"dice"`
	Damage int   `json:"damage"`
	// Effect is the chosen Brutal Strike effect. FollowFeet is the move
	// toward a target Forceful Blow pushed.
	Effect     string `json:"effect,omitempty"`
	FollowFeet int    `json:"follow_feet,omitempty"`
	// DamageType, Taken and Resistance describe a separate damage part, such as
	// Radiant Strikes': the type, what the target took after any Resistance
	// and the halving that applied.
	DamageType string             `json:"damage_type,omitempty"`
	Taken      int                `json:"taken,omitempty"`
	Resistance *ResistanceReceipt `json:"resistance,omitempty"`
}

// PrimalKnowledgeApplies reports a check that may use Strength in place of
// its skill's ability: the sheet has Primal Knowledge, its holder rages and
// the skill is one of the five. The player chooses it for each check.
func PrimalKnowledgeApplies(sheet *CharacterSheet, check Check) bool {
	return check.Kind == AbilityCheck && check.Raging && check.Ability == "strength" && skillAbilities[check.Skill] != "strength" && slices.Contains(PrimalKnowledgeSkills, check.Skill) && HasFeature(sheet, FeaturePrimalKnowledge)
}

// primalKnowledgeModifier is the skill's modifier with Strength in place of
// its ability. Proficiency in the skill stays.
func primalKnowledgeModifier(sheet *CharacterSheet, skill string) (Value, bool) {
	value, ok := sheet.Skills[skill]
	if !ok {
		return Value{}, false
	}
	terms := []Term{{Label: PrimalKnowledgeStrength, Value: sheet.Abilities["strength"].Modifier.Value, SourceID: primalKnowledgeSource}}
	for _, t := range value.Derivation {
		if t.Label != skillAbilities[skill] {
			terms = append(terms, t)
		}
	}
	return derived(terms...), true
}

// BrutalStrikeReason names why this attack can't be a Brutal Strike, or "".
// reckless says the player attacks recklessly this turn, and disadvantage
// lists what gives the roll Disadvantage.
func BrutalStrikeReason(sheet *CharacterSheet, effect string, reckless bool, disadvantage []string) string {
	switch {
	case HasFeature(sheet, FeatureBrutalStrike) && BrutalEffectReason(sheet, effect) != "":
		return BrutalEffectReason(sheet, effect)
	case !HasFeature(sheet, FeatureBrutalStrike):
		return "Brutal Strike needs a Barbarian of level 9."
	case !reckless:
		return "Brutal Strike needs a Reckless Attack this turn."
	case len(disadvantage) > 0:
		return "Brutal Strike can't be used on an attack roll with Disadvantage."
	}
	return ""
}

// ApplyBrutalStrike adds Brutal Strike's die to a hit: 1d10 of the attack's
// own damage type, rolled twice on a Critical Hit. The caller rolled the
// attack without Advantage. A miss deals nothing and applies no effect.
func ApplyBrutalStrike(r *AttackReceipt, effect string, dice Dice) error {
	if !slices.Contains(BrutalStrikeEffects, effect) {
		return fmt.Errorf("unsupported Brutal Strike effect")
	}
	if r.Outcome == "miss" {
		return nil
	}
	extra, err := rollExtra(r, brutalStrikeSides, 1, dice)
	if err != nil {
		return err
	}
	extra.Effect = effect
	r.BrutalStrike = extra
	r.SourceIDs = append(r.SourceIDs, brutalStrikeSource)
	if effect == BrutalStaggeringBlow || effect == BrutalSunderingBlow {
		r.SourceIDs = append(r.SourceIDs, improvedBrutalStrikeSource)
	}
	return nil
}

// FrenzyApplies reports a hit Frenzy adds to: a Berserker's Strength attack
// on its own turn while raging and attacking recklessly, the first target it
// hits this turn.
func FrenzyApplies(sheet *CharacterSheet, r *AttackReceipt, raging, reckless, ownTurn, firstHit bool, ability string) bool {
	return HasFeature(sheet, FeatureFrenzy) && r != nil && r.Outcome != "miss" && raging && reckless && ownTurn && firstHit && ability == "strength"
}

// ApplyFrenzy adds Frenzy's dice: as many d6s as the Rage Damage bonus, of
// the attack's own damage type, rolled twice on a Critical Hit.
func ApplyFrenzy(sheet *CharacterSheet, r *AttackReceipt, dice Dice) error {
	count := RageDamage(sheet)
	if count == 0 {
		return fmt.Errorf("Frenzy needs Rage Damage")
	}
	extra, err := rollExtra(r, frenzySides, count, dice)
	if err != nil {
		return err
	}
	r.Frenzy = extra
	r.SourceIDs = append(r.SourceIDs, frenzySource)
	return nil
}

// rollExtra rolls count dice, twice as many on a Critical Hit, and adds them
// to the hit's damage.
func rollExtra(r *AttackReceipt, sides, count int, dice Dice) (*ExtraDamage, error) {
	if dice == nil {
		return nil, fmt.Errorf("dice source required")
	}
	if r.Outcome == "critical-hit" {
		count *= 2
	}
	extra := &ExtraDamage{Dice: []int{}}
	for range count {
		v := dice.Intn(sides)
		if v < 0 || v >= sides {
			return nil, fmt.Errorf("invalid d%d", sides)
		}
		extra.Dice = append(extra.Dice, v+1)
		extra.Damage += v + 1
	}
	r.Damage += extra.Damage
	return extra, nil
}
