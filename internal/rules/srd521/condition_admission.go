package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// Trusted admission and expiry of one source-bound condition instance, such as
// Stunned, Paralyzed, Poisoned or Restrained (SRD 5.2.1 Rules Glossary pp.
// 184-189; adapted, see Attribution). The source's own resolver builds the
// instance; nothing here is decoded from client input, and no instance gets a
// duration of its own.

// ConditionInstanceReceipt records one instance applied to or expired from a
// creature.
type ConditionInstanceReceipt struct {
	RulesVersion string            `json:"rules_version"`
	Applied      bool              `json:"applied"`
	Instance     ConditionInstance `json:"instance"`
	// Immune is set when the creature's condition immunity refused it.
	Immune bool       `json:"immune,omitempty"`
	Before Conditions `json:"before"`
	After  Conditions `json:"after"`
	// Concentration lists any cast that becoming Incapacitated ended.
	Concentration []*EffectReceipt `json:"concentration,omitempty"`
	SourceIDs     []string         `json:"source_ids"`
}

// ResolveInstanceApply adds one trusted instance, unless the creature is
// immune to its condition, which is read again at every application. A creature
// that becomes Incapacitated raises the Concentration event. A creature's grapples
// are applied by the encounter, which checks the hand and reach. The hand of an
// Arcane Hand is no creature, and its grapple comes from here.
func ResolveInstanceApply(before Conditions, instance ConditionInstance, immunities []string) (*ConditionInstanceReceipt, []ConcentrationEvent, error) {
	if err := before.Validate(); err != nil {
		return nil, nil, err
	}
	if err := instance.Validate(); err != nil {
		return nil, nil, err
	}
	if instance.Condition == ConditionGrappled && instance.Source != SourceID(ArcaneHandSpell) {
		return nil, nil, fmt.Errorf("a grapple is applied by the encounter")
	}
	r := &ConditionInstanceReceipt{RulesVersion: "srd-5.2.1", Applied: true, Instance: instance, Before: before.Clone(), After: before.Clone(), SourceIDs: []string{instance.Source, prefix + "rules-glossary/" + instance.Condition}}
	// A Petrified creature is immune to the Poisoned condition.
	petrifiedPoison := instance.Condition == ConditionPoisoned && before.Has(ConditionPetrified)
	if petrifiedPoison || slices.ContainsFunc(immunities, func(name string) bool { return strings.EqualFold(name, instance.Condition) }) {
		r.Applied, r.Immune = false, true
		return r, nil, nil
	}
	after, err := before.WithInstance(instance)
	if err != nil {
		return nil, nil, err
	}
	r.After = after
	var events []ConcentrationEvent
	if !before.IsIncapacitated() && after.IsIncapacitated() {
		events = []ConcentrationEvent{{Kind: ConcentrationIncapacitated}}
		r.SourceIDs = append(r.SourceIDs, incapacitatedSource, prefix+"rules-glossary/concentration")
	}
	return r, events, nil
}

// ResolveInstanceExpiry ends the one instance with id that source applied.
// Every other contribution stays, including another instance of the same
// condition and another source of Incapacitated.
func ResolveInstanceExpiry(before Conditions, id, source string) (*ConditionInstanceReceipt, error) {
	if err := before.Validate(); err != nil {
		return nil, err
	}
	after, ended := before.Without(func(i ConditionInstance) bool { return i.ID == id && i.Source == source })
	if len(ended) != 1 {
		return nil, fmt.Errorf("this source holds no such condition on the creature")
	}
	return &ConditionInstanceReceipt{RulesVersion: "srd-5.2.1", Instance: ended[0], Before: before.Clone(), After: after, SourceIDs: []string{source, prefix + "rules-glossary/" + ended[0].Condition}}, nil
}
