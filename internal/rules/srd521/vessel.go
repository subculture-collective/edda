package srd521

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// The large-vehicle Damage Threshold note and Ship Repair follow SRD 5.2.1
// p. 101, with the Damage Threshold glossary rule on p. 180. A vehicle is not
// an object (p. 12), so no object immunity is applied to it. The source states
// no consequence for a vessel at 0 Hit Points, so none is invented.

const (
	DamageThresholdSourceID = "srd-5.2.1:content/rules-glossary/damage-threshold"
	ShipRepairSourceID      = "srd-5.2.1:content/equipment/ship-repair"
)

// The GM's ruling on Poison or Psychic damage against a vessel.
const (
	VesselDamageAffects  = "affects"
	VesselDamageNoEffect = "no-effect"
)

// MaxRepairHitPoints is the largest Hit Point total in the vessel table, so no
// repair restores more.
const MaxRepairHitPoints = 500

// maxVesselDamage bounds one damage instance.
const maxVesselDamage = 100_000

// VesselDamage is one already resolved damage instance from a single attack or
// effect. Ruling is required for Poison and Psychic damage and names nothing
// else.
type VesselDamage struct {
	Amount int    `json:"amount"`
	Type   string `json:"type"`
	Ruling string `json:"ruling,omitempty"`
}

// VesselDamageResult is what one instance does to a vessel.
type VesselDamageResult struct {
	Taken  int `json:"taken"`
	Before int `json:"hit_points_before"`
	After  int `json:"hit_points_after"`
	// Reason says why the vessel took the whole instance or none of it.
	Reason string `json:"reason"`
}

// Validate requires a whole positive amount, one of the thirteen damage types
// and a ruling exactly where one is needed.
func (d VesselDamage) Validate() error {
	if d.Amount < 1 || d.Amount > maxVesselDamage {
		return fmt.Errorf("amount must be a whole number from 1 to %d", maxVesselDamage)
	}
	if !slices.Contains(monsterDamageTypes, d.Type) {
		return fmt.Errorf("type must be one of: %s", strings.Join(monsterDamageTypes, ", "))
	}
	needsRuling := d.Type == "poison" || d.Type == "psychic"
	switch {
	case needsRuling && d.Ruling != VesselDamageAffects && d.Ruling != VesselDamageNoEffect:
		return errors.New("the source does not say what Poison or Psychic damage does to a vessel; give a ruling of affects or no-effect")
	case !needsRuling && d.Ruling != "":
		return errors.New("a ruling applies only to Poison or Psychic damage")
	}
	return nil
}

// ApplyVesselDamage resolves one instance on its own. An instance that meets or
// exceeds the row's damage threshold is taken whole and a lower one not at all;
// instances are never added together. Hit Points do not go below 0.
func ApplyVesselDamage(row VesselRow, hitPoints int, damage VesselDamage) (VesselDamageResult, error) {
	if err := damage.Validate(); err != nil {
		return VesselDamageResult{}, err
	}
	if hitPoints < 0 || hitPoints > row.HitPoints {
		return VesselDamageResult{}, fmt.Errorf("the %s has no saved Hit Points from 0 to %d", row.Name, row.HitPoints)
	}
	out := VesselDamageResult{Taken: damage.Amount, Before: hitPoints, Reason: "The vessel has no damage threshold, so it takes the instance."}
	switch {
	case damage.Ruling == VesselDamageNoEffect:
		out.Taken, out.Reason = 0, "The GM ruled that this damage has no effect on the vessel."
	case row.DamageThreshold > 0 && damage.Amount < row.DamageThreshold:
		out.Taken, out.Reason = 0, fmt.Sprintf("The instance is below the damage threshold of %d, so it reduces no Hit Points.", row.DamageThreshold)
	case row.DamageThreshold > 0:
		out.Reason = fmt.Sprintf("The instance meets the damage threshold of %d, so the vessel takes all of it.", row.DamageThreshold)
	}
	out.After = max(0, hitPoints-out.Taken)
	return out, nil
}

// The Ship Repair rate per Hit Point. Where supplies and skilled labor are
// abundant both are halved. The half day is kept exact: rounding it down would
// repair one Hit Point in no time.
const (
	repairCPPerHP      = 20 * GoldValueCP
	repairSecondsPerHP = 86400
)

// ShipRepairCost is the price and time to repair a whole number of Hit Points,
// no more than are missing.
func ShipRepairCost(hitPoints, missing int, abundant bool) (priceCP int64, seconds int, err error) {
	switch {
	case missing <= 0:
		return 0, 0, errors.New("no Hit Points are missing")
	case hitPoints < 1:
		return 0, 0, errors.New("choose a whole number of Hit Points to repair")
	case hitPoints > missing:
		return 0, 0, fmt.Errorf("only %d Hit Points are missing", missing)
	}
	priceCP, seconds = int64(hitPoints)*repairCPPerHP, hitPoints*repairSecondsPerHP
	if abundant {
		priceCP, seconds = priceCP/2, seconds/2
	}
	return priceCP, seconds, nil
}

// FormatDays writes a span of whole or half days, for example "7 1/2 days".
func FormatDays(seconds int) string {
	whole, rest := seconds/86400, seconds%86400
	unit := "days"
	if seconds <= 86400 {
		unit = "day"
	}
	switch {
	case rest == 0:
		return fmt.Sprintf("%d %s", whole, unit)
	case rest == 43200 && whole == 0:
		return "half a day"
	case rest == 43200:
		return fmt.Sprintf("%d 1/2 days", whole)
	}
	return fmt.Sprintf("%d seconds", seconds)
}
