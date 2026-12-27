package srd521

import (
	"fmt"
)

// Cutting Words (SRD 5.2.1 PDF p. 35; adapted, see Attribution): the College of
// Lore Bard, from level 3, may use a Reaction and one Bardic Inspiration use
// when a creature it can see within 60 feet makes a damage roll or succeeds on
// an ability check or attack roll. It rolls its Bardic Inspiration die and
// subtracts it from that roll. A foe's hit on the Bard waits for the decision
// before any damage (this file). A foe's hit on another creature and its
// successful ability check hold the action they belong to (held_rolls.go). It has
// no hearing, language or charm-immunity condition and no saving-throw trigger.
const (
	// FeatureCuttingWords is the level 3 College of Lore feature.
	FeatureCuttingWords = "cutting-words"
	// CollegeOfLore is the Bard's one subclass in the pinned source.
	CollegeOfLore = "college-of-lore"
	// CuttingWordsAction takes the Reaction against the pending hit; the entry
	// names the roll the die is subtracted from.
	CuttingWordsAction = "combat-cutting-words"
	// CuttingWordsAttack subtracts from the attack roll; CuttingWordsDamage from
	// the damage roll.
	CuttingWordsAttack = "attack"
	CuttingWordsDamage = "damage"
	// CuttingWordsRangeFeet is how far the creature may be.
	CuttingWordsRangeFeet = 60

	cuttingWordsSource = prefix + "bard/college-of-lore/cutting-words"
	cuttingWordsLevel  = 3
)

// CuttingWordsReceipt is the public account of one use.
type CuttingWordsReceipt struct {
	RulesVersion string `json:"rules_version"`
	Kind         string `json:"kind"`
	// Roll is "attack" or "damage".
	Roll string `json:"roll"`
	// DieSides is the Bardic Inspiration die; Die is the face rolled.
	DieSides int `json:"die_sides"`
	Die      int `json:"die"`
	// Before and After are the attack total or the damage it was subtracted from.
	Before int `json:"before"`
	After  int `json:"after"`
	// ArmorClass is the AC the attack total met; it is 0 for a damage roll.
	ArmorClass int `json:"armor_class,omitempty"`
	// OutcomeBefore and OutcomeAfter are the attack's outcome around an attack
	// roll's reduction.
	OutcomeBefore string   `json:"outcome_before,omitempty"`
	OutcomeAfter  string   `json:"outcome_after,omitempty"`
	UsesBefore    int      `json:"uses_before"`
	UsesAfter     int      `json:"uses_after"`
	SourceIDs     []string `json:"source_ids"`
}

// CuttingWordsReason names why the Bard cannot use Cutting Words against the
// attack now, or "". The caller checks the Reaction, the conditions and that the
// foe is seen within 60 feet.
func CuttingWordsReason(b *Build, sheet *CharacterSheet, attack *AttackReceipt) string {
	if reason := bardFeatureReason(b, sheet, FeatureCuttingWords, "Cutting Words"); reason != "" {
		return reason
	}
	if current, _ := BardicInspirationUsesLeft(sheet); current < 1 {
		return "No Bardic Inspiration use remains."
	}
	if attack == nil || attack.Outcome == "miss" {
		return "Cutting Words answers an attack roll that succeeds or a damage roll."
	}
	return ""
}

// CanCuttingWords reports a waiting hit the sheet's Bard may answer with Cutting
// Words: the feature, a use left and an attack that did not miss. The caller
// checks the Reaction, the conditions and that the attacker is seen within 60
// feet.
func CanCuttingWords(sheet *CharacterSheet, attack *AttackReceipt) bool {
	current, _ := BardicInspirationUsesLeft(sheet)
	return HasFeature(sheet, FeatureCuttingWords) && sheet.HP.Value >= 1 && current >= 1 && attack != nil && attack.Outcome != "miss"
}

// CuttingWordsDie is the die that the sheet's Bard can subtract from another
// creature's roll with Cutting Words, or 0 without the feature or a use left.
func CuttingWordsDie(sheet *CharacterSheet) int {
	if current, _ := BardicInspirationUsesLeft(sheet); !HasFeature(sheet, FeatureCuttingWords) || sheet.HP.Value < 1 || current < 1 {
		return 0
	}
	return BardicInspirationDie(LevelIn(sheet, "bard"))
}

// ResolveCuttingWords rolls the Bardic Inspiration die, subtracts it from the
// named roll of the waiting hit and spends one use (in b only). A reduced
// attack total below armorClass turns the hit into a miss with no damage unless
// the d20 was a natural 20, which always hits. A reduced damage roll stops at 0.
func ResolveCuttingWords(b *Build, sheet *CharacterSheet, attack *AttackReceipt, armorClass int, roll string, dice Dice) (*CuttingWordsReceipt, error) {
	if reason := CuttingWordsReason(b, sheet, attack); reason != "" {
		return nil, fmt.Errorf("Cutting Words unavailable: %s", reason)
	}
	if (roll != CuttingWordsAttack && roll != CuttingWordsDamage) || dice == nil {
		return nil, fmt.Errorf("Cutting Words unavailable: choose the attack roll or the damage roll")
	}
	level := LevelIn(sheet, "bard")
	sides := BardicInspirationDie(level)
	face := dice.Intn(sides)
	if face < 0 || face >= sides {
		return nil, fmt.Errorf("invalid Bardic Inspiration die")
	}
	current, _ := BardicInspirationUsesLeft(sheet)
	r := &CuttingWordsReceipt{RulesVersion: "srd-5.2.1", Kind: FeatureCuttingWords, Roll: roll, DieSides: sides, Die: face + 1, UsesBefore: current, UsesAfter: current - 1, SourceIDs: []string{cuttingWordsSource}}
	b.Features.InspirationSpent++
	if roll == CuttingWordsDamage {
		r.Before, r.After = attack.Damage, max(0, attack.Damage-r.Die)
		attack.Damage = r.After
	} else {
		r.Before, r.After, r.ArmorClass, r.OutcomeBefore = attack.Total, attack.Total-r.Die, armorClass, attack.Outcome
		attack.Total = r.After
		if attack.Die != 20 && r.After < armorClass {
			attack.Outcome, attack.Damage = "miss", 0
		}
		r.OutcomeAfter = attack.Outcome
	}
	attack.CuttingWords = r
	attack.SourceIDs = append(attack.SourceIDs, cuttingWordsSource)
	return r, nil
}
