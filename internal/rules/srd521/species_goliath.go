package srd521

import (
	"encoding/json"
	"fmt"
	"slices"
)

// A Goliath's Giant Ancestry benefits and Large Form (SRD 5.2.1 PDF p. 85;
// adapted, see Attribution).

const (
	// LargeFormSeconds is how long Large Form lasts: 10 minutes.
	LargeFormSeconds   = 600
	LargeFormSpeedFeet = 10
	// LargeFormActive is the capability a running Large Form gives the sheet.
	LargeFormActive = "large-form-active"
	// LargeFormEndEntry ends Large Form early, with no action.
	LargeFormEndEntry = "end"
	// LargeFormAdvantage names what gives a Strength check Advantage.
	LargeFormAdvantage = "Large Form"

	// ChillSpeedFeet is the Speed Frost's Chill takes.
	ChillSpeedFeet = 10
	// StormsThunderFeet is how near the creature that dealt the damage must be.
	StormsThunderFeet = 60
)

// giantBoon is what a benefit deals to the creature a Goliath hit.
type giantBoon struct {
	name, damageType string
	sides            int
}

var giantBoons = map[string]giantBoon{
	TraitFiresBurn:   {"Fire's Burn", "fire", 10},
	TraitFrostsChill: {"Frost's Chill", "cold", 6},
	TraitHillsTumble: {name: "Hill's Tumble"},
}

// GiantReceipt records one use of a Giant Ancestry benefit.
type GiantReceipt struct {
	RulesVersion string `json:"rules_version"`
	Kind         string `json:"kind"`
	Name         string `json:"name"`
	UsesBefore   int    `json:"uses_before"`
	UsesAfter    int    `json:"uses_after"`
	TargetID     string `json:"target_id,omitempty"`
	Target       string `json:"target,omitempty"`
	Dice         []int  `json:"dice,omitempty"`
	// Damage is the roll before the target's defenses, and Taken after them.
	Damage     int      `json:"damage,omitempty"`
	DamageType string   `json:"damage_type,omitempty"`
	Taken      int      `json:"taken,omitempty"`
	Prone      bool     `json:"prone,omitempty"`
	SlowedFeet int      `json:"slowed_feet,omitempty"`
	SourceIDs  []string `json:"source_ids"`
}

// SpeciesTraitReady reports a limited species trait that has a use left. A
// Wild Shape form's stat block has no species traits.
func SpeciesTraitReady(stats []byte, sheet *CharacterSheet, id string, now int) bool {
	return HasSpeciesTrait(sheet, id) && SpeciesUsesLeft(sheet, id) > 0 && !wildShaped(stats, now)
}

// SpeciesTraitReason says why a limited species trait can't be used now, or "".
func SpeciesTraitReason(stats []byte, sheet *CharacterSheet, id, name string, now int) string {
	switch {
	case !HasSpeciesTrait(sheet, id):
		return "Your character doesn't have " + name + "."
	case SpeciesUsesLeft(sheet, id) < 1:
		return "No use of " + name + " is left. A Long Rest restores it."
	case wildShaped(stats, now):
		return "You can't use " + name + " in a Wild Shape form."
	}
	return ""
}

func wildShaped(stats []byte, now int) bool {
	var saved struct {
		Build *Build `json:"srd521"`
	}
	return json.Unmarshal(stats, &saved) == nil && ActiveWildShape(saved.Build, now) != nil
}

// GiantHitBoon is the Goliath's benefit on a hit that deals damage, with its
// name, or "".
func GiantHitBoon(sheet *CharacterSheet) (id, name string) {
	for id, boon := range giantBoons {
		if HasSpeciesTrait(sheet, id) {
			return id, boon.name
		}
	}
	return "", ""
}

// GiantBoonDamage is the damage a benefit adds to a hit; dice is 0 for Hill's
// Tumble. A Critical Hit doubles the dice.
func GiantBoonDamage(id string, critical bool) (dice, sides int, damageType string) {
	boon := giantBoons[id]
	if boon.sides == 0 {
		return 0, 0, ""
	}
	if critical {
		return 2, boon.sides, boon.damageType
	}
	return 1, boon.sides, boon.damageType
}

// UseGiantBoon spends one use of the benefit in b and returns its receipt.
func UseGiantBoon(b *Build, sheet *CharacterSheet, id, name string) (*GiantReceipt, error) {
	left := SpeciesUsesLeft(sheet, id)
	if !HasSpeciesTrait(sheet, id) || left < 1 {
		return nil, fmt.Errorf("no use of %s is left", name)
	}
	if err := SpendSpecies(b, hitDiceLevel(sheet), id); err != nil {
		return nil, err
	}
	return &GiantReceipt{RulesVersion: "srd-5.2.1", Kind: id, Name: name, UsesBefore: left, UsesAfter: left - 1, SourceIDs: []string{sheet.species.source()}}, nil
}

// CloudsJauntReceipt records the teleport.
type CloudsJauntReceipt struct {
	GiantReceipt
	TeleportFeet    int `json:"teleport_feet"`
	FoeDistanceFeet int `json:"foe_distance_feet"`
}

// StonesEnduranceReceipt records the damage Stone's Endurance took from a hit.
type StonesEnduranceReceipt struct {
	GiantReceipt
	Die          int `json:"die"`
	Constitution int `json:"constitution"`
	Reduction    int `json:"reduction"`
	DamageBefore int `json:"damage_before"`
	DamageAfter  int `json:"damage_after"`
}

// CanStonesEndurance reports a hit whose damage Stone's Endurance can lower.
func CanStonesEndurance(stats []byte, sheet *CharacterSheet, attack *AttackReceipt, now int) bool {
	return attack != nil && attack.Outcome != "miss" && attackDamage(attack) > 0 && SpeciesTraitReady(stats, sheet, TraitStonesEndurance, now)
}

// attackDamage is a foe's whole hit: its damage and every further part.
func attackDamage(attack *AttackReceipt) int {
	total := attack.Damage
	for _, part := range attack.FoeExtra {
		total += part.Damage
	}
	return total
}

// ApplyStonesEndurance spends a use in b and lowers the waiting hit's damage by
// 1d12 plus the Constitution modifier, before any Resistance and never below 0.
func ApplyStonesEndurance(b *Build, sheet *CharacterSheet, attack *AttackReceipt, dice Dice) (*StonesEnduranceReceipt, error) {
	use, err := UseGiantBoon(b, sheet, TraitStonesEndurance, "Stone's Endurance")
	if err != nil {
		return nil, err
	}
	rolled, die, err := RollCohortDice(1, 12, dice)
	if err != nil {
		return nil, err
	}
	use.Dice = rolled
	constitution := sheet.Abilities["constitution"].Modifier.Value
	r := &StonesEnduranceReceipt{GiantReceipt: *use, Die: die, Constitution: constitution, Reduction: max(0, die+constitution), DamageBefore: attackDamage(attack)}
	left := r.Reduction
	take := func(damage *int) {
		less := min(left, *damage)
		*damage, left = *damage-less, left-less
	}
	take(&attack.Damage)
	for i := range attack.FoeExtra {
		take(&attack.FoeExtra[i].Damage)
	}
	r.DamageAfter = attackDamage(attack)
	return r, nil
}

// LargeFormReceipt records Large Form starting or ending.
type LargeFormReceipt struct {
	RulesVersion string `json:"rules_version"`
	Kind         string `json:"kind"`
	// StartedAt and EndsAt are campaign seconds; EndsAt is 0 once it ended.
	StartedAt int      `json:"started_at"`
	EndsAt    int      `json:"ends_at"`
	SourceIDs []string `json:"source_ids"`
}

// LargeFormUntil is the campaign second a running Large Form ends.
func LargeFormUntil(b *Build, now int) (int, bool) {
	if b == nil || b.Species == nil || b.Species.LargeUntil == nil || now >= *b.Species.LargeUntil {
		return 0, false
	}
	return *b.Species.LargeUntil, true
}

// StartLargeForm spends the use and makes the Goliath Large for 10 minutes.
// The caller checks the space and the Bonus Action.
func StartLargeForm(b *Build, sheet *CharacterSheet, now int) (*LargeFormReceipt, error) {
	if _, running := LargeFormUntil(b, now); running {
		return nil, fmt.Errorf("a Large Form is already running")
	}
	use, err := UseGiantBoon(b, sheet, TraitLargeForm, "Large Form")
	if err != nil {
		return nil, err
	}
	end := now + LargeFormSeconds
	b.Species.LargeUntil = &end
	return &LargeFormReceipt{RulesVersion: "srd-5.2.1", Kind: TraitLargeForm, StartedAt: now, EndsAt: end, SourceIDs: use.SourceIDs}, nil
}

// EndLargeForm ends a running Large Form early. The use stays spent.
func EndLargeForm(b *Build, now int) (*LargeFormReceipt, error) {
	end, running := LargeFormUntil(b, now)
	if !running {
		return nil, fmt.Errorf("no Large Form is running")
	}
	next := *b.Species
	next.LargeUntil = nil
	b.Species = &next
	return &LargeFormReceipt{RulesVersion: "srd-5.2.1", Kind: TraitLargeForm, StartedAt: end - LargeFormSeconds, SourceIDs: []string{next.source()}}, nil
}

// ApplyLargeForm adds a running Large Form to the sheet: its Speed, and outside
// a Wild Shape form its size and Strength checks, which it reports.
func ApplyLargeForm(stats []byte, sheet *CharacterSheet, now int) bool {
	var saved struct {
		Build *Build `json:"srd521"`
	}
	if json.Unmarshal(stats, &saved) != nil || !HasSpeciesTrait(sheet, TraitLargeForm) {
		return false
	}
	end, running := LargeFormUntil(saved.Build, now)
	if !running {
		return false
	}
	if sheet.Speed != nil && sheet.Speed.Value > 0 {
		speed := derived(append(slices.Clone(sheet.Speed.Derivation), Term{Label: "Large Form", Value: LargeFormSpeedFeet, SourceID: sheet.species.source()})...)
		sheet.Speed = &speed
	}
	if ActiveWildShape(saved.Build, now) != nil {
		return false
	}
	sheet.Capabilities = append(sheet.Capabilities, Capability{LargeFormActive, fmt.Sprintf("Large Form: you are Large, with Advantage on Strength checks and %d feet more Speed, for %d more seconds", LargeFormSpeedFeet, end-now), sheet.species.source(), false})
	return true
}

// InLargeForm reports a sheet that lists a running Large Form.
func InLargeForm(sheet *CharacterSheet) bool {
	return sheet != nil && slices.ContainsFunc(sheet.Capabilities, func(c Capability) bool { return c.ID == LargeFormActive })
}

// LargeFormChecks reports a Large Form that makes the character Large now, and
// gives its Strength checks Advantage, with the campaign second it ends.
func LargeFormChecks(stats []byte, now int) (bool, int) {
	var saved struct {
		Build *Build `json:"srd521"`
	}
	if json.Unmarshal(stats, &saved) != nil {
		return false, 0
	}
	end, running := LargeFormUntil(saved.Build, now)
	return running && ActiveWildShape(saved.Build, now) == nil, end
}

// CurrentSize is the character's size now: its own, or Large in Large Form.
func CurrentSize(stats []byte, now int) string {
	if large, _ := LargeFormChecks(stats, now); large {
		return "large"
	}
	return CharacterSize(stats)
}

// SpeciesSource names where the character's species is in the SRD.
func SpeciesSource(sheet *CharacterSheet) string {
	if sheet == nil || sheet.species == nil {
		return ""
	}
	return sheet.species.source()
}
