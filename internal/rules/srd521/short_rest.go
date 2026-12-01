package srd521

import (
	"fmt"
	"strconv"
	"strings"
)

// The class feature fixtures' Short Rest (SRD 5.2.1 PDF p. 187; adapted, see
// Attribution). The player confirms one completed hour of downtime and how
// many Hit Dice to spend. Edda rolls them one at a time and stops once HP is
// full. An active encounter blocks the rest: rolling Initiative interrupts
// it. The completed rest emits one recharge event; no feature recovers a use
// from it yet.

// RestCompleted is the recharge event a completed Short Rest emits.
const RestCompleted = "short-rest-completed"

// RechargeEvent is the single event a completed rest publishes. Features that
// recover on a rest consume it; the rest itself recovers no feature use.
type RechargeEvent struct {
	Event       string `json:"event"`
	ActionID    string `json:"action_id"`
	CompletedAt int    `json:"completed_at"`
}

// HitDiceEntry is a Short Rest entry spending n Hit Dice.
func HitDiceEntry(n int) string { return fmt.Sprintf("hit-dice-%d", n) }

// ParseHitDiceEntry reads a Short Rest entry; "" spends none.
func ParseHitDiceEntry(entry string) (int, bool) {
	if entry == "" {
		return 0, true
	}
	n, err := strconv.Atoi(strings.TrimPrefix(entry, "hit-dice-"))
	return n, err == nil && n >= 1 && HitDiceEntry(n) == entry
}

// FeatureHitDie is the class feature fixture's Hit Die size, or 0.
func FeatureHitDie(class string) int {
	for _, level := range featureFixtureLevels[class] {
		return level.hitDie
	}
	return 0
}

// FeatureShortRest completes one Short Rest for a class feature fixture under
// the caller's transaction. It needs at least 1 HP.
func FeatureShortRest(b *Build, sheet *CharacterSheet, entry, actionID string, now int, dice Dice) (*EffectReceipt, error) {
	spend, ok := ParseHitDiceEntry(entry)
	sides := 0
	if b != nil {
		sides = FeatureHitDie(b.Class)
	}
	if b == nil || b.Features == nil || !IsClassFeatureFixture(sheet) || sides == 0 || !ok || actionID == "" || now < 0 {
		return nil, fmt.Errorf("unsupported Short Rest")
	}
	if sheet.HP.Value < 1 {
		return nil, fmt.Errorf("a Short Rest needs at least 1 Hit Point")
	}
	if spend > b.HitDice {
		return nil, fmt.Errorf("only %d Hit Dice remain", b.HitDice)
	}
	if spend > 0 && dice == nil {
		return nil, fmt.Errorf("dice source required")
	}
	r := &EffectReceipt{RulesVersion: "srd-5.2.1", Kind: ShortRest, TimeBefore: now, TimeAfter: now + 3600, HPBefore: sheet.HP.Value, HPAfter: sheet.HP.Value, HitDiceBefore: b.HitDice, SourceIDs: []string{prefix + "rules-glossary/short-rest", prefix + "character/hit-dice"}}
	constitution := sheet.Abilities["constitution"].Modifier.Value
	for range spend {
		if r.HPAfter >= sheet.MaxHP.Value {
			break
		}
		v := dice.Intn(sides)
		if v < 0 || v >= sides {
			return nil, fmt.Errorf("invalid d%d", sides)
		}
		r.HealingDice = append(r.HealingDice, v+1)
		b.HitDice--
		r.HPAfter = min(sheet.MaxHP.Value, r.HPAfter+max(1, v+1+constitution))
	}
	r.HitDiceAfter = b.HitDice
	r.Reason = fmt.Sprintf("Completed one-hour Short Rest; spent %d of %d chosen d%d Hit Dice.", len(r.HealingDice), spend, sides)
	if len(r.HealingDice) < spend {
		r.Reason += " HP reached its maximum, so the rest were kept."
	}
	r.Recharge = &RechargeEvent{Event: RestCompleted, ActionID: actionID, CompletedAt: r.TimeAfter}
	return r, nil
}
