package srd521

import "fmt"

// Prayer of Healing's Short Rest benefit (SRD 5.2.1 PDF p. 154; adapted). Each
// creature the spell heals "also gains the benefit of a Short Rest". The
// spell, not the rest transaction, owns this event: no hour passes, no Hit Dice
// are spent and the creature's last rest does not move. What a Short Rest
// recovers for a class feature fixture (one Channel Divinity use for a
// Paladin, for example) is recovered through the same recharge event a
// completed rest publishes. A creature that is not a class feature fixture has
// nothing to recover and gets no benefit. The Hit Dice a Short Rest may spend
// need that rest's own entry and are not played.

// PrayerRestBenefit is one recipient's recovery.
type PrayerRestBenefit struct {
	Recovered []ResourceChange
	SourceIDs []string
	Text      string
}

// ApplyPrayerRestBenefit gives a Prayer of Healing recipient the Short Rest
// benefit in b and sheet, in the caller's transaction. It reports false when
// the recipient is not a class feature fixture, when the cast has no identity
// or the clock is negative, or when nothing was spent that a Short Rest
// returns.
func ApplyPrayerRestBenefit(b *Build, sheet *CharacterSheet, castID string, now int) (*PrayerRestBenefit, bool) {
	if b == nil || b.Features == nil || !restingFixture(sheet) || castID == "" || now < 0 {
		return nil, false
	}
	r := &EffectReceipt{RulesVersion: "srd-5.2.1", Kind: ShortRest, TimeBefore: now, TimeAfter: now, HitDiceBefore: b.HitDice, HitDiceAfter: b.HitDice, SourceIDs: []string{prefix + "content/spells/prayer-of-healing"}}
	r.Recharge = &RechargeEvent{Event: RestCompleted, ActionID: castID, CompletedAt: now}
	recoverOnRest(b, sheet, r)
	if len(r.Recovered) == 0 && r.Rage == nil && r.Focus == nil && r.Wholeness == nil && r.RelentlessDC == nil {
		return nil, false
	}
	out := &PrayerRestBenefit{Recovered: r.Recovered, SourceIDs: r.SourceIDs}
	out.Text = "gains the benefit of a Short Rest"
	for _, c := range r.Recovered {
		out.Text += fmt.Sprintf("; %s %d to %d", c.Label, c.Before, c.After)
	}
	return out, true
}
