package srd521

import "fmt"

// Boon of Spell Recall (SRD 5.2.1 PDF pp. 87-88; adapted, see Attribution).
// The ability score increase and the Spellcasting prerequisite are the feat's
// (feats.go). Free Casting: each time the character casts a spell with a level
// 1 to 4 spell slot, it rolls 1d4; if the die shows the slot's level, the slot
// is not expended.
//
// Edda rolls the die in the cast's confirmation, right after the slot is
// spent and before any die of the spell's own, and keeps it in the cast's
// receipt, so a retry or reload shows the same die and never rolls again. A
// preview rolls nothing. Only a cast that expends a slot of level 1 to 4 rolls:
// a cantrip, a Ritual, a free casting of Magic Initiate and a slot of level 5 or
// higher do not. The entitled fixture owns its slots (feat_initiate.go).
const (
	// FeatBoonOfSpellRecall is the boon's ID.
	FeatBoonOfSpellRecall = "boon-of-spell-recall"

	// SpellRecallDie is the die's sides; SpellRecallMaxSlot the highest slot
	// level that rolls it.
	SpellRecallDie     = 4
	SpellRecallMaxSlot = 4

	spellRecallSource = prefix + "feats/boon-of-spell-recall"
)

// SpellRecallRoll is the Boon of Spell Recall's die for one cast.
type SpellRecallRoll struct {
	Die       int  `json:"die"`
	SlotLevel int  `json:"slot_level"`
	Retained  bool `json:"retained"`
}

// SpellRecallApplies reports a slot of a level the boon rolls for.
func SpellRecallApplies(sheet *CharacterSheet, slot int) bool {
	return HasFeat(sheet, FeatBoonOfSpellRecall) && slot >= 1 && slot <= SpellRecallMaxSlot
}

// RecallSpellSlot rolls the Boon of Spell Recall's die for a cast
// BeginCohortCast just made on the detached build, and gives the slot back
// when the die shows its level. Any other cast is left as it was. The caller
// saves the build in the same transaction as the cast.
func RecallSpellSlot(b *Build, sheet *CharacterSheet, r *CohortCastReceipt, dice Dice) error {
	if r == nil || r.Wish || !isInitiateCaster(b) || !SpellRecallApplies(sheet, r.SlotLevel) || r.SlotsAfter != r.SlotsBefore-1 {
		return nil
	}
	_, total, err := RollCohortDice(1, SpellRecallDie, dice)
	if err != nil {
		return err
	}
	roll := &SpellRecallRoll{Die: total, SlotLevel: r.SlotLevel, Retained: total == r.SlotLevel}
	r.Recall = roll
	r.SourceIDs = append(r.SourceIDs, spellRecallSource)
	if roll.Retained {
		b.Casting.SpellCohort.Slots[r.SlotLevel-1]++
		r.SlotsAfter = r.SlotsBefore
		r.Reason += fmt.Sprintf(" Boon of Spell Recall: the d4 showed %d, so the level %d slot is not expended.", roll.Die, roll.SlotLevel)
		return nil
	}
	r.Reason += fmt.Sprintf(" Boon of Spell Recall: the d4 showed %d, so the level %d slot is expended.", roll.Die, roll.SlotLevel)
	return nil
}
