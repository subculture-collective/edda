package srd521

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
)

// The failed save window (SRD 5.2.1 PDF pp. 31-32 and 48; adapted, see
// Attribution): some features act on a saving throw the character has just
// failed, once the failure is known. Edda opens the window on the declared
// saving throw against damage (save_damage.go), the only saving throw whose DC
// and outcome the player is told. The damage waits until the character
// chooses one of:
//
//   - indomitable: the Fighter's Indomitable rerolls the save with a bonus
//     equal to its Fighter level, and the new roll stands even if it is worse.
//     It spends one use.
//   - bardic-inspiration: the character rolls the Bardic Inspiration die it
//     holds and adds the number to the failed save, which may turn it into a
//     success. The die is expended when rolled.
//   - dark-ones-own-luck: the Fiend Patron Warlock rolls 1d10 and adds it to
//     the failed save, which may turn it into a success. It spends one use.
//   - boon-of-fate: Boon of Fate's Improve Fate rolls 2d4 and adds the total
//     to the failed save, which may turn it into a success. It spends the
//     one use (boon_fate.go).
//   - accept: the failure stands. Nothing is rolled or spent.
//
// A save that succeeds, one with a hidden DC, and one that failed without a
// roll (a condition's automatic failure) open no window. One choice closes it:
// a die that still leaves the save failed does not offer the other option.

const (
	// FailedSaveChoice is the action kind that settles the window.
	FailedSaveChoice = "failed-save-choice"
	// The window's choices.
	FailedSaveIndomitable = "indomitable"
	FailedSaveInspiration = "bardic-inspiration"
	FailedSaveOwnLuck     = "dark-ones-own-luck"
	FailedSaveFate        = FeatBoonOfFate
	FailedSaveAccept      = "accept"

	// FailedSaveKey holds the open window in the character's stats.
	FailedSaveKey = "srd521_failed_save"

	bardicInspirationUseSource = prefix + "bard/bardic-inspiration"
)

// FailedSave is the open window: the declared effect's ID and the failed
// save's receipt so far, with its damage dice rolled and no damage applied.
type FailedSave struct {
	CheckID       string            `json:"check_id"`
	DeclarationID string            `json:"declaration_id"`
	Receipt       SaveDamageReceipt `json:"receipt"`
}

// effect is the declared effect the window holds back; its DC is known.
func (w FailedSave) effect() SaveDamage {
	return SaveDamage{Ability: w.Receipt.Ability, DC: *w.Receipt.DC, DCKnown: true, DamageType: w.Receipt.DamageType, DiceCount: len(w.Receipt.Dice), DieSides: w.Receipt.DieSides}
}

func (w FailedSave) valid() bool {
	r := w.Receipt
	return w.CheckID != "" && w.DeclarationID != "" && r.Outcome == "failure" && r.Check != nil && r.DC != nil && len(r.Dice) > 0 && w.effect().Validate() == nil
}

// DecodeFailedSave strictly reads the open window; missing is none.
func DecodeFailedSave(stats []byte) (*FailedSave, error) {
	var envelope map[string]json.RawMessage
	if len(stats) == 0 || json.Unmarshal(stats, &envelope) != nil || len(envelope[FailedSaveKey]) == 0 || string(envelope[FailedSaveKey]) == "null" {
		return nil, nil
	}
	d := json.NewDecoder(bytes.NewReader(envelope[FailedSaveKey]))
	d.DisallowUnknownFields()
	var w FailedSave
	if d.Decode(&w) != nil || !w.valid() {
		return nil, fmt.Errorf("unsupported failed saving throw state")
	}
	return &w, nil
}

// WaitingFailedSave is what the sheet shows of an open window: the player
// already saw the total and the known DC.
type WaitingFailedSave struct {
	Ability string `json:"ability"`
	Total   int    `json:"total"`
	DC      int    `json:"dc"`
}

// FailedSaveOptions are the choices a character has on a known failed save:
// Indomitable with a use left, a live Bardic Inspiration die it holds at
// campaign second now, and always accepting the failure. It returns nil when
// no feature applies, so no window opens.
func FailedSaveOptions(sheet *CharacterSheet, held *HeldInspiration, now int) []string {
	var options []string
	if IndomitableReason(sheet, true) == "" {
		options = append(options, FailedSaveIndomitable)
	}
	if held.Live(now) {
		options = append(options, FailedSaveInspiration)
	}
	if left, _ := DarkOnesOwnLuckUses(sheet); HasFeature(sheet, FeatureDarkOnesOwnLuck) && left > 0 {
		options = append(options, FailedSaveOwnLuck)
	}
	if FateReason(sheet) == "" {
		options = append(options, FailedSaveFate)
	}
	if len(options) == 0 {
		return nil
	}
	return append(options, FailedSaveAccept)
}

// OpenFailedSave builds the window for a declared save that failed with a
// roll and a known DC, when the character has a feature that acts on it. It
// reports false, and the damage applies at once, otherwise.
func OpenFailedSave(r *SaveDamageReceipt, checkID, declarationID string, options []string) (*FailedSave, bool) {
	if r == nil || len(options) == 0 || r.Outcome != "failure" || r.Check == nil || r.DC == nil {
		return nil, false
	}
	w := FailedSave{CheckID: checkID, DeclarationID: declarationID, Receipt: *r}
	w.Receipt.Dice = slices.Clone(r.Dice)
	w.Receipt.SourceIDs = slices.Clone(r.SourceIDs)
	return &w, w.valid()
}

// InspirationSpend is one Bardic Inspiration die rolled and added to a failed
// saving throw.
type InspirationSpend struct {
	Die       int      `json:"die"`
	Roll      int      `json:"roll"`
	GivenBy   string   `json:"given_by"`
	Original  int      `json:"original"`
	Total     int      `json:"total"`
	SourceIDs []string `json:"source_ids"`
}

// ResolveFailedSave settles the window with the chosen option and returns the
// declared save's receipt: the final check, outcome and the damage after the
// save and Evasion, before Resistance. The caller saves the spent use or die
// and applies the damage. bless is the live Bless cast that a reroll keeps;
// held is the die the character holds at campaign second now.
func ResolveFailedSave(sheet *CharacterSheet, w FailedSave, choice string, conditions Conditions, bless string, held *HeldInspiration, now int, dice Dice) (*SaveDamageReceipt, error) {
	if !w.valid() || (choice != FailedSaveAccept && !slices.Contains(FailedSaveOptions(sheet, held, now), choice)) {
		return nil, fmt.Errorf("that choice is not available for this failed saving throw")
	}
	r := w.Receipt
	r.SourceIDs = slices.Clone(w.Receipt.SourceIDs)
	original := *w.Receipt.Check
	success := false
	switch choice {
	case FailedSaveIndomitable:
		if dice == nil {
			return nil, fmt.Errorf("dice required")
		}
		effect := w.effect()
		effect.Bless = bless
		reroll, rerolled, err := rerollFailedSave(sheet, effect, conditions, original.Luck != nil, dice)
		if err != nil {
			return nil, err
		}
		reroll.Original = original
		r.Indomitable, r.Check, success = reroll, rerolled.receipt, rerolled.success
		r.SourceIDs = append(r.SourceIDs, indomitableSource)
	case FailedSaveInspiration, FailedSaveOwnLuck:
		if dice == nil {
			return nil, fmt.Errorf("dice required")
		}
		die, source, givenBy := 10, darkOnesOwnLuckSource, ""
		if choice == FailedSaveInspiration {
			die, source, givenBy = held.Die, bardicInspirationUseSource, held.GivenBy
		}
		face := dice.Intn(die)
		if face < 0 || face >= die {
			return nil, fmt.Errorf("invalid added die")
		}
		spend := &InspirationSpend{Die: die, Roll: face + 1, GivenBy: givenBy, Original: original.Total, Total: original.Total + face + 1, SourceIDs: []string{source}}
		check := original
		check.Dice = slices.Clone(original.Dice)
		check.SourceIDs = append(slices.Clone(original.SourceIDs), source)
		check.Total, success = spend.Total, spend.Total >= *r.DC
		check.Outcome = "failure"
		if success {
			check.Outcome = "success"
		}
		if choice == FailedSaveOwnLuck {
			r.OwnLuck = spend
		} else {
			r.Inspiration = spend
		}
		r.Check = &check
		r.SourceIDs = append(r.SourceIDs, source)
	case FailedSaveFate:
		fate, err := rollFate(sheet, FateBonus, original.Total, dice)
		if err != nil {
			return nil, err
		}
		check := original
		check.Dice = slices.Clone(original.Dice)
		check.SourceIDs = append(slices.Clone(original.SourceIDs), fateSource)
		check.Total, success = fate.After, fate.After >= *r.DC
		check.Outcome = "failure"
		if success {
			check.Outcome = "success"
		}
		fate.OutcomeBefore, fate.OutcomeAfter = "failure", check.Outcome
		r.Fate, r.Check = fate, &check
		r.SourceIDs = append(r.SourceIDs, fateSource)
	}
	r.Outcome = "failure"
	if success {
		r.Outcome = "success"
	}
	r.SaveDamage = SaveForHalfDamage(r.Ability, r.Rolled, success, r.Evasion)
	r.Damage = r.SaveDamage
	return &r, nil
}

// FailedSaveLabel names a choice for a client.
func FailedSaveLabel(choice string) string {
	switch choice {
	case FailedSaveIndomitable:
		return "Indomitable"
	case FailedSaveInspiration:
		return "Bardic Inspiration"
	case FailedSaveOwnLuck:
		return "Dark One’s Own Luck"
	case FailedSaveFate:
		return "Improve Fate"
	}
	return "accept the failure"
}
