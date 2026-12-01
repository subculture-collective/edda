package srd521

import "fmt"

// Rage (SRD 5.2.1 PDF pp. 28-29; adapted, see Attribution). Edda plays its
// entry, extension and ending on the isolated class feature Barbarian. Rage
// gives no damage resistance, Rage Damage, Strength Advantage or casting
// restriction yet, and no rest recovers a use.
const (
	rageSource = prefix + "barbarian/rage"
	// RageMaxRounds is ten minutes of six-second rounds.
	RageMaxRounds = 100
)

// rageUses is the Rages column of the Barbarian table for the fixture levels.
var rageUses = map[string]map[int]int{"barbarian": {2: 2, 7: 4, 18: 6}}

// RageState is an active Rage, saved on the player's encounter actor. Round
// is the round of the player turn in which it began or was last extended; it
// lasts until the end of the player's turn in the next round.
type RageState struct {
	ID         string `json:"id"`
	StartRound int    `json:"start_round"`
	Round      int    `json:"round"`
}

// LastRound is the last round whose player turn the Rage can reach: ten
// minutes after it began.
func (r *RageState) LastRound() int { return r.StartRound + RageMaxRounds - 1 }

// EndsAfterTurn reports whether the Rage ends when the player's turn in round
// ends: it was not extended on that turn, or it reached ten minutes.
func (r *RageState) EndsAfterTurn(round int) bool {
	return r != nil && (round > r.Round || round >= r.LastRound())
}

// ExtendReason names why the player cannot extend r in round, or "".
func (r *RageState) ExtendReason(round int) string {
	switch {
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
	Mode       string   `json:"mode"`
	UsesBefore int      `json:"uses_before"`
	UsesAfter  int      `json:"uses_after"`
	StartRound int      `json:"start_round"`
	Round      int      `json:"round"`
	LastsUntil int      `json:"lasts_until_round"`
	SourceIDs  []string `json:"source_ids"`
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
		return "Rage requires the isolated class feature Barbarian."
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
	state := &RageState{ID: id, StartRound: round, Round: round}
	return state, &RageReceipt{RulesVersion: "srd-5.2.1", Kind: FeatureRage, Mode: "enter", UsesBefore: current, UsesAfter: current - 1, StartRound: round, Round: round, LastsUntil: round + 1, SourceIDs: []string{rageSource}}, nil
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

// IsHeavyArmor reports armor in the Heavy category.
func IsHeavyArmor(armor string) bool {
	switch armor {
	case "ring-mail", "chain-mail", "splint-armor", "plate-armor":
		return true
	}
	return false
}
