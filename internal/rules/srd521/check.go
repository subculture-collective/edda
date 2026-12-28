package srd521

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// Dice supplies zero-based random values. Implementations shared between turns
// must be safe for concurrent use, as math/rand/v2's top-level functions are.
type Dice interface {
	Intn(n int) int
}

// Check identifies a supported test. Circumstances are adjudicated by the caller;
// no hidden entity or world fact is copied into a receipt, and no free-form
// reason except the one a Ruling holds, which the player reads anyway.
type Check struct {
	Kind         string
	Ability      string
	Skill        string
	Advantage    bool
	Disadvantage bool
	// Precipitation is actual whole-scene weather, supplied only by its owner.
	Precipitation string
	// Bless names the live Bless cast on the roller. Its d4 applies to saving
	// throws only; an ability check ignores it.
	Bless string
	// Guidance names the live Guidance cast on the roller for the chosen
	// skill. Its d4 applies to ability checks only.
	Guidance string
	// Burst says the roller's Sphinx of Wonder uses Burst of Ingenuity on this
	// roll. It adds 2 to an ability check or saving throw that rolls a die.
	Burst bool
	// Enhanced names the live Enhance Ability cast on the roller for this
	// check's ability. It gives an ability check Advantage, never a save or an
	// attack.
	Enhanced     string
	SpectralPack bool
	// Conditions is the roller's server-known condition state. Features that
	// depend on it, such as Danger Sense, need it: nil means unknown.
	Conditions *Conditions
	// Senses names the senses an ability check relies on, from the caller's
	// adjudication: Blinded fails a sight check and Deafened a hearing check.
	Senses CheckSenses
	// Ruling is what the storyteller said about a check it asked for
	// (Circumstances.Rule).
	Ruling CheckRuling
	// Roller is the roller's creature ID and Sees the scene's line-of-sight
	// ruling, read when a Frightened roller's source of fear may be in sight.
	Roller string
	Sees   func(observer, creature string) (seen, known bool)
	// Against is the condition a saving throw avoids or ends, or "": several
	// species have Advantage against one.
	Against string
	// Saver is the ID of the character that makes this saving throw, when a
	// feature may answer its failure (save_window.go), and SaveAgainst what the
	// player reads that the save is for.
	Saver, SaveAgainst string
	// Tester is the same for an ability check: the ID of the character that
	// makes it, when the player is told that it failed and a feature may answer
	// that (held_rolls.go).
	Tester string
	// EndsGrapple marks an ability check that ends the Grappled condition.
	EndsGrapple bool
	// Tool names a tool the roller uses for this ability check.
	Tool        string
	bookSkill   string
	trainedTool bool
	// Raging says the roller's Rage is active, from the server's encounter.
	Raging bool
	// Concentration marks a Constitution saving throw made to maintain
	// Concentration.
	Concentration bool
	// ForcedByType is the creature type of the creature that forced a saving
	// throw, and HolyNimbus says the roller's nimbus shines (Holy Ward, #882).
	ForcedByType string
	HolyNimbus   bool
	// LuckUsed says a Halfling's Luck already rerolled a die of this D20 Test,
	// so a reroll of the whole test can't use it again.
	LuckUsed bool
}

// Supported test kinds exclude attacks and death saving throws.
const (
	AbilityCheck = "ability-check"
	SavingThrow  = "saving-throw"
)

// Difficulty is trusted server context, never a client-supplied disclosure flag.
// OutcomeKnown independently controls whether the result can be shown to players.
type Difficulty struct {
	Value        int
	PlayerKnown  bool
	OutcomeKnown bool
}

// CheckDie records each die, including the discarded die of a two-d20 test.
type CheckDie struct {
	Sides int  `json:"sides"`
	Value int  `json:"value"`
	Kept  bool `json:"kept"`
}

// CheckReceipt is the player-safe transport shared by sheet and TUI consumers.
// It has no margin, raw request, narrative, hidden fact or private outcome field.
type CheckReceipt struct {
	RulesVersion string     `json:"rules_version"`
	Kind         string     `json:"kind"`
	Ability      string     `json:"ability"`
	Skill        string     `json:"skill,omitempty"`
	Mode         string     `json:"mode"`
	Dice         []CheckDie `json:"dice"`
	Modifier     Value      `json:"modifier"`
	Total        int        `json:"total"`
	DC           *int       `json:"dc,omitempty"`
	Bless        *BlessRoll `json:"bless,omitempty"`
	// Guidance is the Guidance d4 added to this ability check.
	Guidance *BlessRoll `json:"guidance,omitempty"`
	// Burst is the Sphinx of Wonder's Burst of Ingenuity bonus.
	Burst int `json:"burst_of_ingenuity,omitempty"`
	// AdvantageFrom names the class features that gave this roll Advantage.
	AdvantageFrom []string `json:"advantage_from,omitempty"`
	// DisadvantageFrom names the conditions and worn armor that gave this roll
	// Disadvantage.
	DisadvantageFrom []string `json:"disadvantage_from,omitempty"`
	// AutomaticFailure names the condition that failed the check without a roll.
	AutomaticFailure string `json:"automatic_failure,omitempty"`
	// IndomitableMight records a Strength total the Barbarian's Strength
	// score replaced. Total is the score; the dice and modifier are kept.
	IndomitableMight *ReplacedTotal `json:"indomitable_might,omitempty"`
	// ReliableTalent records a kept d20 of 9 or lower that the Rogue's
	// Reliable Talent treated as a 10. Dice keep the rolled value.
	ReliableTalent *ReplacedDie `json:"reliable_talent,omitempty"`
	// Luck records the 1 a Halfling's Luck rerolled; Dice hold the new face.
	Luck *LuckReroll `json:"luck,omitempty"`
	// Answered records what a feature did to this failed saving throw.
	Answered *AnsweredSave `json:"answered,omitempty"`
	// RollChoice records the same for this failed ability check.
	RollChoice *RollChoiceReceipt `json:"roll_choice,omitempty"`
	Outcome    string             `json:"outcome"`
	SourceIDs  []string           `json:"source_ids"`
}

// CheckResolution retains a private outcome for server adjudication. JSON
// marshaling emits only PlayerReceipt, never the private outcome.
type CheckResolution struct {
	receipt CheckReceipt
	success bool
}

// Success returns the actual outcome for trusted server consumers.
func (r CheckResolution) Success() bool { return r.success }

// MarshalJSON defaults to the player-safe projection even when a caller tries
// to serialize the whole server resolution.
func (r CheckResolution) MarshalJSON() ([]byte, error) { return json.Marshal(r.PlayerReceipt()) }

// PlayerReceipt returns an independent copy with only explicitly public context.
func (r CheckResolution) PlayerReceipt() CheckReceipt {
	c := r.receipt
	c.Dice = append([]CheckDie(nil), c.Dice...)
	c.Modifier.Derivation = append([]Term(nil), c.Modifier.Derivation...)
	c.SourceIDs = append([]string(nil), c.SourceIDs...)
	c.AdvantageFrom = append([]string(nil), c.AdvantageFrom...)
	if c.Guidance != nil {
		guidance := *c.Guidance
		c.Guidance = &guidance
	}
	c.DisadvantageFrom = append([]string(nil), c.DisadvantageFrom...)
	if c.DC != nil {
		dc := *c.DC
		c.DC = &dc
	}
	if c.Bless != nil {
		bless := *c.Bless
		c.Bless = &bless
	}
	if c.IndomitableMight != nil {
		might := *c.IndomitableMight
		c.IndomitableMight = &might
	}
	if c.Luck != nil {
		luck := *c.Luck
		c.Luck = &luck
	}
	return c
}

// ReplacedTotal is a rolled total and the score used in its place.
type ReplacedTotal struct {
	RolledTotal int `json:"rolled_total"`
	Score       int `json:"score"`
}

// ResolveCheck rolls against the server projection. Skill checks use their
// recorded ability, proficiency and expertise; saves use only save proficiency.
// SRD checks/saves have no automatic natural-1 failure or natural-20 success.
// This is not an attack, death save, reroll or situational-feature resolver.
func ResolveCheck(sheet *CharacterSheet, check Check, difficulty Difficulty, dice Dice) (*CheckResolution, error) {
	if sheet == nil || sheet.RulesVersion != "srd-5.2.1" {
		return nil, fmt.Errorf("SRD character sheet required")
	}
	if dice == nil {
		return nil, fmt.Errorf("dice source required")
	}
	if difficulty.Value < 0 {
		return nil, fmt.Errorf("nonnegative difficulty required")
	}
	// An active Aura of Protection adds to the Paladin's own saving throws. It
	// needs known conditions: an Incapacitated Paladin's aura is inactive.
	if check.Kind == SavingThrow {
		withAura := *sheet
		if ApplyAuraOfProtection(&withAura, check.Conditions) {
			sheet = &withAura
		}
	}
	modifier, sources, err := CheckModifier(sheet, check)
	if err != nil {
		return nil, err
	}
	if hasTerm(modifier, auraOfProtectionSource) {
		sources = append(sources, auraOfProtectionSource)
	}
	receipt := CheckReceipt{
		RulesVersion: sheet.RulesVersion, Kind: check.Kind, Ability: check.Ability,
		Skill: check.Skill, Mode: "ordinary", Modifier: modifier, Outcome: "unknown",
		SourceIDs: sources,
	}
	// A feature's Advantage joins any other: it never adds a second extra die.
	if RemarkableAthletics(sheet, check) {
		check.Advantage = true
		receipt.AdvantageFrom = append(receipt.AdvantageFrom, RemarkableAthleteAdvantage)
		receipt.SourceIDs = append(receipt.SourceIDs, RemarkableAthleteSource)
	}
	if DangerSenseApplies(sheet, check) {
		check.Advantage = true
		receipt.AdvantageFrom = []string{DangerSenseAdvantage}
		receipt.SourceIDs = append(receipt.SourceIDs, dangerSenseSource)
	}
	if BoomingVoiceApplies(sheet.BoomingVoice, check) {
		check.Advantage = true
		receipt.AdvantageFrom = append(receipt.AdvantageFrom, BoomingVoiceAdvantage)
		receipt.SourceIDs = append(receipt.SourceIDs, SourceID(ThaumaturgySpell))
	}
	if BeaconOfHopeAppliesTo(sheet.BeaconOfHope, check) {
		check.Advantage = true
		receipt.AdvantageFrom = append(receipt.AdvantageFrom, BeaconOfHopeAdvantage)
		receipt.SourceIDs = append(receipt.SourceIDs, SourceID(BeaconOfHopeSpell))
	}
	if labels, wardSources := sheet.Wards.Advantage(check.Kind, check.Ability); len(labels) > 0 {
		check.Advantage = true
		receipt.AdvantageFrom = append(receipt.AdvantageFrom, labels...)
		receipt.SourceIDs = append(receipt.SourceIDs, wardSources...)
	}
	helps := rulingAdvantage(sheet, check)
	if item, has := sheet.itemAdvantage[check.Skill]; has && check.Kind == AbilityCheck {
		helps = append([]Term{item}, helps...)
	}
	for _, by := range helps {
		check.Advantage = true
		receipt.AdvantageFrom = append(receipt.AdvantageFrom, by.Label)
		if by.SourceID != "" {
			receipt.SourceIDs = append(receipt.SourceIDs, by.SourceID)
		}
	}
	if EldritchMindApplies(sheet, check) {
		check.Advantage = true
		receipt.AdvantageFrom = append(receipt.AdvantageFrom, EldritchMindAdvantage)
		receipt.SourceIDs = append(receipt.SourceIDs, eldritchMindSource)
	}
	if check.Kind == SavingThrow {
		if name, source := SpeciesSaveAdvantage(sheet, check.Ability, check.Against); name != "" {
			check.Advantage = true
			receipt.AdvantageFrom = append(receipt.AdvantageFrom, name)
			receipt.SourceIDs = append(receipt.SourceIDs, source)
		}
	}
	if check.Kind == AbilityCheck && check.EndsGrapple {
		if name, source := EscapeAdvantage(sheet); name != "" {
			check.Advantage = true
			receipt.AdvantageFrom = append(receipt.AdvantageFrom, name)
			receipt.SourceIDs = append(receipt.SourceIDs, source)
		}
	}
	if check.Kind == SavingThrow && HolyWardApplies(check.HolyNimbus, check.Conditions, check.ForcedByType) {
		check.Advantage = true
		receipt.AdvantageFrom = append(receipt.AdvantageFrom, HolyWardAdvantage)
		receipt.SourceIDs = append(receipt.SourceIDs, holyNimbusSource)
	}
	if check.Kind == AbilityCheck && check.Enhanced != "" {
		check.Advantage = true
		receipt.AdvantageFrom = append(receipt.AdvantageFrom, EnhanceAdvantage)
		receipt.SourceIDs = append(receipt.SourceIDs, EnhanceSource)
	}
	if check.SpectralPack && check.Kind == SavingThrow && check.Ability == "strength" {
		check.Advantage = true
		receipt.AdvantageFrom = append(receipt.AdvantageFrom, ConjureAnimalsAdvantage)
		receipt.SourceIDs = append(receipt.SourceIDs, ConjureAnimalsSource)
	}
	if EnlargeStrengthAdvantage(sheet, check) {
		check.Advantage = true
		receipt.AdvantageFrom = append(receipt.AdvantageFrom, EnlargeAdvantage)
		receipt.SourceIDs = append(receipt.SourceIDs, EnlargeSource)
	}
	if InLargeForm(sheet) && check.Kind == AbilityCheck && check.Ability == "strength" {
		check.Advantage = true
		receipt.AdvantageFrom = append(receipt.AdvantageFrom, LargeFormAdvantage)
		receipt.SourceIDs = append(receipt.SourceIDs, sheet.species.source())
	}
	if RageCheckApplies(sheet, check) {
		check.Advantage = true
		receipt.AdvantageFrom = append(receipt.AdvantageFrom, RageAdvantage)
		receipt.SourceIDs = append(receipt.SourceIDs, rageSource)
	}
	if check.Kind == AbilityCheck && check.Conditions != nil {
		held := *check.Conditions
		courage := SelfCourage(sheet, check.Conditions)
		if courage {
			// Aura of Courage: a Frightened instance has no effect while the
			// Paladin is in its own aura; it is not deleted.
			held = SuppressFrightened(held)
		}
		held = sheet.Wards.Suppress(held)
		autoFail, disadvantage, sources, err := ConditionCheck(Combatant{ID: check.Roller, Conditions: held}, check.Senses, check.Sees)
		if err != nil {
			return nil, err
		}
		receipt.SourceIDs = append(receipt.SourceIDs, sources...)
		if courage && check.Conditions.Has(ConditionFrightened) {
			receipt.SourceIDs = append(receipt.SourceIDs, auraOfCourageSource)
		}
		if autoFail != "" {
			receipt.AutomaticFailure = autoFail
			if difficulty.PlayerKnown {
				dc := difficulty.Value
				receipt.DC = &dc
			}
			if difficulty.OutcomeKnown {
				receipt.Outcome = "failure"
			}
			return &CheckResolution{receipt: receipt}, nil
		}
		if len(disadvantage) > 0 {
			check.Disadvantage = true
			receipt.DisadvantageFrom = disadvantage
		}
	}
	if check.Kind == SavingThrow && check.Conditions != nil {
		if name := check.Conditions.AutoFailCondition(check.Ability); name != "" {
			receipt.AutomaticFailure = "you are " + name + ", so this saving throw fails"
			receipt.SourceIDs = append(receipt.SourceIDs, prefix+"rules-glossary/"+strings.ToLower(name))
			receipt.Dice, receipt.Outcome = []CheckDie{}, "failure"
			if difficulty.PlayerKnown {
				dc := difficulty.Value
				receipt.DC = &dc
			}
			return &CheckResolution{receipt: receipt}, nil
		}
		if reason := check.Conditions.SaveDisadvantage(check.Ability); reason != "" {
			check.Disadvantage = true
			receipt.DisadvantageFrom = []string{reason}
			receipt.SourceIDs = append(receipt.SourceIDs, prefix+"rules-glossary/restrained")
		}
	}
	if len(check.Ruling.Disadvantage) > 0 {
		check.Disadvantage = true
		receipt.DisadvantageFrom = append(slices.Clone(receipt.DisadvantageFrom), check.Ruling.Disadvantage...)
	}
	if reasons := sheet.Hindered(check.Ability, check.Skill); len(reasons) > 0 {
		check.Disadvantage = true
		receipt.DisadvantageFrom = append(receipt.DisadvantageFrom, reasons...)
		receipt.SourceIDs = append(receipt.SourceIDs, sheet.HinderedBy(check.Ability, check.Skill)...)
	}
	if check.Precipitation != "" {
		if check.Kind != AbilityCheck || check.Ability != "wisdom" || check.Skill != "perception" || !HeavyPrecipitation(check.Precipitation) {
			return nil, fmt.Errorf("weather applies only to a Wisdom (Perception) check")
		}
		check.Disadvantage = true
		receipt.DisadvantageFrom = append(receipt.DisadvantageFrom, "whole-scene "+check.Precipitation)
		receipt.SourceIDs = append(receipt.SourceIDs, PrecipitationSource)
	}
	if ReduceActive(sheet) && check.Ability == "strength" && (check.Kind == AbilityCheck || check.Kind == SavingThrow) {
		check.Disadvantage = true
		receipt.DisadvantageFrom = append(receipt.DisadvantageFrom, "Reduce")
		receipt.SourceIDs = append(receipt.SourceIDs, EnlargeSource)
	}
	if sheet.Seared && check.Kind == AbilityCheck {
		check.Disadvantage = true
		receipt.DisadvantageFrom = append(receipt.DisadvantageFrom, SearedDisadvantage)
		receipt.SourceIDs = append(receipt.SourceIDs, SourceID(HeatMetalSpell))
	}
	count := 1
	if check.Advantage || check.Disadvantage {
		receipt.SourceIDs = append(receipt.SourceIDs, prefix+"d20-tests/advantage-disadvantage")
	}
	if check.Advantage != check.Disadvantage {
		count = 2
		receipt.Mode = "advantage"
		if check.Disadvantage {
			receipt.Mode = "disadvantage"
		}
	}
	faces, luck, err := rollD20s(count, roller{lucky: HasLuck(sheet) && !check.LuckUsed}, dice)
	if err != nil {
		return nil, err
	}
	if receipt.Luck = luck; luck != nil {
		receipt.SourceIDs = append(receipt.SourceIDs, HalflingSource)
	}
	kept := 0
	for i, face := range faces {
		receipt.Dice = append(receipt.Dice, CheckDie{Sides: 20, Value: face})
		if (receipt.Mode == "advantage" && receipt.Dice[i].Value > receipt.Dice[kept].Value) ||
			(receipt.Mode == "disadvantage" && receipt.Dice[i].Value < receipt.Dice[kept].Value) {
			kept = i
		}
	}
	receipt.Dice[kept].Kept = true
	if check.Kind == SavingThrow {
		if receipt.Bless, err = rollBless(check.Bless, dice); err != nil {
			return nil, err
		}
		if receipt.Bless != nil {
			receipt.SourceIDs = append(receipt.SourceIDs, blessSource)
		}
	}
	if check.Kind == AbilityCheck && check.Skill != "" {
		if receipt.Guidance, err = rollBless(check.Guidance, dice); err != nil {
			return nil, err
		}
		if receipt.Guidance != nil {
			receipt.SourceIDs = append(receipt.SourceIDs, prefix+"spells/guidance")
		}
	}
	die := receipt.Dice[kept].Value
	// Reliable Talent (PDF p. 63): a proficient skill check's d20 of 9 or
	// lower counts as 10.
	if die < reliableTalentLeast && reliableTalentApplies(sheet, check, modifier) {
		receipt.ReliableTalent = &ReplacedDie{Rolled: die, Used: reliableTalentLeast}
		receipt.SourceIDs = append(receipt.SourceIDs, reliableTalentSource)
		die = reliableTalentLeast
	}
	if check.Burst {
		receipt.Burst = BurstBonus
		receipt.SourceIDs = append(receipt.SourceIDs, burstSource)
	}
	receipt.Total = die + modifier.Value + receipt.Bless.Bonus() + receipt.Guidance.Bonus() + receipt.Burst
	// Indomitable Might (PDF p. 30): a Strength check or save total below the
	// Strength score uses the score. Edda always takes it: it never lowers
	// the total.
	if score := sheet.Abilities["strength"].Score; check.Ability == "strength" && HasFeature(sheet, FeatureIndomitableMight) && receipt.Total < score {
		receipt.IndomitableMight = &ReplacedTotal{RolledTotal: receipt.Total, Score: score}
		receipt.Total = score
		receipt.SourceIDs = append(receipt.SourceIDs, prefix+"barbarian/indomitable-might")
	}
	success := receipt.Total >= difficulty.Value
	if difficulty.PlayerKnown {
		dc := difficulty.Value
		receipt.DC = &dc
	}
	if check.Kind == SavingThrow && !success && check.Saver != "" {
		facts := FailedSaveFacts{Saver: check.Saver, Ability: check.Ability, Die: die, Total: receipt.Total, Single: len(receipt.Dice) == 1, DC: receipt.DC, Against: check.SaveAgainst, Deathly: check.Ruling.Deathly}
		answered, err := answerFailedSave(facts, dice, func(c saveChange) (int, bool, error) {
			switch {
			case c.Succeeds:
				success = true
			case c.Natural == 0:
				again := check
				again.Saver, again.LuckUsed = "", receipt.Luck != nil
				next, err := ResolveCheck(withSaveBonus(sheet, check.Ability, c.Bonus), again, difficulty, dice)
				if err != nil {
					return 0, false, err
				}
				receipt, success = next.receipt, next.success
			default:
				receipt.Total += c.Natural - die + c.Bonus
				success = receipt.Total >= difficulty.Value
			}
			return receipt.Total, success, nil
		})
		if err != nil {
			return nil, err
		}
		if receipt.Answered = answered; answered != nil {
			receipt.SourceIDs = append(receipt.SourceIDs, answered.SourceIDs...)
		}
	}
	if check.Kind == AbilityCheck && !success && check.Tester != "" {
		did, err := answerCheck(check.Tester, sheet, receipt, difficulty.Value, dice)
		if err != nil {
			return nil, err
		}
		if did != nil {
			outcome := receipt.Outcome
			receipt, success = ApplyRollChoiceToCheck(receipt, did), did.Success
			receipt.RollChoice, receipt.Outcome = did, outcome
		}
	}
	if difficulty.OutcomeKnown {
		receipt.Outcome = "failure"
		if success {
			receipt.Outcome = "success"
		}
	}
	return &CheckResolution{receipt: receipt, success: success}, nil
}

// CheckModifier validates a supported test and returns its derived modifier and
// public source identifiers without rolling dice or adjudicating an outcome.
func CheckModifier(sheet *CharacterSheet, check Check) (Value, []string, error) {
	if sheet == nil || sheet.RulesVersion != "srd-5.2.1" {
		return Value{}, nil, fmt.Errorf("SRD character sheet required")
	}
	ability, ok := sheet.Abilities[check.Ability]
	if !ok {
		return Value{}, nil, fmt.Errorf("unsupported ability")
	}
	var modifier Value
	source := "d20-tests/ability-checks"
	switch check.Kind {
	case AbilityCheck:
		modifier = ability.Modifier
		if check.Skill != "" {
			primal := PrimalKnowledgeApplies(sheet, check)
			if skillAbilities[check.Skill] != check.Ability && !primal {
				return Value{}, nil, fmt.Errorf("unsupported skill and ability pairing")
			}
			modifier, ok = sheet.Skills[check.Skill]
			if primal {
				modifier, ok = primalKnowledgeModifier(sheet, check.Skill)
			}
			if !ok {
				return Value{}, nil, fmt.Errorf("skill projection required")
			}
		}
	case SavingThrow:
		if check.Skill != "" {
			return Value{}, nil, fmt.Errorf("skills do not apply to saving throws")
		}
		modifier, ok = sheet.Saves[check.Ability]
		if !ok {
			return Value{}, nil, fmt.Errorf("save projection required")
		}
		source = "d20-tests/saving-throws"
	default:
		return Value{}, nil, fmt.Errorf("unsupported test kind")
	}
	modifier.Derivation = append([]Term(nil), modifier.Derivation...)
	if check.Kind == AbilityCheck && check.Skill == "" && len(sheet.checkBonus) > 0 {
		modifier = derived(append(modifier.Derivation, sheet.checkBonus...)...)
	}
	if check.Kind == AbilityCheck && check.Skill == "" && check.trainedTool {
		modifier = derived(append(modifier.Derivation, Term{Label: "Tool proficiency", Value: sheet.Proficiency.Value, SourceID: prefix + "character/tool-proficiency"})...)
	}
	modifier = rulingModifier(sheet, check, modifier)
	sources := []string{prefix + source}
	for _, by := range check.Ruling.Bonus {
		sources = append(sources, by.SourceID)
	}
	if check.bookSkill != "" {
		if check.Kind != AbilityCheck || check.Ability != "intelligence" || check.Skill != check.bookSkill {
			return Value{}, nil, fmt.Errorf("book consultation requires the declared Intelligence check")
		}
		id := EquipmentIdentityForSlug("book")
		modifier = derived(append(modifier.Derivation, Term{Label: "Consulted accurate nonfiction", Value: 5, SourceID: id})...)
		sources = append(sources, id)
	}
	if sheet.Exhaustion > 0 {
		sources = append(sources, exhaustionSource)
	}
	if sheet.RaiseDeadPenalty > 0 {
		sources = append(sources, raiseDeadSource)
	}
	modifier = withExhaustion(sheet, modifier)
	for _, id := range []string{jackOfAllTradesSource, primalKnowledgeSource, thaumaturgeSource, magicianSource} {
		if hasTerm(modifier, id) {
			sources = append(sources, id)
		}
	}
	return modifier, sources, nil
}

// AbilityForSkill returns the supported standard ability for a skill selection.
func AbilityForSkill(skill string) (string, bool) {
	ability, ok := skillAbilities[skill]
	return ability, ok
}
