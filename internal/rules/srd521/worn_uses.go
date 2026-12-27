package srd521

import "fmt"

// Uses of worn items (SRD 5.2.1 PDF pp. 235-236; adapted, see Attribution): the
// Magic action of a Periapt of Health and of a Pearl of Power, each once until the
// next dawn.
const (
	periaptDice, periaptDie, periaptBonus = 2, 4, 2

	// PearlMaxSlot is the highest level of a spell slot a Pearl of Power gives
	// back.
	PearlMaxSlot = 3
)

// PeriaptHealing is what a Periapt of Health gives back: 2d4 + 2 Hit Points.
type PeriaptHealing struct {
	Dice     []int `json:"dice"`
	Bonus    int   `json:"bonus"`
	Total    int   `json:"total"`
	HPBefore int   `json:"hp_before"`
	HPAfter  int   `json:"hp_after"`
}

// WornUseReason names why the item's Magic action isn't open at campaign second
// now, or "". A Periapt of Health is worn; a Pearl of Power only has to be
// carried. Neither works while it is merged into a Wild Shape form.
func WornUseReason(sheet *CharacterSheet, stats []byte, item ItemRecord, now int) string {
	switch {
	case sheet == nil || !item.Owned || item.ID != PeriaptOfHealthID && item.ID != PearlOfPowerID:
		return "That is not an item with such a use."
	case sheet.HP.Value < 1:
		return "You need at least 1 Hit Point to use the " + item.Name + "."
	case !item.Attuned:
		return "Attune to the " + item.Name + " first."
	case item.ID == PeriaptOfHealthID && !item.Worn:
		return "Put on the " + item.Name + " first."
	case itemMerged(readBuild(stats), item.Instance, now):
		return "The " + item.Name + " is merged into your form."
	case item.Charges == nil || *item.Charges < 1:
		return "The " + item.Name + " can't be used again until the next dawn."
	case item.ID == PeriaptOfHealthID && sheet.NoHealing() != "":
		return sheet.NoHealing()
	case item.ID == PeriaptOfHealthID && sheet.HP.Value >= sheet.MaxHP.Value:
		return "You have all your Hit Points."
	case item.ID == PearlOfPowerID && PearlSlot(sheet) == 0:
		return fmt.Sprintf("You have no expended spell slot of level %d or lower.", PearlMaxSlot)
	}
	return ""
}

// PearlSlot is the level of the spell slot a Pearl of Power gives back: the
// highest expended one of level 3 or lower, or 0 for none.
func PearlSlot(sheet *CharacterSheet) int {
	for level := PearlMaxSlot; level > 0; level-- {
		if left, most := resourceUses(sheet, fmt.Sprintf("spell-slot-%d", level)); left < most {
			return level
		}
	}
	return 0
}

// RegainSlot gives back one expended spell slot of level on the detached build.
// It is false when none is expended.
func RegainSlot(b *Build, level int) bool {
	switch {
	case b == nil || level < 1 || level > 9:
		return false
	case b.Features != nil && b.Features.PactSlotsSpent > 0:
		b.Features.PactSlotsSpent--
	case b.Features != nil && level <= len(b.Features.SlotsSpent) && b.Features.SlotsSpent[level-1] > 0:
		b.Features.SlotsSpent[level-1]--
		normalizeSlotsSpent(b.Features)
	case (b.Features == nil || isInitiateCaster(b)) && b.Casting != nil && b.Casting.SpellCohort != nil:
		b.Casting.SpellCohort.Slots[level-1]++
	default:
		return false
	}
	return true
}

// RollPeriaptHealing rolls a Periapt of Health's 2d4 + 2. The caller gives the
// Hit Points and records them.
func RollPeriaptHealing(sheet *CharacterSheet, dice Dice) (*PeriaptHealing, error) {
	rolls, total, err := RollCohortDice(periaptDice, periaptDie, BeaconDice(sheet.BeaconOfHope, dice))
	if err != nil {
		return nil, err
	}
	return &PeriaptHealing{Dice: rolls, Bonus: periaptBonus, Total: total + periaptBonus}, nil
}
