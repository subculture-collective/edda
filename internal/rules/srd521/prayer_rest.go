package srd521

import (
	"encoding/json"
	"fmt"
)

// Prayer of Healing's Short Rest benefit (SRD 5.2.1 PDF p. 154; adapted). Each
// creature the spell heals "also gains the benefit of a Short Rest". The
// spell owns the event: no hour passes and the creature's last rest does not
// move. Hit Dice and recharge use the same mechanics as a completed rest.

// PrayerRestBenefit is one recipient's recovery.
type PrayerRestBenefit struct {
	Recovered []ResourceChange
	SourceIDs []string
	Text      string
	HitDice   *PrayerHitDiceResult
}

// PrayerHitDiceResult is the recipient's spend inside the cast, not a rest receipt.
type PrayerHitDiceResult struct {
	Chosen   int   `json:"chosen"`
	Sides    int   `json:"sides"`
	Rolls    []int `json:"rolls"`
	Before   int   `json:"before"`
	After    int   `json:"after"`
	HPBefore int   `json:"hp_before"`
	HPAfter  int   `json:"hp_after"`
}

// PrayerHitDiceAvailable describes the saved dice ledger of an already
// eligible known owned recipient. Confirmation also projects its live sheet.
func PrayerHitDiceAvailable(stats []byte) int {
	var envelope struct {
		Build Build `json:"srd521"`
	}
	if json.Unmarshal(stats, &envelope) != nil || IsRotting(stats) {
		return 0
	}
	b := &envelope.Build
	if b.Features == nil || b.Features.Profile != FeatureFixtureProfile || !b.Features.Entitled || b.HitDieSides() == 0 {
		return 0
	}
	return max(0, min(20, b.HitDice))
}

func ApplyPrayerRestBenefit(b *Build, sheet *CharacterSheet, castID string, now int) (*PrayerRestBenefit, bool) {
	benefit, err := ApplyPrayerRestBenefitWithDice(b, sheet, castID, now, 0, nil)
	return benefit, err == nil && benefit != nil
}

// ApplyPrayerRestBenefitWithDice resolves one recipient after the spell's healing.
func ApplyPrayerRestBenefitWithDice(b *Build, sheet *CharacterSheet, castID string, now, spend int, dice Dice) (*PrayerRestBenefit, error) {
	if b == nil || b.Features == nil || !restingFixture(sheet) || castID == "" || now < 0 {
		if spend != 0 {
			return nil, fmt.Errorf("this creature has no Short Rest record")
		}
		return nil, nil
	}
	sides := b.HitDieSides()
	if spend < 0 || spend > b.HitDice || (spend > 0 && (sides == 0 || sheet.HP.Value < 1 || dice == nil || restingLastLongRest(b) == nil)) {
		return nil, fmt.Errorf("unavailable Hit Dice choice")
	}
	r := &EffectReceipt{RulesVersion: "srd-5.2.1", Kind: ShortRest, TimeBefore: now, TimeAfter: now, HPBefore: sheet.HP.Value, HPAfter: sheet.HP.Value, HitDiceBefore: b.HitDice, HitDiceAfter: b.HitDice, SourceIDs: []string{prefix + "content/spells/prayer-of-healing"}}
	pools := b.largestHitDice(spend)
	if len(pools) > 0 {
		sides = pools[0].Sides
	}
	if err := spendRestHitDice(b, sheet, pools, r, dice); err != nil {
		return nil, err
	}
	r.Recharge = &RechargeEvent{Event: RestCompleted, ActionID: castID, CompletedAt: now}
	recoverOnRest(b, sheet, r)
	if spend == 0 && len(r.Recovered) == 0 && r.Rage == nil && r.Focus == nil && r.Wholeness == nil && r.RelentlessDC == nil {
		return nil, nil
	}
	out := &PrayerRestBenefit{Recovered: r.Recovered, SourceIDs: r.SourceIDs}
	out.Text = "gains the benefit of a Short Rest"
	for _, c := range r.Recovered {
		out.Text += fmt.Sprintf("; %s %d to %d", c.Label, c.Before, c.After)
	}
	if spend > 0 {
		out.HitDice = &PrayerHitDiceResult{Chosen: spend, Sides: sides, Rolls: r.HealingDice, Before: r.HitDiceBefore, After: r.HitDiceAfter, HPBefore: r.HPBefore, HPAfter: r.HPAfter}
		out.SourceIDs = append(out.SourceIDs, prefix+"rules-glossary/short-rest", prefix+"character/hit-dice")
		out.Text += fmt.Sprintf("; spent %s Hit Dice", hitDiceSpent(b, len(r.HealingDice), pools))
	}
	return out, nil
}
