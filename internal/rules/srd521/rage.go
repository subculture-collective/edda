package srd521

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Rage (SRD 5.2.1 PDF pp. 28-29; adapted, see Attribution). Edda plays its
// entry, extension and ending on a Barbarian, its
// Resistance, Rage Damage and Strength Advantage, and its recovery on rests.
// It imposes no casting restriction: no fixture that can Rage can cast.
const (
	rageSource = prefix + "barbarian/rage"

	// RageNoCastingReason is why a spell can't be cast during a Rage (PDF p.
	// 29): a Rage ends Concentration as it begins and allows no spellcasting, of
	// any class, feat, ritual, scroll or item spell.
	RageNoCastingReason = "You can't cast spells or maintain Concentration while Raging."
	// RageMaxRounds is ten minutes of six-second rounds.
	RageMaxRounds = 100
	// RageAdvantage labels the Advantage Rage gives Strength checks and saves.
	RageAdvantage = "Rage"
)

// Rage uses and damage bonus by Barbarian level (SRD 5.2.1 p. 28).
// Index zero represents a character without a Barbarian level.
var rageByLevel = [...]struct{ uses, damage int }{
	{},
	{2, 2}, {2, 2}, {3, 2}, {3, 2}, {3, 2},
	{4, 2}, {4, 2}, {4, 2}, {4, 3}, {4, 3},
	{4, 3}, {5, 3}, {5, 3}, {5, 3}, {5, 3},
	{5, 4}, {6, 4}, {6, 4}, {6, 4}, {6, 4},
}

// RageResistances are the Resistances an active Rage gives: Bludgeoning,
// Piercing and Slashing. Damage is halved once however many sources resist it.
func RageResistances(id string) []ResistanceSource {
	var out []ResistanceSource
	for _, damageType := range []string{"bludgeoning", "piercing", "slashing"} {
		out = append(out, ResistanceSource{ID: "rage-" + id + "-" + damageType, DamageType: damageType, Name: "Rage", Origin: "Rage", Ends: "when your Rage ends"})
	}
	return out
}

// RageDamage is the sheet's Rage Damage, or 0 without Rage.
func RageDamage(sheet *CharacterSheet) int {
	if !HasFeature(sheet, FeatureRage) {
		return 0
	}
	return sheet.RageDamage
}

// ApplyRageDamage adds the Rage Damage to a hit of an attack that uses
// Strength with a weapon or an Unarmed Strike and deals damage. The caller
// checks the Rage is active and the attack uses Strength.
func ApplyRageDamage(sheet *CharacterSheet, r *AttackReceipt) {
	bonus := RageDamage(sheet)
	if r == nil || r.Outcome == "miss" || bonus == 0 {
		return
	}
	r.RageDamage = bonus
	r.DamageModifier += bonus
	r.Damage += bonus
	r.SourceIDs = append(r.SourceIDs, rageSource)
}

// RageCheckApplies reports Advantage on a Strength check or saving throw from
// an active Rage. The caller says whether the Rage is active.
func RageCheckApplies(sheet *CharacterSheet, check Check) bool {
	return check.Raging && check.Ability == "strength" && HasFeature(sheet, FeatureRage)
}

// RecoverRage restores Rage uses from one completed rest's event: one spent
// use after a Short Rest, all of them after a Long Rest. Nothing else
// recharges it. It returns the change, or nil when b has no Rage.
func RecoverRage(b *Build, sheet *CharacterSheet, event *RechargeEvent) *UsesChange {
	current, maximum := RageUses(sheet)
	if b == nil || b.Features == nil || event == nil || maximum == 0 {
		return nil
	}
	change := &UsesChange{Before: current}
	switch event.Event {
	case RestCompleted:
		b.Features.RageSpent = max(0, b.Features.RageSpent-1)
	case LongRestCompleted:
		b.Features.RageSpent = 0
	default:
		return nil
	}
	change.After = maximum - b.Features.RageSpent
	return change
}

// UsesChange is a feature's remaining uses before and after a rest.
type UsesChange struct {
	Before int `json:"before"`
	After  int `json:"after"`
}

// RageState is an active Rage, saved on the player's encounter actor. Round
// is the round of the player turn in which it began or was last extended; it
// lasts until the end of the player's turn in the next round.
type RageState struct {
	ID         string `json:"id"`
	StartRound int    `json:"start_round"`
	Round      int    `json:"round"`
	// Persistent is a Rage entered with Persistent Rage: it lasts 10 minutes
	// without extension and ends on Unconscious, not Incapacitated.
	Persistent bool `json:"persistent,omitempty"`
	// Mindless is a Rage a Berserker with Mindless Rage entered: while it lasts
	// the Barbarian can't be Charmed or Frightened.
	Mindless bool `json:"mindless,omitempty"`
}

// LastRound is the last round whose player turn the Rage can reach: ten
// minutes after it began.
func (r *RageState) LastRound() int { return r.StartRound + RageMaxRounds - 1 }

// EndsAfterTurn reports whether the Rage ends when the player's turn in round
// ends: it was not extended on that turn, or it reached ten minutes.
func (r *RageState) EndsAfterTurn(round int) bool {
	return r != nil && (round > r.Round && !r.Persistent || round >= r.LastRound())
}

// ExtendReason names why the player cannot extend r in round, or "".
func (r *RageState) ExtendReason(round int) string {
	switch {
	case r.Persistent:
		return "Persistent Rage lasts 10 minutes without being extended."
	case r.Round >= round:
		return "This Rage already lasts until the end of your next turn."
	case round+1 > r.LastRound():
		return "A Rage lasts at most 10 minutes; it cannot be extended again."
	}
	return ""
}

// RageReceipt is the public account of entering or extending a Rage.
type RageReceipt struct {
	RulesVersion string `json:"rules_version"`
	Kind         string `json:"kind"`
	// Mode is "enter" or "extend".
	Mode       string `json:"mode"`
	UsesBefore int    `json:"uses_before"`
	UsesAfter  int    `json:"uses_after"`
	StartRound int    `json:"start_round"`
	Round      int    `json:"round"`
	LastsUntil int    `json:"lasts_until_round"`
	// PounceFeet is the Instinctive Pounce move made with the entry.
	PounceFeet int `json:"pounce_feet,omitempty"`
	// ConditionsEnded are the Charmed and Frightened instances Mindless Rage
	// ended as the Rage began; they do not return when it ends.
	ConditionsEnded []ConditionInstance `json:"conditions_ended,omitempty"`
	SourceIDs       []string            `json:"source_ids"`
}

// RageUses returns the remaining and maximum Rage uses the sheet projects.
func RageUses(sheet *CharacterSheet) (current, maximum int) {
	if !HasFeature(sheet, FeatureRage) {
		return 0, 0
	}
	for _, r := range sheet.Resources {
		if r.ID == FeatureRage {
			return r.Current, r.Maximum
		}
	}
	return 0, 0
}

// RageEntryReason names why the Barbarian cannot enter a Rage, or "". The
// caller checks the turn, Bonus Action and Incapacitated.
func RageEntryReason(b *Build, sheet *CharacterSheet) string {
	current, _ := RageUses(sheet)
	switch {
	case !HasFeature(sheet, FeatureRage) || b == nil || b.Features == nil:
		return "Rage requires a Barbarian."
	case IsHeavyArmor(b.Armor):
		return "You can't enter a Rage while wearing Heavy armor."
	case current < 1:
		return "No Rage use remains."
	}
	return ""
}

// EnterRage spends one Rage use and returns the new state. It starts in round.
func EnterRage(b *Build, sheet *CharacterSheet, id string, round int) (*RageState, *RageReceipt, error) {
	if reason := RageEntryReason(b, sheet); reason != "" || id == "" || round < 1 {
		return nil, nil, fmt.Errorf("Rage unavailable: %s", reason)
	}
	current, _ := RageUses(sheet)
	b.Features.RageSpent++
	state := &RageState{ID: id, StartRound: round, Round: round, Persistent: HasFeature(sheet, FeaturePersistentRage), Mindless: HasFeature(sheet, FeatureMindlessRage)}
	return state, &RageReceipt{RulesVersion: "srd-5.2.1", Kind: FeatureRage, Mode: "enter", UsesBefore: current, UsesAfter: current - 1, StartRound: round, Round: round, LastsUntil: state.lastsUntil(), SourceIDs: []string{rageSource}}, nil
}

// MindlessRageConditions are what Mindless Rage ends as the Rage begins and keeps
// away while it lasts.
var MindlessRageConditions = []string{ConditionCharmed, ConditionFrightened}

// Immune reports that the Rage keeps the condition away. A nil Rage keeps none away.
func (r *RageState) Immune(condition string) bool {
	return r != nil && r.Mindless && slices.Contains(MindlessRageConditions, condition)
}

// lastsUntil is the round whose player turn the Rage reaches without another
// extension.
func (r *RageState) lastsUntil() int {
	if r.Persistent {
		return r.LastRound()
	}
	return r.Round + 1
}

// ExtendRage extends an active Rage with a Bonus Action in round.
func ExtendRage(r *RageState, sheet *CharacterSheet, round int) (*RageReceipt, error) {
	if r == nil || !HasFeature(sheet, FeatureRage) {
		return nil, fmt.Errorf("no active Rage")
	}
	if reason := r.ExtendReason(round); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	r.Round = round
	current, _ := RageUses(sheet)
	return &RageReceipt{RulesVersion: "srd-5.2.1", Kind: FeatureRage, Mode: "extend", UsesBefore: current, UsesAfter: current, StartRound: r.StartRound, Round: round, LastsUntil: round + 1, SourceIDs: []string{rageSource}}, nil
}

// Instinctive Pounce (SRD 5.2.1 PDF p. 29): from level 7, entering a Rage can
// include a move of up to half the Barbarian's Speed. The entry
// "pounce-N" moves N feet toward the foe; an extension never pounces.
const pounceEntry = "pounce-"

// PounceSource is Instinctive Pounce's source.
const PounceSource = prefix + "barbarian/instinctive-pounce"

// PounceEntry is the Rage entry that pounces feet toward the foe.
func PounceEntry(feet int) string { return pounceEntry + strconv.Itoa(feet) }

// ParsePounceEntry reads a Rage entry; "" pounces 0 feet.
func ParsePounceEntry(entry string) (int, bool) {
	if entry == "" {
		return 0, true
	}
	n, err := strconv.Atoi(strings.TrimPrefix(entry, pounceEntry))
	return n, err == nil && n >= 5 && n%5 == 0 && PounceEntry(n) == entry
}

// IsHeavyArmor reports armor in the Heavy category.
func IsHeavyArmor(armor string) bool {
	switch armor {
	case "ring-mail", "chain-mail", "splint-armor", "plate-armor":
		return true
	}
	return false
}
