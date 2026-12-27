package srd521

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Curses and ability score reductions (SRD 5.2.1 PDF pp. 137, 158, 184 and 309;
// adapted, see Attribution; docs/curses.md). Each is a record of one source
// instance on one character. The model can write neither.
const (
	// CursesKey holds the curses on a character, in its stats.
	CursesKey = "srd521_curses"
	// AbilityReductionsKey holds the reductions to a character's ability
	// scores. The build's own scores are never changed by them.
	AbilityReductionsKey = "srd521_ability_reductions"

	// GreaterRestorationCurse is Greater Restoration ending one curse, or one
	// Attunement to a cursed magic item. GreaterRestorationAbility is it ending
	// every reduction to one ability score.
	GreaterRestorationCurse   = "curse"
	GreaterRestorationAbility = "ability-score"
	// GreaterRestorationMemory is it restoring the true memory of a creature that
	// Modify Memory changed (SRD 5.2.1 p. 151).
	GreaterRestorationMemory = "true-memory"
	// GreaterRestorationMind is it ending a Befuddlement (SRD 5.2.1 p. 112).
	GreaterRestorationMind = "befuddlement"

	// RemoveCurseSpell is a level 3 Action, touch: it ends every curse on a
	// creature, or the Attunement of a cursed magic item's owner.
	RemoveCurseSpell = "remove-curse"

	// RottingFistSource is a Mummy, whose Rotting Fist curses, and
	// CursedTouchSource a Rakshasa, whose Cursed Touch does.
	RottingFistSource = prefix + "monsters/mummy"
	CursedTouchSource = prefix + "monsters/rakshasa"
)

// curseNames are the source effects whose text puts a curse on a creature and
// that a character's record may name. A spell or effect that is not here is no
// curse, whatever a narration calls it.
var curseNames = map[string]string{
	RottingFistSource:          "Rotting Fist",
	CursedTouchSource:          "Cursed Touch",
	SourceID(BestowCurseSpell): "Bestow Curse",
}

func init() {
	paladinWave3Spells = append(paladinWave3Spells, CohortSpell{ID: RemoveCurseSpell, Label: "Remove Curse", Level: 3, Casting: CastingAction, RangeFeet: 5, Somatic: true})
}

// Curse is one curse on one character: the ID of the instance that placed it,
// its source, which says what it does, and when it began. It lasts until
// something ends curses.
type Curse struct {
	ID        string `json:"id"`
	Source    string `json:"source"`
	StartedAt int    `json:"started_at"`
	// Days is how many 24-hour periods a Rotting Fist's curse has taken its toll for.
	Days int `json:"days,omitempty"`
}

// Name is what the curse's source calls it.
func (c Curse) Name() string { return curseNames[c.Source] }

// Validate requires an identity, a source that places curses and a start.
func (c Curse) Validate() error {
	if c.ID == "" || curseNames[c.Source] == "" || c.StartedAt < 0 || c.Days < 0 || c.Days > 0 && !c.rots() {
		return fmt.Errorf("a curse needs an ID, a source that places curses and a start")
	}
	return nil
}

// DecodeCurses strictly reads the stored curses; missing is none.
func DecodeCurses(stats []byte) ([]Curse, error) {
	var out []Curse
	found, err := strictKey(stats, CursesKey, &out)
	if !found {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("invalid saved curses")
	}
	for i, c := range out {
		if c.Validate() != nil || slices.ContainsFunc(out[:i], func(o Curse) bool { return o.ID == c.ID }) {
			return nil, fmt.Errorf("invalid saved curses")
		}
	}
	return out, nil
}

// AddCurse adds one curse. added is false, and nothing changes, for one the
// list already holds and for a second curse from the same source effect: the
// same effect does not combine with itself.
func AddCurse(stored []Curse, c Curse) (out []Curse, added bool, err error) {
	if err := c.Validate(); err != nil {
		return stored, false, err
	}
	if slices.ContainsFunc(stored, func(o Curse) bool { return o.ID == c.ID || o.Source == c.Source }) {
		return stored, false, nil
	}
	return append(slices.Clone(stored), c), true, nil
}

// AbilityReduction is one effect lowering one ability score. Its own source
// owns the amount and any other way it ends.
type AbilityReduction struct {
	ID      string `json:"id"`
	Source  string `json:"source"`
	Ability string `json:"ability"`
	Amount  int    `json:"amount"`
	// HPMaximum is what the lower Constitution modifier took from the Hit
	// Point maximum; it returns with the score.
	HPMaximum int `json:"hp_maximum,omitempty"`
}

// Validate requires an identity, a trusted source, one ability and a positive
// amount.
func (r AbilityReduction) Validate() error {
	if r.ID == "" || !strings.HasPrefix(r.Source, trustedSourcePrefix) || !slices.Contains(abilityNames, r.Ability) || r.Amount < 1 || r.HPMaximum < 0 || (r.HPMaximum > 0 && r.Ability != "constitution") {
		return fmt.Errorf("an ability score reduction needs an ID, a trusted source, one ability and a positive amount")
	}
	return nil
}

// DecodeAbilityReductions strictly reads the stored reductions; missing is
// none.
func DecodeAbilityReductions(stats []byte) ([]AbilityReduction, error) {
	var out []AbilityReduction
	found, err := strictKey(stats, AbilityReductionsKey, &out)
	if !found {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("invalid saved ability score reductions")
	}
	for i, r := range out {
		if r.Validate() != nil || slices.ContainsFunc(out[:i], func(o AbilityReduction) bool { return o.ID == r.ID }) {
			return nil, fmt.Errorf("invalid saved ability score reductions")
		}
	}
	return out, nil
}

// AbilityReductionTotal is how much the reductions take from one score.
func AbilityReductionTotal(reductions []AbilityReduction, ability string) int {
	total := 0
	for _, r := range reductions {
		if r.Ability == ability {
			total += r.Amount
		}
	}
	return total
}

// ConstitutionReduced reports a character whose Constitution is lowered. Its
// next level would gain Hit Points from the lowered score, so it waits.
func ConstitutionReduced(stats []byte) bool {
	reductions, err := DecodeAbilityReductions(stats)
	return err == nil && AbilityReductionTotal(reductions, "constitution") > 0
}

// SplitAbilityReductions separates the reductions of one ability from the
// rest, and sums what the first took from the Hit Point maximum.
func SplitAbilityReductions(stored []AbilityReduction, ability string) (removed, kept []AbilityReduction, hpMaximum int) {
	for _, r := range stored {
		if r.Ability != ability {
			kept = append(kept, r)
			continue
		}
		removed = append(removed, r)
		hpMaximum += r.HPMaximum
	}
	return removed, kept, hpMaximum
}

// AbilityReductionReceipt records one trusted reduction.
type AbilityReductionReceipt struct {
	RulesVersion string           `json:"rules_version"`
	Reduction    AbilityReduction `json:"reduction"`
	ScoreBefore  int              `json:"score_before"`
	ScoreAfter   int              `json:"score_after"`
	MaxHPBefore  int              `json:"max_hp_before"`
	MaxHPAfter   int              `json:"max_hp_after"`
	HPAfter      int              `json:"hp_after"`
	SourceIDs    []string         `json:"source_ids"`
}

// ResolveAbilityReduction lowers one score of a projected sheet. The score
// must stay at least 1: a score of 0 kills and is not supported. A lower
// Constitution modifier takes that much from the Hit Point maximum for each
// level, as if the character had always had it, and current Hit Points are
// capped there. aidBonus is a live Aid's part of the maximum, which ends on its
// own, so the maximum without it must stay at least 1.
func ResolveAbilityReduction(sheet *CharacterSheet, level, aidBonus int, stored []AbilityReduction, r AbilityReduction) (*AbilityReductionReceipt, error) {
	r.HPMaximum = 0
	if err := r.Validate(); err != nil {
		return nil, err
	}
	if slices.ContainsFunc(stored, func(o AbilityReduction) bool { return o.ID == r.ID }) {
		return nil, fmt.Errorf("the ability score reduction %q is already in effect", r.ID)
	}
	// An item that sets the score covers the lowered one: it doesn't change it.
	before := sheet.ownScore(r.Ability)
	after := before - r.Amount
	if after < 1 {
		return nil, fmt.Errorf("an ability score reduced to 0 is not supported")
	}
	if r.Ability == "constitution" {
		if sheet.levels > 0 {
			level = mostHitDice(sheet) // in a host, whose Hit Point Dice count
		}
		r.HPMaximum = level * (abilityModifier(before) - abilityModifier(after))
	}
	maximum := sheet.MaxHP.Value - r.HPMaximum
	if maximum-aidBonus < 1 {
		return nil, fmt.Errorf("a Hit Point maximum reduced to 0 is not supported")
	}
	return &AbilityReductionReceipt{RulesVersion: "srd-5.2.1", Reduction: r, ScoreBefore: before, ScoreAfter: after, MaxHPBefore: sheet.MaxHP.Value, MaxHPAfter: maximum, HPAfter: min(sheet.HP.Value, maximum), SourceIDs: []string{r.Source}}, nil
}

// applyAbilityReductions lowers the projected scores and everything the sheet
// derives from their modifiers. The build's scores, and so every earned
// increase, stay as they are; other abilities are not touched. An Armor Class
// that a fixture binds as one number names no ability and does not move.
func applyAbilityReductions(sheet *CharacterSheet, reductions []AbilityReduction) {
	for _, name := range abilityNames {
		total := AbilityReductionTotal(reductions, name)
		if total == 0 {
			continue
		}
		old := sheet.Abilities[name].Score
		score := max(1, old-total)
		source := reductions[slices.IndexFunc(reductions, func(r AbilityReduction) bool { return r.Ability == name })].Source
		shiftAbility(sheet, name, score, fmt.Sprintf("%s score reduced by %d", abilityLabels[name], old-score), source)
	}
}

// shiftAbility sets a projected score and moves everything the sheet derives
// from its modifier. label and source name what changed it.
func shiftAbility(sheet *CharacterSheet, name string, score int, label, source string) {
	old := sheet.Abilities[name]
	t := Term{Label: label, Value: abilityModifier(score) - abilityModifier(old.Score), SourceID: source}
	shifted := func(v Value) Value {
		if t.Value == 0 {
			return v
		}
		return derived(append(slices.Clone(v.Derivation), t)...)
	}
	sheet.Abilities[name] = Ability{Score: score, Modifier: shifted(old.Modifier)}
	sheet.Saves[name] = shifted(sheet.Saves[name])
	for skill, ability := range skillAbilities {
		if ability == name {
			sheet.Skills[skill] = shifted(sheet.Skills[skill])
		}
	}
	if t.Value == 0 {
		return
	}
	switch name {
	case "wisdom":
		sheet.PassivePerception.Value = shifted(sheet.PassivePerception.Value)
		if sheet.FocusSaveDC != nil {
			dc := shifted(*sheet.FocusSaveDC)
			sheet.FocusSaveDC = &dc
		}
	case "dexterity":
		if v, ok := sheet.Defenses["initiative"]; ok {
			sheet.Defenses["initiative"] = shifted(v)
		}
	}
	if v, ok := sheet.Defenses["armor-class"]; ok {
		terms := slices.Clone(v.Derivation)
		for i := range terms {
			terms[i].Value = armorTermAfter(terms[i], name, sheet.Abilities[name].Modifier.Value)
		}
		sheet.Defenses["armor-class"] = derived(terms...)
	}
	if c := sheet.Spellcasting; c != nil && c.Ability == name {
		c.Modifier = sheet.Abilities[name].Modifier
	}
}

// armorTermAfter is an Armor Class term's value once ability's modifier is
// modifier. Terms name the ability they add, with the armor's maximum if it has
// one; any other term keeps its value.
func armorTermAfter(t Term, ability string, modifier int) int {
	rest, ok := strings.CutPrefix(t.Label, ability)
	if !ok || (rest != "" && rest[0] != ' ') {
		return t.Value
	}
	if limit, capped := strings.CutPrefix(rest, " (maximum "); capped {
		if n, err := strconv.Atoi(strings.TrimSuffix(limit, ")")); err == nil {
			return min(n, modifier)
		}
	}
	return modifier
}
