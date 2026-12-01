package srd521

import "fmt"

// AdvanceLevel is the bounded level transition. EntryID selects HP.
const AdvanceLevel = "advance-level"

// Advancement records the HP decision and newly acquired, read-only features.
// Level is the level it gained; the Fighter's saved choice predates it.
type Advancement struct {
	Choice string `json:"choice"`
	Die    int    `json:"die"`
	HPGain int    `json:"hp_gain"`
	Level  int    `json:"level,omitempty"`
}

// AdvancementReceipt is saved with the action so a retry cannot reroll HP.
type AdvancementReceipt struct {
	RulesVersion string `json:"rules_version"`
	Kind         string `json:"kind"`
	Class        string `json:"class,omitempty"`
	Advancement
	LevelBefore int      `json:"level_before"`
	LevelAfter  int      `json:"level_after"`
	MaxHPBefore int      `json:"max_hp_before"`
	MaxHPAfter  int      `json:"max_hp_after"`
	SourceIDs   []string `json:"source_ids"`
}

// Label names the level gained, such as "Fighter level 2".
func (r *AdvancementReceipt) Label() string {
	class := "Fighter"
	if r.Class == "barbarian" {
		class = "Barbarian"
	}
	return fmt.Sprintf("%s level %d", class, r.LevelAfter)
}

// LevelTransition is one supported advancement: the class, the level it
// leaves, the Hit Die, and the fixed Hit Points (die / 2 + 1; PDF p. 23).
type LevelTransition struct {
	Class, Label     string
	From, Die, Fixed int
	sources          []string
}

// XP returns the Experience Points the next level needs (PDF p. 23).
func (t LevelTransition) XP() int { return clericLevelXP[t.From+1] }

var (
	fighterTransition   = LevelTransition{"fighter", "Fighter", 1, 10, 6, []string{prefix + "character/level-advancement", prefix + "fighter/action-surge", prefix + "fighter/tactical-mind"}}
	barbarianTransition = LevelTransition{"barbarian", "Barbarian", 4, 12, 7, []string{prefix + "character/level-advancement", prefix + "barbarian/core-traits", fastMovementSource}}
)

// SupportedTransition returns the one transition the projected character may
// take: the supported Fighter at level 1, or the isolated, entitled Barbarian
// fixture at level 4. Earned XP is checked by Advance.
func SupportedTransition(b *Build, sheet *CharacterSheet, level int) (LevelTransition, bool) {
	if b == nil || sheet == nil || b.Advancement != nil {
		return LevelTransition{}, false
	}
	if b.Class == "fighter" && level == 1 && sheet.Spellcasting == nil && !IsClassFixture(sheet) && !IsClassFeatureFixture(sheet) {
		return fighterTransition, true
	}
	if b.Class == "barbarian" && level == 4 && IsBarbarianFixture(sheet) {
		return barbarianTransition, true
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
	a := &Advancement{Choice: choice, Die: die, HPGain: max(1, die+sheet.Abilities["constitution"].Modifier.Value)}
	if t.Class != "fighter" {
		a.Level = level + 1
	}
	b.Advancement = a
	b.HitDice++
	class := t.Class
	if class == "fighter" {
		// Saved Fighter receipts never named the class.
		class = ""
	}
	return &AdvancementReceipt{RulesVersion: "srd-5.2.1", Kind: AdvanceLevel, Class: class, Advancement: *a, LevelBefore: level, LevelAfter: level + 1, MaxHPBefore: sheet.MaxHP.Value, MaxHPAfter: sheet.MaxHP.Value + a.HPGain, SourceIDs: t.sources}, nil
}

// AdvanceFighter applies the Fighter 1 to 2 transition.
func AdvanceFighter(b *Build, sheet *CharacterSheet, choice string, dice Dice) (*AdvancementReceipt, error) {
	if b == nil || b.Class != "fighter" {
		return nil, fmt.Errorf("fighter level 1, 300 earned XP and an explicit HP choice required")
	}
	return Advance(b, sheet, 1, choice, dice)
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
