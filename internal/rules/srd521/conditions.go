package srd521

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// Condition names for the shared Incapacitated and Unconscious state (SRD
// 5.2.1 Rules Glossary pp. 184 and 191; adapted, see Attribution). Any other
// name fails closed.
const (
	ConditionIncapacitated = "incapacitated"
	ConditionUnconscious   = "unconscious"
)

// Conditions is an actor's durable condition state. It is saved in
// stats.srd521_conditions outside encounters and on the player actor inside
// one. Each condition has exactly one flag: Unconscious implies Incapacitated
// and keeps Prone set, so neither is copied into another field.
// Incapacitated records only an Incapacitated source other than Unconscious.
// Class features such as Rage and Danger Sense read IsIncapacitated and
// Unconscious; they never keep their own copies.
type Conditions struct {
	Prone         bool `json:"prone,omitempty"`
	Incapacitated bool `json:"incapacitated,omitempty"`
	Unconscious   bool `json:"unconscious,omitempty"`
	// Instances holds the source-bound conditions; see ConditionInstance.
	Instances []ConditionInstance `json:"instances,omitempty"`
	// saveRider names a one-shot Disadvantage on the next saving throw, such
	// as Staggering Blow's. It is set on a copy just before the roll and never
	// saved.
	saveRider string
	// resized is a live Enlarge or Reduce, which a Strength saving throw feels.
	resized string
}

// StaggeringBlowSave is the reason a Staggering Blow gives for Disadvantage on
// the next saving throw.
const StaggeringBlowSave = "Staggering Blow"

// WithSaveRider returns c with Disadvantage on its next saving throw, for
// reason. The copy is meant for one roll.
func (c Conditions) WithSaveRider(reason string) Conditions {
	c.saveRider = reason
	return c
}

// WithResize returns c with what Enlarge or Reduce (choice, or "") does to a Strength
// saving throw. The copy is meant for one roll.
func (c Conditions) WithResize(choice string) Conditions {
	c.resized = choice
	return c
}

// SaveAdvantage names why a target's saving throw with ability has Advantage, or "".
func (c Conditions) SaveAdvantage(ability string) string {
	if ability == "strength" && c.resized == EnlargeChoice {
		return "Enlarge"
	}
	return ""
}

// IsIncapacitated reports the Incapacitated condition from any supported
// source: the flag, Unconscious, or an Incapacitated, Paralyzed, Petrified or
// Stunned instance.
func (c Conditions) IsIncapacitated() bool {
	return c.Incapacitated || c.IsUnconscious() || c.Has(ConditionIncapacitated) || c.Has(ConditionParalyzed) || c.Has(ConditionPetrified) || c.Has(ConditionStunned)
}

// IsUnconscious reports the Unconscious condition from the flag or from a
// source-bound instance, such as Sleep's.
func (c Conditions) IsUnconscious() bool { return c.Unconscious || c.Has(ConditionUnconscious) }

// Validate refuses a state the supported rules cannot produce.
func (c Conditions) Validate() error {
	if c.IsUnconscious() && !c.IsProne() {
		return fmt.Errorf("an Unconscious actor is Prone; this condition state needs a GM ruling")
	}
	return validateInstances(c.Instances)
}

// DecodeConditions reads stats.srd521_conditions strictly: an unknown
// condition or a state Validate refuses returns an error, so callers fail
// closed instead of ignoring it. Missing state is no condition.
func DecodeConditions(stats []byte) (Conditions, error) {
	var envelope struct {
		Conditions json.RawMessage `json:"srd521_conditions"`
	}
	var c Conditions
	if len(stats) == 0 {
		return c, nil
	}
	if err := json.Unmarshal(stats, &envelope); err != nil {
		return c, fmt.Errorf("character stats are unreadable")
	}
	if len(envelope.Conditions) == 0 || string(envelope.Conditions) == "null" {
		return c, nil
	}
	decoder := json.NewDecoder(bytes.NewReader(envelope.Conditions))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&c); err != nil {
		return Conditions{}, fmt.Errorf("this character has conditions the supported rules do not cover; actions need a GM ruling")
	}
	return c, c.Validate()
}

// ConditionEffects lists what the current conditions do. It is the one place
// those rules are written down; previews, encounters and later features read it.
type ConditionEffects struct {
	// Incapacitated (from any source, including Paralyzed and Stunned): no actions, Bonus Actions or Reactions, no speech,
	// Disadvantage on Initiative, and Concentration ends.
	NoActions              bool `json:"no_actions,omitempty"`
	NoSpeech               bool `json:"no_speech,omitempty"`
	InitiativeDisadvantage bool `json:"initiative_disadvantage,omitempty"`
	// Unconscious also: held objects drop, Speed 0, attacks against it have
	// Advantage, Strength and Dexterity saves fail, a hit from within 5 feet
	// is a Critical Hit, and it is unaware of its surroundings. Paralyzed has
	// the same Speed, Advantage, save and Critical Hit effects; Stunned the
	// Advantage and save effects; Grappled sets Speed 0; Restrained sets Speed
	// 0 and gives attacks against it Advantage.
	DropsHeldObjects   bool     `json:"drops_held_objects,omitempty"`
	SpeedZero          bool     `json:"speed_zero,omitempty"`
	AttackedAdvantage  bool     `json:"attacked_with_advantage,omitempty"`
	AutoFailSaves      []string `json:"auto_fail_saves,omitempty"`
	CriticalWithinFeet int      `json:"critical_within_feet,omitempty"`
	Unaware            bool     `json:"unaware,omitempty"`
	SourceIDs          []string `json:"source_ids,omitempty"`
}

// Effects returns the effects of c.
func (c Conditions) Effects() ConditionEffects {
	var e ConditionEffects
	if c.IsIncapacitated() {
		e.NoActions, e.NoSpeech, e.InitiativeDisadvantage = true, true, true
		e.SourceIDs = append(e.SourceIDs, prefix+"rules-glossary/incapacitated")
	}
	paralyzed, stunned, restrained, unconscious := c.Has(ConditionParalyzed), c.Has(ConditionStunned), c.Has(ConditionRestrained), c.IsUnconscious()
	petrified := c.Has(ConditionPetrified)
	if unconscious || paralyzed || restrained || petrified || c.Has(ConditionGrappled) || c.Has(ConditionTrapped) || hypnoticSpeedZero(c) {
		e.SpeedZero = true
	}
	if unconscious || paralyzed || stunned || restrained || petrified {
		e.AttackedAdvantage = true
	}
	if unconscious || paralyzed || stunned || petrified {
		e.AutoFailSaves = []string{"strength", "dexterity"}
	}
	if unconscious || paralyzed {
		e.CriticalWithinFeet = 5
	}
	for _, name := range []string{ConditionParalyzed, ConditionPetrified, ConditionStunned, ConditionGrappled, ConditionRestrained} {
		if c.Has(name) {
			e.SourceIDs = append(e.SourceIDs, prefix+"rules-glossary/"+name)
		}
	}
	if unconscious {
		e.DropsHeldObjects, e.Unaware = true, true
		e.SourceIDs = append(e.SourceIDs, prefix+"rules-glossary/unconscious", prefix+"rules-glossary/prone")
	}
	return e
}

// AutoFailsSave reports whether a saving throw with ability fails automatically.
func (c Conditions) AutoFailsSave(ability string) bool {
	for _, a := range c.Effects().AutoFailSaves {
		if a == ability {
			return true
		}
	}
	return false
}

// AutoFailCondition names the condition that fails a saving throw with ability
// without a roll, or "".
func (c Conditions) AutoFailCondition(ability string) string {
	switch {
	case !c.AutoFailsSave(ability):
		return ""
	case c.IsUnconscious():
		return "Unconscious"
	case c.Has(ConditionParalyzed):
		return "Paralyzed"
	case c.Has(ConditionPetrified):
		return "Petrified"
	}
	return "Stunned"
}

// RestrainedSave is the Disadvantage Restrained gives a Dexterity saving throw.
const RestrainedSave = "Restrained"

// SaveDisadvantage names why a saving throw with ability has Disadvantage from
// conditions, or "". It never makes the save fail by itself.
func (c Conditions) SaveDisadvantage(ability string) string {
	if ability == "dexterity" && c.Has(ConditionRestrained) {
		return RestrainedSave
	}
	if ability == "dexterity" && c.HasFromSource(ConditionCharmed, SourceID(IrresistibleDanceSpell)) {
		return "Irresistible Dance"
	}
	if ability == "strength" && c.resized == ReduceChoice && c.saveRider == "" {
		return "Reduce"
	}
	return c.saveRider
}

// UnavailableReason names why an incapacitated actor cannot take a choice, or
// returns "" when c does not restrict it. move reports a choice that only
// spends movement; it stays open while Incapacitated but not at Speed 0.
func (c Conditions) UnavailableReason(move bool) string {
	switch {
	case c.IsUnconscious():
		return "You are Unconscious: you can't act, move or speak."
	case c.IsIncapacitated() && !move:
		return "You are Incapacitated: you can't take actions, Bonus Actions or Reactions, or speak."
	case c.CantTakeActions() && !move:
		return "You are Poisoned by Stinking Cloud: you can't take an action or a Bonus Action until the end of this turn."
	}
	return ""
}

// ConditionChange applies or ends one condition. Callers build it from a
// server-resolved result; it is never decoded from client input.
type ConditionChange struct {
	Condition string
	Apply     bool
}

// ConditionReceipt records one condition change. Dropped lists the item IDs
// the actor dropped; Concentration lists any cast the change ended.
type ConditionReceipt struct {
	RulesVersion string     `json:"rules_version"`
	Condition    string     `json:"condition"`
	Applied      bool       `json:"applied"`
	Changed      bool       `json:"changed"`
	Before       Conditions `json:"before"`
	After        Conditions `json:"after"`
	Dropped      []string   `json:"dropped,omitempty"`
	// Unclassified lists equipped items that may be held or worn. They stay
	// equipped and need adjudication.
	Unclassified []string `json:"unclassified,omitempty"`
	// Note names the unclassified items for the GM.
	Note          string           `json:"note,omitempty"`
	Concentration []*EffectReceipt `json:"concentration,omitempty"`
	// WildShapeEnded names the Wild Shape form the Incapacitated condition
	// ended.
	WildShapeEnded string   `json:"wild_shape_ended,omitempty"`
	SourceIDs      []string `json:"source_ids"`
}

// ResolveConditionChange returns the receipt for change and the Concentration
// events it raises. Applying Unconscious also applies Prone; ending it leaves
// Prone. Ending Unconscious leaves an Incapacitated flag from another source.
// A change that is already true is a no-op receipt with no events. Unknown
// conditions and invalid states fail closed.
func ResolveConditionChange(before Conditions, change ConditionChange) (*ConditionReceipt, []ConcentrationEvent, error) {
	if err := before.Validate(); err != nil {
		return nil, nil, err
	}
	after := before.Clone()
	var source string
	switch change.Condition {
	case ConditionIncapacitated:
		after.Incapacitated = change.Apply
		source = prefix + "rules-glossary/incapacitated"
	case ConditionUnconscious:
		after.Unconscious = change.Apply
		if change.Apply {
			after.Prone = true
		}
		source = prefix + "rules-glossary/unconscious"
	default:
		return nil, nil, fmt.Errorf("unsupported condition %q", change.Condition)
	}
	r := &ConditionReceipt{RulesVersion: "srd-5.2.1", Condition: change.Condition, Applied: change.Apply, Changed: !after.Equal(before), Before: before, After: after, SourceIDs: []string{source}}
	if change.Condition == ConditionUnconscious && change.Apply && !before.IsProne() {
		r.SourceIDs = append(r.SourceIDs, prefix+"rules-glossary/prone")
	}
	var events []ConcentrationEvent
	if !before.IsIncapacitated() && after.IsIncapacitated() {
		kind := ConcentrationIncapacitated
		if after.Unconscious {
			kind = ConcentrationUnconscious
		}
		events = []ConcentrationEvent{{Kind: kind}}
		r.SourceIDs = append(r.SourceIDs, prefix+"rules-glossary/concentration")
	}
	return r, events, nil
}
