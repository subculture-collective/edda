package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// The Fighter table (SRD 5.2.1 pp. 47–49, adapted). Repeated resource
// features cite their own source again when their capacity increases.
var fighterRows = [21][]string{
	1:  {"fighting-style", "second-wind", "weapon-mastery"},
	2:  {"action-surge", "tactical-mind"},
	3:  {"fighter-subclass"},
	4:  {"ability-score-improvement"},
	5:  {"extra-attack", "tactical-shift"},
	6:  {"ability-score-improvement"},
	8:  {"ability-score-improvement"},
	9:  {"indomitable", "tactical-master"},
	11: {"two-extra-attacks"},
	12: {"ability-score-improvement"},
	13: {"indomitable", "studied-attacks"},
	14: {"ability-score-improvement"},
	16: {"ability-score-improvement"},
	17: {"action-surge", "indomitable"},
	19: {"epic-boon"},
	20: {"three-extra-attacks"},
}

const fighterFeatureSource = subclassCatalogue + "feature/fighter/"

func validFighterRow(b *Build, level int) bool {
	f := b.Features
	c := f.FighterChoices
	if level < 1 || level > 20 || b.Class != "fighter" || !f.Entitled || f.Profile != FeatureFixtureProfile || b.Multiclass != nil || b.CreationChoices != nil || b.FeatSelection != nil || b.Monk != nil || b.Barbarian != nil || b.Bard != nil || f.BarbarianChoices != nil || f.ArmorClass != 0 {
		return false
	}
	if (level < 3 && f.Subclass != "") || (level >= 3 && f.Subclass != "champion") || (c.Champion && level != 2) {
		return false
	}
	if a := b.Advancement; a != nil && (a.Level != level || a.Entered != "" || a.Raised != "") {
		return false
	}
	if !correctMasteryKinds(c.Masteries, FighterMasteryWeapons(), fighterMasteryCount(level)) {
		return false
	}
	if c.NextMastery != "" && (level == 20 || !correctMasteryKinds(append(slices.Clone(c.Masteries), c.NextMastery), FighterMasteryWeapons(), fighterMasteryCount(level+1))) {
		return false
	}
	return ValidateFighterChoices(c, level, f.Subclass) == nil
}

func validFighterEntry(c *FighterChoices) bool {
	return c != nil && !c.Champion && c.Replacement == "" && c.NextMastery == "" && c.AdditionalStyle == "" && ValidateFighterChoices(c, 1, "") == nil && correctMasteryKinds(c.Masteries, FighterMasteryWeapons(), 3)
}

func fighterAdvance(t LevelTransition, b *Build) (LevelTransition, bool) {
	var c *FighterChoices
	if t.Entry {
		c = b.Multiclass.Enter.FighterChoices
		if !validFighterEntry(c) {
			return LevelTransition{}, false
		}
	} else {
		c = b.Features.FighterChoices
		if c == nil || !validFighterRow(b, t.From) || requiredFighterChoices(c, t.From, b.Features.Subclass) != nil {
			return LevelTransition{}, false
		}
		t.ClassLevel = t.From + 1
	}
	l := t.ClassLevel
	t.sources = append(t.sources, fmt.Sprintf("%slevel/fighter/%d", subclassCatalogue, l))
	for _, id := range fighterRows[l] {
		t.sources = append(t.sources, fighterFeatureSource+id)
	}
	champion, _ := classSubclass("fighter")
	if l == 3 {
		t.sources = append(t.sources, champion.SourceID())
	}
	for _, feature := range champion.Features {
		if feature.Level == l {
			t.sources = append(t.sources, champion.FeatureSourceID(feature.ID))
		}
	}
	if t.Entry || c.NextMastery != "" {
		t.sources = append(t.sources, FighterMasterySource)
	}
	if t.Entry || c.Replacement != "" {
		t.sources = append(t.sources, subclassCatalogue+"choice/fighter/fighting-style", featCatalogue+c.Style)
	}
	if c.Replacement != "" {
		t.sources = append(t.sources, featCatalogue+c.Replacement)
	}
	if l == 7 {
		t.sources = append(t.sources, subclassCatalogue+"choice/fighter/champion/additional-fighting-style", featCatalogue+c.AdditionalStyle)
	}
	return t, true
}

func projectFighterProgression(sheet *CharacterSheet, b *Build, level, hp int) error {
	f := b.Features
	c := f.FighterChoices
	held := heldStyles(b, level)
	for _, style := range FighterStyleCapabilities(c, level, f.Subclass) {
		if slices.ContainsFunc(held, func(t SelectedFeat) bool { return featCapabilityID(t.Feat) == style.ID }) {
			sheet.Capabilities = append(sheet.Capabilities, style)
		}
	}
	armor := b.Armor
	if armor == "none" {
		armor = ""
	}
	ac, err := featArmorClass(sheet, &FeatSelectionFixture{Armor: armor, Shield: b.Shield}, ArmorTraining(b), hasStyle(b, level, "defense"))
	if err != nil {
		return err
	}
	sheet.Defenses["armor-class"] = ac
	speed := derived(speciesSpeedTerm(b))
	if hp == 0 {
		speed = derived(append(speed.Derivation, term("Unconscious: Speed is 0", -speed.Value, "rules-glossary/unconscious"))...)
	}
	sheet.Speed = &speed
	sheet.Capabilities = append(sheet.Capabilities, Capability{FeatureWeaponMastery, "Weapon Mastery (" + strings.Join(c.Masteries, ", ") + ")", FighterMasterySource, true})
	if level < 20 && fighterMasteryCount(level+1) > len(c.Masteries) {
		for _, weapon := range FighterMasteryWeapons() {
			if !slices.Contains(c.Masteries, weapon) {
				sheet.FighterMasteryOptions = append(sheet.FighterMasteryOptions, weapon)
			}
		}
	}
	if level >= 3 {
		champion, _ := classSubclass("fighter")
		projectSubclassFeatures(sheet, champion, level)
	}
	for _, l := range asiLevels("fighter") {
		if level >= l {
			sheet.Capabilities = append(sheet.Capabilities, Capability{fmt.Sprintf("ability-score-improvement-%d", l), fmt.Sprintf("Ability Score Improvement or another feat (level %d)", l), fighterFeatureSource + "ability-score-improvement", false})
		}
	}
	if level >= 19 {
		sheet.Capabilities = append(sheet.Capabilities, Capability{"epic-boon", "Epic Boon or another feat", fighterFeatureSource + "epic-boon", false})
	}
	return nil
}

// FighterSummary names the staged choices before either HP decision is saved.
func (t LevelTransition) FighterSummary(b *Build) string {
	name := func(id string) string {
		f, _ := fighterStyle(id)
		return f.name
	}
	if t.Entry {
		c := b.Multiclass.Enter.FighterChoices
		return fmt.Sprintf("Fighting Style: %s. Second Wind: 2 uses. Master %s.", name(c.Style), strings.Join(c.Masteries, ", "))
	}
	c := b.Features.FighterChoices
	l := t.ClassLevel
	text := ""
	if b.part == nil {
		text = fmt.Sprintf("Fighter level %d requires %d total XP. ", l, t.XP())
	}
	text += fmt.Sprintf("Capacities: Second Wind %d, Action Surge %d, Indomitable %d, Weapon Mastery %d.", SecondWindUses(l), ActionSurgeCapacity(l), IndomitableUses(l), fighterMasteryCount(l))
	if c.Replacement != "" {
		text += " Replace " + name(c.Style) + " with " + name(c.Replacement) + "."
	} else if !wishedAway(b, fightingStyleGrant) {
		text += " Keep Fighting Style: " + name(c.Style) + "."
	}
	if c.NextMastery != "" {
		text += " Add mastery of " + c.NextMastery + "."
	}
	if l == 3 {
		text += " Confirm Champion."
	}
	if l == 7 {
		text += " Additional Fighting Style: " + name(c.AdditionalStyle) + "."
	}
	for _, id := range fighterRows[l] {
		if id == "fighter-subclass" || (id == "indomitable" && l > 9) || (id == "action-surge" && l > 2) {
			continue
		}
		text += " Gain " + strings.ReplaceAll(id, "-", " ") + "."
	}
	champion, _ := classSubclass("fighter")
	for _, g := range champion.Features {
		if g.Level == l && l != 7 {
			text += " Gain " + g.Name + "."
		}
	}
	if slices.Contains(asiLevels("fighter"), l) || l == 19 {
		text += " " + chooseFeatAfter + "."
	}
	return text
}

// BindAdvancementChoice stages a player's caster or Fighter choices on the request's
// private build. Both preview and confirmation decode the same intent.
// Bare HP choices keep the Fighter fixture's reviewed choices on retries.
func BindAdvancementChoice(b *Build, level int, entry string) (string, error) {
	parts := strings.Split(entry, "+")
	if parts[0] != "fixed" && parts[0] != "roll" {
		return "", fmt.Errorf("choose fixed or rolled HP")
	}
	if isArcaneCaster(b) && b.Class == "wizard" {
		return parts[0], bindWizardStep(b, level, parts[1:])
	}
	if isClericCaster(b) {
		return parts[0], bindClericStep(b, level, parts[1:])
	}
	if isSorcererCaster(b) {
		return parts[0], bindSorcererStep(b, level, parts[1:])
	}
	if isRangerCaster(b) {
		return parts[0], bindRangerStep(b, level, parts[1:])
	}
	if isWarlockCaster(b) {
		return parts[0], bindWarlockStep(b, level, parts[1:])
	}
	if isDruidCaster(b) {
		return parts[0], bindDruidStep(b, level, parts[1:])
	}
	if isBardCaster(b) {
		return parts[0], bindBardStep(b, level, parts[1:])
	}
	if b != nil && b.Class == "barbarian" && b.Features != nil && b.Features.BarbarianChoices != nil {
		return parts[0], bindBarbarianStep(b, level, parts[1:])
	}
	if len(parts) == 1 {
		if b != nil && b.Class == "fighter" && b.Features != nil && b.Features.FighterChoices != nil && level >= 1 && level < 20 {
			if err := requiredFighterChoices(b.Features.FighterChoices, level, b.Features.Subclass); err != nil {
				return "", err
			}
		}
		return parts[0], nil
	}
	if b == nil || b.Class != "fighter" || b.Features == nil || b.Features.FighterChoices == nil || level < 1 || level >= 20 || len(parts) > 3 {
		return "", fmt.Errorf("choose a Fighting Style only when gaining a Fighter level")
	}
	c := cloneFighterChoices(b.Features.FighterChoices)
	if parts[1] == "" {
		return "", fmt.Errorf("keep or replace the current Fighting Style")
	}
	c.Replacement = parts[1]
	if c.Replacement == "keep" {
		c.Replacement = ""
	}
	if len(parts) == 3 {
		switch level {
		case 2:
			if parts[2] != "champion" {
				return "", fmt.Errorf("choose Champion to gain Fighter level 3")
			}
			c.Champion = true
		case 3, 9, 15:
			weapon := strings.ReplaceAll(parts[2], "_", " ")
			names := FighterMasteryWeapons()
			index := slices.IndexFunc(names, func(name string) bool { return strings.EqualFold(name, weapon) })
			if index < 0 || slices.Contains(c.Masteries, names[index]) {
				return "", fmt.Errorf("choose a different proficient weapon kind for Weapon Mastery")
			}
			c.NextMastery = names[index]
		case 6:
			c.AdditionalStyle = parts[2]
		default:
			return "", fmt.Errorf("no additional Fighter choice at this level")
		}
	}
	if err := requiredFighterChoices(c, level, b.Features.Subclass); err != nil {
		return "", err
	}
	if reason := wishedStyleReason(b, c); reason != "" {
		return "", playerError(reason)
	}
	b.Features.FighterChoices = c
	return parts[0], nil
}

func requiredFighterChoices(c *FighterChoices, level int, subclass string) error {
	if level == 2 && !c.Champion {
		return fmt.Errorf("choose Champion to gain Fighter level 3")
	}
	if fighterMasteryCount(level+1) > len(c.Masteries) && c.NextMastery == "" {
		return fmt.Errorf("choose an additional Weapon Mastery for Fighter level %d", level+1)
	}
	return ValidateFighterStyleAdvance(c, level, subclass)
}
