package srd521

import (
	"fmt"
	"strings"
)

// Hurl Through Hell (SRD 5.2.1 PDF p. 76, Fiend Patron; adapted, see
// Attribution): from Warlock level 14, once per turn when the Warlock hits a
// creature with an attack roll, the target makes a Charisma saving throw
// against the Warlock's spell save DC. On a failure it disappears through the
// Lower Planes, takes 8d10 Psychic damage unless it is a Fiend, and has the
// Incapacitated condition until the end of the Warlock's next turn, when it
// returns to the space it left. The use comes back on a Long Rest, or by
// expending a Pact Magic slot with no action.
const (
	FeatureHurlThroughHell = "hurl-through-hell"
	HurlThroughHellLevel   = 14
	// HurlDice and HurlDie are the Psychic damage dice: 8d10.
	HurlDice = 8
	HurlDie  = 10

	// HurlThroughHellSource is the feature's source ID, also the source of
	// the Incapacitated instance it gives.
	HurlThroughHellSource = prefix + "warlock/fiend-patron/hurl-through-hell"
)

// HurlReceipt is the account of one Hurl Through Hell: the save against DC,
// whether a Pact Magic slot of SlotLevel restored the spent use first, and on
// a failed save the Psychic damage (none for a Fiend) and the Incapacitated
// condition until the end of the Warlock's next turn.
type HurlReceipt struct {
	DC        int         `json:"dc"`
	Save      *TargetSave `json:"save"`
	Restored  bool        `json:"restored_with_pact_slot,omitempty"`
	SlotLevel int         `json:"slot_level,omitempty"`
	// Transported says the target failed and is away until the end of the
	// Warlock's next turn.
	Transported bool `json:"transported"`
	// Fiend says the target is a Fiend and takes no damage.
	Fiend bool `json:"fiend,omitempty"`
	// Psychic is the 8d10 Psychic damage, or nil.
	Psychic *ExtraDamage `json:"psychic,omitempty"`
	// Incapacitated is false when the target is immune to the condition.
	Incapacitated bool     `json:"incapacitated"`
	SourceIDs     []string `json:"source_ids"`
}

// HurlDC is the Warlock's spell save DC: 8 plus the Proficiency Bonus plus
// the Charisma modifier.
func HurlDC(sheet *CharacterSheet) int {
	return 8 + sheet.Proficiency.Value + sheet.Abilities["charisma"].Modifier.Value
}

// HurlReason names why a hit gets no Hurl Through Hell, or "". restore asks to
// expend a Pact Magic slot to restore a spent use first; the use must be
// spent for that, and a slot left.
func HurlReason(sheet *CharacterSheet, r *AttackReceipt, restore, usedThisTurn bool) string {
	uses, _ := resourceUses(sheet, FeatureHurlThroughHell)
	switch {
	case !HasFeature(sheet, FeatureHurlThroughHell):
		return "Hurl Through Hell needs the isolated Fiend Patron Warlock of level 14 or higher."
	case usedThisTurn:
		return "Hurl Through Hell was already used this turn."
	case r == nil || r.Outcome == "miss":
		return "Hurl Through Hell needs a hit."
	case !restore && uses < 1:
		return "Hurl Through Hell is expended until you finish a Long Rest; add +hurl-through-hell-slot to restore it with a Pact Magic slot."
	case restore:
		return HurlRestoreReason(sheet)
	}
	return ""
}

// ResolveHurl rolls the target's Charisma save against the Warlock's spell
// save DC and, on a failure, the 8d10 Psychic damage unless fiend. The caller
// spends the use, deals the damage and applies the condition.
func ResolveHurl(sheet *CharacterSheet, modifier int, conditions Conditions, bless string, fiend bool, dice Dice) (*HurlReceipt, error) {
	dc := HurlDC(sheet)
	save, err := ResolveTargetSaveOf("charisma", modifier, conditions, bless, dc, dice)
	if err != nil {
		return nil, err
	}
	r := &HurlReceipt{DC: dc, Save: save, SourceIDs: []string{HurlThroughHellSource}}
	if save.Outcome != "failure" {
		return r, nil
	}
	r.Transported, r.Fiend = true, fiend
	if fiend {
		return r, nil
	}
	r.Psychic = &ExtraDamage{Dice: []int{}, DamageType: "psychic"}
	for range HurlDice {
		v := dice.Intn(HurlDie)
		if v < 0 || v >= HurlDie {
			return nil, fmt.Errorf("invalid d%d", HurlDie)
		}
		r.Psychic.Dice = append(r.Psychic.Dice, v+1)
		r.Psychic.Damage += v + 1
	}
	return r, nil
}

// RestoredWith records that a Pact Magic slot of slotLevel restored the spent
// use before this one. The slot is spent as a resource, not to cast a spell.
func (r *HurlReceipt) RestoredWith(slotLevel int) {
	r.Restored, r.SlotLevel = true, slotLevel
	r.SourceIDs = append(r.SourceIDs, pactMagicSource)
}

// HurlRestoreReason names why +hurl-through-hell-slot can't be chosen now, or
// "": the use must be expended and a Pact Magic slot left.
func HurlRestoreReason(sheet *CharacterSheet) string {
	uses, _ := resourceUses(sheet, FeatureHurlThroughHell)
	slots, _ := resourceUses(sheet, fmt.Sprintf("spell-slot-%d", PactSlotLevel(WarlockLevel(sheet))))
	switch {
	case uses > 0:
		return "Hurl Through Hell's use is not expended, so a Pact Magic slot can't restore it."
	case slots < 1:
		return "Restoring Hurl Through Hell expends a Pact Magic slot, and none is left."
	}
	return ""
}

// The options a weapon attack, an Unarmed Strike or a spell attack entry adds
// with "+" to use Hurl Through Hell on a hit.
const (
	HurlOption     = "hurl-through-hell"
	HurlSlotOption = "hurl-through-hell-slot"
)

// HurlEntry reports the Hurl Through Hell option of an entry, and whether it
// first expends a Pact Magic slot to restore the use.
func HurlEntry(entry string) (hurl, slot bool) {
	for _, part := range strings.Split(entry, "+")[1:] {
		if part == HurlOption || part == HurlSlotOption {
			return true, part == HurlSlotOption
		}
	}
	return false, false
}

// HurlChoiceReason names why an entry can't add Hurl Through Hell, or "".
// castSlot is the slot level the attack itself spends, or 0: a restoring
// entry needs a second Pact Magic slot then.
func HurlChoiceReason(sheet *CharacterSheet, restore bool, castSlot int) string {
	if !HasFeature(sheet, FeatureHurlThroughHell) {
		return "Hurl Through Hell needs the isolated Fiend Patron Warlock of level 14 or higher."
	}
	if !restore {
		return ""
	}
	if reason := HurlRestoreReason(sheet); reason != "" {
		return reason
	}
	if slots, _ := resourceUses(sheet, fmt.Sprintf("spell-slot-%d", PactSlotLevel(WarlockLevel(sheet)))); castSlot > 0 && slots < 2 {
		return "Casting this spell and restoring Hurl Through Hell expend two Pact Magic slots, and only one is left."
	}
	return ""
}

// HurlPreview describes what the Hurl Through Hell option does on a hit.
func HurlPreview(sheet *CharacterSheet, restore bool) string {
	text := fmt.Sprintf("Hurl Through Hell: once per turn in an encounter, a hit spends its use and the target makes a Charisma saving throw against DC %d. On a failure it disappears through the Lower Planes, takes %dd%d Psychic damage unless it is a Fiend, and has the Incapacitated condition until the end of your next turn, when it returns to the space it left. A miss spends nothing.", HurlDC(sheet), HurlDice, HurlDie)
	if restore {
		text += fmt.Sprintf(" First, with no action, a level %d Pact Magic slot restores its expended use.", PactSlotLevel(WarlockLevel(sheet)))
	}
	return text
}
