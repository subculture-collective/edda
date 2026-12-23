package srd521

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// Countercharm (SRD 5.2.1 PDF p. 33; adapted, see Attribution): from Bard level
// 7 the Bard may use a Reaction when it or a creature within 30 feet fails a
// saving throw against an effect that applies Charmed or Frightened, so that
// the creature rerolls the save with Advantage. No Bardic Inspiration is spent
// and no sight or hearing is checked. A trusted caller names the failed save;
// nothing here is read from client input.

const (
	// CountercharmAction confirms a server-declared Countercharm trigger.
	CountercharmAction = "countercharm"
	// CountercharmKey holds the bounded test-fixture trigger in the Bard's
	// server-owned stats. No client endpoint writes this record.
	CountercharmKey     = "srd521_countercharm"
	FeatureCountercharm = "countercharm"
	countercharmSource  = prefix + "bard/countercharm"
	countercharmLevel   = 7
	// CountercharmRangeFeet is how far from the Bard the creature may be.
	CountercharmRangeFeet = 30
)

// PendingCountercharm is a server-declared failed saving throw against one
// effect that would apply Charmed or Frightened. Encounter and TargetID bind
// it to existing public encounter state; Modifier and DC never leave the
// trusted action path before the save receipt is confirmed.
type PendingCountercharm struct {
	ID          string `json:"id"`
	EncounterID string `json:"encounter_id"`
	TargetID    string `json:"target_id"`
	Condition   string `json:"condition"`
	Ability     string `json:"ability"`
	Modifier    int    `json:"modifier"`
	DC          int    `json:"dc"`
	Die         int    `json:"die"`
	Source      string `json:"source"`
	Creator     string `json:"creator"`
}

func (p PendingCountercharm) valid() bool {
	return p.ID != "" && p.EncounterID != "" && p.TargetID != "" &&
		(p.Condition == ConditionCharmed || p.Condition == ConditionFrightened) &&
		slices.Contains(abilityNames, p.Ability) && p.Modifier >= -20 && p.Modifier <= 30 &&
		p.Die >= 1 && p.Die <= 20 && p.DC >= 1 && p.DC <= 30 && p.Die+p.Modifier < p.DC &&
		strings.HasPrefix(p.Source, trustedSourcePrefix) && p.Creator != ""
}

// DecodePendingCountercharm strictly reads a bounded trusted trigger.
func DecodePendingCountercharm(stats []byte) (*PendingCountercharm, error) {
	var envelope map[string]json.RawMessage
	if len(stats) == 0 || json.Unmarshal(stats, &envelope) != nil || len(envelope[CountercharmKey]) == 0 || string(envelope[CountercharmKey]) == "null" {
		return nil, nil
	}
	decoder := json.NewDecoder(bytes.NewReader(envelope[CountercharmKey]))
	decoder.DisallowUnknownFields()
	var pending PendingCountercharm
	if decoder.Decode(&pending) != nil || !pending.valid() {
		return nil, fmt.Errorf("unsupported Countercharm trigger")
	}
	return &pending, nil
}

// CountercharmTrigger is one failed save a trusted effect resolver offers.
type CountercharmTrigger struct {
	// Creature names who failed; DistanceFeet is from the Bard (0 for the Bard).
	Creature     string
	DistanceFeet int
	// Condition is what the effect applies; it must be Charmed or Frightened.
	Condition string
	// Failed is false for a save that succeeded.
	Failed bool
	// Modifier and DC are the save's server-held numbers; neither is returned.
	Modifier, DC int
	// ReactionAvailable is the Bard's Reaction; it is false while the Bard is
	// Incapacitated. Rerolled is true when this save was already rerolled.
	ReactionAvailable, Rerolled bool
	// Lucky says the creature is a Halfling character whose Luck this save has
	// not used yet.
	Lucky bool
}

// CountercharmReceipt is the player-safe record. It does not state the DC.
type CountercharmReceipt struct {
	RulesVersion string `json:"rules_version"`
	Creature     string `json:"creature"`
	Condition    string `json:"condition"`
	// Dice are the two fresh d20s; Die is the higher, which counts.
	Dice []int `json:"dice"`
	Die  int   `json:"die"`
	// Luck records the 1 a Halfling's Luck rerolled; Dice hold the new face.
	Luck             *LuckReroll `json:"luck,omitempty"`
	Total            int         `json:"total"`
	Success          bool        `json:"success"`
	ConditionApplied bool        `json:"condition_applied,omitempty"`
	Immune           bool        `json:"immune,omitempty"`
	SourceIDs        []string    `json:"source_ids"`
}

// ResolveCountercharm rolls the replacement save with Advantage. The caller
// applies Success to the effect that asked for the save.
func ResolveCountercharm(sheet *CharacterSheet, t CountercharmTrigger, dice Dice) (*CountercharmReceipt, error) {
	// Countercharm is a Bard class feature, not a property of the legacy
	// isolated Bard fixture. The trusted caller has already projected the
	// character, so the playable capability is the entitlement boundary.
	has := sheet != nil && slices.ContainsFunc(sheet.Capabilities, func(c Capability) bool { return c.ID == FeatureCountercharm && c.Playable })
	condition := strings.ToLower(t.Condition)
	switch {
	case !has:
		return nil, fmt.Errorf("Countercharm needs a Bard of level 7")
	case !t.Failed:
		return nil, fmt.Errorf("Countercharm answers a failed saving throw")
	case condition != ConditionCharmed && condition != ConditionFrightened:
		return nil, fmt.Errorf("Countercharm answers only an effect that applies Charmed or Frightened")
	case t.DistanceFeet < 0 || t.DistanceFeet > CountercharmRangeFeet || t.Creature == "":
		return nil, fmt.Errorf("the creature must be the Bard or within %d feet", CountercharmRangeFeet)
	case !t.ReactionAvailable:
		return nil, fmt.Errorf("Countercharm needs the Bard's Reaction")
	case t.Rerolled:
		return nil, fmt.Errorf("a save is rerolled once")
	case dice == nil:
		return nil, fmt.Errorf("dice required")
	}
	r := &CountercharmReceipt{RulesVersion: "srd-5.2.1", Creature: t.Creature, Condition: condition, SourceIDs: []string{countercharmSource, prefix + "d20-tests/advantage-disadvantage", prefix + "rules-glossary/" + condition}}
	faces, luck, err := rollD20s(2, roller{lucky: t.Lucky, creature: t.Creature}, dice)
	if err != nil {
		return nil, err
	}
	r.Dice, r.Die, r.Luck = faces, slices.Max(faces), luck
	r.Total = r.Die + t.Modifier
	r.Success = r.Total >= t.DC
	return r, nil
}
