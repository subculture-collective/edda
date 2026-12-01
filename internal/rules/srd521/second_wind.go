package srd521

import "fmt"

// Second Wind (SRD 5.2.1 PDF p. 48; adapted, see Attribution): as a Bonus Action
// the Fighter regains 1d10 plus the Fighter level in Hit Points, up to its
// maximum, and spends one use. A completed Short Rest recovers one use and a
// Long Rest all of them (RecoverClassResources). Edda plays it on the isolated
// Fighter fixture inside an encounter turn, where the Bonus Action exists. It
// gives no Heroic Inspiration reroll: that window covers only ability checks
// and saving throws.

// SecondWindReceipt is the public account of one Second Wind.
type SecondWindReceipt struct {
	RulesVersion string `json:"rules_version"`
	Kind         string `json:"kind"`
	Die          int    `json:"die"`
	// FighterLevel is the bonus added to the d10.
	FighterLevel int      `json:"fighter_level"`
	Healing      int      `json:"healing"`
	HPBefore     int      `json:"hp_before"`
	HPAfter      int      `json:"hp_after"`
	UsesBefore   int      `json:"uses_before"`
	UsesAfter    int      `json:"uses_after"`
	SourceIDs    []string `json:"source_ids"`
}

// SecondWindUsesLeft returns the sheet's remaining and maximum Second Wind uses.
func SecondWindUsesLeft(sheet *CharacterSheet) (current, maximum int) {
	return resourceUses(sheet, FeatureSecondWind)
}

// resourceUses returns the sheet's remaining and maximum uses of a resource.
func resourceUses(sheet *CharacterSheet, id string) (current, maximum int) {
	if sheet == nil {
		return 0, 0
	}
	for _, r := range sheet.Resources {
		if r.ID == id {
			return r.Current, r.Maximum
		}
	}
	return 0, 0
}

// SecondWindReason names why the Fighter cannot use Second Wind now, or "". The
// caller checks the encounter turn, the Bonus Action and the conditions.
func SecondWindReason(b *Build, sheet *CharacterSheet) string {
	current, _ := SecondWindUsesLeft(sheet)
	switch {
	case !HasFeature(sheet, FeatureSecondWind) || b == nil || b.Features == nil || b.Class != "fighter":
		return "Second Wind requires the isolated class feature Fighter."
	case sheet.HP.Value < 1:
		return "Second Wind needs at least 1 Hit Point."
	case current < 1:
		return "No Second Wind use remains."
	}
	return ""
}

// UseSecondWind rolls the d10, spends one use and returns the healing. It
// changes only b; the caller saves the spent count and the new Hit Points.
func UseSecondWind(b *Build, sheet *CharacterSheet, dice Dice) (*SecondWindReceipt, error) {
	if reason := SecondWindReason(b, sheet); reason != "" {
		return nil, fmt.Errorf("Second Wind unavailable: %s", reason)
	}
	if dice == nil {
		return nil, fmt.Errorf("dice source required")
	}
	v := dice.Intn(10)
	if v < 0 || v >= 10 {
		return nil, fmt.Errorf("invalid d10")
	}
	_, level := hitDiceResource(sheet)
	current, _ := SecondWindUsesLeft(sheet)
	healing := v + 1 + level
	hp := min(sheet.MaxHP.Value, sheet.HP.Value+healing)
	b.Features.SecondWindSpent++
	return &SecondWindReceipt{RulesVersion: "srd-5.2.1", Kind: FeatureSecondWind, Die: v + 1, FighterLevel: level, Healing: hp - sheet.HP.Value, HPBefore: sheet.HP.Value, HPAfter: hp, UsesBefore: current, UsesAfter: current - 1, SourceIDs: []string{secondWindSource}}, nil
}
