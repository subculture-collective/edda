package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// The isolated Rogue (SRD 5.2.1 PDF pp. 61-63; adapted, see Attribution): an
// entitled class feature fixture of any level from 1 to 20 (class_features.go).
// It plays Sneak Attack with a Dagger, Cunning Action, Steady Aim, Uncanny Dodge, Evasion,
// Reliable Talent, Slippery Mind, Elusive and Stroke of Luck. It grants no
// production class admission and no other Rogue feature.
const (
	FeatureSneakAttack    = "sneak-attack"
	FeatureCunningAction  = "cunning-action"
	FeatureSteadyAim      = "steady-aim"
	FeatureUncannyDodge   = "uncanny-dodge"
	FeatureReliableTalent = "reliable-talent"
	FeatureSlipperyMind   = "slippery-mind"
	FeatureElusive        = "elusive"
	FeatureStrokeOfLuck   = "stroke-of-luck"

	// The Rogue levels of the features after the first.
	CunningActionLevel  = 2
	SteadyAimLevel      = 3
	UncannyDodgeLevel   = 5
	RogueEvasionLevel   = 7
	ReliableTalentLevel = 7
	SlipperyMindLevel   = 15
	ElusiveLevel        = 18
	StrokeOfLuckLevel   = 20

	// SteadyAimAdvantage and ElusiveSource name the features on a roll.
	SteadyAimAdvantage = "Steady Aim"

	// Dagger is the one weapon the Rogue fixture attacks with: a Simple melee
	// weapon with Finesse, Light and Thrown, 1d4 Piercing (PDF p. 90).
	Dagger = "dagger"
)

const (
	rogueCoreSource      = prefix + "rogue/core-traits"
	sneakAttackSource    = prefix + "rogue/sneak-attack"
	SteadyAimSource      = prefix + "rogue/steady-aim"
	CunningActionSource  = prefix + "rogue/cunning-action"
	uncannyDodgeSource   = prefix + "rogue/uncanny-dodge"
	rogueEvasionSource   = prefix + "rogue/evasion"
	reliableTalentSource = prefix + "rogue/reliable-talent"
	slipperyMindSource   = prefix + "rogue/slippery-mind"
	ElusiveSource        = prefix + "rogue/elusive"
	strokeOfLuckSource   = prefix + "rogue/stroke-of-luck"
	daggerSource         = prefix + "weapons/dagger"
)

// rogueCapabilities are the Rogue fixture's capability rows at level.
func rogueCapabilities(level int, add func(minLevel int, id, label, source string)) {
	add(rogueExpertiseLevel, FeatureRogueExpertise, "Expertise (two proficient skills; two more at level 6)", rogueExpertiseSource)
	add(1, FeatureSneakAttack, fmt.Sprintf("Sneak Attack (%dd6, once per turn; Finesse or Ranged weapon)", SneakAttackDice(level)), sneakAttackSource)
	add(1, FeatureThievesCant, "Thieves’ Cant (and one more language)", thievesCantSource)
	add(1, FeatureWeaponMastery, "Weapon Mastery (two kinds of weapon)", rogueMasterySource)
	add(CunningActionLevel, FeatureCunningAction, "Cunning Action (Bonus Action Dash, Disengage or Hide on your turn)", CunningActionSource)
	add(CunningStrikeLevel, FeatureCunningStrike, "Cunning Strike (forgo Sneak Attack d6s for Poison, Trip or Withdraw)", cunningStrikeSource)
	add(SteadyAimLevel, FeatureSteadyAim, "Steady Aim (Bonus Action; no movement this turn)", SteadyAimSource)
	add(UncannyDodgeLevel, FeatureUncannyDodge, "Uncanny Dodge (Reaction; halve an attack's damage)", uncannyDodgeSource)
	add(RogueEvasionLevel, FeatureEvasion, "Evasion", rogueEvasionSource)
	add(ImprovedCunningStrikeLevel, FeatureImprovedCunningStrike, "Improved Cunning Strike (up to two Cunning Strike effects)", improvedStrikeSource)
	add(DeviousStrikesLevel, FeatureDeviousStrikes, "Devious Strikes (Cunning Strike adds Daze, Knock Out and Obscure)", deviousStrikesSource)
	add(ReliableTalentLevel, FeatureReliableTalent, "Reliable Talent (a proficient skill or tool check's d20 of 9 or lower counts as 10)", reliableTalentSource)
	add(SlipperyMindLevel, FeatureSlipperyMind, "Slippery Mind (Wisdom and Charisma saving throw proficiency)", slipperyMindSource)
	add(ElusiveLevel, FeatureElusive, "Elusive (no attack roll against you has Advantage)", ElusiveSource)
	add(StrokeOfLuckLevel, FeatureStrokeOfLuck, "Stroke of Luck (a failed declared saving throw's d20 counts as 20)", strokeOfLuckSource)
}

// IsRogueFixture reports a sheet projected from the isolated Rogue.
func IsRogueFixture(sheet *CharacterSheet) bool {
	return IsClassFeatureFixture(sheet) && strings.HasPrefix(sheet.Scope, "rogue-")
}

// RogueLevel is the isolated Rogue's level, or 0.
func RogueLevel(sheet *CharacterSheet) int {
	if !IsRogueFixture(sheet) {
		return 0
	}
	_, level := hitDiceResource(sheet)
	return level
}

// SneakAttackDice is the Rogue table's Sneak Attack d6 count: half the Rogue
// level, rounded up.
func SneakAttackDice(level int) int {
	if level < 1 || level > 20 {
		return 0
	}
	return (level + 1) / 2
}

// RogueWeaponProficient reports a weapon the Rogue's training covers: a Simple
// weapon, or a Martial weapon with the Finesse or Light property (PDF p. 61).
func RogueWeaponProficient(w ItemWeapon) bool {
	return w.ProficiencyCategory == "simple" || w.ProficiencyCategory == "martial" && (slices.Contains(w.Properties, "finesse") || slices.Contains(w.Properties, "light"))
}

// DaggerModifier is the Rogue's Dagger attack modifier: Finesse lets it use
// the higher of Strength and Dexterity, plus Simple weapon proficiency.
func DaggerModifier(sheet *CharacterSheet) Value {
	w, _ := LookupWeapon(Dagger)
	v, _ := WeaponModifier(sheet, w)
	return v
}

// finesseAbility is the higher of Strength and Dexterity; a tie uses Dexterity.
func finesseAbility(sheet *CharacterSheet) string {
	if sheet.Abilities["strength"].Modifier.Value > sheet.Abilities["dexterity"].Modifier.Value {
		return "strength"
	}
	return "dexterity"
}

// ResolveDaggerAgainst resolves the Rogue's one-handed Dagger melee attack
// through the shared weapon attack. Callers validate the Rogue, the equipped
// Dagger and the target.
func ResolveDaggerAgainst(sheet *CharacterSheet, armorClass int, facts IncomingAttack, dice Dice) (*AttackReceipt, error) {
	w, ok := LookupWeapon(Dagger)
	if !IsRogueFixture(sheet) || !ok {
		return nil, fmt.Errorf("the isolated Rogue, a target and dice required")
	}
	return ResolveWeaponAttack(sheet, w, armorClass, facts, dice)
}

// SneakAttackFacts are the facts Sneak Attack reads besides the roll. The
// caller states them from durable encounter state; an unknown fact is false.
type SneakAttackFacts struct {
	// FinesseOrRanged says the attack used a weapon with Finesse or a Ranged
	// weapon. An Unarmed Strike is neither.
	FinesseOrRanged bool
	// Creature says the target is a creature, not an object.
	Creature bool
	// AllyWithinFive says an ally of the Rogue that is not Incapacitated is
	// within 5 feet of the target.
	AllyWithinFive bool
	// UsedThisTurn says Sneak Attack already dealt damage this turn, whose
	// turn it is.
	UsedThisTurn bool
}

// SneakAttackReason names why a hit gets no Sneak Attack, or "". The roll
// needs Advantage, or an ally next to the target and no Disadvantage. When
// Advantage and Disadvantage cancel the roll has neither.
func SneakAttackReason(sheet *CharacterSheet, r *AttackReceipt, facts SneakAttackFacts) string {
	advantage := r != nil && len(r.Advantage) > 0 && len(r.Disadvantage) == 0
	ally := r != nil && facts.AllyWithinFive && len(r.Disadvantage) == 0
	switch {
	case !HasFeature(sheet, FeatureSneakAttack):
		return "Sneak Attack needs the isolated Rogue."
	case r == nil || r.Outcome == "miss":
		return "Sneak Attack needs a hit."
	case !facts.FinesseOrRanged:
		return "Sneak Attack needs a Finesse or Ranged weapon."
	case !facts.Creature:
		return "Sneak Attack needs a creature."
	case facts.UsedThisTurn:
		return "Sneak Attack was already used this turn."
	case !advantage && !ally:
		return "Sneak Attack needs Advantage, or an ally within 5 feet of the target and no Disadvantage."
	}
	return ""
}

// ApplySneakAttack adds Sneak Attack's d6s to an eligible hit, of the weapon's
// own damage type and rolled twice on a Critical Hit. It returns false and
// rolls nothing for a hit that does not qualify.
func ApplySneakAttack(sheet *CharacterSheet, r *AttackReceipt, facts SneakAttackFacts, dice Dice) (bool, error) {
	return ApplySneakAttackForgoing(sheet, r, facts, 0, dice)
}

// ApplySneakAttackForgoing is ApplySneakAttack with forgo d6s removed before
// rolling, as Cunning Strike pays.
func ApplySneakAttackForgoing(sheet *CharacterSheet, r *AttackReceipt, facts SneakAttackFacts, forgo int, dice Dice) (bool, error) {
	count := SneakAttackDice(RogueLevel(sheet)) - forgo
	if SneakAttackReason(sheet, r, facts) != "" || forgo < 0 || count < 1 {
		return false, nil
	}
	extra, err := rollExtra(r, 6, count, dice)
	if err != nil {
		return false, err
	}
	r.SneakAttack = extra
	r.SourceIDs = append(r.SourceIDs, sneakAttackSource)
	return true, nil
}

// SteadyAimReason names why the Rogue can't take Steady Aim now, or "". It
// needs the feature, the Bonus Action and no movement yet this turn.
func SteadyAimReason(sheet *CharacterSheet, bonusAction bool, moved int) string {
	switch {
	case !HasFeature(sheet, FeatureSteadyAim):
		return "Steady Aim needs the isolated Rogue of level 3 or higher."
	case !bonusAction:
		return "Your Bonus Action is already spent this turn."
	case moved > 0:
		return "Steady Aim needs you not to have moved this turn."
	}
	return ""
}

// HalvedDamage is the damage before and after a feature halved it.
type HalvedDamage struct {
	Before    int      `json:"before"`
	After     int      `json:"after"`
	SourceIDs []string `json:"source_ids"`
}

// CanUncannyDodge reports a hit the Rogue may halve with its Reaction: the
// attack roll hit for some damage and the Rogue sees the attacker. The caller
// checks the Reaction is available.
func CanUncannyDodge(sheet *CharacterSheet, attack *AttackReceipt, seesAttacker bool) bool {
	return HasFeature(sheet, FeatureUncannyDodge) && attack != nil && attack.Outcome != "miss" && attack.Damage > 0 && seesAttacker
}

// ApplyUncannyDodge halves the pending hit's damage, rounded down, before any
// Resistance.
func ApplyUncannyDodge(attack *AttackReceipt) *HalvedDamage {
	h := &HalvedDamage{Before: attack.Damage, After: attack.Damage / 2, SourceIDs: []string{uncannyDodgeSource, prefix + "combat/reactions"}}
	attack.Damage = h.After
	// A foe's further damage parts are part of the same hit.
	for i := range attack.FoeExtra {
		attack.FoeExtra[i].Damage /= 2
	}
	attack.UncannyDodge = h
	return h
}

// ElusiveApplies reports a Rogue against whom no attack roll has Advantage:
// level 18 and not Incapacitated. Unknown conditions (nil) give nothing.
func ElusiveApplies(sheet *CharacterSheet, conditions *Conditions) bool {
	return HasFeature(sheet, FeatureElusive) && conditions != nil && !conditions.IsIncapacitated()
}

// ReplacedDie is a d20 a feature replaced: the rolled value and the one used.
type ReplacedDie struct {
	Rolled int `json:"rolled"`
	Used   int `json:"used"`
}

// reliableTalentApplies reports an ability check whose skill or tool the Rogue is
// proficient in.
func reliableTalentApplies(sheet *CharacterSheet, check Check, modifier Value) bool {
	return check.Kind == AbilityCheck && (check.Skill != "" || check.trainedTool) && HasFeature(sheet, FeatureReliableTalent) && (hasTerm(modifier, prefix+"character/skill-proficiencies") || hasTerm(modifier, prefix+"character/expertise") || hasTerm(modifier, prefix+"character/tool-proficiency"))
}

// StrokeOfLuckEntry is the suffix of a declared saving throw's entry that
// makes the standing instruction "if this save fails, its d20 counts as 20".
const StrokeOfLuckEntry = ":stroke-of-luck"

// StrokeOfLuckReason names why the Rogue can't choose Stroke of Luck for a
// saving throw whose DC the player knows or not, or "".
func StrokeOfLuckReason(sheet *CharacterSheet, dcKnown bool) string {
	current, _ := resourceUses(sheet, FeatureStrokeOfLuck)
	switch {
	case !HasFeature(sheet, FeatureStrokeOfLuck):
		return "Stroke of Luck requires the isolated Rogue of level 20."
	case current < 1:
		return "Stroke of Luck is spent until you finish a Short or Long Rest."
	case !dcKnown:
		return "Stroke of Luck needs a saving throw whose result you can see: this DC is hidden."
	}
	return ""
}

// StrokeOfLuck is the account of one failed save turned into a 20. The
// original roll is kept; the declared saving throw's check is the new one.
type StrokeOfLuck struct {
	Original  CheckReceipt `json:"original"`
	SourceIDs []string     `json:"source_ids"`
}

// strokeOfLuck turns the failed save's kept d20 into a 20 and adds the same
// modifiers again. A 20 on a saving throw is not a Critical Hit or an
// automatic success: the total still meets the DC or not.
func strokeOfLuck(check *CheckReceipt, dc int) (*CheckReceipt, bool) {
	next := *check
	next.Dice = slices.Clone(check.Dice)
	for i := range next.Dice {
		if next.Dice[i].Kept {
			next.Total += 20 - next.Dice[i].Value
			next.Dice[i].Value = 20
		}
	}
	next.Outcome = "failure"
	if next.Total >= dc {
		next.Outcome = "success"
	}
	next.SourceIDs = append(slices.Clone(check.SourceIDs), strokeOfLuckSource)
	return &next, next.Total >= dc
}
