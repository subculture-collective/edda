package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// AllyAid is an ally's turn spent helping the player character at 0 HP outside encounters;
// in one, companions help on their own turns (docs/help-in-fights.md) (SRD 5.2.1 PDF pp. 17-18 "Stabilizing a
// Character", p. 99 "Potion of Healing" and p. 204 "Using a Potion"; adapted, see
// Attribution). The Unconscious player takes no action: the ally does.
const AllyAid = "ally-aid"

// AllyAidMedicine is the Help action to stabilize: DC 10 Wisdom (Medicine).
const AllyAidMedicine = "medicine"

// AllyAidOwnPotion has a companion give the player a Potion of Healing that it carries.
const AllyAidOwnPotion = "own-potion"

// StabilizeDC is the Wisdom (Medicine) DC to stabilize a creature at 0 HP.
const StabilizeDC = 10

// Zero-HP receipt events for help from another creature.
const (
	ZeroHPAllyStabilize = "ally-stabilize"
	ZeroHPAllyHealing   = "ally-healing"
)

// ResolveAllyStabilize is a helper's Help action to stabilize a dying
// character: a d20 plus the helper's Wisdom (Medicine) modifier against DC 10.
// Success makes the character Stable and resets the counts. Failure changes
// nothing. Ability checks have no automatic success on a 20 or failure on a 1.
// advantage names what gives the check Advantage.
func ResolveAllyStabilize(saves DeathSaves, maxHP, modifier int, dice Dice, advantage ...string) (*ZeroHPReceipt, error) {
	if err := saves.Validate(); err != nil {
		return nil, err
	}
	if saves.Dead || saves.Stable || maxHP < 1 || dice == nil {
		return nil, fmt.Errorf("the character is not dying")
	}
	rolls := []int{dice.Intn(20)}
	if len(advantage) > 0 {
		rolls = append(rolls, dice.Intn(20))
	}
	for _, roll := range rolls {
		if roll < 0 || roll >= 20 {
			return nil, fmt.Errorf("invalid d20")
		}
	}
	roll := slices.Max(rolls)
	m := modifier
	r := &ZeroHPReceipt{RulesVersion: "srd-5.2.1", Event: ZeroHPAllyStabilize, Die: roll + 1, Modifier: &m, Total: roll + 1 + modifier, DC: StabilizeDC, MaxHP: maxHP, Before: saves, After: saves, SourceIDs: []string{prefix + "damage/stabilizing-a-character", prefix + "actions/help"}}
	r.Reason = fmt.Sprintf("Help to stabilize: Wisdom (Medicine) d20 %d %+d = %d against DC %d", r.Die, modifier, r.Total, StabilizeDC)
	if len(advantage) > 0 {
		r.Lower, r.AdvantageFrom = slices.Min(rolls)+1, advantage
		r.Reason += fmt.Sprintf(" (Advantage from %s; the other d20 was %d)", strings.Join(advantage, ", "), r.Lower)
	}
	if r.Total >= StabilizeDC {
		r.Outcome, r.After = "stable", DeathSaves{Stable: true}
		r.SourceIDs = append(r.SourceIDs, prefix+"rules-glossary/stable")
		r.Reason += ": success. Stable at 0 HP, still Unconscious; no more Death Saving Throws."
		return r, nil
	}
	r.Outcome = "failure"
	r.Reason += ": failure. Still dying (" + saves.counts() + ")."
	return r, nil
}

// ResolveAdministeredPotion is a Potion of Healing that another creature
// administers. Unlike drinking one, the target may be at 0 HP: any healing
// ends Unconscious and resets the Death Saving Throw counts, which the caller
// applies.
func ResolveAdministeredPotion(potion HealingPotion, hp, maxHP int, dice Dice) (*HealingReceipt, error) {
	return resolveHealingPotion(potion, hp, maxHP, 0, dice)
}

// AllyHealing is the receipt of an ally's healing, by a potion or a spell, that brings a
// character back from 0 Hit Points: Unconscious ends, Prone remains and the counts clear.
func AllyHealing(saves DeathSaves, maxHP, hp int, healing *HealingReceipt, sources []string) *ZeroHPReceipt {
	return &ZeroHPReceipt{RulesVersion: "srd-5.2.1", Event: ZeroHPAllyHealing, Outcome: "healed", HPAfter: hp, MaxHP: maxHP, Before: saves, Healing: healing,
		SourceIDs: append(slices.Clone(sources), prefix+"damage/falling-unconscious")}
}

const HealersKitSource = "srd-5.2.1:content/items/healers-kit/variant/standard"
const HealersKitMaxUses = 10
const ZeroHPAllyHealersKit = "ally-healers-kit"

type HealersKitSpend struct {
	UsesBefore int `json:"uses_before"`
	UsesAfter  int `json:"uses_after"`
}

// ResolveHealersKit is the p97 Utilize action: spend one use to stabilize
// the Unconscious target at 0 HP without a Wisdom (Medicine) check.
func ResolveHealersKit(saves DeathSaves, maxHP, uses int) (*ZeroHPReceipt, error) {
	if err := saves.Validate(); err != nil {
		return nil, err
	}
	if saves.Dead || saves.Stable || maxHP < 1 || uses < 1 || uses > HealersKitMaxUses {
		return nil, fmt.Errorf("the target or kit is unavailable")
	}
	return &ZeroHPReceipt{RulesVersion: "srd-5.2.1", Event: ZeroHPAllyHealersKit, Outcome: "stable", MaxHP: maxHP, Before: saves, After: DeathSaves{Stable: true}, HealersKit: &HealersKitSpend{uses, uses - 1}, SourceIDs: []string{HealersKitSource, prefix + "actions/utilize", prefix + "rules-glossary/stable"}}, nil
}
