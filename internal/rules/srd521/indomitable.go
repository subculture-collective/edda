package srd521

import (
	"fmt"
	"strings"
)

// Indomitable (SRD 5.2.1 PDF p. 48; adapted, see Attribution): when the Fighter
// fails a saving throw, it can reroll it with a bonus equal to its Fighter
// level and must use the new roll. It has one use from level 9, two from 13
// and three from 17, and a Long Rest recovers every use; a Short Rest recovers
// none (RecoverClassResources).
//
// Edda adaptation: the reroll applies to the declared saving throw
// (save_damage.go), the only saving throw whose outcome the player is told.
// The player chooses it before the roll, as the standing instruction "if this
// save fails, reroll it". Nothing is spent unless the first roll fails and the
// DC is known. A save the player cannot see the outcome of, a save that
// succeeds, and a save that fails without a roll (an automatic failure from a
// condition, which a new roll would not change) spend no use. An ability check,
// an attack roll and a death saving throw never qualify.

// IndomitableEntry is the suffix of a declared saving throw's entry that makes
// the standing instruction.
const IndomitableEntry = ":indomitable"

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

// IndomitableReason names why the Fighter cannot choose Indomitable for a saving
// throw whose DC the player knows or not, or "".
func IndomitableReason(sheet *CharacterSheet, dcKnown bool) string {
	current, _ := IndomitableUsesLeft(sheet)
	switch {
	case !HasFeature(sheet, FeatureIndomitable):
		return "Indomitable requires the isolated Fighter of level 9 or higher."
	case current < 1:
		return "No Indomitable use remains."
	case !dcKnown:
		return "Indomitable needs a saving throw whose result you can see: this DC is hidden."
	}
	return ""
}

// rerollFailedSave rolls the failed save again with the Fighter level added.
// It returns the account, the new resolution and whether the new roll
// succeeded. The caller saves the spent use.
func rerollFailedSave(sheet *CharacterSheet, effect SaveDamage, conditions Conditions, dice Dice) (*IndomitableReroll, struct {
	receipt *CheckReceipt
	success bool
}, error) {
	var none struct {
		receipt *CheckReceipt
		success bool
	}
	if reason := IndomitableReason(sheet, effect.DCKnown); reason != "" {
		return nil, none, fmt.Errorf("%s", reason)
	}
	_, level := hitDiceResource(sheet)
	current, _ := IndomitableUsesLeft(sheet)
	// A copy of the sheet whose save carries the bonus, so ResolveCheck's usual
	// terms, Advantage and Bless apply to the new roll.
	bonused := *sheet
	bonused.Saves = map[string]Value{}
	for name, value := range sheet.Saves {
		bonused.Saves[name] = value
	}
	save := sheet.Saves[effect.Ability]
	bonused.Saves[effect.Ability] = derived(append(append([]Term(nil), save.Derivation...), Term{Label: "Indomitable (Fighter level)", Value: level, SourceID: indomitableSource})...)
	resolution, err := ResolveCheck(&bonused, Check{Kind: SavingThrow, Ability: effect.Ability, Bless: effect.Bless, Conditions: &conditions}, Difficulty{Value: effect.DC, PlayerKnown: effect.DCKnown, OutcomeKnown: true}, dice)
	if err != nil {
		return nil, none, err
	}
	receipt := resolution.PlayerReceipt()
	none.receipt, none.success = &receipt, resolution.Success()
	return &IndomitableReroll{Bonus: level, UsesBefore: current, UsesAfter: current - 1, SourceIDs: []string{indomitableSource}}, none, nil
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
