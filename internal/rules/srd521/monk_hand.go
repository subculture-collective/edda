package srd521

import (
	"fmt"
	"strconv"
	"strings"
)

// The Warrior of the Open Hand's Open Hand Technique (level 3) and the
// detonation of its Quivering Palm (level 17) on the isolated Monk (SRD 5.2.1
// PDF p. 52; adapted, see Attribution).

const (
	FeatureOpenHandTechnique = "open-hand-technique"

	openHandTechniqueSource = subclassCatalogue + "feature/monk/warrior-of-the-open-hand/open-hand-technique"
	openHandTechniqueLevel  = 3

	// HandPrefix starts each Open Hand Technique part of an Unarmed Strike
	// entry. One part belongs to each strike of a Flurry of Blows, in order.
	HandPrefix = "hand-"
	// TechniqueAddle, TechniquePush, TechniqueTopple and TechniqueNone are the
	// effects a Flurry-granted hit may add. None leaves that strike plain.
	TechniqueAddle  = "addle"
	TechniquePush   = "push"
	TechniqueTopple = "topple"
	TechniqueNone   = "none"
	// TechniquePushFeet is how far a Push may send the target.
	TechniquePushFeet = 15

	// PalmDetonateEntry ends Quivering Palm's vibrations with the Monk's
	// action; PalmDetonateAttackEntry forgoes one attack of the Attack action
	// instead.
	PalmDetonateEntry       = "detonate"
	PalmDetonateAttackEntry = "detonate-attack"
	// PalmDice and PalmSides are the 10d12 of the detonation.
	PalmDice  = 10
	PalmSides = 12
)

// Technique is one parsed Open Hand Technique part.
type Technique struct {
	Effect string
	// Feet is the push distance chosen, 5, 10 or 15.
	Feet int
}

// ParseTechnique reads "hand-addle", "hand-topple", "hand-none" or
// "hand-push", which pushes up to 15 feet, with "hand-push5" and "hand-push10"
// for less.
func ParseTechnique(part string) (Technique, bool) {
	name, ok := strings.CutPrefix(part, HandPrefix)
	if !ok {
		return Technique{}, false
	}
	switch name {
	case TechniqueAddle, TechniqueTopple, TechniqueNone:
		return Technique{Effect: name}, true
	case TechniquePush:
		return Technique{Effect: TechniquePush, Feet: TechniquePushFeet}, true
	}
	if feet, err := strconv.Atoi(strings.TrimPrefix(name, TechniquePush)); err == nil && strings.HasPrefix(name, TechniquePush) && (feet == 5 || feet == 10) {
		return Technique{Effect: TechniquePush, Feet: feet}, true
	}
	return Technique{}, false
}

// TechniqueReason names why the Monk can't add an Open Hand Technique to a
// Flurry of Blows, or "".
func TechniqueReason(sheet *CharacterSheet, strikes int) string {
	switch {
	case !IsMonkFixture(sheet) || !HasFeature(sheet, FeatureOpenHandTechnique):
		return "Open Hand Technique needs a Warrior of the Open Hand of Monk level 3."
	case sheet.FocusSaveDC == nil:
		return "Open Hand Technique needs the Focus save DC."
	case strikes > FlurryStrikes(sheet.MonkLevel):
		return fmt.Sprintf("Your Flurry of Blows makes %d strikes; choose a technique for each at most.", FlurryStrikes(sheet.MonkLevel))
	}
	return ""
}

// TechniqueReceipt is the account of one Open Hand Technique on a Flurry hit.
// The target's modifier and total stay on the server.
type TechniqueReceipt struct {
	// Strike counts from 1.
	Strike int         `json:"strike"`
	Effect string      `json:"effect"`
	DC     int         `json:"dc,omitempty"`
	Save   *TargetSave `json:"save,omitempty"`
	// Applied says the effect took hold: Addle always, Push and Topple on a
	// failed save.
	Applied bool `json:"applied"`
	// PushedFeet is how far the target was pushed.
	PushedFeet int      `json:"pushed_feet,omitempty"`
	SourceIDs  []string `json:"source_ids"`
}

// TechniqueSaveAbility is the ability the target saves with, or "" for Addle.
func TechniqueSaveAbility(effect string) string {
	switch effect {
	case TechniquePush:
		return "strength"
	case TechniqueTopple:
		return "dexterity"
	}
	return ""
}

// ResolveTechnique rolls the target's saving throw for one technique against
// the Focus save DC. The caller applies the effect when Applied is set.
func ResolveTechnique(sheet *CharacterSheet, technique Technique, strike, modifier int, conditions Conditions, bless string, dice Dice) (*TechniqueReceipt, error) {
	if reason := TechniqueReason(sheet, 0); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	r := &TechniqueReceipt{Strike: strike, Effect: technique.Effect, SourceIDs: []string{openHandTechniqueSource}}
	ability := TechniqueSaveAbility(technique.Effect)
	if ability == "" {
		r.Applied = technique.Effect == TechniqueAddle
		return r, nil
	}
	r.DC = sheet.FocusSaveDC.Value
	save, err := ResolveTargetSaveOf(ability, modifier, conditions, bless, r.DC, dice)
	if err != nil {
		return nil, err
	}
	r.Save, r.Applied = save, save.Outcome == "failure"
	if r.Applied && technique.Effect == TechniquePush {
		r.PushedFeet = technique.Feet
	}
	return r, nil
}

// PalmDetonation is the account of ending Quivering Palm's vibrations in a
// creature: its Constitution saving throw against the Focus save DC and the
// 10d12 Force damage, halved on a success.
type PalmDetonation struct {
	DC    int         `json:"dc"`
	Save  *TargetSave `json:"save"`
	Dice  []int       `json:"dice"`
	Sides int         `json:"sides"`
	// Rolled is the sum of the dice, Damage what the save leaves (half, rounded
	// down, on a success) and Taken what the creature lost after Resistance.
	Rolled     int                `json:"rolled"`
	Damage     int                `json:"damage"`
	Taken      int                `json:"taken"`
	Half       bool               `json:"half"`
	Resistance *ResistanceReceipt `json:"resistance,omitempty"`
}

// PalmDetonateReason names why the Monk can't end the vibrations in a creature
// with a Constitution saving throw, or "". The caller checks that the creature
// is the one under Quivering Palm and the action or attack that pays.
func PalmDetonateReason(sheet *CharacterSheet, now int) string {
	switch {
	case !IsMonkFixture(sheet) || !HasFeature(sheet, FeatureQuiveringPalm):
		return "Quivering Palm needs a Warrior of the Open Hand of Monk level 17."
	case !sheet.QuiveringPalm.Live(now):
		return "No creature is under your Quivering Palm."
	case sheet.FocusSaveDC == nil:
		return "Quivering Palm needs the Focus save DC."
	}
	return ""
}

// ResolvePalmDetonation rolls the Constitution saving throw and then ten d12.
// The damage is Force: the full roll on a failure, half rounded down on a
// success. The caller applies it, with any Resistance.
func ResolvePalmDetonation(sheet *CharacterSheet, modifier int, conditions Conditions, bless string, dice Dice) (*PalmDetonation, error) {
	if sheet.FocusSaveDC == nil || dice == nil {
		return nil, fmt.Errorf("unsupported Quivering Palm detonation")
	}
	r := &PalmDetonation{DC: sheet.FocusSaveDC.Value, Sides: PalmSides, Dice: []int{}}
	save, err := ResolveTargetSaveOf("constitution", modifier, conditions, bless, r.DC, dice)
	if err != nil {
		return nil, err
	}
	r.Save = save
	for range PalmDice {
		roll := dice.Intn(PalmSides)
		if roll < 0 || roll >= PalmSides {
			return nil, fmt.Errorf("invalid d12")
		}
		r.Dice = append(r.Dice, roll+1)
		r.Rolled += roll + 1
	}
	r.Damage = r.Rolled
	if save.Outcome != "failure" {
		r.Half, r.Damage = true, r.Rolled/2
	}
	return r, nil
}
