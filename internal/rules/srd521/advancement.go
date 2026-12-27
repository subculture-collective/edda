package srd521

import (
	"fmt"
	"slices"
)

// AdvanceLevel is the bounded level transition. EntryID selects HP.
const AdvanceLevel = "advance-level"

// chooseFeatAfter ends the preview of a level that grants a feat.
const chooseFeatAfter = "Choose a feat after advancing"

// Advancement records the HP decision and newly acquired, read-only features.
// Level is the level it gained; the Fighter's saved choice predates it.
type Advancement struct {
	Choice string `json:"choice"`
	Die    int    `json:"die"`
	HPGain int    `json:"hp_gain"`
	Level  int    `json:"level,omitempty"`
	// Entered is the class a multiclass fixture entered at its level 1.
	Entered string `json:"entered,omitempty"`
	// Raised is a class the multiclass fixture already had and raised by one.
	Raised string `json:"raised,omitempty"`
	// Class is the later class of a character with several that the level is in,
	// or empty for its first class (class_levels.go).
	Class string `json:"class,omitempty"`
}

// AdvancementReceipt is saved with the action so a retry cannot reroll HP.
type AdvancementReceipt struct {
	RulesVersion string `json:"rules_version"`
	Kind         string `json:"kind"`
	Class        string `json:"class,omitempty"`
	Advancement
	// ClassLevel is the raised class's new level.
	ClassLevel      int      `json:"class_level,omitempty"`
	WizardChoices   string   `json:"wizard_choices,omitempty"`
	ClericChoices   string   `json:"cleric_choices,omitempty"`
	SorcererChoices string   `json:"sorcerer_choices,omitempty"`
	BardChoices     string   `json:"bard_choices,omitempty"`
	WarlockChoices  string   `json:"warlock_choices,omitempty"`
	ClassChoices    string   `json:"class_choices,omitempty"`
	FighterChoices  string   `json:"fighter_choices,omitempty"`
	LevelBefore     int      `json:"level_before"`
	LevelAfter      int      `json:"level_after"`
	MaxHPBefore     int      `json:"max_hp_before"`
	MaxHPAfter      int      `json:"max_hp_after"`
	SourceIDs       []string `json:"source_ids"`
}

// Label names the level gained, such as "Fighter level 2".
func (r *AdvancementReceipt) Label() string {
	class := "Fighter"
	if label, ok := featureClassLabels[r.Class]; ok {
		class = label
	}
	if r.Entered != "" {
		return fmt.Sprintf("%s level 1 (character level %d)", class, r.LevelAfter)
	}
	if r.Raised != "" {
		return fmt.Sprintf("%s level %d (character level %d)", class, r.ClassLevel, r.LevelAfter)
	}
	return fmt.Sprintf("%s level %d", class, r.LevelAfter)
}

// LevelTransition is one supported advancement: the class, the level it
// leaves, the Hit Die, and the fixed Hit Points (die / 2 + 1; PDF p. 23).
// Legacy marks the original Fighter 1 to 2, whose saved choice has no level.
// Entry marks a multiclass fixture entering Class at its level 1, and Raise
// one raising a class it has to ClassLevel; From is then the character level.
type LevelTransition struct {
	Class, Label         string
	From, Die, Fixed     int
	sources              []string
	Legacy, Entry, Raise bool
	ClassLevel           int
}

// SourceIDs names the same rules for preview and confirmation.
func (t LevelTransition) SourceIDs() []string { return slices.Clone(t.sources) }

// XP returns the Experience Points the next level needs (PDF p. 23).
func (t LevelTransition) XP() int { return clericLevelXP[t.From+1] }

var (
	fighterTransition   = LevelTransition{"fighter", "Fighter", 1, 10, 6, []string{prefix + "character/level-advancement", prefix + "fighter/action-surge", prefix + "fighter/tactical-mind"}, true, false, false, 0}
	barbarianTransition = LevelTransition{"barbarian", "Barbarian", 4, 12, 7, []string{prefix + "character/level-advancement", prefix + "barbarian/core-traits", fastMovementSource}, false, false, false, 0}
)

// classHitDice gives each advancing class's Hit Die and fixed Hit Points
// (SRD 5.2.1 pp. 28–74).
var classHitDice = map[string][2]int{"wizard": {6, 4}, "sorcerer": {6, 4}, "barbarian": {12, 7}, "fighter": {10, 6}, "bard": {8, 5}, "cleric": {8, 5}, "druid": {8, 5}, "monk": {8, 5}, "paladin": {10, 6}, "warlock": {8, 5}, "rogue": {8, 5}, "ranger": {10, 6}}

// AdvancementHitDie is the Hit Die a feature fixture class advances with.
func AdvancementHitDie(class string) int { return classHitDice[class][0] }

// ProficiencyBonus is the Proficiency Bonus at a character level (PDF p. 23).
func ProficiencyBonus(level int) int { return 2 + (level-1)/4 }

// SupportedTransition returns the one transition the projected character may
// take. The original Fighter and Fast Movement fixtures keep their own
// transitions. Advance checks earned XP before taking any HP roll.
func SupportedTransition(b *Build, sheet *CharacterSheet, level int) (LevelTransition, bool) {
	if b == nil || sheet == nil {
		return LevelTransition{}, false
	}
	if b.Multiclass != nil {
		t, err := multiclassTransition(b, sheet, level)
		if err != nil {
			return LevelTransition{}, false
		}
		if t.Entry && (t.Class == "barbarian" || t.Class == "fighter") {
			if _, err := validateMulticlass(b, level); err != nil {
				return LevelTransition{}, false
			}
			if t.Class == "fighter" {
				return fighterAdvance(t, b)
			}
			return barbarianAdvance(t, b)
		}
		return monkTransition(t, b, sheet)
	}
	if b.Class == "fighter" && level == 1 && b.Advancement == nil && sheet.Spellcasting == nil && !IsClassFixture(sheet) && !IsClassFeatureFixture(sheet) {
		return fighterTransition, true
	}
	if b.Class == "barbarian" && level == 4 && IsBarbarianFixture(sheet) {
		return barbarianTransition, true
	}
	hd, ok := classHitDice[b.Class]
	fixture := (b.Class == "monk" && b.Monk != nil && b.Features == nil) || (b.Class != "monk" && b.Features != nil && b.Monk == nil)
	if ok && fixture && IsClassFeatureFixture(sheet) && sheet.Scope == fmt.Sprintf("%s-%d%s", b.Class, level, featureScopeSuffix) && level >= 1 && level < 20 {
		t := LevelTransition{b.Class, featureClassLabels[b.Class], level, hd[0], hd[1], []string{prefix + "character/level-advancement", prefix + b.Class + "/core-traits"}, false, false, false, 0}
		if isBardCaster(b) || isSorcererCaster(b) || isClericCaster(b) || isWarlockCaster(b) || isDruidCaster(b) || isRangerCaster(b) || b.Class == "wizard" && isArcaneCaster(b) {
			if b.casterStep == nil || b.casterStep.from != level || b.casterStep.after.Class != b.Class {
				return LevelTransition{}, false
			}
			t.ClassLevel = level + 1
			t.sources = append(t.sources, b.casterStep.sources...)
			return t, true
		}
		if b.Class == "sorcerer" || b.Class == "wizard" || b.Class == "ranger" {
			return LevelTransition{}, false
		}
		if b.Class == "fighter" && b.Features.FighterChoices != nil {
			return fighterAdvance(t, b)
		}
		if b.Class == "barbarian" {
			return barbarianAdvance(t, b)
		}
		return monkTransition(t, b, sheet)
	}
	return LevelTransition{}, false
}

// Advance applies one supported transition; XP is earned separately. It adds
// one Hit Die and the chosen Hit Points (minimum 1), without healing. Every
// other value is derived again from the new level.
func Advance(b *Build, sheet *CharacterSheet, level int, choice string, dice Dice) (*AdvancementReceipt, error) {
	t, ok := SupportedTransition(b, sheet, level)
	if !ok || sheet.Progression.CurrentXP < t.XP() || (choice != "fixed" && choice != "roll") {
		return nil, fmt.Errorf("a supported level, earned XP and an explicit HP choice are required")
	}
	die := t.Fixed
	if choice == "roll" {
		if dice == nil {
			return nil, fmt.Errorf("HP dice required")
		}
		die = dice.Intn(t.Die) + 1
		if die < 1 || die > t.Die {
			return nil, fmt.Errorf("invalid HP die")
		}
	}
	a := &Advancement{Choice: choice, Die: die, HPGain: max(1, die+abilityModifier(sheet.buildConstitutionScore()))}
	var wizardChoices string
	if t.Class == "wizard" {
		if t.Entry || t.Raise {
			wizardChoices = t.WizardMulticlassSummary(b)
		} else {
			wizardChoices = b.CasterSummary()
			*b = *b.casterStep.after
		}
	}
	var clericChoices string
	if t.Class == "cleric" && b.casterStep != nil {
		clericChoices = b.CasterSummary()
		*b = *b.casterStep.after
	}
	var sorcererChoices string
	if t.Class == "sorcerer" {
		if t.Entry || t.Raise {
			sorcererChoices = t.SorcererMulticlassSummary(b)
		} else {
			sorcererChoices = b.CasterSummary()
			*b = *b.casterStep.after
			if b.Features.DraconicHP && t.ClassLevel == subclassLevel {
				a.HPGain += subclassLevel
			} else if b.Features.DraconicHP {
				a.HPGain++
			}
		}
	}
	var bardChoices string
	if t.Class == "bard" && t.Entry {
		bardChoices = t.BardEntrySummary(b)
	} else if t.Class == "bard" && b.casterStep != nil {
		bardChoices = b.CasterSummary()
		*b = *b.casterStep.after
	}
	var warlockChoices string
	if t.Class == "warlock" && b.casterStep != nil {
		warlockChoices = b.CasterSummary()
		*b = *b.casterStep.after
	}
	classChoices := t.ClassEntrySummary(b)
	if (t.Class == "druid" || t.Class == "ranger") && !t.Entry && !t.Raise && b.casterStep != nil {
		classChoices = b.CasterSummary()
		*b = *b.casterStep.after
	}
	var fighterChoices string
	if t.Class == "fighter" && t.Entry {
		fighterChoices = t.FighterSummary(b)
	} else if t.Class == "fighter" && !t.Raise && t.ClassLevel > 0 {
		fighterChoices = t.FighterSummary(b)
		f := b.Features
		c := f.FighterChoices
		if err := ApplyFighterStyleAdvance(c, level, f.Subclass); err != nil {
			return nil, err
		}
		if c.Champion {
			f.Subclass = "champion"
			c.Champion = false
		}
		if c.NextMastery != "" {
			c.Masteries = append(c.Masteries, c.NextMastery)
			c.NextMastery = ""
		}
	}
	if t.Class == "barbarian" && !t.Entry && !t.Raise {
		switch t.ClassLevel {
		case 3:
			b.Features.Subclass = Berserker
			b.Features.BarbarianChoices.Berserker = false
			if skill := b.Features.BarbarianChoices.PrimalSkill; skill != "" {
				b.Skills = append(b.Skills, skill)
			}
		case 20:
			// Reprice the previous 19 levels once, then apply the minimum
			// to the latest die using the new Constitution modifier.
			con := sheet.buildConstitutionScore()
			after := abilityModifier(primalChampion("constitution", con))
			a.HPGain = level*(after-abilityModifier(con)) + max(1, die+after)
		}
	}
	class := t.Class
	if t.Legacy {
		// Saved Fighter 1 to 2 receipts never named the class or level.
		class = ""
	} else {
		a.Level = level + 1
	}
	if t.Entry {
		a.Entered = t.Class
	}
	if t.Raise {
		a.Raised = t.Class
	}
	a.HPGain += speciesHP(b, 1)
	if b.Advancement != nil {
		b.PriorAdvancements = append(slices.Clone(b.PriorAdvancements), *b.Advancement)
	}
	b.Advancement = a
	b.HitDice++
	return &AdvancementReceipt{RulesVersion: "srd-5.2.1", Kind: AdvanceLevel, Class: class, WizardChoices: wizardChoices, ClericChoices: clericChoices, SorcererChoices: sorcererChoices, BardChoices: bardChoices, WarlockChoices: warlockChoices, ClassChoices: classChoices, FighterChoices: fighterChoices, Advancement: *a, ClassLevel: t.ClassLevel, LevelBefore: level, LevelAfter: level + 1, MaxHPBefore: sheet.MaxHP.Value, MaxHPAfter: sheet.MaxHP.Value + a.HPGain, SourceIDs: t.sources}, nil
}

// AdvanceFighter applies the Fighter 1 to 2 transition.
func AdvanceFighter(b *Build, sheet *CharacterSheet, choice string, dice Dice) (*AdvancementReceipt, error) {
	if b == nil || b.Class != "fighter" {
		return nil, fmt.Errorf("fighter level 1, 300 earned XP and an explicit HP choice required")
	}
	return Advance(b, sheet, 1, choice, dice)
}

// advancementHistory returns every saved gain, oldest first. The gains end at
// level with none missing. Levels below the first had the fixed Hit Points.
func advancementHistory(b *Build, level int) ([]Advancement, error) {
	if b.Advancement == nil {
		if len(b.PriorAdvancements) != 0 {
			return nil, fmt.Errorf("invalid saved advancements")
		}
		return nil, nil
	}
	history := append(slices.Clone(b.PriorAdvancements), *b.Advancement)
	if len(history) > level-1 || slices.ContainsFunc(history, func(a Advancement) bool { return a.Entered != "" || a.Raised != "" }) {
		return nil, fmt.Errorf("invalid saved advancements")
	}
	return history, nil
}

// savedAdvancementTerm validates a saved non-Fighter advancement at level and
// returns its Hit Points term. The gain is derived from the saved die and the
// current Constitution modifier, so a later change counts once per level.
func (f classFixture) savedAdvancementTerm(a *Advancement, level, constitution int) (Term, error) {
	if a.Level != level || level < 2 || (a.Choice != "fixed" && a.Choice != "roll") || a.Die < 1 || a.Die > f.hitDie || (a.Choice == "fixed" && a.Die != f.perLevel) {
		return Term{}, fmt.Errorf("invalid saved advancement")
	}
	return term(fmt.Sprintf("Level %d HP (saved %s d%d %d + Constitution)", level, a.Choice, f.hitDie, a.Die), max(1, a.Die+constitution), "character/level-advancement"), nil
}
