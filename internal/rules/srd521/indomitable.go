package srd521

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Indomitable (SRD 5.2.1 PDF p. 48; adapted, see Attribution): when the Fighter
// fails a saving throw, it can reroll it with a bonus equal to its Fighter
// level and must use the new roll. It has one use from level 9, two from 13
// and three from 17, and a Long Rest recovers every use; a Short Rest recovers
// none (RecoverClassResources).
//
// Edda adaptation: the reroll is offered when a saving throw of the acting
// character fails: the declared one (failed_save.go), or any other that an
// action rolls (save_window.go).
// The player chooses it after a known failure, in the failed save window
// (failed_save.go), before any damage. A save with a hidden DC, a save that
// succeeds, and a save that fails without a roll (an automatic failure from a
// condition, which a new roll would not change) open no window. An ability
// check, an attack roll and a death saving throw never qualify.

// IndomitableReroll is the account of one rerolled save. The original roll is
// kept; the declared saving throw's check is the new, binding one.
type IndomitableReroll struct {
	Original   CheckReceipt `json:"original"`
	Bonus      int          `json:"bonus"`
	UsesBefore int          `json:"uses_before"`
	UsesAfter  int          `json:"uses_after"`
	SourceIDs  []string     `json:"source_ids"`
}

// IndomitableUsesLeft returns the sheet's remaining and maximum Indomitable
// uses; the feature needs the playable capability.
func IndomitableUsesLeft(sheet *CharacterSheet) (current, maximum int) {
	if !HasFeature(sheet, FeatureIndomitable) {
		return 0, 0
	}
	return resourceUses(sheet, FeatureIndomitable)
}

// IndomitableReason names why the Fighter cannot choose Indomitable for a failed
// saving throw, or "".
func IndomitableReason(sheet *CharacterSheet) string {
	current, _ := IndomitableUsesLeft(sheet)
	switch {
	case !HasFeature(sheet, FeatureIndomitable):
		return "Indomitable requires a Fighter of level 9 or higher."
	case current < 1:
		return "No Indomitable use remains."
	}
	return ""
}

// rerollFailedSave rolls the failed save again with the Fighter level added.
// It returns the account, the new resolution and whether the new roll
// succeeded. The caller saves the spent use.
func rerollFailedSave(sheet *CharacterSheet, effect SaveDamage, conditions Conditions, luckUsed bool, dice Dice) (*IndomitableReroll, struct {
	receipt *CheckReceipt
	success bool
}, error) {
	var none struct {
		receipt *CheckReceipt
		success bool
	}
	if reason := IndomitableReason(sheet); reason != "" {
		return nil, none, fmt.Errorf("%s", reason)
	}
	level := LevelIn(sheet, "fighter")
	current, _ := IndomitableUsesLeft(sheet)
	resolution, err := ResolveCheck(withSaveBonus(sheet, effect.Ability, level), Check{Kind: SavingThrow, Ability: effect.Ability, Bless: effect.Bless, Conditions: &conditions, LuckUsed: luckUsed}, Difficulty{Value: effect.DC, PlayerKnown: effect.DCKnown, OutcomeKnown: true}, dice)
	if err != nil {
		return nil, none, err
	}
	receipt := resolution.PlayerReceipt()
	none.receipt, none.success = &receipt, resolution.Success()
	return &IndomitableReroll{Bonus: level, UsesBefore: current, UsesAfter: current - 1, SourceIDs: []string{indomitableSource}}, none, nil
}

// withSaveBonus is a copy of the sheet whose save carries Indomitable's bonus, so
// ResolveCheck's usual terms, Advantage and Bless apply to the new roll. No bonus
// leaves the sheet as it is.
func withSaveBonus(sheet *CharacterSheet, ability string, bonus int) *CharacterSheet {
	if bonus == 0 {
		return sheet
	}
	bonused := *sheet
	bonused.Saves = maps.Clone(sheet.Saves)
	save := sheet.Saves[ability]
	bonused.Saves[ability] = derived(append(slices.Clone(save.Derivation), Term{Label: "Indomitable (Fighter level)", Value: bonus, SourceID: indomitableSource})...)
	return &bonused
}

// IndomitableNote describes the reroll for a narrative.
func (r *IndomitableReroll) IndomitableNote(final *CheckReceipt) string {
	if r == nil || final == nil {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, " Indomitable: the failed save (total %d) is rerolled with +%d; the new roll (total %d) stands. %d of %d uses remain.", r.Original.Total, r.Bonus, final.Total, r.UsesAfter, r.UsesBefore)
	return b.String()
}
