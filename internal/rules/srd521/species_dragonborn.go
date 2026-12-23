package srd521

import "fmt"

// Dragonborn traits (SRD 5.2.1 PDF p. 84; adapted, see Attribution). Breath
// Weapon replaces one attack of the Attack action: each creature in a 15-foot
// Cone or a 30-foot Line 5 feet wide makes a Dexterity saving throw against 8
// plus the Constitution modifier and the Proficiency Bonus, and takes 1d10
// damage of the ancestry's type (2d10 from level 5, 3d10 from 11, 4d10 from
// 17), half on a success. Draconic Flight gives a Fly Speed equal to the Speed
// for 10 minutes, once per Long Rest. The breath is no spell: it has no
// components, slot or Concentration.
const (
	BreathWeaponCone = "cone"
	BreathWeaponLine = "line"

	// DraconicFlightDismissEntry retracts the wings, with no action.
	DraconicFlightDismissEntry = "dismiss"
	DraconicFlightSeconds      = 600
	// CapabilityDraconicFlight is on the sheet while the wings are out.
	CapabilityDraconicFlight = "draconic-flight-active"

	breathWeaponSides = 10
	draconicFlightAt  = 5
)

// DragonbornSource is the species' source ID.
const DragonbornSource = speciesSource + "dragonborn"

// The breath's two areas are read like a spell's: from the GM's ruling, or from
// the declared distances of a fight.
func init() {
	areaSpells[TraitDragonbornBreath+"-"+BreathWeaponCone] = AreaSpell{Shape: "cone", SizeFeet: 15, FromCaster: true, Ability: "dexterity", HalfOnSave: true}
	areaSpells[TraitDragonbornBreath+"-"+BreathWeaponLine] = AreaSpell{Shape: "line", SizeFeet: 30, FromCaster: true, Ability: "dexterity", HalfOnSave: true}
}

// BreathArea is the area of a chosen shape in the terms an area ruling reads.
func BreathArea(shape string) (CohortSpell, AreaSpell, bool) {
	id := TraitDragonbornBreath + "-" + shape
	area, ok := areaSpells[id]
	return CohortSpell{ID: id, Label: "Breath Weapon"}, area, ok
}

// BreathWeaponDice is the number of d10 the breath rolls at a character level.
func BreathWeaponDice(level int) int {
	switch {
	case level >= 17:
		return 4
	case level >= 11:
		return 3
	case level >= 5:
		return 2
	}
	return 1
}

// BreathWeaponDC is 8 plus the Constitution modifier and the Proficiency Bonus.
func BreathWeaponDC(sheet *CharacterSheet) int {
	return 8 + sheet.Abilities["constitution"].Modifier.Value + sheet.Proficiency.Value
}

// BreathWeaponType is the damage type of the character's Draconic Ancestry.
func BreathWeaponType(sheet *CharacterSheet) string {
	if !HasSpeciesTrait(sheet, TraitDragonbornBreath) {
		return ""
	}
	return sheet.species.lineage().resistance
}

// BreathWeaponReason names why a Dragonborn can't exhale now, or "". The caller
// checks the turn, the Attack action and the area.
func BreathWeaponReason(b *Build, sheet *CharacterSheet, now int) string {
	return SpeciesTraitReason(b, sheet, TraitDragonbornBreath, "Breath Weapon", "a Dragonborn", now)
}

// RollBreathWeapon rolls the one damage roll every creature in the area shares.
func RollBreathWeapon(level int, dice Dice) ([]int, int, error) {
	return RollCohortDice(BreathWeaponDice(level), breathWeaponSides, dice)
}

// BreathWeaponReceipt is the public account of one exhalation. It lists no
// creature's Hit Points.
type BreathWeaponReceipt struct {
	RulesVersion string          `json:"rules_version"`
	Kind         string          `json:"kind"`
	Shape        string          `json:"shape"`
	SizeFeet     int             `json:"size_feet"`
	DC           int             `json:"dc"`
	DamageType   string          `json:"damage_type"`
	Dice         []int           `json:"dice"`
	Total        int             `json:"total"`
	UsesBefore   int             `json:"uses_before"`
	UsesAfter    int             `json:"uses_after"`
	Results      []ChannelResult `json:"results"`
	SourceIDs    []string        `json:"source_ids"`
}

// DraconicFlightUntil is the campaign second the wings retract, while they are
// out at now.
func DraconicFlightUntil(b *Build, now int) (int, bool) {
	r := b.species()
	if r.FlightUntil == nil || *r.FlightUntil <= now || ActiveWildShape(b, now) != nil {
		return 0, false
	}
	return *r.FlightUntil, true
}

// WingsFlyAt is the Fly Speed in feet that a character's own wings give at
// campaign second now, or 0: Dragon Wings', or for Draconic Flight its Speed.
func WingsFlyAt(b *Build, sheet *CharacterSheet, now int) int {
	fly := DragonWingsFlyAt(b, sheet, now)
	if _, out := DraconicFlightUntil(b, now); out {
		fly = max(fly, sheet.WalkingSpeed())
	}
	return fly
}

// DraconicFlightReason names why a Dragonborn can't sprout its wings now, or
// "". The caller checks the Bonus Action.
func DraconicFlightReason(b *Build, sheet *CharacterSheet, now int) string {
	if _, out := DraconicFlightUntil(b, now); out {
		return "Your spectral wings are already out."
	}
	return SpeciesTraitReason(b, sheet, TraitDraconicFlight, "Draconic Flight", "a Dragonborn of level 5 or more", now)
}

// DraconicFlightReceipt is the public account of sprouting or retracting the
// wings. EndsAt is 0 once they are retracted.
type DraconicFlightReceipt struct {
	RulesVersion string   `json:"rules_version"`
	Kind         string   `json:"kind"`
	StartedAt    int      `json:"started_at"`
	EndsAt       int      `json:"ends_at"`
	FlySpeedFeet int      `json:"fly_speed_feet"`
	SourceIDs    []string `json:"source_ids"`
}

// StartDraconicFlight spends the use and brings the wings out for 10 minutes
// from campaign second now. It changes only b.
func StartDraconicFlight(b *Build, sheet *CharacterSheet, level, now int) (*DraconicFlightReceipt, error) {
	if reason := DraconicFlightReason(b, sheet, now); reason != "" {
		return nil, fmt.Errorf("no Draconic Flight: %s", reason)
	}
	if err := SpendSpecies(b, level, TraitDraconicFlight); err != nil {
		return nil, err
	}
	end := now + DraconicFlightSeconds
	b.Species.FlightUntil = &end
	return &DraconicFlightReceipt{RulesVersion: "srd-5.2.1", Kind: TraitDraconicFlight, StartedAt: now, EndsAt: end, FlySpeedFeet: sheet.WalkingSpeed(), SourceIDs: []string{DragonbornSource}}, nil
}

// EndDraconicFlight retracts the wings. The use stays spent.
func EndDraconicFlight(b *Build, now int) (*DraconicFlightReceipt, error) {
	end, out := DraconicFlightUntil(b, now)
	if !out {
		return nil, fmt.Errorf("no spectral wings to retract")
	}
	next := *b.Species
	next.FlightUntil = nil
	b.Species = &next
	return &DraconicFlightReceipt{RulesVersion: "srd-5.2.1", Kind: TraitDraconicFlight, StartedAt: end - DraconicFlightSeconds, SourceIDs: []string{DragonbornSource}}, nil
}

// ApplyDraconicFlight lists the wings that are out, and their Fly Speed, on the
// sheet.
func ApplyDraconicFlight(b *Build, sheet *CharacterSheet, now int) {
	if end, out := DraconicFlightUntil(b, now); out && HasSpeciesTrait(sheet, TraitDraconicFlight) {
		sheet.FlySpeed = max(sheet.FlySpeed, sheet.WalkingSpeed())
		sheet.Capabilities = append(sheet.Capabilities, Capability{CapabilityDraconicFlight, fmt.Sprintf("Draconic Flight: spectral wings give you a Fly Speed of %d feet until campaign second %d (%d seconds left)", sheet.WalkingSpeed(), end, end-now), DragonbornSource, false})
	}
}
