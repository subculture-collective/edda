package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// The isolated Monk fixture (SRD 5.2.1 PDF pp. 49-52; adapted, see
// Attribution): an explicitly entitled Monk of any class level, with the
// features its level has and Edda plays. It is a test entitlement: no
// creation, advancement or import writes it, and it grants no Monk
// eligibility. Features it does not list stay unimplemented.

const (
	// MonkFixtureProfile names the only stored builds that have these features.
	MonkFixtureProfile = "monk-features-isolated-v1"

	FeatureUnarmoredDefense  = "unarmored-defense"
	FeatureUnarmoredMovement = "unarmored-movement"
	FeatureAcrobaticMovement = "acrobatic-movement"
	FeatureDeflectAttacks    = "deflect-attacks"
	FeatureSlowFall          = "slow-fall"
	FeatureExtraAttack       = "extra-attack"
	FeatureSelfRestoration   = "self-restoration"
	FeatureBodyAndMind       = "body-and-mind"

	AcrobaticMovementSource = subclassCatalogue + "feature/monk/acrobatic-movement"
	unarmoredDefenseSource  = prefix + "monk/unarmored-defense"
	unarmoredMovementSource = prefix + "monk/unarmored-movement"
	deflectAttacksSource    = prefix + "monk/deflect-attacks"
	slowFallSource          = prefix + "monk/slow-fall"
	extraAttackSource       = prefix + "monk/extra-attack"
	selfRestorationSource   = prefix + "monk/self-restoration"
	bodyAndMindSource       = prefix + "monk/body-and-mind"

	bodyAndMindLevel = 20
	// BodyAndMindRaise is the Dexterity and Wisdom increase of Body and Mind and
	// AbilityScoreMaximum the most it can raise a score to.
	BodyAndMindRaise    = 4
	AbilityScoreMaximum = 25
	// DeflectAnyTypeLevel is the Monk level from which Deflect Attacks answers
	// damage of any type.
	DeflectAnyTypeLevel = 13

	// SlowFallChoice names the Slow Fall Reaction when resolving a fall.
	SlowFallChoice     = "slow-fall"
	slowFallMultiplier = 5
)

// MonkFixture is the isolated Monk's entitlement.
type MonkFixture struct {
	Profile  string `json:"profile"`
	Entitled bool   `json:"isolated_entitlement"`
	// Subclass is the Monk subclass chosen at level 3 or later; only Warrior
	// of the Open Hand exists in the pinned source.
	Subclass string `json:"subclass,omitempty"`
	// FocusSpent counts expended Focus Points and WholenessSpent expended
	// Wholeness of Body uses. Only a completed rest's event restores them.
	FocusSpent     int `json:"focus_spent,omitempty"`
	WholenessSpent int `json:"wholeness_spent,omitempty"`
	// MetabolismSpent says Uncanny Metabolism was used since the last
	// completed Long Rest.
	MetabolismSpent bool `json:"metabolism_spent,omitempty"`
	// QuiveringPalm is the creature the Open Hand Monk's vibrations are in.
	QuiveringPalm *QuiveringPalm `json:"quivering_palm,omitempty"`
	// LastLongRest is the campaign second the last completed Long Rest
	// finished.
	LastLongRest *int `json:"last_long_rest,omitempty"`
	ClassFeats
}

type monkFeature struct {
	level             int
	id, label, source string
}

// monkFeatures lists each played feature from the Monk level that gains it.
var monkFeatures = []monkFeature{
	{1, FeatureMartialArts, "Martial Arts", martialArtsSource},
	{1, FeatureUnarmoredDefense, "Unarmored Defense", unarmoredDefenseSource},
	{2, FeatureUnarmoredMovement, "Unarmored Movement", unarmoredMovementSource},
	{3, FeatureDeflectAttacks, "Deflect Attacks", deflectAttacksSource},
	{4, FeatureSlowFall, "Slow Fall", slowFallSource},
	{5, FeatureExtraAttack, "Extra Attack", extraAttackSource},
	{6, FeatureEmpoweredStrikes, "Empowered Strikes", empoweredStrikesSource},
	{7, FeatureEvasion, "Evasion", evasionSource},
	{9, FeatureAcrobaticMovement, "Acrobatic Movement", AcrobaticMovementSource},
	{2, FeatureMonksFocus, "Monk's Focus", monksFocusSource},
	{HeightenedFocusLevel, "heightened-focus", "Heightened Focus", prefix + "monk/heightened-focus"},
	{10, FeatureSelfRestoration, "Self-Restoration", selfRestorationSource},
	{DeflectAnyTypeLevel, "deflect-energy", "Deflect Energy", prefix + "monk/deflect-energy"},
	{flurryLevel, FeatureFlurryOfBlows, "Flurry of Blows", flurrySource},
	{metabolismLevel, FeatureUncannyMetabolism, "Uncanny Metabolism", metabolismSource},
	{stunLevel, FeatureStunningStrike, "Stunning Strike", StunningStrikeSource},
	{survivorLevel, FeatureDisciplinedSurvivor, "Disciplined Survivor", survivorSource},
	{superiorLevel, FeatureSuperiorDefense, "Superior Defense", superiorSource},
	{perfectFocusLevel, FeaturePerfectFocus, "Perfect Focus", perfectFocusSource},
	{bodyAndMindLevel, FeatureBodyAndMind, "Body and Mind", bodyAndMindSource},
}

// experienceByLevel is the Experience Points each level needs (PDF p. 23).
var experienceByLevel = []int{0, 300, 900, 2700, 6500, 14000, 23000, 34000, 48000, 64000, 85000, 100000, 120000, 140000, 165000, 195000, 225000, 265000, 305000, 355000}

// UnarmoredMovementFeet is the Monk table's Speed increase at a Monk level:
// none at 1, then +10, +15, +20, +25 and +30 feet from levels 2, 6, 10, 14
// and 18. It reads the Monk level, never the character level.
func UnarmoredMovementFeet(monkLevel int) int {
	if monkLevel < 2 || monkLevel > 20 {
		return 0
	}
	return 10 + 5*((monkLevel-2)/4)
}

// BodyAndMindScore is the score Body and Mind gives: 4 more, at most 25. The
// saved score is never changed, so the increase is applied once however often
// the sheet is projected.
func BodyAndMindScore(score int) int {
	return max(score, min(AbilityScoreMaximum, score+BodyAndMindRaise))
}

// monkAbilities are the Monk's scores at a level: Body and Mind raises
// Dexterity and Wisdom at level 20.
func monkAbilities(abilities map[string]int, level int) map[string]int {
	out := make(map[string]int, len(abilities))
	for name, score := range abilities {
		if level >= bodyAndMindLevel && (name == "dexterity" || name == "wisdom") {
			score = BodyAndMindScore(score)
		}
		out[name] = score
	}
	return out
}

func projectMonkFixture(sheet *CharacterSheet, b *Build, conditions Conditions, level, hp, maxHP, xp int) (*CharacterSheet, error) {
	f := b.Monk
	other := *b
	other.Monk, other.Shield, other.Advancement, other.PriorAdvancements = nil, false, nil, nil
	if isInitiateCaster(b) {
		other.Casting = nil
	}
	// Chain mail needs Strength 13, or it lowers Speed, which is unsupported.
	if b.Class != "monk" || f.Profile != MonkFixtureProfile || !f.Entitled || !validMonkUses(f, monkAbilities(b.Abilities, level), level) || b.Bard != nil || b.Barbarian != nil || b.CreationChoices != nil || martialOrCasterFields(&other) || len(b.Expertise) > 0 || level < 1 || level > 20 || (b.Armor != "none" && (b.Armor != "chain-mail" || b.Abilities["strength"] < 13)) {
		return nil, fmt.Errorf("supported Monk projection: the entitled isolated fixture, unarmored or in chain mail, only")
	}
	if a := b.Advancement; a != nil && (a.Entered != "" || a.Raised != "") {
		return nil, fmt.Errorf("a single-class Monk cannot have a multiclass advancement")
	}
	table := classFixtureLevel{ProficiencyBonus(level), clericLevelXP[level], 0}
	if level < 20 {
		table.nextXP = clericLevelXP[level+1]
	}
	raise := func(name string, score int) int {
		if level >= bodyAndMindLevel && (name == "dexterity" || name == "wisdom") {
			return BodyAndMindScore(score)
		}
		return score
	}
	shared := classFixture{class: "monk", label: "Monk", hitDie: 8, perLevel: 5, saves: []string{"strength", "dexterity"}, levels: map[int]classFixtureLevel{level: table}, raise: raise}
	if err := shared.project(sheet, b, level, hp, maxHP, xp); err != nil {
		return nil, err
	}
	// Disciplined Survivor: proficiency in every saving throw, once. The two
	// the Monk class already has keep their own derivation, and no save gets
	// Expertise.
	if level >= survivorLevel {
		for _, name := range abilityNames {
			if !slices.Contains(shared.saves, name) {
				save := sheet.Saves[name]
				sheet.Saves[name] = derived(append(append([]Term(nil), save.Derivation...), Term{Label: "Disciplined Survivor saving throw proficiency", Value: sheet.Proficiency.Value, SourceID: survivorSource})...)
			}
		}
	}
	sheet.Scope = fmt.Sprintf("monk-%d%s", level, featureScopeSuffix)
	sheet.MonkLevel = level
	heavy := b.Armor == "chain-mail"
	unarmored := !heavy && !b.Shield
	// One Armor Class formula applies. A Monk has no Shield training, so a
	// Shield adds nothing and still ends both Unarmored features.
	dexterity := sheet.Abilities["dexterity"].Modifier.Value
	ac := monkUnarmoredDefense(sheet)
	switch {
	case heavy:
		ac = []Term{term("Chain mail", 16, "armor/chain-mail")}
		sheet.UntrainedArmor = untrainedHeavyArmor
	case b.Shield:
		ac = []Term{term("Unarmored; Unarmored Defense is withheld with a Shield, which adds nothing without training", 10, "armor/unarmored"), term("dexterity", dexterity, "character/ability-modifiers")}
	}
	sheet.Defenses["armor-class"] = derived(ac...)
	speed := []Term{term("Walking Speed (Human)", humanSpeedFeet, "species/human")}
	if bonus := UnarmoredMovementFeet(level); bonus > 0 {
		label := "Unarmored Movement"
		if !unarmored {
			label, bonus = "Unarmored Movement withheld while wearing armor or a Shield", 0
		}
		speed = append(speed, Term{Label: label, Value: bonus, SourceID: unarmoredMovementSource})
	}
	if hp == 0 || conditions.Unconscious {
		speed = append(speed, term("Unconscious: Speed is 0", -derived(speed...).Value, "rules-glossary/unconscious"))
	}
	value := derived(speed...)
	sheet.Speed = &value
	sheet.Capabilities = []Capability{}
	for _, feature := range monkFeatures {
		if level < feature.level {
			continue
		}
		// Martial Arts, like both Unarmored features, needs no armor or Shield.
		playable := true
		switch feature.id {
		case FeatureMartialArts, FeatureUnarmoredDefense, FeatureUnarmoredMovement, FeatureAcrobaticMovement:
			playable = unarmored
		}
		sheet.Capabilities = append(sheet.Capabilities, Capability{feature.id, feature.label, feature.source, playable})
	}
	projectMonkChoices(sheet, level)
	if level >= subclassLevel && f.Subclass == "" {
		hand, _ := classSubclass("monk")
		sheet.CreationChoices = []CreationChoice{{ChooseSubclass, hand.ID, hand.Name, ""}}
	}
	projectMonkResources(sheet, f, level)
	if err := projectClassFeats(sheet, b, level); err != nil {
		return nil, err
	}
	return sheet, nil
}

// IsMonkFixture reports a sheet projected from the isolated Monk.
func IsMonkFixture(sheet *CharacterSheet) bool {
	return IsClassFeatureFixture(sheet) && strings.HasPrefix(sheet.Scope, "monk-") && sheet.MonkLevel > 0
}

// AttacksPerAction is how many attacks one Attack action on the character's own
// turn makes. Extra Attack makes it two. Every source gives a total, so the
// largest one applies: two classes' Extra Attack never add up.
func (s *CharacterSheet) AttacksPerAction() int {
	attacks := 1
	if slices.ContainsFunc(s.Capabilities, func(c Capability) bool { return c.ID == FeatureExtraAttack && c.Playable }) && IsMonkFixture(s) {
		attacks = max(attacks, 2)
	}
	return max(attacks, FighterAttacks(s), RangerAttacks(s), BarbarianAttacks(s), PaladinAttacks(s), ThirstingAttacks(s))
}

// FighterAttacks is how many attacks the isolated Fighter's Attack action makes:
// 2 from level 5 (Extra Attack), 3 from level 11 (Two Extra Attacks) and 4 from
// level 20 (Three Extra Attacks), or 1 without the feature. It counts only the
// Attack action on the character's own turn: an Opportunity Attack, a Reaction
// and the Magic action are single attacks, and Action Surge's extra action is
// a separate Attack action with its own count.
func FighterAttacks(s *CharacterSheet) int {
	level := fixtureClassLevel(s, "fighter")
	if !HasFeature(s, FeatureExtraAttack) {
		return 1
	}
	switch {
	case level >= 20:
		return 4
	case level >= 11:
		return 3
	case level >= 5:
		return 2
	}
	return 1
}

// fixtureClassLevel is the class level of an isolated class feature fixture of
// class, or 0.
func fixtureClassLevel(s *CharacterSheet, class string) int {
	if !IsClassFeatureFixture(s) {
		return 0
	}
	var level int
	var name string
	if _, err := fmt.Sscanf(s.Scope, class+"-%d-%s", &level, &name); err != nil && level == 0 {
		return 0
	}
	return level
}

// SlowFallReduction is the fall damage Slow Fall's Reaction takes away, five
// times the Monk level, or 0 without the feature.
func SlowFallReduction(sheet *CharacterSheet) int {
	if !HasFeature(sheet, FeatureSlowFall) {
		return 0
	}
	return slowFallMultiplier * sheet.MonkLevel
}

// DeflectReceipt records one Deflect Attacks Reaction: 1d10 plus Dexterity
// plus the Monk level, taken from the attack's damage before any Resistance.
type DeflectReceipt struct {
	Die          int      `json:"die"`
	Dexterity    int      `json:"dexterity"`
	MonkLevel    int      `json:"monk_level"`
	Reduction    int      `json:"reduction"`
	DamageBefore int      `json:"damage_before"`
	DamageAfter  int      `json:"damage_after"`
	SourceIDs    []string `json:"source_ids"`
	// Redirect and Focus are set when the Monk chose to redirect a hit that
	// the reduction took to 0.
	Redirect *RedirectReceipt `json:"redirect,omitempty"`
	Focus    *FocusSpend      `json:"focus,omitempty"`
}

// CanDeflect reports a hit that Deflect Attacks can answer: the character has
// the feature and the attack roll's damage is Bludgeoning, Piercing or
// Slashing, or of any type from Monk level 13. A miss and damage without an
// attack roll (a saving throw effect) can't be deflected. The caller checks
// the Reaction and conditions.
func CanDeflect(sheet *CharacterSheet, attack *AttackReceipt) bool {
	if !HasFeature(sheet, FeatureDeflectAttacks) || attack == nil || attack.Outcome == "miss" || attack.Damage <= 0 {
		return false
	}
	return sheet.MonkLevel >= DeflectAnyTypeLevel || slices.Contains([]string{"bludgeoning", "piercing", "slashing"}, attack.DamageType)
}

// ResolveDeflect rolls the reduction and applies it to the attack's damage.
func ResolveDeflect(sheet *CharacterSheet, attack *AttackReceipt, dice Dice) (*DeflectReceipt, error) {
	if !CanDeflect(sheet, attack) || dice == nil {
		return nil, fmt.Errorf("this attack cannot be deflected")
	}
	roll := dice.Intn(10)
	if roll < 0 || roll >= 10 {
		return nil, fmt.Errorf("invalid Deflect Attacks die")
	}
	r := &DeflectReceipt{Die: roll + 1, Dexterity: sheet.Abilities["dexterity"].Modifier.Value, MonkLevel: sheet.MonkLevel, DamageBefore: attack.Damage, SourceIDs: []string{deflectAttacksSource}}
	r.Reduction = max(0, r.Die+r.Dexterity+r.MonkLevel)
	r.DamageAfter = max(0, attack.Damage-r.Reduction)
	attack.Damage, attack.Deflect = r.DamageAfter, r
	// What the weapon part did not use reduces a foe's further damage parts.
	for left, i := r.Reduction-(r.DamageBefore-r.DamageAfter), 0; i < len(attack.FoeExtra); i++ {
		cut := min(left, attack.FoeExtra[i].Damage)
		attack.FoeExtra[i].Damage, left = attack.FoeExtra[i].Damage-cut, left-cut
	}
	attack.SourceIDs = append(attack.SourceIDs, deflectAttacksSource)
	return r, nil
}

func monkUnarmoredDefense(sheet *CharacterSheet) []Term {
	return []Term{{Label: "Unarmored Defense base", Value: 10, SourceID: unarmoredDefenseSource}, term("dexterity", sheet.Abilities["dexterity"].Modifier.Value, "character/ability-modifiers"), term("wisdom (Unarmored Defense)", sheet.Abilities["wisdom"].Modifier.Value, "monk/unarmored-defense")}
}
