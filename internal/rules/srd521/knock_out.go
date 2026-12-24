package srd521

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// Knocking Out a Creature (SRD 5.2.1 PDF pp. 17 and 184; adapted, see
// Attribution): when a melee attack would reduce a creature to 0 Hit Points,
// the attacker may reduce it to 1 Hit Point instead. The creature then has the
// Unconscious condition and starts a Short Rest. The condition ends when that
// rest finishes, when the creature regains any Hit Points, or when someone
// takes an action to give it first aid and succeeds on a DC 10 Wisdom
// (Medicine) check. This is not Cunning Strike's Knock Out, which has its own
// source, saving throw and minute (cunning_strike.go).
const (
	// KnockOutOption is the attack option that chooses it, on the entry of a
	// weapon, a damaging Unarmed Strike, a Wild Shape attack or a melee spell
	// attack. One choice covers every melee attack of its confirmation.
	KnockOutOption = "knock-out"
	KnockOutSource = prefix + "rules-glossary/knocking-out-a-creature"
	// KnockOutKey is the property that holds a creature's KnockOutRecord.
	KnockOutKey = "srd521_knock_out"
	// KnockOutRestSeconds is how long its Short Rest takes.
	KnockOutRestSeconds = 3600

	// FirstAid is the action that wakes a knocked-out creature.
	FirstAid   = "first-aid"
	FirstAidDC = 10
	// FirstAidFeet is the reach of first aid: you tend the creature by hand.
	FirstAidFeet = 5

	// KnockOutMeleeReason refuses the option for a ranged attack.
	KnockOutMeleeReason = "Only a melee attack can knock a creature out; this attack is ranged."
	// KnockOutNoAttackReason refuses it for a cast that attacks nobody.
	KnockOutNoAttackReason = "Knocking a creature out needs a melee attack roll, which this cast does not make."
)

// The states of the Short Rest a knock-out starts.
const (
	KnockOutResting     = "resting"
	KnockOutInterrupted = "interrupted"
	KnockOutRested      = "finished"
)

// What ended a knock-out's Unconscious condition.
const (
	KnockOutEndedRest     = "rest"
	KnockOutEndedHealing  = "healing"
	KnockOutEndedFirstAid = "first-aid"
)

// KnockOutRecord is a knocked-out creature's one Short Rest and what ended the
// Unconscious condition, if anything has. The creature is at 1 Hit Point while
// the record is live, so more Hit Points mean it regained some.
type KnockOutRecord struct {
	InstanceID string `json:"instance_id"`
	StartedAt  int    `json:"started_at"`
	Rest       string `json:"rest"`
	Ended      string `json:"ended,omitempty"`
}

// NewKnockOut starts the record of the knock-out action made at campaign
// second now.
func NewKnockOut(actionID string, now int) KnockOutRecord {
	return KnockOutRecord{InstanceID: "knock-out:" + actionID, StartedAt: now, Rest: KnockOutResting}
}

// DecodeKnockOut reads a saved record; a missing one is nil.
func DecodeKnockOut(raw []byte) (*KnockOutRecord, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var r KnockOutRecord
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&r) != nil || r.InstanceID == "" || r.StartedAt < 0 || (r.Rest != KnockOutResting && r.Rest != KnockOutInterrupted && r.Rest != KnockOutRested) {
		return nil, fmt.Errorf("this creature's knock-out record is unreadable")
	}
	return &r, nil
}

// Live reports a record whose Unconscious condition has not ended.
func (r *KnockOutRecord) Live() bool { return r != nil && r.Ended == "" }

// Instance is the Unconscious condition the knock-out gives.
func (r KnockOutRecord) Instance() ConditionInstance {
	return ConditionInstance{ID: r.InstanceID, Condition: ConditionUnconscious, Source: KnockOutSource}
}

// KnockedOut reports the Unconscious condition from Knocking Out a Creature.
func (c Conditions) KnockedOut() bool {
	return c.HasFromSource(ConditionUnconscious, KnockOutSource)
}

// WithoutKnockOut ends that condition only. The creature stays Prone.
func (c Conditions) WithoutKnockOut() Conditions {
	after, _ := c.Without(func(i ConditionInstance) bool {
		return i.Condition == ConditionUnconscious && i.Source == KnockOutSource
	})
	return after
}

// KnockOutEntry reports the option on the entry of a spell cast or a Wild Shape
// attack.
func KnockOutEntry(entry string) bool {
	return slices.Contains(strings.Split(entry, "+")[1:], KnockOutOption)
}

// KnockOutSpellReason names why a cast can't knock a creature out, or "". Only
// a melee spell attack can: the cast's own, or a later one the spell allows.
func KnockOutSpellReason(spell, choice string) string {
	attack, ok := AttacksWith(spell, choice)
	switch {
	case !ok, choice == "" && spell == FlameBladeSpell, choice != "" && choice != CohortRepeat && choice != ArcaneSwordRepeat && spell != ArcaneHandSpell && !attack.Ranged:
		return KnockOutNoAttackReason
	case attack.Ranged:
		return KnockOutMeleeReason
	}
	return ""
}

// KnockOutReceipt is a melee hit that left its target at 1 Hit Point instead of
// 0. Applied is false for a creature that is Immune to the Unconscious
// condition: it stays conscious and starts no Short Rest.
type KnockOutReceipt struct {
	Applied   bool     `json:"applied"`
	Immune    bool     `json:"immune,omitempty"`
	StartedAt int      `json:"rest_started_at,omitempty"`
	Effect    string   `json:"effect"`
	SourceIDs []string `json:"source_ids"`
}

// KnockOutSources are the rules a knock-out follows.
func KnockOutSources() []string {
	return []string{KnockOutSource, prefix + "rules-glossary/unconscious", prefix + "rules-glossary/short-rest"}
}

// KnockOutPreview says before the roll what the option does. It is the same
// for every creature, so it reveals nothing about this one.
func KnockOutPreview() string {
	return "Knock out: if this hit would reduce the creature to 0 Hit Points, it is reduced to 1 instead, whatever damage is left. It is then Unconscious and starts a 1-hour Short Rest. A hit that leaves it above 0 changes nothing. A creature immune to the Unconscious condition stays conscious at 1 Hit Point."
}

// FirstAidReceipt is one action spent on first aid: its Wisdom (Medicine) check
// and whether the creature woke.
type FirstAidReceipt struct {
	RulesVersion string       `json:"rules_version"`
	Kind         string       `json:"kind"`
	TargetID     string       `json:"target_id"`
	Target       string       `json:"target"`
	Check        CheckReceipt `json:"check"`
	Woke         bool         `json:"woke"`
	TimeBefore   int          `json:"time_before"`
	TimeAfter    int          `json:"time_after"`
	SourceIDs    []string     `json:"source_ids"`
}
