package srd521

import (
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
	// CountercharmAction answers a failed save that waits for the Bard.
	CountercharmAction  = "countercharm"
	FeatureCountercharm = "countercharm"
	countercharmSource  = prefix + "bard/countercharm"
	countercharmLevel   = 7
	// CountercharmRangeFeet is how far from the Bard the creature may be.
	CountercharmRangeFeet = 30
)

// CanCountercharm reports a character with the feature.
func CanCountercharm(sheet *CharacterSheet) bool {
	return sheet != nil && slices.ContainsFunc(sheet.Capabilities, func(c Capability) bool { return c.ID == FeatureCountercharm && c.Playable })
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
	// Hindered says that something gives the save Disadvantage, which cancels the
	// Advantage: one new d20 is rolled.
	Hindered bool
}

// CountercharmReceipt is the player-safe record. It does not state the DC.
type CountercharmReceipt struct {
	RulesVersion string `json:"rules_version"`
	Creature     string `json:"creature"`
	Condition    string `json:"condition"`
	// Dice are the two fresh d20s, or one when Disadvantage cancels the Advantage;
	// Die is the higher, which counts.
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
	condition := strings.ToLower(t.Condition)
	switch {
	case !CanCountercharm(sheet):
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
	count := 2
	if t.Hindered {
		count = 1
	}
	faces, luck, err := rollD20s(count, roller{lucky: t.Lucky, creature: t.Creature}, dice)
	if err != nil {
		return nil, err
	}
	r.Dice, r.Die, r.Luck = faces, slices.Max(faces), luck
	r.Total = r.Die + t.Modifier
	r.Success = r.Total >= t.DC
	return r, nil
}
