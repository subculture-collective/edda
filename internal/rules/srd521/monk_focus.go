package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// Monk's Focus and Wholeness of Body (SRD 5.2.1 PDF pp. 50 and 52; adapted,
// see Attribution) on the isolated Monk. Focus Points are the Monk level from
// level 2; a level 1 Monk has none. Wholeness of Body belongs to a Warrior of
// the Open Hand from Monk level 6. Each counts expended uses on the fixture,
// and only a completed rest's recharge event restores them (RecoverMonk).

const (
	FeatureMonksFocus      = "monks-focus"
	FeatureWholenessOfBody = "wholeness-of-body"
	// OpenHand is the one Monk subclass in the pinned source.
	OpenHand = "warrior-of-the-open-hand"

	monksFocusSource      = prefix + "monk/monks-focus"
	wholenessOfBodySource = subclassCatalogue + "feature/monk/warrior-of-the-open-hand/wholeness-of-body"

	focusLevel = 2

	// StepOfTheWindEntry is the Dash intent's entry for free Step of the Wind
	// (a Bonus Action Dash); StepOfTheWindFocusEntry pays 1 Focus Point for a
	// Bonus Action that takes both Disengage and Dash (PDF p. 51).
	StepOfTheWindEntry      = "step-of-the-wind"
	StepOfTheWindFocusEntry = "step-of-the-wind-focus"
	StepOfTheWindSource     = prefix + "monk/step-of-the-wind"
	wholenessLevel          = 6

	// PatientDefenseEntry is the Disengage intent's entry for free Patient
	// Defense (a Bonus Action Disengage); PatientDefenseFocusEntry pays 1
	// Focus Point for a Bonus Action that takes both Disengage and Dodge (PDF
	// pp. 50-51).
	PatientDefenseEntry      = "patient-defense"
	PatientDefenseFocusEntry = "patient-defense-focus"
	PatientDefenseSource     = prefix + "monk/patient-defense"

	// Heightened Focus (PDF p. 52) from Monk level 10: when Patient Defense
	// spends a Focus Point, the Monk rolls two Martial Arts dice and gains that
	// many Temporary Hit Points. The free variant gains none.
	PatientDefenseDice         = 2
	patientDefenseTempHPSource = prefix + "monk/heightened-focus/patient-defense"

	// FeatureFleetStep is the Warrior of the Open Hand's level 11 feature: right
	// after a Bonus Action other than Step of the Wind, Step of the Wind may
	// be used at once (PDF p. 52).
	FeatureFleetStep = "fleet-step"

	// PassengerLevel is the Monk level from which paid Step of the Wind can
	// carry a willing creature within PassengerFeet along (PDF p. 52).
	PassengerLevel  = 10
	PassengerFeet   = 5
	FleetStepSource = subclassCatalogue + "feature/monk/warrior-of-the-open-hand/fleet-step"
	fleetStepLevel  = 11
)

// FocusPoints is the Monk table's Focus Points at a Monk level: the level
// itself from level 2, and none at level 1.
func FocusPoints(monkLevel int) int {
	if monkLevel < focusLevel || monkLevel > 20 {
		return 0
	}
	return monkLevel
}

// WholenessUses is Wholeness of Body's uses: the Wisdom modifier, at least 1.
func WholenessUses(wisdom int) int { return max(1, wisdom) }

// abilityModifier is the modifier of an ability score of at least 1.
func abilityModifier(score int) int { return score/2 - 5 }

// validMonkUses checks the fixture's subclass and expended uses against its
// level and Wisdom score.
func validMonkUses(f *MonkFixture, abilities map[string]int, level int) bool {
	wholeness := 0
	if f.Subclass == OpenHand && level >= wholenessLevel {
		wholeness = WholenessUses(abilityModifier(abilities["wisdom"]))
	}
	palm := f.QuiveringPalm == nil || f.Subclass == OpenHand && level >= palmLevel && f.QuiveringPalm.TargetID != "" && f.QuiveringPalm.ExpiresAt > f.QuiveringPalm.StartedAt
	return palm && (f.Subclass == "" || f.Subclass == OpenHand && level >= subclassLevel) && f.FocusSpent >= 0 && f.FocusSpent <= FocusPoints(level) && f.WholenessSpent >= 0 && f.WholenessSpent <= wholeness
}

// projectMonkResources adds the Focus Points, the Focus save DC and Wholeness
// of Body to the Monk's sheet.
func projectMonkResources(sheet *CharacterSheet, f *MonkFixture, level int) {
	if points := FocusPoints(level); points > 0 {
		sheet.Resources = append(sheet.Resources, Resource{FeatureMonksFocus, "Focus Points", points - f.FocusSpent, points, monksFocusSource})
		dc := derived(Term{Label: "Monk's Focus base", Value: 8, SourceID: monksFocusSource}, term("wisdom", sheet.Abilities["wisdom"].Modifier.Value, "character/ability-modifiers"), term("Proficiency Bonus", sheet.Proficiency.Value, "character/proficiency"))
		sheet.FocusSaveDC = &dc
	}
	if level >= metabolismLevel {
		used := 0
		if f.MetabolismSpent {
			used = 1
		}
		sheet.Resources = append(sheet.Resources, Resource{FeatureUncannyMetabolism, "Uncanny Metabolism", 1 - used, 1, metabolismSource})
	}
	if f.Subclass == OpenHand && level >= openHandTechniqueLevel {
		sheet.Capabilities = append(sheet.Capabilities, Capability{FeatureOpenHandTechnique, "Open Hand Technique", openHandTechniqueSource, true})
	}
	if f.Subclass == OpenHand && level >= palmLevel {
		sheet.Capabilities = append(sheet.Capabilities, Capability{FeatureQuiveringPalm, "Quivering Palm", quiveringPalmSource, true})
		sheet.QuiveringPalm = f.QuiveringPalm
	}
	if f.Subclass == OpenHand && level >= fleetStepLevel {
		sheet.Capabilities = append(sheet.Capabilities, Capability{FeatureFleetStep, "Fleet Step (right after a Bonus Action other than Step of the Wind, use Step of the Wind at once)", FleetStepSource, true})
	}
	if f.Subclass == OpenHand && level >= wholenessLevel {
		uses := WholenessUses(sheet.Abilities["wisdom"].Modifier.Value)
		sheet.Resources = append(sheet.Resources, Resource{FeatureWholenessOfBody, "Wholeness of Body", uses - f.WholenessSpent, uses, wholenessOfBodySource})
		sheet.Capabilities = append(sheet.Capabilities, Capability{FeatureWholenessOfBody, "Wholeness of Body", wholenessOfBodySource, true})
	}
}

// recoverMetabolism makes Uncanny Metabolism usable again after a completed
// Long Rest. It reports the change, or nil.
func recoverMetabolism(b *Build, sheet *CharacterSheet, event *RechargeEvent) *ResourceChange {
	current, maximum := resourceUses(sheet, FeatureUncannyMetabolism)
	if b == nil || b.Monk == nil || event == nil || event.Event != LongRestCompleted || maximum == 0 {
		return nil
	}
	b.Monk.MetabolismSpent = false
	return &ResourceChange{ID: FeatureUncannyMetabolism, Label: "Uncanny Metabolism", Before: current, After: maximum}
}

// RecoverMonk restores the Monk's uses from one completed rest's event: a
// Short or Long Rest restores every Focus Point, and only a Long Rest
// restores Wholeness of Body. It reports each change, or nil.
func RecoverMonk(b *Build, sheet *CharacterSheet, event *RechargeEvent) (focus, wholeness *UsesChange) {
	if b == nil || b.Monk == nil || event == nil || (event.Event != RestCompleted && event.Event != LongRestCompleted) {
		return nil, nil
	}
	if current, maximum := resourceUses(sheet, FeatureMonksFocus); maximum > 0 {
		b.Monk.FocusSpent = 0
		focus = &UsesChange{Before: current, After: maximum}
	}
	if current, maximum := resourceUses(sheet, FeatureWholenessOfBody); maximum > 0 && event.Event == LongRestCompleted {
		b.Monk.WholenessSpent = 0
		wholeness = &UsesChange{Before: current, After: maximum}
	}
	return focus, wholeness
}

// WholenessReceipt is the public account of one Wholeness of Body.
type WholenessReceipt struct {
	RulesVersion string   `json:"rules_version"`
	Kind         string   `json:"kind"`
	Sides        int      `json:"sides"`
	Die          int      `json:"die"`
	Wisdom       int      `json:"wisdom"`
	Healing      int      `json:"healing"`
	HPBefore     int      `json:"hp_before"`
	HPAfter      int      `json:"hp_after"`
	UsesBefore   int      `json:"uses_before"`
	UsesAfter    int      `json:"uses_after"`
	SourceIDs    []string `json:"source_ids"`
}

// WholenessReason names why the Monk can't use Wholeness of Body, or "". The
// caller checks the turn and the Bonus Action.
func WholenessReason(sheet *CharacterSheet) string {
	current, _ := resourceUses(sheet, FeatureWholenessOfBody)
	switch {
	case !HasFeature(sheet, FeatureWholenessOfBody) || !IsMonkFixture(sheet):
		return "Wholeness of Body needs a Warrior of the Open Hand of Monk level 6."
	case current < 1:
		return "No Wholeness of Body use remains until you finish a Long Rest."
	}
	return ""
}

// ResolveWholeness spends one use and rolls the Martial Arts die: the Monk
// regains the roll plus the Wisdom modifier, at least 1, up to its maximum.
// It heals only the Monk itself.
func ResolveWholeness(b *Build, sheet *CharacterSheet, dice Dice) (*WholenessReceipt, error) {
	if reason := WholenessReason(sheet); reason != "" || b == nil || b.Monk == nil || dice == nil {
		return nil, fmt.Errorf("Wholeness of Body unavailable: %s", reason)
	}
	sides := MartialArtsDie(sheet.MonkLevel)
	roll := BeaconDice(sheet.BeaconOfHope, dice).Intn(sides)
	if roll < 0 || roll >= sides {
		return nil, fmt.Errorf("invalid Martial Arts die")
	}
	current, _ := resourceUses(sheet, FeatureWholenessOfBody)
	r := &WholenessReceipt{RulesVersion: "srd-5.2.1", Kind: FeatureWholenessOfBody, Sides: sides, Die: roll + 1, Wisdom: sheet.Abilities["wisdom"].Modifier.Value, HPBefore: sheet.HP.Value, UsesBefore: current, UsesAfter: current - 1, SourceIDs: []string{wholenessOfBodySource, martialArtsSource}}
	r.Healing = max(1, r.Die+r.Wisdom)
	r.HPAfter = min(sheet.MaxHP.Value, r.HPBefore+r.Healing)
	b.Monk.WholenessSpent++
	return r, nil
}

// passengerSizes are the sizes a Step of the Wind passenger may have, smallest
// first: Large or smaller.
var passengerSizes = []string{"tiny", "small", "medium", "large"}

// PassengerSizeReason names why a creature with these sizes can't ride along
// with Step of the Wind, or "". A creature listing several sizes counts as
// the largest. Huge, Gargantuan and an undeclared size are refused.
func PassengerSizeReason(sizes []string) string {
	if len(sizes) == 0 {
		return "The creature's size is not declared, so Edda can't tell it is Large or smaller."
	}
	for _, size := range sizes {
		if !slices.Contains(passengerSizes, strings.ToLower(size)) {
			return "Step of the Wind carries a creature that is Large or smaller."
		}
	}
	return ""
}

// StepPassengerReason names why this Monk can't carry a passenger, or "".
func StepPassengerReason(sheet *CharacterSheet) string {
	if sheet == nil || !IsMonkFixture(sheet) || sheet.MonkLevel < PassengerLevel {
		return "Carrying a passenger needs Monk level 10."
	}
	return ""
}

// PatientDefenseTempHPReceipt is the Temporary Hit Points that one paid
// Patient Defense gave a Monk of level 10 or more.
type PatientDefenseTempHPReceipt struct {
	Sides  int           `json:"sides"`
	Rolls  []int         `json:"rolls"`
	Total  int           `json:"total"`
	TempHP TempHPReceipt `json:"temporary_hp"`
}

// PatientDefenseGivesTempHP reports whether the Monk's paid Patient Defense
// rolls Martial Arts dice for Temporary Hit Points: it needs the isolated Monk
// at level 10 (Heightened Focus). Its Focus Point cost is checked separately.
func PatientDefenseGivesTempHP(sheet *CharacterSheet) bool {
	return IsMonkFixture(sheet) && sheet.MonkLevel >= HeightenedFocusLevel
}

// RollPatientDefenseDice rolls the Martial Arts die twice for the Temporary Hit
// Points of a paid Patient Defense and returns the rolls and their total.
func RollPatientDefenseDice(sheet *CharacterSheet, dice Dice) (sides int, rolls []int, total int) {
	sides = MartialArtsDie(sheet.MonkLevel)
	for range PatientDefenseDice {
		roll := dice.Intn(sides) + 1
		rolls = append(rolls, roll)
		total += roll
	}
	return sides, rolls, total
}

// PatientDefenseTempHPSources are the source IDs a Heightened Focus grant cites.
func PatientDefenseTempHPSources() []string {
	return []string{patientDefenseTempHPSource, TempHPSource}
}
