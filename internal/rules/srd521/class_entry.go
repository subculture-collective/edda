package srd521

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// Taking a level in any class: raising one the character has, or entering a new
// one (SRD 5.2.1 PDF pp. 24-26).

// ClassOption is a class the character can take its next level in.
type ClassOption struct {
	Class string `json:"class"`
	Label string `json:"label"`
	// Level is the class level it gives. At level 1 the class is new.
	Level  int `json:"level"`
	HitDie int `json:"hit_die"`
	// Gives lists the proficiencies a new class gives.
	Gives string `json:"gives,omitempty"`
	// Reason says why the class isn't open, for example a low ability score.
	Reason  string              `json:"reason,omitempty"`
	Choices []ClassOptionChoice `json:"choices"`
}

// ClassOptionChoice is one choice the level asks for.
type ClassOptionChoice struct {
	CasterLevelChoice
	// Needs is another choice, such as "order/thaumaturge", without which this
	// one isn't made.
	Needs string `json:"needs,omitempty"`
}

// classEntrySeparator parts the class from its choices, as in
// "wizard:fixed+cantrip/light/…". Without it a level is in the only class.
const classEntrySeparator = ":"

// AdvancementClass splits a level's entry into the class it names, or "", and
// the choices.
func AdvancementClass(entry string) (class, choices string) {
	// An invocation's own colon comes after a "+".
	head, _, _ := strings.Cut(entry, "+")
	if class, _, ok := strings.Cut(head, classEntrySeparator); ok {
		return class, entry[len(class)+len(classEntrySeparator):]
	}
	return "", entry
}

// ClassOptions lists every class for the character's next level: its own
// first, then the others with what entering them asks for.
func ClassOptions(b *Build, sheet *CharacterSheet, level int) []ClassOption {
	if b == nil || level >= 20 || b.Features == nil && b.Monk == nil || b.Multiclass != nil || !IsClassFeatureFixture(sheet) {
		return nil
	}
	levels := b.Levels(level)
	out := make([]ClassOption, 0, len(classLabelOrder))
	for _, l := range levels {
		option := ClassOption{Class: l.Class, Label: featureClassLabels[l.Class], Level: l.Level + 1, HitDie: classTraitTable[l.Class].hitDie, Choices: []ClassOptionChoice{}}
		part, _ := b.Part(l.Class, level)
		view := sheet.As(l.Class)
		groups := fighterLevelChoices(part, l.Level)
		if of := view.choicesFor(l.Class); of != nil {
			groups = *of
		}
		for _, g := range groups {
			option.Choices = append(option.Choices, ClassOptionChoice{CasterLevelChoice: g})
		}
		out = append(out, option)
	}
	held := classNames(levels)
	for _, class := range classLabelOrder {
		if slices.Contains(held, class) {
			continue
		}
		option := ClassOption{Class: class, Label: featureClassLabels[class], Level: 1, HitDie: classTraitTable[class].hitDie, Gives: laterProficiencies(class), Choices: b.entryChoices(sheet, class, level)}
		if err := MulticlassEligible(b.Abilities, append(slices.Clone(held), class)...); err != nil {
			option.Reason, option.Choices = err.Error()+".", []ClassOptionChoice{}
		}
		out = append(out, option)
	}
	return out
}

var classLabelOrder = sortedKeys(featureClassLabels)

// laterProficiencies names what a class gives a character that already has
// another.
func laterProficiencies(class string) string {
	given, _ := MulticlassProficiencies(class)
	names := make([]string, len(given))
	for i, id := range given {
		names[i] = strings.ReplaceAll(id, "-", " ")
	}
	return strings.Join(names, ", ")
}

// fighterLevelChoices are the choices of a Fighter's next level, which its own
// form asks for in another way.
func fighterLevelChoices(b *Build, level int) []CasterLevelChoice {
	if b == nil || b.Class != "fighter" || b.Features == nil || b.Features.FighterChoices == nil {
		return nil
	}
	c := b.Features.FighterChoices
	whole, total := b.entire(level)
	open := []string{}
	for _, f := range feats {
		if f.category == FeatFightingStyle && !hasStyle(whole, total, f.id) {
			open = append(open, f.id)
		}
	}
	groups := []CasterLevelChoice{{"replace-style", "Replace your Fighting Style", 1, open, []string{c.Style}}}
	if level == 2 {
		groups = append(groups, CasterLevelChoice{"subclass", "Subclass", 1, []string{"champion"}, nil})
	}
	if level == 6 {
		groups = append(groups, CasterLevelChoice{"style", "Additional Fighting Style", 1, open, nil})
	}
	if fighterMasteryCount(level+1) > len(c.Masteries) {
		groups = append(groups, CasterLevelChoice{"mastery", "New Weapon Mastery", 1, weaponOptions(FighterMasteryWeapons(), c.Masteries), nil})
	}
	return groups
}

// weaponOptions are the entries of weapon kinds not held yet.
func weaponOptions(names, held []string) []string {
	out := []string{}
	for _, name := range names {
		if !slices.Contains(held, name) {
			out = append(out, strings.ReplaceAll(name, " ", "_"))
		}
	}
	return out
}

// fighterEntry puts a Fighter level's choices in the order its own rules read.
func fighterEntry(choices string) string {
	method, rest, _ := strings.Cut(choices, "+")
	style, more := "keep", ""
	for _, part := range strings.Split(rest, "+") {
		verb, id, _ := strings.Cut(part, "/")
		switch verb {
		case "replace-style":
			_, style, _ = strings.Cut(id, "/")
		case "subclass", "style", "mastery":
			more = "+" + id
		case "":
		default:
			return choices
		}
	}
	return method + "+" + style + more
}

// entryVerbs are the choices of a class's first level by the field creation
// keeps them in, in the order they are asked.
var entryVerbs = map[string]string{
	"order": "order", "cantrips": "cantrip", "book": "spellbook", "prepared": "prepared", "style": "style", "masteries": "mastery",
	"expertise": "expertise", "language": "language", "invocation": "invocation", "instruments": "instrument",
}

// entryChoices are what the first level in class asks of this character.
func (b *Build) entryChoices(sheet *CharacterSheet, class string, level int) []ClassOptionChoice {
	out := []ClassOptionChoice{}
	add := func(verb, label string, count int, options []string, needs string) {
		out = append(out, ClassOptionChoice{CasterLevelChoice{verb, label, count, options, nil}, needs})
	}
	trained := func(skill string) bool {
		return slices.Contains(b.Skills, skill) || b.Features != nil && slices.Contains(b.Features.LoreSkills, skill)
	}
	skills := slices.DeleteFunc(slices.Clone(classTraitTable[class].skills), trained)
	if given, _ := MulticlassProficiencies(class); slices.ContainsFunc(given, func(id string) bool { return strings.Contains(id, "skill") }) {
		add("skill", "Skill", 1, skills, "")
	}
	for _, p := range startingPicks(class) {
		verb, ok := entryVerbs[p.Field]
		if !ok {
			continue // the class's starting skills and tools are its first character's
		}
		options, count, label := make([]string, 0, len(p.Options)), p.Count, strings.ToUpper(p.Label[:1])+p.Label[1:]
		for _, o := range p.Options {
			options = append(options, o.ID)
		}
		switch verb {
		case "expertise":
			options = slices.DeleteFunc(slices.Concat(b.Skills, skills), func(skill string) bool {
				_, ok := skillAbilities[skill]
				return !ok || b.expert(skill)
			})
			if b.Features != nil {
				options = append(options, b.Features.LoreSkills...)
			}
			slices.Sort(options)
			options = slices.Compact(options)
		case "mastery":
			options = weaponOptions(options, nil)
		case "style":
			options = slices.DeleteFunc(options, func(id string) bool { return hasStyle(b, level, id) })
		case "instrument":
			count, label = 1, "Musical instrument you are proficient with"
		case "language":
			options = slices.DeleteFunc(options, func(name string) bool { return slices.Contains(sheet.Languages, name) })
			for i, name := range options {
				options[i] = strings.TrimPrefix(languageEntry(name), "language-")
			}
		}
		add(verb, label, count, options, "")
		if p.Extra != nil {
			add("extra-"+verb, "Extra cantrip of the "+creationOrders[p.Extra.Option], p.Extra.Count, options, "order/"+p.Extra.Option)
		}
	}
	return out
}

// entryPicks reads "verb/option/…" entries against the offered choices.
func entryPicks(groups []ClassOptionChoice, entries []string, label string) (map[string][]string, error) {
	picks := map[string][]string{}
	for _, entry := range entries {
		parts := strings.Split(entry, "/")
		i := slices.IndexFunc(groups, func(g ClassOptionChoice) bool { return g.Verb == parts[0] })
		if i < 0 || len(parts) < 2 {
			return nil, playerError(fmt.Sprintf("Entering %s offers no such choice.", label))
		}
		picks[parts[0]] = append(picks[parts[0]], parts[1:]...)
	}
	for _, g := range groups {
		need := g.Count
		if verb, id, ok := strings.Cut(g.Needs, "/"); ok && !slices.Contains(picks[verb], id) {
			need = 0
		}
		picked := picks[g.Verb]
		if len(picked) != need {
			return nil, playerError(fmt.Sprintf("Entering %s: choose %d for %s.", label, need, g.Label))
		}
		for i, id := range picked {
			if !slices.Contains(g.Options, id) || slices.Contains(picked[:i], id) {
				return nil, playerError(fmt.Sprintf("Entering %s: %q can’t be chosen for %s.", label, id, g.Label))
			}
		}
	}
	if extra := picks["extra-cantrip"]; len(extra) > 0 {
		for _, id := range extra {
			if slices.Contains(picks["cantrip"], id) {
				return nil, playerError("Choose different cantrips.")
			}
		}
		picks["cantrip"] = append(picks["cantrip"], extra...)
	}
	for _, id := range picks["prepared"] {
		if book := picks["spellbook"]; len(book) > 0 && !slices.Contains(book, id) {
			return nil, playerError("Prepare spells from the spellbook you are choosing.")
		}
	}
	return picks, nil
}

// entryRecord is the class's own level 1 record with these choices, and what
// the character's list of classes keeps of them.
func (b *Build) entryRecord(class string, picks map[string][]string) (*Build, ClassShare, error) {
	one := func(verb string) string { return cmp.Or(append(slices.Clone(picks[verb]), "")...) }
	kinds := make([]string, 0, 3)
	for _, id := range picks["mastery"] {
		kinds = append(kinds, strings.ReplaceAll(id, "_", " "))
	}
	share := ClassShare{Gained: slices.Concat(picks["skill"], picks["instrument"])}
	f := &FeatureFixture{Profile: FeatureFixtureProfile, Entitled: true}
	entry := &Build{Class: class, Abilities: b.Abilities, Skills: slices.Concat(b.Skills, picks["skill"]), Armor: "none", HitDice: 1, Features: f}
	if b.Features != nil {
		entry.Skills = append(entry.Skills, b.Features.LoreSkills...)
	}
	spells := slices.Concat(picks["cantrip"], picks["prepared"])
	switch class {
	case "barbarian":
		f.BarbarianChoices = &BarbarianChoices{Masteries: kinds}
	case "bard":
		f.BardInstruments = picks["instrument"]
	case "cleric":
		f.DivineOrder = one("order")
	case "druid":
		f.DruidUnarmored, f.PrimalOrder = true, one("order")
	case "fighter":
		f.FighterChoices = &FighterChoices{Style: one("style"), Masteries: kinds}
	case "monk":
		entry.Features, entry.Monk = nil, &MonkFixture{Profile: MonkFixtureProfile, Entitled: true}
	case "paladin", "ranger":
		share.Masteries = kinds
	case "rogue":
		share.Masteries = kinds
		if err := ChooseRogueExpertise(entry, 1, picks["expertise"]); err != nil {
			return nil, share, err
		}
		i := slices.IndexFunc(rogueStartingLanguages(), func(name string) bool { return languageEntry(name) == "language-"+one("language") })
		if i < 0 {
			return nil, share, playerError("Choose a language besides Thieves’ Cant.")
		}
		if _, err := ChooseRogueLanguage(entry, 1, rogueStartingLanguages()[i], nil); err != nil {
			return nil, share, err
		}
		share.Gained = append(share.Gained, "thieves-tools")
	case "sorcerer":
		f.SorcererTraining = true
	case "warlock":
		features, casting, err := warlockFirstLevel(b.Abilities, one("invocation"), picks["cantrip"], picks["prepared"])
		if err != nil {
			return nil, share, err
		}
		entry.Features, entry.Casting = features, casting
		return entry, share, nil
	case "wizard":
		book, err := InitialSpellbook(picks["cantrip"], picks["spellbook"])
		if err != nil {
			return nil, share, err
		}
		book.Prepared = picks["prepared"]
		f.WizardTraining, f.Spellbook, spells = true, book, nil
	}
	if profile := castProfiles[class]; profile != "" {
		entry.Casting = &CastingBuild{Verbal: true, Somatic: true, Focus: class != "druid" && class != "wizard", SpellCohort: &SpellCohortFixture{Profile: profile, Entitled: true, Spells: append([]string{}, spells...)}}
	}
	return entry, share, nil
}

// GainClassLevel gives the character its next level in the class that entry
// names, "class:fixed+…" or "class:roll+…", and returns the changed record. A
// class the character doesn't have yet starts at level 1.
func GainClassLevel(b *Build, sheet *CharacterSheet, level int, entry string, dice Dice) (*AdvancementReceipt, *Build, error) {
	class, choices := AdvancementClass(entry)
	options := ClassOptions(b, sheet, level)
	i := slices.IndexFunc(options, func(o ClassOption) bool { return o.Class == class })
	switch {
	case i < 0:
		return nil, nil, playerError("Choose one of the twelve classes for this level.")
	case options[i].Reason != "":
		return nil, nil, playerError(options[i].Reason)
	case sheet.Progression.CurrentXP < clericLevelXP[level+1]:
		return nil, nil, playerError(fmt.Sprintf("Level %d needs %d XP.", level+1, clericLevelXP[level+1]))
	}
	var receipt *AdvancementReceipt
	var next *Build
	var err error
	if options[i].Level == 1 {
		receipt, next, err = b.enter(sheet, level, options[i], choices, dice)
	} else {
		if class == "fighter" {
			choices = fighterEntry(choices)
		}
		next = b.copied()
		receipt, err = next.RaiseClass(sheet, level, class, choices, dice)
	}
	if err != nil {
		return nil, nil, err
	}
	if reason := next.repeatedStyle(level + 1); reason != "" {
		return nil, nil, playerError(reason)
	}
	return receipt, next, nil
}

// AdvanceIn gives the character its next level: in the class that entry names,
// or in its only class. It returns the changed record.
func AdvanceIn(b *Build, sheet *CharacterSheet, level int, entry string, dice Dice) (*AdvancementReceipt, *Build, error) {
	if class, _ := AdvancementClass(entry); class != "" || b.Multi() {
		return GainClassLevel(b, sheet, level, entry, dice)
	}
	hp, err := BindAdvancementChoice(b, level, entry)
	if err != nil {
		return nil, nil, err
	}
	receipt, err := Advance(b, sheet, level, hp, dice)
	return receipt, b, err
}

// ClassLevelText says what the level that entry names gives, before it is
// taken, and the rules behind it.
func ClassLevelText(b *Build, sheet *CharacterSheet, level int, entry string) (lines, sources []string, err error) {
	class, choices := AdvancementClass(entry)
	method, rest, _ := strings.Cut(choices, "+")
	if method != "fixed" && method != "roll" {
		return nil, nil, playerError(classLevelNeeds(ClassOptions(b, sheet, level), class))
	}
	fixed := class + classEntrySeparator + "fixed"
	if rest != "" {
		fixed += "+" + rest
	}
	r, next, err := GainClassLevel(b, sheet, level, fixed, nil)
	if err != nil {
		return nil, nil, err
	}
	gained, err := next.gainedFeatures(sheet, class, level+1)
	if err != nil {
		return nil, nil, err
	}
	die := classTraitTable[class].hitDie
	text := fmt.Sprintf("%s level %d. Character level %d to %d, Proficiency Bonus +%d to +%d. Gain one d%d Hit Die. Keep current HP, spent uses and spent slots.",
		featureClassLabels[class], r.ClassLevel, r.LevelBefore, r.LevelAfter, ProficiencyBonus(r.LevelBefore), ProficiencyBonus(r.LevelAfter), die)
	told := false
	for _, more := range []string{r.WizardChoices, r.ClericChoices, r.SorcererChoices, r.BardChoices, r.WarlockChoices, r.ClassChoices, r.FighterChoices} {
		if more != "" {
			told = true
			text += " " + more
		}
	}
	// The choices of a class the character has already name its new features.
	if len(gained) > 0 && (r.Entered != "" || !told) {
		text += " New: " + strings.Join(gained, ", ") + "."
	}
	hp := fmt.Sprintf("Fixed HP: %d + Constitution (minimum 1) added to maximum HP.", die/2+1)
	if method == "roll" {
		hp = fmt.Sprintf("Rolled HP: d%d + Constitution (minimum 1); roll only on confirmation and save the result.", die)
	}
	return []string{text, hp}, r.SourceIDs, nil
}

// classLevelNeeds says how to take the next level in class and lists what it
// asks for.
func classLevelNeeds(options []ClassOption, class string) string {
	i := slices.IndexFunc(options, func(o ClassOption) bool { return o.Class == class })
	if i < 0 {
		return "Choose one of the twelve classes for this level."
	}
	o := options[i]
	if o.Reason != "" {
		return o.Reason
	}
	text := fmt.Sprintf("%s level %d: choose fixed or rolled Hit Points", o.Label, o.Level)
	for _, g := range o.Choices {
		count := fmt.Sprintf("choose %d", g.Count)
		if len(g.Replace) > 0 {
			count = "optional, OLD/NEW; OLD: " + strings.Join(g.Replace, ", ")
		}
		if g.Needs != "" {
			count += ", with " + g.Needs
		}
		text += fmt.Sprintf(".\n%s (%s; %s): %s", g.Label, g.Verb, count, strings.Join(g.Options, ", "))
	}
	return text + "."
}

// gainedFeatures names what the class has at this character level and before,
// the sheet of the level below, doesn't.
func (b *Build) gainedFeatures(before *CharacterSheet, class string, level int) ([]string, error) {
	raw, err := json.Marshal(map[string]any{"srd521": b, "srd521_creation": map[string]string{"background": before.background}})
	if err != nil {
		return nil, err
	}
	hp, err := featHitPoints(b, level, b.Abilities["constitution"])
	if err != nil {
		return nil, err
	}
	after, err := Project(raw, level, hp, hp, before.Progression.CurrentXP)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, c := range after.As(class).Capabilities {
		if !slices.ContainsFunc(before.Capabilities, func(h Capability) bool { return h.ID == c.ID }) {
			out = append(out, c.Label)
		}
	}
	return out, nil
}

// enter gives the first level in a new class.
func (b *Build) enter(sheet *CharacterSheet, level int, option ClassOption, choices string, dice Dice) (*AdvancementReceipt, *Build, error) {
	parts := strings.Split(choices, "+")
	gain := Advancement{Choice: parts[0], Die: option.HitDie/2 + 1, Entered: option.Class}
	switch {
	case gain.Choice == "roll" && dice != nil:
		gain.Die = dice.Intn(option.HitDie) + 1
		if gain.Die < 1 || gain.Die > option.HitDie {
			return nil, nil, fmt.Errorf("invalid HP die")
		}
	case gain.Choice != "fixed":
		return nil, nil, playerError("Choose fixed or rolled Hit Points.")
	}
	gain.HPGain = max(1, gain.Die+abilityModifier(sheet.buildConstitutionScore())) + speciesHP(b, 1)
	picks, err := entryPicks(option.Choices, parts[1:], option.Label)
	if err != nil {
		return nil, nil, err
	}
	entry, share, err := b.entryRecord(option.Class, picks)
	if err != nil {
		return nil, nil, err
	}
	next, err := b.Join(entry, level, gain, share)
	if err != nil {
		return nil, nil, err
	}
	return &AdvancementReceipt{
		RulesVersion: "srd-5.2.1", Kind: AdvanceLevel, Class: option.Class, Advancement: *next.Advancement, ClassLevel: 1, ClassChoices: entrySummary(option, picks),
		LevelBefore: level, LevelAfter: level + 1, MaxHPBefore: sheet.MaxHP.Value, MaxHPAfter: sheet.MaxHP.Value + gain.HPGain,
		SourceIDs: []string{multiclassSource, prefix + "character/level-advancement", prefix + option.Class + "/core-traits", subclassCatalogue + "level/" + option.Class + "/1"},
	}, next, nil
}

// entrySummary says what entering a class gives and what was chosen.
func entrySummary(option ClassOption, picks map[string][]string) string {
	out := "Proficiencies: none."
	if option.Gives != "" {
		out = "Proficiencies: " + option.Gives + "."
	}
	for _, g := range option.Choices {
		if picked := picks[g.Verb]; len(picked) > 0 && !strings.HasPrefix(g.Verb, "extra-") {
			names := make([]string, len(picked))
			for i, id := range picked {
				names[i] = strings.NewReplacer("-", " ", "_", " ").Replace(id)
			}
			out += " " + g.Label + ": " + strings.Join(names, ", ") + "."
		}
	}
	return out
}

// repeatedStyle refuses a Fighting Style feat two classes both gave: each can be
// taken once.
func (b *Build) repeatedStyle(level int) string {
	seen := []string{}
	for _, style := range heldStyles(b, level) {
		if slices.Contains(seen, style.Feat) {
			f, _ := fighterStyle(style.Feat)
			return "You already have " + f.name + ", which can be taken only once."
		}
		seen = append(seen, style.Feat)
	}
	return ""
}
