package srd521

import (
	"fmt"
	"slices"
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
	// Berserker is the one Barbarian subclass in the pinned source.
	Berserker = "berserker"

	primalKnowledgeSource = prefix + "barbarian/primal-knowledge"
	brutalStrikeSource    = prefix + "barbarian/brutal-strike"
	frenzySource          = subclassCatalogue + "feature/barbarian/berserker/frenzy"

	// PrimalKnowledgeStrength labels the Strength a check uses in place of
	// the skill's ability.
	PrimalKnowledgeStrength = "Strength (Primal Knowledge)"
	brutalStrikeSides       = 10
	frenzySides             = 6
)

// The Brutal Strike effects of level 9. Edda records the chosen one; its
// consequence is a later item (#451, #452), so it changes nothing yet.
const (
	BrutalForcefulBlow  = "forceful-blow"
	BrutalHamstringBlow = "hamstring-blow"
)

// BrutalStrikeEffects lists the effects a level 9 Brutal Strike chooses from.
var BrutalStrikeEffects = []string{BrutalForcefulBlow, BrutalHamstringBlow}

// PrimalKnowledgeSkills are the skills whose checks may use Strength while
// the Barbarian rages.
var PrimalKnowledgeSkills = []string{"acrobatics", "intimidation", "perception", "stealth", "survival"}

// ExtraDamage is a feature's extra damage dice on one hit.
type ExtraDamage struct {
	Dice   []int `json:"dice"`
	Damage int   `json:"damage"`
	// Effect is the chosen Brutal Strike effect, which is recorded but not
	// yet applied.
	Effect string `json:"effect,omitempty"`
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
func BrutalStrikeReason(sheet *CharacterSheet, reckless bool, disadvantage []string) string {
	switch {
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
