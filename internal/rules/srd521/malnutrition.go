package srd521

import "fmt"

// Malnutrition (SRD 5.2.1 p.185). The qualified ration fixture uses one
// source-owned day package intended for a known Small or Medium creature.
// The portion is an explicitly consumed fraction, never inferred from gross
// item weight.
const MalnutritionSource = prefix + "rules-glossary/malnutrition"
const DehydrationSource = prefix + "rules-glossary/dehydration"
const MalnutritionDC = 10
const NutritionDaySeconds = 86400

type UnpackedRationStack struct {
	ItemID   string `json:"item_id"`
	OwnerID  string `json:"owner_id"`
	Quantity int    `json:"quantity"`
}

type NutritionDayRule struct {
	ZeroStreak          int
	RequiresSave        bool
	AutomaticExhaustion bool
	UnlockRecovery      bool
}

func ResolveNutritionDay(previous, quarters int) (NutritionDayRule, error) {
	if previous < 0 || quarters < 0 || quarters > 4 {
		return NutritionDayRule{}, fmt.Errorf("Unknown daily food portion.")
	}
	if quarters == 0 {
		return NutritionDayRule{ZeroStreak: previous + 1, AutomaticExhaustion: previous+1 >= 5}, nil
	}
	return NutritionDayRule{RequiresSave: quarters < 2, UnlockRecovery: quarters == 4}, nil
}

// UnlockMalnutrition does not remove any level; the normal recovery owner
// may remove a now-removable level later. Other sources stay unchanged.
func UnlockMalnutrition(before Exhaustion) (Exhaustion, []string, error) {
	return unlockNutritionSource(before, MalnutritionSource)
}

func UnlockDehydration(before Exhaustion) (Exhaustion, []string, error) {
	return unlockNutritionSource(before, DehydrationSource)
}

func unlockNutritionSource(before Exhaustion, source string) (Exhaustion, []string, error) {
	if err := before.Validate(); err != nil {
		return before, nil, err
	}
	after := Exhaustion{Levels: append([]ExhaustionLevel(nil), before.Levels...)}
	ids := []string{}
	for i, l := range after.Levels {
		if l.Source == source && l.NonRemovable {
			after.Levels[i].NonRemovable = false
			ids = append(ids, l.ID)
		}
	}
	return after, ids, nil
}
