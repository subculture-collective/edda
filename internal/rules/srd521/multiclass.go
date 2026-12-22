package srd521

import (
	"bytes"
	_ "embed"
	"fmt"
	"slices"
	"strings"
	"sync"
)

// Multiclassing (SRD 5.2.1 PDF pp. 24-26; adapted, see Attribution). The
// isolated multiclass fixture is an explicitly entitled character with levels
// in one or more classes and one named class it may enter next. Entering it is
// the shared advance-level transition (advancement.go) into that class's
// level 1. The fixture derives Proficiency Bonus and XP from the total level,
// mixed Hit Dice, Hit Points with each class's die, the reduced proficiencies
// of a later class, each class's features at its own class level, Extra Attack
// and Unarmored Defense once, and spell slots from the multiclass table. It
// plays no feature, spell or slot, and nothing grants production admission.

//go:embed testdata/character-multiclass.json
var multiclassCatalogueJSON []byte

// multiclassRules is #320's catalogue: primary abilities, the later-class
// proficiency subsets, the slot terms and the multiclass slot table.
var multiclassRules = sync.OnceValues(func() (MulticlassCatalogue, error) {
	return DecodeMulticlassCatalogue(bytes.NewReader(multiclassCatalogueJSON))
})

const (
	// MulticlassProfile names the only stored builds that are the fixture.
	MulticlassProfile   = "multiclass-isolated-v1"
	multiclassSource    = prefix + "character/multiclassing"
	multiclassScopeHead = "multiclass-"
	multiclassScopeTail = "-isolated-fixture"
)

// MulticlassFixture is the isolated entitlement. Classes lists each class and
// its level, the first class first; Enter is the one class it may enter.
// UnarmoredDefense chooses the Barbarian or Monk formula when it has both.
type MulticlassFixture struct {
	Profile          string          `json:"profile"`
	Entitled         bool            `json:"isolated_entitlement"`
	Classes          []ClassLevel    `json:"classes"`
	Enter            MulticlassEntry `json:"enter"`
	WizardSlotsSpent []int           `json:"wizard_slots_spent,omitempty"`
	UnarmoredDefense string          `json:"unarmored_defense,omitempty"`
}

// ClassLevel is one class and the character's level in it.
type ClassLevel struct {
	Class string `json:"class"`
	Level int    `json:"level"`
}

// MulticlassEntry is the class the fixture may enter. A Bard entry names its
// one skill and one Musical Instrument (PDF p. 31); a Ranger or Rogue entry
// names one class skill (PDF pp. 57 and 61).
type MulticlassEntry struct {
	Class        string   `json:"class"`
	Skill        string   `json:"skill,omitempty"`
	Instrument   string   `json:"instrument,omitempty"`
	BardCantrips []string `json:"bard_cantrips,omitempty"`
	BardSpells   []string `json:"bard_spells,omitempty"`
	// SorcererCantrips and SorcererSpells are the complete choices held by
	// the isolated later-class Sorcerer. Metamagic first appears at level 2.
	// They remain a record of the class row, never an executable casting build.
	SorcererCantrips []string `json:"sorcerer_cantrips,omitempty"`
	SorcererSpells   []string `json:"sorcerer_spells,omitempty"`
	Metamagic        []string `json:"metamagic,omitempty"`
	// WizardSpellbook holds the complete own-level spellbook of a later-class
	// Wizard. WizardSubclass is empty before the Wizard's subclass level, or
	// Evoker when its level-three features and Savant choices are present.
	WizardSpellbook *WizardSpellbook `json:"wizard_spellbook,omitempty"`
	WizardSubclass  string           `json:"wizard_subclass,omitempty"`
	WizardScholar   string           `json:"wizard_scholar,omitempty"`
	FighterChoices  *FighterChoices  `json:"fighter_choices,omitempty"`
	Masteries       []string         `json:"masteries,omitempty"`
	// RangerSpells are the two level 1 spells a later-class Ranger prepares.
	RangerSpells []string `json:"ranger_spells,omitempty"`
	// PrimalOrder and DruidSpells (cantrips and prepared spells) are a
	// later-class Druid's level 1 choices.
	PrimalOrder string   `json:"primal_order,omitempty"`
	DruidSpells []string `json:"druid_spells,omitempty"`
}

// validRangerEntry reports the choices a later-class Ranger's level 1 makes
// (PDF p. 57): two Weapon Mastery kinds and two prepared level 1 Ranger spells.
// Hunter's Mark is always prepared and is not one of them. Only spells with an
// executable cohort contract are accepted.
func validRangerEntry(entry MulticlassEntry) bool {
	if !correctMasteryKinds(entry.Masteries, RangerMasteryWeapons(), 2) || len(entry.RangerSpells) != rangerPrepared[0] || entry.RangerSpells[0] == entry.RangerSpells[1] {
		return false
	}
	return !slices.ContainsFunc(entry.RangerSpells, func(id string) bool {
		listed, onList := RangerListSpell(id)
		_, executable := CohortSpellByID(id)
		return !onList || !executable || listed.Level != 1 || id == HuntersMarkSpell
	})
}

// ClassEntrySummary names the level 1 choices of a later-class Ranger or Druid
// entry.
func (t LevelTransition) ClassEntrySummary(b *Build) string {
	if !t.Entry || b == nil || b.Multiclass == nil {
		return ""
	}
	entry := b.Multiclass.Enter
	labels := func(ids []string) string {
		var out []string
		for _, id := range ids {
			spell, _ := CohortSpellByID(id)
			out = append(out, spell.Label)
		}
		return strings.Join(out, ", ")
	}
	switch {
	case t.Class == "ranger" && validRangerEntry(entry):
		return fmt.Sprintf("Ranger features: Spellcasting, Favored Enemy (%d uses; Hunter's Mark always prepared) and Weapon Mastery (%s). Prepared level-one spells: %s.", FavoredEnemyUses(1), strings.Join(entry.Masteries, ", "), labels(entry.RangerSpells))
	case t.Class == "druid" && validDruidLevelOne(entry.PrimalOrder, entry.DruidSpells):
		return fmt.Sprintf("Druid features: Spellcasting, Druidic (Speak with Animals always prepared) and Primal Order (%s). Cantrips and prepared level-one spells: %s.", entry.PrimalOrder, labels(entry.DruidSpells))
	}
	return ""
}

// multiclassClass is what each admitted class contributes: Hit Die, fixed Hit
// Points per level after the first, and first-class saving throws.
type multiclassClass struct {
	die, fixed int
	saves      []string
}

// multiclassClasses are the classes the fixture admits. A Wizard entry keeps
// its own spellbook and casting qualification separately; classes without
// fixtures are unsupported and fail closed.
var multiclassClasses = map[string]multiclassClass{
	"barbarian": {12, 7, []string{"strength", "constitution"}},
	"fighter":   {10, 6, []string{"strength", "constitution"}},
	"bard":      {8, 5, []string{"dexterity", "charisma"}},
	"cleric":    {8, 5, []string{"wisdom", "charisma"}},
	"druid":     {8, 5, []string{"intelligence", "wisdom"}},
	"monk":      {8, 5, []string{"strength", "dexterity"}},
	"sorcerer":  {6, 4, []string{"constitution", "charisma"}},
	"ranger":    {10, 6, []string{"strength", "dexterity"}},
	"paladin":   {10, 6, []string{"wisdom", "charisma"}},
	"rogue":     {8, 5, []string{"dexterity", "intelligence"}},
	"warlock":   {8, 5, []string{"wisdom", "charisma"}},
	"wizard":    {6, 4, []string{"intelligence", "wisdom"}},
}

var multiclassLabels = map[string]string{"paladin": "Paladin", "ranger": "Ranger", "warlock": "Warlock", "rogue": "Rogue"}

func multiclassLabel(class string) string {
	if label, ok := featureClassLabels[class]; ok {
		return label
	}
	return multiclassLabels[class]
}

// bardInstruments are the Musical Instruments a Bard entry may choose (PDF p. 94).
var bardInstruments = monkTools[len(monkTools)-10:]

// validBardEntrySpells keeps the later-class Bard's level-one preparation
// separate from its combined multiclass slot table. Only spells with an
// executable Bard cohort contract are accepted by this isolated fixture.
func validBardEntrySpells(entry MulticlassEntry) bool {
	if len(entry.BardCantrips) != BardCantrips(1) || len(entry.BardSpells) != BardPreparedCount(1) {
		return false
	}
	seen := map[string]bool{}
	for i, id := range slices.Concat(entry.BardCantrips, entry.BardSpells) {
		listed, onList := BardListSpell(id)
		_, executable := CohortSpellByID(id)
		if !onList || !executable || seen[id] {
			return false
		}
		if (i < len(entry.BardCantrips) && listed.Level != 0) || (i >= len(entry.BardCantrips) && listed.Level != 1) {
			return false
		}
		seen[id] = true
	}
	return true
}

// validSorcererEntryChoices keeps the later-class Sorcerer's selections
// separate from its combined multiclass slots. The fixture records every
// choice already due at its own class level and exposes no casting path.
func validSorcererEntryChoices(entry MulticlassEntry, level int) bool {
	if level < 1 || level > 2 || len(entry.SorcererCantrips) != sorcererCantrips(level) || len(entry.SorcererSpells) != SorcererPreparedCount(level) ||
		len(entry.Metamagic) != MetamagicKnown(level) || validMetamagic(entry.Metamagic, level) != nil || entry.Skill != "" || entry.Instrument != "" {
		return false
	}
	spells := slices.Concat(entry.SorcererCantrips, entry.SorcererSpells)
	for i, id := range spells {
		if sorcererChoosable(id, level, nil, i < len(entry.SorcererCantrips)) != nil || slices.Contains(spells[:i], id) {
			return false
		}
	}
	return true
}

func (e MulticlassEntry) hasSorcererChoices() bool {
	return e.SorcererCantrips != nil || e.SorcererSpells != nil || e.Metamagic != nil
}

func (e MulticlassEntry) hasWizardChoices() bool {
	return e.WizardSpellbook != nil || e.WizardSubclass != "" || e.WizardScholar != ""
}

// SorcererMulticlassSummary records the selections in a player-safe
// advancement receipt. It deliberately describes capacity only.
func (t LevelTransition) SorcererMulticlassSummary(b *Build) string {
	if b == nil || b.Multiclass == nil || t.Class != "sorcerer" || !validSorcererEntryChoices(b.Multiclass.Enter, t.ClassLevel) {
		return ""
	}
	e := b.Multiclass.Enter
	labels := func(ids []string) []string {
		out := make([]string, 0, len(ids))
		for _, id := range ids {
			spell, _ := SorcererListSpell(id)
			out = append(out, spell.Name)
		}
		return out
	}
	text := fmt.Sprintf("Sorcerer cantrips: %s. Prepared spells: %s. Sorcerer features are listed without enabling casting.", strings.Join(labels(e.SorcererCantrips), ", "), strings.Join(labels(e.SorcererSpells), ", "))
	if len(e.Metamagic) > 0 {
		text += " Metamagic: " + strings.Join(e.Metamagic, ", ") + "."
	}
	return text
}

// WizardMulticlassSummary records the complete own-level spellbook of a
// later-class Wizard. The summary is descriptive: casting is supplied only by
// the separately qualified multiclass casting projection.
func (t LevelTransition) WizardMulticlassSummary(b *Build) string {
	if b == nil || b.Multiclass == nil || t.Class != "wizard" || !validWizardEntryChoices(b, t.ClassLevel) {
		return ""
	}
	entry := b.Multiclass.Enter
	text := fmt.Sprintf("Wizard choices include %d cantrips, %d spellbook spells and %d prepared spells.", len(entry.WizardSpellbook.Cantrips), len(entry.WizardSpellbook.Book), len(entry.WizardSpellbook.Prepared))
	if entry.WizardScholar != "" {
		text += " Scholar expertise selected."
	}
	if entry.WizardSubclass == Evoker {
		text += fmt.Sprintf(" Evocation Savant adds %d spells.", len(entry.WizardSpellbook.Savant))
	}
	return text
}

// BardEntrySummary is the player-safe preparation record for a Bard added as
// a later class. The shared advancement receipt retains it beside the reduced
// proficiencies and combined slots.
func (t LevelTransition) BardEntrySummary(b *Build) string {
	if !t.Entry || t.Class != "bard" || b == nil || b.Multiclass == nil || !validBardEntrySpells(b.Multiclass.Enter) {
		return ""
	}
	entry := b.Multiclass.Enter
	labels := func(ids []string) []string {
		out := make([]string, 0, len(ids))
		for _, id := range ids {
			spell, _ := CohortSpellByID(id)
			out = append(out, spell.Label)
		}
		return out
	}
	return fmt.Sprintf("Bard cantrips: %s. Prepared level-one spells: %s. Bard features: Bardic Inspiration and Spellcasting. Later-class proficiencies: %s.", strings.Join(labels(entry.BardCantrips), ", "), strings.Join(labels(entry.BardSpells), ", "), laterGrants("bard", entry))
}

func multiclassRecord(class string) (MulticlassClass, error) {
	c, err := multiclassRules()
	if err != nil {
		return MulticlassClass{}, err
	}
	for _, rec := range c.Classes {
		if rec.ClassRef == "srd-5.2.1:character/class/"+class {
			return rec, nil
		}
	}
	return MulticlassClass{}, fmt.Errorf("unknown class %q", class)
}

// MulticlassEligible checks the primary ability prerequisite of every class:
// the classes the character has and the one it enters (PDF p. 24). Each class
// needs a score of 13 in its primary ability; the Fighter in Strength or
// Dexterity, the Monk in both Dexterity and Wisdom.
func MulticlassEligible(abilities map[string]int, classes ...string) error {
	for _, class := range classes {
		rec, err := multiclassRecord(class)
		if err != nil {
			return err
		}
		met := slices.ContainsFunc(rec.PrimaryAny, func(group []string) bool {
			return !slices.ContainsFunc(group, func(a string) bool { return abilities[a] < rec.MinimumScore })
		})
		if !met {
			var groups []string
			for _, group := range rec.PrimaryAny {
				var names []string
				for _, a := range group {
					names = append(names, strings.ToUpper(a[:1])+a[1:])
				}
				groups = append(groups, strings.Join(names, " and "))
			}
			return fmt.Errorf("%s needs %s %d or higher to multiclass", multiclassLabel(class), strings.Join(groups, " or "), rec.MinimumScore)
		}
	}
	return nil
}

// MulticlassProficiencies are the proficiencies a later class gives (PDF p.
// 25): never its saving throws, other skills, Simple weapons, tools or starting
// equipment.
func MulticlassProficiencies(class string) ([]string, error) {
	rec, err := multiclassRecord(class)
	if err != nil {
		return nil, err
	}
	return slices.Clone(rec.Proficiencies), nil
}

// casterTerm returns a class's divisor in the shared caster level, or 0 for a
// class without the Spellcasting feature's slots (the Warlock's Pact Magic
// stays separate; PDF p. 26).
func casterTerm(c MulticlassCatalogue, class string) int {
	for _, t := range c.SlotTerms {
		if t.ClassRef == "srd-5.2.1:character/class/"+class {
			return t.LevelDivisor
		}
	}
	return 0
}

// MulticlassSpellSlots returns the spell slots of levels 1 to 9 (PDF pp.
// 25-26). With Spellcasting from one class, that class's own table applies
// (a half caster's is the full table at half its level, rounded up). With two
// or more, the full levels of the Bard, Cleric, Druid, Sorcerer and Wizard and
// half the Paladin's and Ranger's levels, each rounded up, are added and the
// Multiclass Spellcaster table gives the slots. A Warlock adds nothing.
func MulticlassSpellSlots(levels []ClassLevel) ([9]int, error) {
	c, err := multiclassRules()
	if err != nil {
		return [9]int{}, err
	}
	casters, casterLevel, single := 0, 0, 0
	for _, l := range levels {
		if _, err := multiclassRecord(l.Class); err != nil || l.Level < 1 || l.Level > 20 {
			return [9]int{}, fmt.Errorf("unsupported class level %s %d", l.Class, l.Level)
		}
		if divisor := casterTerm(c, l.Class); divisor > 0 {
			casters++
			single = (l.Level + divisor - 1) / divisor
			casterLevel += single
		}
	}
	switch {
	case casters == 0:
		return [9]int{}, nil
	case casters == 1:
		return FullCasterSlots(single), nil
	case casterLevel > 20:
		return [9]int{}, fmt.Errorf("caster level above 20")
	}
	for _, row := range c.SlotRows {
		if row.Level == casterLevel {
			var out [9]int
			copy(out[:], row.Slots)
			return out, nil
		}
	}
	return [9]int{}, fmt.Errorf("no multiclass slot row %d", casterLevel)
}

// sorcererPrepared, rangerPrepared and paladinPrepared are the Prepared Spells
// columns (PDF pp. 64, 59 and 54). The Paladin's and Ranger's are the same.
var (
	sorcererPrepared = [20]int{2, 4, 6, 7, 9, 10, 11, 12, 14, 15, 16, 16, 17, 17, 18, 18, 19, 20, 21, 22}
	rangerPrepared   = [20]int{2, 3, 4, 5, 6, 6, 7, 7, 9, 9, 10, 10, 11, 11, 12, 12, 14, 14, 15, 15}
	paladinPrepared  = rangerPrepared
)

// MulticlassPreparation returns how many spells a class prepares and the
// highest spell level it may prepare, each from its own single-class table at
// its own class level, never from the combined slots (PDF p. 25). Edda has the
// Prepared Spells column of the Bard, Sorcerer, Ranger, Paladin, Wizard, Cleric
// and Druid only.
func MulticlassPreparation(class string, level int) (count, highest int, err error) {
	c, err := multiclassRules()
	if err != nil {
		return 0, 0, err
	}
	divisor := casterTerm(c, class)
	if divisor == 0 || level < 1 || level > 20 {
		return 0, 0, fmt.Errorf("%s level %d has no Spellcasting slots", class, level)
	}
	switch class {
	case "bard":
		count = BardPreparedCount(level)
	case "sorcerer":
		count = sorcererPrepared[level-1]
	case "ranger":
		count = rangerPrepared[level-1]
	case "paladin":
		count = paladinPrepared[level-1]
	case "wizard":
		count = WizardPreparedCount(level)
	case "cleric":
		count = ClericPreparedCount(level)
	case "druid":
		count = DruidPreparedCount(level)
	default:
		return 0, 0, fmt.Errorf("the %s Prepared Spells column is unsupported", class)
	}
	for i, n := range FullCasterSlots((level + divisor - 1) / divisor) {
		if n > 0 {
			highest = i + 1
		}
	}
	return count, highest, nil
}

// IsMulticlassFixture reports a sheet projected from the multiclass fixture.
func IsMulticlassFixture(sheet *CharacterSheet) bool {
	return sheet != nil && strings.HasPrefix(sheet.Scope, multiclassScopeHead) && strings.HasSuffix(sheet.Scope, multiclassScopeTail)
}

// raising reports whether the fixture's named class is one it already has:
// advancing then raises that class by one level instead of entering it.
func (m *MulticlassFixture) raising() bool {
	return slices.ContainsFunc(m.Classes, func(l ClassLevel) bool { return l.Class == m.Enter.Class })
}

// multiclassLevels are the fixture's class levels once its advancement is
// saved: the entered class at level 1, or the raised class one level higher.
func multiclassLevels(b *Build) []ClassLevel {
	levels := slices.Clone(b.Multiclass.Classes)
	if b.Advancement != nil {
		if i := slices.IndexFunc(levels, func(l ClassLevel) bool { return l.Class == b.Multiclass.Enter.Class }); i >= 0 {
			levels[i].Level++
		} else {
			levels = append(levels, ClassLevel{b.Multiclass.Enter.Class, 1})
		}
	}
	return levels
}

func classNames(levels []ClassLevel) []string {
	var out []string
	for _, l := range levels {
		out = append(out, l.Class)
	}
	return out
}

// validateMulticlass checks the entitlement and returns its class levels.
func validateMulticlass(b *Build, level int) ([]ClassLevel, error) {
	m := b.Multiclass
	invalid := fmt.Errorf("supported multiclass projection: the entitled isolated multiclass fixture only")
	if m.Profile != MulticlassProfile || !m.Entitled || len(m.Classes) == 0 || m.Classes[0].Class != b.Class || ((b.Casting != nil || len(m.WizardSlotsSpent) != 0) && !validWizardMulticlassCasting(b, level)) || b.Wizard != nil || b.Bard != nil || b.Barbarian != nil || b.Features != nil || b.Monk != nil || b.CreationChoices != nil || b.FeatSelection != nil || b.FightingStyle != "" || b.Armor != "none" || b.Shield || b.SecondWind != 0 || b.ActionSurgeSpent || b.LastFighterLongRest != nil || len(b.Expertise) != 0 {
		return nil, invalid
	}
	enter := m.Enter
	if _, ok := multiclassClasses[enter.Class]; !ok {
		return nil, fmt.Errorf("entering %q is unsupported", enter.Class)
	}
	raising := m.raising()
	if enter.FighterChoices != nil && (raising || enter.Class != "fighter" || !validFighterEntry(enter.FighterChoices)) {
		return nil, fmt.Errorf("invalid Fighter entry choices")
	}
	if len(enter.BardCantrips) != 0 || len(enter.BardSpells) != 0 {
		if raising || enter.Class != "bard" || !validBardEntrySpells(enter) {
			return nil, fmt.Errorf("invalid Bard entry spells")
		}
	}
	if enter.hasSorcererChoices() {
		classLevel := 1
		if raising && enter.Class == "sorcerer" {
			classLevel += m.Classes[slices.IndexFunc(m.Classes, func(l ClassLevel) bool { return l.Class == "sorcerer" })].Level
		}
		if enter.Class != "sorcerer" || !validSorcererEntryChoices(enter, classLevel) {
			return nil, fmt.Errorf("invalid Sorcerer entry choices")
		}
	}
	if enter.hasWizardChoices() || (enter.Class == "wizard" && (!raising || len(m.Classes) > 1)) {
		classLevel := 1
		if raising && enter.Class == "wizard" {
			classLevel += m.Classes[slices.IndexFunc(m.Classes, func(l ClassLevel) bool { return l.Class == "wizard" })].Level
		}
		if enter.Class != "wizard" || !validWizardEntryChoices(b, classLevel) {
			return nil, fmt.Errorf("invalid Wizard entry choices")
		}
	}
	if len(enter.Masteries) > 0 && enter.Class != "ranger" && (raising || enter.Class != "barbarian" || ValidateBarbarianMastery(1, enter.Masteries) != nil) {
		return nil, fmt.Errorf("invalid Barbarian entry mastery choices")
	}
	if ranger := enter.Class == "ranger" && !raising; (ranger && !validRangerEntry(enter)) || (!ranger && (len(enter.RangerSpells) > 0 || (enter.Class == "ranger" && len(enter.Masteries) > 0))) {
		return nil, fmt.Errorf("a Ranger entry names two Weapon Mastery kinds and two prepared level-one Ranger spells")
	}
	if raising {
		// Raising a class it has grants no new skill or instrument.
		if enter.Skill != "" || enter.Instrument != "" {
			return nil, fmt.Errorf("raising a class it already has gains no skill or instrument")
		}
	} else if enter.Class == "bard" {
		if _, ok := skillAbilities[enter.Skill]; !ok || slices.Contains(b.Skills, enter.Skill) || !slices.Contains(bardInstruments, enter.Instrument) || !validBardEntrySpells(enter) {
			return nil, fmt.Errorf("a Bard entry names one new skill, one Musical Instrument, two cantrips and four level-one spells")
		}
	} else if enter.Class == "ranger" || enter.Class == "rogue" {
		// A Ranger or Rogue entry names one new class skill (PDF pp. 57 and 61)
		// and no instrument.
		if !slices.Contains(classTraitTable[enter.Class].skills, enter.Skill) || slices.Contains(b.Skills, enter.Skill) || enter.Instrument != "" {
			return nil, fmt.Errorf("a %s entry names one new %s class skill", multiclassLabel(enter.Class), multiclassLabel(enter.Class))
		}
	} else if enter.Skill != "" || enter.Instrument != "" {
		return nil, fmt.Errorf("only a Bard, Ranger or Rogue entry gains a skill, and only a Bard an instrument")
	}
	if a := b.Advancement; len(b.PriorAdvancements) != 0 || a != nil && ((!raising && (a.Entered != enter.Class || a.Raised != "")) || (raising && (a.Raised != enter.Class || a.Entered != "")) || a.Level != level) {
		return nil, fmt.Errorf("invalid saved advancement")
	}
	if druid := enter.Class == "druid" && !raising; (druid && !validDruidLevelOne(enter.PrimalOrder, enter.DruidSpells)) || (!druid && (enter.PrimalOrder != "" || len(enter.DruidSpells) > 0)) {
		return nil, fmt.Errorf("a Druid entry names a Primal Order, its cantrips and four prepared level-one Druid spells")
	}
	levels, total := multiclassLevels(b), 0
	for i, l := range levels {
		if _, ok := multiclassClasses[l.Class]; !ok || l.Level < 1 || l.Level > 20 || slices.ContainsFunc(levels[:i], func(o ClassLevel) bool { return o.Class == l.Class }) {
			return nil, fmt.Errorf("unsupported or repeated class level %s %d", l.Class, l.Level)
		}
		total += l.Level
	}
	if total != level || level > 20 {
		return nil, fmt.Errorf("class levels must add up to the character level")
	}
	// Levels in more than one class need every class's prerequisite.
	if len(levels) > 1 {
		if err := MulticlassEligible(b.Abilities, classNames(levels)...); err != nil {
			return nil, err
		}
	}
	present := append(classNames(levels), enter.Class)
	both := slices.Contains(present, "barbarian") && slices.Contains(present, "monk")
	if (both && m.UnarmoredDefense != "barbarian" && m.UnarmoredDefense != "monk") || (!both && m.UnarmoredDefense != "") {
		return nil, fmt.Errorf("choose one Unarmored Defense only when both the Barbarian and Monk give it")
	}
	return levels, nil
}

// multiclassFeatures are a class's features at its own class level.
func multiclassFeatures(class string, level int) []fixtureFeature {
	switch class {
	case "barbarian":
		var out []fixtureFeature
		for _, f := range []struct {
			level int
			fixtureFeature
		}{
			{1, rage}, {1, fixtureFeature{"weapon-mastery", "Weapon Mastery", "barbarian/weapon-mastery"}}, {1, fixtureFeature{FeatureUnarmoredDefense, "Unarmored Defense", "barbarian/unarmored-defense"}}, {2, dangerSense}, {2, reckless}, {3, primal},
			{5, fixtureFeature{FeatureExtraAttack, "Extra Attack", "barbarian/extra-attack"}}, {5, fixtureFeature{"fast-movement", "Fast Movement", "barbarian/fast-movement"}}, {7, feralInstinct}, {7, pounce},
		} {
			if level >= f.level {
				out = append(out, f.fixtureFeature)
			}
		}
		return out
	case "monk":
		var out []fixtureFeature
		for _, f := range monkFeatures {
			if level >= f.level {
				out = append(out, fixtureFeature{f.id, f.label, f.source})
			}
		}
		return out
	}
	return classCapabilities(class, level)
}

// projectMulticlassFixture derives the isolated multiclass sheet.
func projectMulticlassFixture(sheet *CharacterSheet, b *Build, level, hp, maxHP, xp int) (*CharacterSheet, error) {
	levels, err := validateMulticlass(b, level)
	if err != nil {
		return nil, err
	}
	first := multiclassClasses[b.Class]
	sheet.Scope = fmt.Sprintf("%s%d%s", multiclassScopeHead, level, multiclassScopeTail)
	sheet.Proficiency = derived(term(fmt.Sprintf("Character level %d proficiency (all classes)", level), ProficiencyBonus(level), "character/proficiency"))
	projected := *b
	if b.Advancement != nil && !b.Multiclass.raising() && (b.Multiclass.Enter.Class == "bard" || b.Multiclass.Enter.Class == "ranger" || b.Multiclass.Enter.Class == "rogue") {
		projected.Skills = append(slices.Clone(b.Skills), b.Multiclass.Enter.Skill)
	}
	if err := projectAbilities(sheet, &projected, multiclassLabel(b.Class)+" (first class)", b.Class+"/core-traits", first.saves...); err != nil {
		return nil, err
	}
	con := sheet.Abilities["constitution"].Modifier.Value
	terms := []Term{term(multiclassLabel(b.Class)+" first-level Hit Die", first.die, b.Class+"/core-traits"), term("constitution", con, "character/hit-points")}
	dice, advanced := map[int]int{}, -1
	if b.Advancement != nil {
		advanced = slices.IndexFunc(levels, func(l ClassLevel) bool { return l.Class == b.Multiclass.Enter.Class })
	}
	for i, l := range levels {
		c := multiclassClasses[l.Class]
		dice[c.die] += l.Level
		fixed := l.Level
		if i == 0 {
			fixed--
		}
		if i == advanced {
			fixed--
		}
		if fixed > 0 {
			terms = append(terms, term(fmt.Sprintf("%s levels (fixed %d + Constitution each)", multiclassLabel(l.Class), c.fixed), fixed*max(1, c.fixed+con), "character/level-advancement"))
		}
	}
	if b.Advancement != nil {
		c := multiclassClasses[b.Multiclass.Enter.Class]
		saved, err := classFixture{hitDie: c.die, perLevel: c.fixed}.savedAdvancementTerm(b.Advancement, level, con)
		if err != nil {
			return nil, err
		}
		saved.Label = fmt.Sprintf("%s level %d %s", multiclassLabel(b.Multiclass.Enter.Class), levels[advanced].Level, strings.TrimPrefix(saved.Label, fmt.Sprintf("Level %d HP ", level)))
		terms = append(terms, saved)
	}
	sheet.MaxHP = derived(terms...)
	if maxHP != sheet.MaxHP.Value || hp < 0 || hp > maxHP || xp < clericLevelXP[level] || b.HitDice != level {
		return nil, fmt.Errorf("invalid multiclass fixture vitals or resources")
	}
	sheet.HP = derived(term("Current hit points", hp, "character/hit-points"))
	dex := sheet.Abilities["dexterity"].Modifier.Value
	sheet.Defenses["initiative"] = derived(term("dexterity", dex, "combat/initiative"))
	sheet.Resources = []Resource{}
	for _, die := range []int{12, 10, 8, 6} {
		if dice[die] > 0 {
			sheet.Resources = append(sheet.Resources, Resource{fmt.Sprintf("hit-dice-d%d", die), fmt.Sprintf("Hit Dice (d%d)", die), dice[die], dice[die], prefix + "character/hit-dice"})
		}
	}
	slots, err := MulticlassSpellSlots(levels)
	if err != nil {
		return nil, err
	}
	c, err := multiclassRules()
	if err != nil {
		return nil, err
	}
	casters := 0
	for _, l := range levels {
		if casterTerm(c, l.Class) > 0 {
			casters++
		}
	}
	slotSource := multiclassSource
	if casters == 1 {
		slotSource = prefix + "character/spellcasting"
	}
	for i, n := range slots {
		if n > 0 {
			sheet.Resources = append(sheet.Resources, Resource{fmt.Sprintf("spell-slot-%d", i+1), fmt.Sprintf("Level %d spell slots", i+1), n, n, slotSource})
		}
	}
	// Each class's features at its own class level, listed only. Extra Attack
	// and Unarmored Defense come once, however many classes give them.
	sheet.Capabilities = []Capability{}
	for _, l := range levels {
		if l.Class == "sorcerer" && b.Multiclass.Enter.hasSorcererChoices() {
			entry := b.Multiclass.Enter
			// Before a raise, only the first two spells belong to the old row.
			sheet.Resources = append(sheet.Resources, Resource{FeatureInnateSorcery, "Innate Sorcery", InnateSorceryUses, InnateSorceryUses, innateSorcerySource})
			if points := SorceryPoints(l.Level); points > 0 {
				sheet.Resources = append(sheet.Resources, Resource{ResourceSorceryPoints, "Sorcery Points", points, points, fontOfMagicSource})
			}
			for _, id := range slices.Concat(entry.SorcererCantrips, entry.SorcererSpells[:SorcererPreparedCount(l.Level)]) {
				spell, _ := SorcererListSpell(id)
				sheet.Capabilities = append(sheet.Capabilities, Capability{"prepared-spell-sorcerer-" + id, "Sorcerer entry spell: " + spell.Name, prefix + "spells/" + id, false})
			}
		}
		if l.Class == "wizard" && b.Multiclass.Enter.hasWizardChoices() {
			projectWizardMulticlassScholar(sheet, b.Multiclass.Enter, l.Level)
			projectWizardMulticlassSubclass(sheet, b.Multiclass.Enter, l.Level)
		}
		if l.Class == "bard" && b.Multiclass.Enter.Class == "bard" && b.Multiclass.Enter.BardCantrips != nil {
			uses := BardicInspirationUses(sheet.Abilities["charisma"].Modifier.Value)
			sheet.Resources = append(sheet.Resources, Resource{FeatureBardicInspiration, "Bardic Inspiration (d6)", uses, uses, bardicInspirationSource})
			for _, id := range slices.Concat(b.Multiclass.Enter.BardCantrips, b.Multiclass.Enter.BardSpells) {
				spell, _ := CohortSpellByID(id)
				sheet.Capabilities = append(sheet.Capabilities, Capability{"prepared-spell-bard-" + id, "Bard entry spell: " + spell.Label, prefix + "spells/" + id, false})
			}
		}
		if l.Class == "ranger" {
			uses := FavoredEnemyUses(l.Level)
			sheet.Resources = append(sheet.Resources, Resource{FeatureFavoredEnemy, "Favored Enemy: Hunter's Mark without a slot", uses, uses, favoredEnemySource})
			sheet.Capabilities = append(sheet.Capabilities, Capability{FeatureFavoredEnemy, "Favored Enemy (Hunter's Mark is always prepared)", favoredEnemySource, false})
		}
		if entry := b.Multiclass.Enter; l.Class == "ranger" && entry.Class == "ranger" && validRangerEntry(entry) {
			sheet.Capabilities = append(sheet.Capabilities, Capability{FeatureWeaponMastery, "Ranger Weapon Mastery (" + strings.Join(entry.Masteries, ", ") + ")", RangerMasterySource, false})
			for _, id := range entry.RangerSpells {
				spell, _ := RangerListSpell(id)
				sheet.Capabilities = append(sheet.Capabilities, Capability{"prepared-spell-ranger-" + id, "Ranger entry spell: " + spell.Name, prefix + "spells/" + id, false})
			}
		}
		if entry := b.Multiclass.Enter; l.Class == "druid" && entry.Class == "druid" && validDruidLevelOne(entry.PrimalOrder, entry.DruidSpells) {
			sheet.Capabilities = append(sheet.Capabilities, Capability{"druidic", "Druidic (Speak with Animals is always prepared)", DruidicSource, false})
			projectPrimalOrder(sheet, &FeatureFixture{PrimalOrder: entry.PrimalOrder})
			// The multiclass fixture lists features; it plays none.
			sheet.Capabilities[len(sheet.Capabilities)-1].Playable = false
			for _, id := range entry.DruidSpells {
				spell, _ := DruidListSpell(id)
				sheet.Capabilities = append(sheet.Capabilities, Capability{"prepared-spell-druid-" + id, "Druid entry spell: " + spell.Name, prefix + "spells/" + id, false})
			}
		}
		if c := b.Multiclass.Enter.FighterChoices; l.Class == "fighter" && c != nil {
			sheet.Resources = append(sheet.Resources, Resource{FeatureSecondWind, "Second Wind", 2, 2, secondWindSource})
			sheet.Capabilities = append(sheet.Capabilities, FighterStyleCapabilities(c, 1, "")...)
			label := "Fighter Weapon Mastery (" + strings.Join(c.Masteries, ", ") + ")"
			if i := slices.IndexFunc(sheet.Capabilities, func(c Capability) bool { return c.ID == FeatureWeaponMastery }); i >= 0 {
				sheet.Capabilities[i].Label += " · " + label
			} else {
				sheet.Capabilities = append(sheet.Capabilities, Capability{FeatureWeaponMastery, label, FighterMasterySource, false})
			}
		}
		if l.Class == "druid" && WildShapeUses(l.Level) > 0 {
			sheet.Resources = append(sheet.Resources, Resource{FeatureWildShape, "Wild Shape", WildShapeUses(l.Level), WildShapeUses(l.Level), wildShapeSource})
		}
		if l.Class == "barbarian" {
			uses := rageByLevel[l.Level].uses
			sheet.RageDamage = rageByLevel[l.Level].damage
			sheet.Resources = append(sheet.Resources, Resource{FeatureRage, "Rage", uses, uses, rageSource})
		}
		if l.Class == "monk" {
			// Use the Monk row, independently of total-level proficiency. The
			// isolated multiclass fixture lists features; it does not activate
			// single-class Monk action paths.
			sheet.MonkLevel = l.Level
			projectMonkChoices(sheet, l.Level)
			if bonus := UnarmoredMovementFeet(l.Level); bonus > 0 {
				speed := derived(term("Walking Speed (Human fixture)", humanSpeedFeet, "species/human"), Term{Label: "Unarmored Movement", Value: bonus, SourceID: unarmoredMovementSource})
				if hp == 0 {
					speed = derived(append(speed.Derivation, term("Unconscious: Speed is 0", -speed.Value, "rules-glossary/unconscious"))...)
				}
				sheet.Speed = &speed
			}
			if points := FocusPoints(l.Level); points > 0 {
				sheet.Resources = append(sheet.Resources, Resource{FeatureMonksFocus, "Focus Points", points, points, monksFocusSource})
				dc := derived(Term{Label: "Monk's Focus base", Value: 8, SourceID: monksFocusSource}, term("wisdom", sheet.Abilities["wisdom"].Modifier.Value, "character/ability-modifiers"), term("Proficiency Bonus", sheet.Proficiency.Value, "character/proficiency"))
				sheet.FocusSaveDC = &dc
			}
		}
		for _, f := range multiclassFeatures(l.Class, l.Level) {
			if f.id == FeatureMetamagic && len(b.Multiclass.Enter.Metamagic) > 0 {
				f.label = "Metamagic (" + strings.Join(b.Multiclass.Enter.Metamagic, ", ") + ")"
			}
			if l.Class == "barbarian" && f.id == "weapon-mastery" && len(b.Multiclass.Enter.Masteries) > 0 {
				f.label += " (" + strings.Join(b.Multiclass.Enter.Masteries, ", ") + ")"
			}
			// Monk features already carry full content or character catalogue IDs.
			source := f.source
			if l.Class != "monk" {
				source = prefix + source
			} else if f.id == FeatureMartialArts {
				f.label += fmt.Sprintf(" (d%d)", MartialArtsDie(l.Level))
			}
			if i := slices.IndexFunc(sheet.Capabilities, func(c Capability) bool { return c.ID == f.id }); i >= 0 {
				sheet.Capabilities[i].Label += fmt.Sprintf("; %s's does not stack", multiclassLabel(l.Class))
				continue
			}
			sheet.Capabilities = append(sheet.Capabilities, Capability{f.id, fmt.Sprintf("%s (%s %d)", f.label, multiclassLabel(l.Class), l.Level), source, false})
		}
		if count, highest, err := MulticlassPreparation(l.Class, l.Level); err == nil {
			sheet.Capabilities = append(sheet.Capabilities, Capability{"prepared-spells-" + l.Class, fmt.Sprintf("%s prepares %d spells of levels 1 to %d (own %s level %d table, not the combined slots)", multiclassLabel(l.Class), count, highest, multiclassLabel(l.Class), l.Level), prefix + l.Class + "/spellcasting", false})
		}
	}
	// A Cleric's own level 1 also gives its cantrips and Divine Order (PDF p.
	// 36), listed like the other features: a later-class entry stores no Divine
	// Order choice, so none is played.
	for _, l := range levels {
		if l.Class == "cleric" {
			sheet.Capabilities = append(sheet.Capabilities,
				Capability{"cantrips-cleric", fmt.Sprintf("Cleric knows %d cantrips (own Cleric level %d table)", ClericCantrips(l.Level), l.Level), clericSpellcastingSrc, false},
				Capability{"divine-order-cleric", "Divine Order (Cleric 1: Protector or Thaumaturge; the choice is not stored by a later-class entry)", divineOrderSource, false})
		}
	}
	for _, l := range levels[1:] {
		sheet.Capabilities = append(sheet.Capabilities, Capability{"multiclass-proficiencies-" + l.Class, fmt.Sprintf("%s later-class proficiencies: %s; no saving throws, other skills, tools or starting equipment", multiclassLabel(l.Class), laterGrants(l.Class, b.Multiclass.Enter)), multiclassSource, false})
	}
	sheet.Defenses["armor-class"] = multiclassArmorClass(sheet, levels, b.Multiclass.UnarmoredDefense)
	sheet.Progression = Progression{xp, clericLevelXP[level], 0, prefix + "character/level-advancement"}
	if level < 20 {
		sheet.Progression.NextLevelXP = clericLevelXP[level+1]
	}
	if b.Casting != nil {
		if err := projectWizardMulticlassCasting(sheet, b, level); err != nil {
			return nil, err
		}
	}
	return sheet, nil
}

// multiclassArmorClass is the unarmored Armor Class: one Unarmored Defense
// formula, the chosen one when the Barbarian and Monk both give it.
func multiclassArmorClass(sheet *CharacterSheet, levels []ClassLevel, chosen string) Value {
	base := []Term{term("Unarmored", 10, "armor/unarmored"), term("dexterity", sheet.Abilities["dexterity"].Modifier.Value, "character/ability-modifiers")}
	has := func(class string) bool {
		return slices.ContainsFunc(levels, func(l ClassLevel) bool { return l.Class == class })
	}
	if !has(chosen) {
		chosen = ""
	}
	if chosen == "" && has("barbarian") {
		chosen = "barbarian"
	} else if chosen == "" && has("monk") {
		chosen = "monk"
	}
	switch chosen {
	case "barbarian":
		return derived(append(base, term("constitution (Unarmored Defense)", sheet.Abilities["constitution"].Modifier.Value, "barbarian/unarmored-defense"))...)
	case "monk":
		return derived(append(base, term("wisdom (Unarmored Defense)", sheet.Abilities["wisdom"].Modifier.Value, "monk/unarmored-defense"))...)
	}
	return derived(base...)
}

// multiclassTransition is the fixture's one advancement in its named class,
// entering it at level 1 or raising a class it has by one level, or the reason
// it is unavailable. Either way every class's own prerequisite applies once the
// character has levels in more than one class (PDF p. 24).
func multiclassTransition(b *Build, sheet *CharacterSheet, level int) (LevelTransition, error) {
	if !IsMulticlassFixture(sheet) || b.Advancement != nil || level >= 20 {
		return LevelTransition{}, fmt.Errorf("the isolated multiclass fixture advances its named class once, below level 20")
	}
	class, raising := b.Multiclass.Enter.Class, b.Multiclass.raising()
	if !raising || len(b.Multiclass.Classes) > 1 {
		if err := MulticlassEligible(b.Abilities, append(classNames(b.Multiclass.Classes), class)...); err != nil {
			return LevelTransition{}, err
		}
	}
	if !raising && class == "fighter" && !validFighterEntry(b.Multiclass.Enter.FighterChoices) {
		return LevelTransition{}, fmt.Errorf("entering Fighter requires one Fighting Style and three distinct mastery weapons")
	}
	if !raising && class == "bard" && !validBardEntrySpells(b.Multiclass.Enter) {
		return LevelTransition{}, fmt.Errorf("entering Bard requires two cantrips and four level-one Bard spells")
	}
	if !raising && class == "barbarian" {
		if err := ValidateBarbarianMastery(1, b.Multiclass.Enter.Masteries); err != nil {
			return LevelTransition{}, err
		}
	}
	classLevel := 1
	if raising {
		classLevel += b.Multiclass.Classes[slices.IndexFunc(b.Multiclass.Classes, func(l ClassLevel) bool { return l.Class == class })].Level
	}
	c := multiclassClasses[class]
	sources := []string{prefix + "character/level-advancement", multiclassSource, prefix + class + "/core-traits"}
	if !raising && class == "bard" {
		sources = append(sources, bardRowSources(1)...)
	}
	// A single-class HP adapter may still exercise the die alone. A
	// later-class Sorcerer must have complete choices before confirmation.
	if class == "sorcerer" && (!raising || len(b.Multiclass.Classes) > 1 || b.Multiclass.Enter.hasSorcererChoices()) {
		if !validSorcererEntryChoices(b.Multiclass.Enter, classLevel) {
			return LevelTransition{}, fmt.Errorf("choose the cantrips, spells and Metamagic required for Sorcerer level %d", classLevel)
		}
		sources = append(sources, fmt.Sprintf("%slevel/sorcerer/%d", subclassCatalogue, classLevel), sorcererSpellcastingSource, innateSorcerySource)
		if classLevel == 2 {
			sources = append(sources, fontOfMagicSource, metamagicSource)
		}
	}
	if class == "wizard" && (!raising || len(b.Multiclass.Classes) > 1 || b.Multiclass.Enter.hasWizardChoices()) {
		if !validWizardEntryChoices(b, classLevel) {
			return LevelTransition{}, wizardEntryChoiceError(classLevel)
		}
		sources = append(sources, wizardRowSources(classLevel)...)
		if b.Multiclass.Enter.WizardSubclass == Evoker && classLevel >= subclassLevel {
			sources = append(sources, subclassCatalogue+"subclass/wizard/"+Evoker+"/identity", subclassCatalogue+"feature/wizard/"+Evoker+"/evocation-savant", EvokerPotentAttackSource)
		}
	}
	if class == "druid" && raising {
		sources = append(sources, druidRowSources(classLevel)...)
	}
	return LevelTransition{class, multiclassLabel(class), level, c.die, c.fixed, sources, false, !raising, raising, classLevel}, nil
}

// MulticlassEntryReason says why the multiclass fixture cannot enter its
// class now, or "" when it can once the XP is earned.
func MulticlassEntryReason(b *Build, sheet *CharacterSheet, level int) string {
	if b == nil || b.Multiclass == nil {
		return ""
	}
	if _, err := multiclassTransition(b, sheet, level); err != nil {
		return err.Error()
	}
	return ""
}

// MulticlassHitDie is the Hit Die of an admitted class, or 0.
func MulticlassHitDie(class string) int { return multiclassClasses[class].die }

// MulticlassEntryGrants names the proficiencies the fixture's entry gives.
func MulticlassEntryGrants(b *Build) string {
	if b == nil || b.Multiclass == nil {
		return ""
	}
	return laterGrants(b.Multiclass.Enter.Class, b.Multiclass.Enter)
}

// laterGrants names a later class's proficiencies; a Bard's skill and
// instrument are named only for the entry that chose them.
func laterGrants(class string, enter MulticlassEntry) string {
	if class == "bard" && enter.Class == "bard" {
		return fmt.Sprintf("light-armor, %s skill, %s", enter.Skill, enter.Instrument)
	}
	grants, err := MulticlassProficiencies(class)
	if err != nil || len(grants) == 0 {
		return "none"
	}
	if (class == "ranger" || class == "rogue") && enter.Class == class && enter.Skill != "" {
		grants = slices.Replace(slices.Clone(grants), slices.Index(grants, "class-skill"), slices.Index(grants, "class-skill")+1, enter.Skill+" skill")
	}
	return strings.Join(grants, ", ")
}
