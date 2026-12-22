package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// The isolated Ranger's Hunter features (SRD 5.2.1 PDF pp. 59 and 61; adapted,
// see Attribution): Precise Hunter and Foe Slayer from Ranger levels 17 and 20,
// and a chosen Hunter's Hunter's Lore and one Hunter's Prey option, Colossus
// Slayer or Horde Breaker. Each follows the Ranger's own class level. Another
// subclass, an unchosen Hunter and the other Hunter's Prey option grant
// nothing. No player can reach them, and they grant no production eligibility.
const (
	FeaturePreciseHunter  = "precise-hunter"
	FeatureForeSlayer     = "foe-slayer"
	FeatureHuntersLore    = "hunters-lore"
	FeatureColossusSlayer = "colossus-slayer"
	FeatureHordeBreaker   = "horde-breaker"

	PreciseHunterLevel = 17
	ForeSlayerLevel    = 20

	// ForeSlayerDie replaces Hunter's Mark's d6; ColossusSlayerDie is the d8
	// of Colossus Slayer's extra damage.
	ForeSlayerDie     = 10
	ColossusSlayerDie = 8

	// PreciseHunterAdvantage labels the Advantage Precise Hunter gives.
	PreciseHunterAdvantage = "Precise Hunter: your Hunter's Mark is on the target"

	preciseHunterSource   = prefix + "ranger/precise-hunter"
	foeSlayerSource       = prefix + "ranger/foe-slayer"
	huntersPreySource     = subclassCatalogue + "choice/ranger/hunter/hunters-prey"
	colossusSlayerLabel   = "Colossus Slayer (Hunter's Prey; once per turn, a weapon hit on a creature missing Hit Points deals an extra 1d8 damage of the weapon's type)"
	hordeBreakerLabel     = "Horde Breaker (Hunter's Prey; once on each of your turns, when you attack with a weapon you may attack with it again against a different creature within 5 feet of the first and within the weapon's range that you have not attacked this turn)"
	preciseHunterLabel    = "Precise Hunter (Advantage on attack rolls against the creature your Hunter's Mark is on)"
	foeSlayerLabel        = "Foe Slayer (your Hunter's Mark damage die is a d10, not a d6)"
	huntersPreyOptionName = "Hunter’s Prey"
)

// HuntersPreyOptions are the Hunter's Prey options the level 3 Hunter picks
// one of.
func HuntersPreyOptions() []string { return []string{FeatureColossusSlayer, FeatureHordeBreaker} }

// validateHuntersPrey checks a saved Hunter's Prey: only a Hunter of Ranger
// level 3 or more has one, and it is one of the two listed options.
func validateHuntersPrey(class string, level int, subclass, prey string) error {
	if prey == "" {
		return nil
	}
	if class != "ranger" || subclass != Hunter || level < subclassLevel || !slices.Contains(HuntersPreyOptions(), prey) {
		return fmt.Errorf("%s is a chosen Hunter's choice of Colossus Slayer or Horde Breaker from Ranger level %d", huntersPreyOptionName, subclassLevel)
	}
	return nil
}

// projectHuntersPrey lists the one chosen Hunter's Prey option. Only the chosen
// option is a capability: the other is never granted.
func projectHuntersPrey(sheet *CharacterSheet, class, subclass, prey string) {
	if class != "ranger" || subclass != Hunter || prey == "" {
		return
	}
	id, label := prey, colossusSlayerLabel
	if id == FeatureHordeBreaker {
		label = hordeBreakerLabel
	}
	sheet.Capabilities = append(sheet.Capabilities, Capability{id, label, huntersPreySource, false})
}

// projectCohortHunter lists the spell cohort Ranger's Hunter features: Precise
// Hunter and Foe Slayer by its own Ranger level, and, for a chosen Hunter of
// level 3 or more, the Hunter and its Hunter's Lore, Hunter's Prey and later
// features at or below that level. The Hunter's Mark they act on is the cohort
// Ranger's own live Concentration.
func projectCohortHunter(sheet *CharacterSheet, class string, level int, f *SpellCohortFixture) error {
	if class != "ranger" {
		if f.Subclass != "" || f.HuntersPrey != "" || f.DefensiveTactics != "" {
			return fmt.Errorf("only a Ranger chooses the Hunter")
		}
		return nil
	}
	if f.Subclass != "" && (f.Subclass != Hunter || level < subclassLevel) {
		return fmt.Errorf("a Hunter needs Ranger level %d", subclassLevel)
	}
	if err := validateHuntersPrey(class, level, f.Subclass, f.HuntersPrey); err != nil {
		return err
	}
	if err := validateDefensiveTactics(class, level, f.Subclass, f.DefensiveTactics); err != nil {
		return err
	}
	if f.Subclass == Hunter && level >= SuperiorHuntersPreyLevel {
		sheet.Capabilities = append(sheet.Capabilities, Capability{FeatureSuperiorHuntersPrey, "Superior Hunter’s Prey", SuperiorHuntersPreySource, true})
	}
	if level >= PreciseHunterLevel {
		sheet.Capabilities = append(sheet.Capabilities, Capability{FeaturePreciseHunter, preciseHunterLabel, preciseHunterSource, false})
	}
	if level >= ForeSlayerLevel {
		sheet.Capabilities = append(sheet.Capabilities, Capability{FeatureForeSlayer, foeSlayerLabel, foeSlayerSource, false})
	}
	if level >= RelentlessHunterLevel {
		sheet.Capabilities = append(sheet.Capabilities, Capability{FeatureRelentlessHunter, "Relentless Hunter (damage can't break your Concentration on Hunter's Mark)", relentlessHunterSource, false})
	}
	projectFeralSenses(sheet, level)
	if f.Subclass == Hunter {
		subclass, _ := classSubclass("ranger")
		sheet.Capabilities = append(sheet.Capabilities, Capability{subclass.ID, subclass.Name, subclass.SourceID(), false})
		for _, feature := range subclass.FeaturesAt(level) {
			sheet.Capabilities = append(sheet.Capabilities, Capability{feature.ID, feature.Name, subclass.FeatureSourceID(feature.ID), false})
		}
	}
	projectHuntersPrey(sheet, class, f.Subclass, f.HuntersPrey)
	projectDefensiveTactics(sheet, class, level, f.Subclass, f.DefensiveTactics)
	return nil
}

// hasFeatureRow reports a capability row of an isolated Ranger fixture, playable
// or not: these Ranger features have no activation of their own. The class
// feature Ranger and the spell cohort Ranger, which holds a live Hunter's Mark,
// both have them.
func hasFeatureRow(sheet *CharacterSheet, id string) bool {
	return (IsClassFeatureFixture(sheet) || CohortClass(sheet) == "ranger") && slices.ContainsFunc(sheet.Capabilities, func(c Capability) bool { return c.ID == id })
}

// HasHunterFeature reports that the isolated Ranger fixture has one of these
// features: Precise Hunter, Foe Slayer, Hunter's Lore, Colossus Slayer, Horde
// Breaker or Superior Hunter's Prey.
func HasHunterFeature(sheet *CharacterSheet, id string) bool {
	return slices.Contains([]string{FeaturePreciseHunter, FeatureForeSlayer, FeatureHuntersLore, FeatureColossusSlayer, FeatureHordeBreaker, FeatureSuperiorHuntersPrey}, id) && hasFeatureRow(sheet, id)
}

// PreciseHunterApplies reports Advantage from Precise Hunter on an attack roll
// against target at campaign second now: the Ranger has the feature and its
// own Hunter's Mark is live on exactly that creature. An expired mark, one
// moved to another creature, a Hex and another caster's mark give none.
func PreciseHunterApplies(sheet *CharacterSheet, target string, now int) bool {
	return sheet != nil && hasFeatureRow(sheet, FeaturePreciseHunter) && HuntersMarkMarks(sheet.Concentration, target, now)
}

// HuntersMarkDieOf is the die of the Ranger's own Hunter's Mark extra damage:
// a d10 with Foe Slayer, otherwise the d6.
func HuntersMarkDieOf(sheet *CharacterSheet) int {
	if hasFeatureRow(sheet, FeatureForeSlayer) {
		return ForeSlayerDie
	}
	return HuntersMarkDie
}

// ColossusSlayerReason names why the hit gets no Colossus Slayer, or "". hp
// and maxHP are the target's trusted Hit Points before this hit; an unknown
// maximum (0) never counts as missing Hit Points. The reasons about Hit Points
// say nothing about them.
func ColossusSlayerReason(sheet *CharacterSheet, r *AttackReceipt, hp, maxHP int, usedThisTurn bool) string {
	switch {
	case !hasFeatureRow(sheet, FeatureColossusSlayer):
		return "Colossus Slayer needs a Hunter that chose it for Hunter's Prey."
	case r == nil || r.Outcome == "miss":
		return "Colossus Slayer needs a weapon hit."
	case usedThisTurn:
		return "Colossus Slayer was already used this turn."
	case maxHP <= 0 || hp >= maxHP:
		return "Colossus Slayer does not apply to this hit."
	}
	return ""
}

// ApplyColossusSlayer rolls Colossus Slayer's d8 as a separate damage part of
// the weapon's damage type, two dice on a Critical Hit. Like Divine Strike it is
// not added to r.Damage.
func ApplyColossusSlayer(sheet *CharacterSheet, r *AttackReceipt, dice Dice) error {
	if !hasFeatureRow(sheet, FeatureColossusSlayer) {
		return fmt.Errorf("Colossus Slayer needs a Hunter that chose it for Hunter's Prey")
	}
	before := r.Damage
	extra, err := rollExtra(r, ColossusSlayerDie, 1, dice)
	if err != nil {
		return err
	}
	r.Damage = before
	extra.DamageType = r.DamageType
	r.ColossusSlayer = extra
	r.SourceIDs = append(r.SourceIDs, huntersPreySource)
	return nil
}

// HordeBreakerReason names why Horde Breaker's second attack can't be made, or
// "". It works once on each of the Ranger's own turns, against a creature it has
// not attacked this turn.
func HordeBreakerReason(sheet *CharacterSheet, ownTurn, usedThisTurn, attackedSecond bool) string {
	switch {
	case !hasFeatureRow(sheet, FeatureHordeBreaker):
		return "Horde Breaker needs a Hunter that chose it for Hunter's Prey."
	case !ownTurn:
		return "Horde Breaker works only on your own turn."
	case usedThisTurn:
		return "Horde Breaker was already used this turn."
	case attackedSecond:
		return "You already attacked that creature this turn."
	}
	return ""
}

// Superior Hunter's Prey (SRD 5.2.1 PDF p. 61; adapted, see Attribution): from
// Ranger level 11, once per turn when the Hunter deals damage to the creature
// its own Hunter's Mark is on, it can deal the spell's extra damage to a
// different creature it can see within 30 feet of the first.
const (
	FeatureSuperiorHuntersPrey = "superior-hunters-prey"
	SuperiorHuntersPreyLevel   = 11
	SuperiorHuntersPreySource  = subclassCatalogue + "feature/ranger/hunter/superior-hunters-prey"
)

// SplitSuperiorPrey takes the chosen second creature of Superior Hunter's Prey
// off a spell or Unarmed Strike entry, where it is the last part.
func SplitSuperiorPrey(entry string) (base, prey string) {
	if i := strings.LastIndex(entry, "+superior-"); i >= 0 && i+len("+superior-") < len(entry) && !strings.Contains(entry[i+1:], "+") {
		return entry[:i], entry[i+len("+superior-"):]
	}
	return entry, ""
}

// SuperiorPrey is the second creature and the one damage die it took.
type SuperiorPrey struct {
	TargetID string       `json:"target_id"`
	Target   string       `json:"target"`
	Damage   *ExtraDamage `json:"damage"`
}

// SuperiorHuntersPreyReason names why the feature can't act for the Hunter's
// Mark on target at second now, or "".
func SuperiorHuntersPreyReason(sheet *CharacterSheet, target string, now int, used bool) string {
	switch {
	case !hasFeatureRow(sheet, FeatureSuperiorHuntersPrey):
		return "Superior Hunter's Prey needs a level 11 Hunter."
	case used:
		return "Superior Hunter's Prey was already used this turn."
	}
	if rider, ok := MarkRiderOn(sheet.Concentration, target, now); !ok || rider.Label != "Hunter's Mark" {
		return "Superior Hunter's Prey needs damage to the creature your Hunter's Mark is on."
	}
	return ""
}

// HuntersLoreDefenses is what Hunter's Lore tells the Hunter about the
// creature its own Hunter's Mark is on: its damage Immunities, Resistances and
// Vulnerabilities and its condition Immunities, from trusted stat block facts.
// It says nothing of Hit Points or the rest of the stat block.
type HuntersLoreDefenses struct {
	Immunities, Resistances, Vulnerabilities, ConditionImmunities []string
}

// Known reports that trusted defense facts back the lore. A creature with no
// stat block gets none: nothing is inferred.
func (d *HuntersLoreDefenses) Known() bool { return d != nil }

// HuntersLoreFor gives the lore of a stat block for the creature at target
// when the Hunter's own live Hunter's Mark is on it, or nil. A Hex, an expired
// or moved mark, another caster's mark, a Ranger that is no chosen Hunter of
// level 3 and a creature with no trusted stat block get nothing.
func HuntersLoreFor(sheet *CharacterSheet, target string, now int, block *Monster) *HuntersLoreDefenses {
	if sheet == nil || block == nil || !hasFeatureRow(sheet, FeatureHuntersLore) || !HuntersMarkMarks(sheet.Concentration, target, now) {
		return nil
	}
	return &HuntersLoreDefenses{
		Immunities:          slices.Clone(block.Immunities),
		Resistances:         slices.Clone(block.Resistances),
		Vulnerabilities:     slices.Clone(block.Vulnerabilities),
		ConditionImmunities: slices.Clone(block.ConditionImmunities),
	}
}

// Text is the lore as one sentence for a preview or receipt.
func (d *HuntersLoreDefenses) Text(name string) string {
	list := func(label string, items []string) string {
		if len(items) == 0 {
			return "no " + label
		}
		return label + ": " + strings.Join(items, ", ")
	}
	return fmt.Sprintf("Hunter's Lore: %s has %s; %s; %s; %s.", name, list("damage Immunities", d.Immunities), list("Resistances", d.Resistances), list("Vulnerabilities", d.Vulnerabilities), list("condition Immunities", d.ConditionImmunities))
}
