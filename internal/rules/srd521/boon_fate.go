package srd521

import (
	"fmt"
)

// Boon of Fate: Improve Fate (SRD 5.2.1 PDF p. 88; adapted, see Attribution).
// When the character or another creature within 60 feet succeeds on or fails
// a D20 Test, the character can roll 2d4 and apply the total as a bonus or a
// penalty to that d20 roll. It is not a Reaction. One use, regained when the
// character rolls Initiative or finishes a Short or Long Rest.
//
// Edda offers it on the two D20 Tests whose result the player sees and that
// can wait for an answer: a foe's attack roll that hits the player (a penalty,
// before any Reaction and before damage), and the player's own failed declared
// saving throw (a bonus, in the failed save window). Other D20 Tests resolve
// without it.

const (
	// FeatBoonOfFate is the Boon of Fate's ID.
	FeatBoonOfFate = "boon-of-fate"
	// FateAction answers a foe's attack roll waiting for Improve Fate; its
	// entry is FatePenalty.
	FateAction = "combat-improve-fate"
	// FateBonus adds the 2d4 to the roll; FatePenalty subtracts it.
	FateBonus   = "bonus"
	FatePenalty = "penalty"
	// FateRangeFeet is how far the other creature may be.
	FateRangeFeet = 60
	// FateResource is the sheet's use counter.
	FateResource = "improve-fate"

	fateSource = prefix + "feats/boon-of-fate"
)

// FateReceipt is the public account of one use: the two d4s, their total and
// the roll before and after.
type FateReceipt struct {
	RulesVersion string `json:"rules_version"`
	Kind         string `json:"kind"`
	// Apply is FateBonus or FatePenalty.
	Apply  string `json:"apply"`
	Dice   []int  `json:"dice"`
	Amount int    `json:"amount"`
	Before int    `json:"before"`
	After  int    `json:"after"`
	// OutcomeBefore and OutcomeAfter are the roll's outcome around the change.
	OutcomeBefore string   `json:"outcome_before"`
	OutcomeAfter  string   `json:"outcome_after"`
	UsesBefore    int      `json:"uses_before"`
	UsesAfter     int      `json:"uses_after"`
	SourceIDs     []string `json:"source_ids"`
}

// Note is the receipt in one sentence.
func (r *FateReceipt) Note() string {
	if r == nil {
		return ""
	}
	sign := "+"
	if r.Apply == FatePenalty {
		sign = "-"
	}
	note := fmt.Sprintf(" Improve Fate: 2d4 (%d, %d) = %s%d, total %d to %d.", r.Dice[0], r.Dice[1], sign, r.Amount, r.Before, r.After)
	if r.OutcomeBefore != r.OutcomeAfter {
		note += fmt.Sprintf(" The %s becomes a %s.", r.OutcomeBefore, r.OutcomeAfter)
	}
	return note
}

// FateUses is the unexpended and maximum Improve Fate uses on the sheet.
func FateUses(sheet *CharacterSheet) (int, int) {
	return resourceUses(sheet, FateResource)
}

// FateReason names why Improve Fate can't be used now, or "".
func FateReason(sheet *CharacterSheet) string {
	switch current, _ := FateUses(sheet); {
	case !HasFeat(sheet, FeatBoonOfFate):
		return "Improve Fate needs the Boon of Fate."
	case sheet.HP.Value < 1:
		return "Improve Fate needs at least 1 Hit Point."
	case current < 1:
		return "Improve Fate is spent until you roll Initiative or finish a Short or Long Rest."
	}
	return ""
}

// CanFateAttack reports a foe's attack roll the player may answer with
// Improve Fate: a hit whose d20 is not a 20, from a creature within 60 feet.
func CanFateAttack(sheet *CharacterSheet, attack *AttackReceipt, distanceFeet *int) bool {
	return FateReason(sheet) == "" && attack != nil && attack.Outcome != "miss" && attack.Die != 20 && distanceFeet != nil && *distanceFeet <= FateRangeFeet
}

// rollFate rolls the 2d4 and applies it to before; the caller saves the
// spent use.
func rollFate(sheet *CharacterSheet, apply string, before int, dice Dice) (*FateReceipt, error) {
	if reason := FateReason(sheet); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	if dice == nil || (apply != FateBonus && apply != FatePenalty) {
		return nil, fmt.Errorf("Improve Fate unavailable")
	}
	r := &FateReceipt{RulesVersion: "srd-5.2.1", Kind: FeatBoonOfFate, Apply: apply, Before: before, UsesBefore: 1, UsesAfter: 0, SourceIDs: []string{fateSource}}
	for range 2 {
		face := dice.Intn(4)
		if face < 0 || face >= 4 {
			return nil, fmt.Errorf("invalid d4")
		}
		r.Dice = append(r.Dice, face+1)
		r.Amount += face + 1
	}
	r.After = before + r.Amount
	if apply == FatePenalty {
		r.After = before - r.Amount
	}
	return r, nil
}

// ResolveFateAttack subtracts 2d4 from a foe's waiting attack roll and spends
// the use (in b only). A total below armorClass turns the hit into a miss with
// no damage.
func ResolveFateAttack(b *Build, sheet *CharacterSheet, attack *AttackReceipt, armorClass int, distanceFeet *int, dice Dice) (*FateReceipt, error) {
	if !CanFateAttack(sheet, attack, distanceFeet) || b == nil || b.FeatSelection == nil {
		return nil, fmt.Errorf("Improve Fate unavailable")
	}
	r, err := rollFate(sheet, FatePenalty, attack.Total, dice)
	if err != nil {
		return nil, err
	}
	b.FeatSelection.FateSpent = true
	r.OutcomeBefore = attack.Outcome
	attack.Total = r.After
	if r.After < armorClass {
		attack.Outcome, attack.Damage = "miss", 0
	}
	r.OutcomeAfter = attack.Outcome
	attack.Fate = r
	attack.SourceIDs = append(attack.SourceIDs, fateSource)
	return r, nil
}

// recoverFate regains the use on a completed Short or Long Rest's event.
func recoverFate(b *Build, event *RechargeEvent) *ResourceChange {
	if b == nil || b.FeatSelection == nil || !b.FeatSelection.FateSpent || event == nil || (event.Event != RestCompleted && event.Event != LongRestCompleted) {
		return nil
	}
	b.FeatSelection.FateSpent = false
	return &ResourceChange{ID: FateResource, Label: "Improve Fate", Before: 0, After: 1}
}

// RecoverFateOnInitiative regains the spent use as Initiative is rolled.
func RecoverFateOnInitiative(b *Build) *UsesChange {
	if b == nil || b.FeatSelection == nil || !b.FeatSelection.FateSpent {
		return nil
	}
	b.FeatSelection.FateSpent = false
	return &UsesChange{Before: 0, After: 1}
}
