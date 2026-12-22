package srd521

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
)

// Guided creation of a level 1 character of any SRD class and open species (SRD
// 5.2.1 PDF pp. 19-23 and 28-86; adapted, see Attribution). CreationOptions lists every choice a
// client offers, and SupportedBuildForChoices checks the same lists, so a
// client holds no rules of its own. The build it returns is a pending
// admission: confirming one starting equipment package on the sheet turns it
// into the class's level 1 character.

// StartingChoices are the player's choices for one species and class. Each
// uses only the fields its CreationOptions entry lists.
type StartingChoices struct {
	// Species is a species ID; empty means Human.
	Species string `json:"species,omitempty"`
	Lineage string `json:"lineage,omitempty"`
	// SpeciesSkill is the skill an Elf's Keen Senses gives, and SpellAbility
	// the spellcasting ability of the species' spells.
	SpeciesSkill string   `json:"species_skill,omitempty"`
	SpellAbility string   `json:"spell_ability,omitempty"`
	Alignment    string   `json:"alignment"`
	Size         string   `json:"size"`
	ClassSkills  []string `json:"class_skills"`
	Style        string   `json:"style,omitempty"`
	Masteries    []string `json:"masteries,omitempty"`
	Expertise    []string `json:"expertise,omitempty"`
	Order        string   `json:"order,omitempty"`
	Instruments  []string `json:"instruments,omitempty"`
	// Tool is the Monk's tool proficiency, or the instrument in the Bard's
	// equipment package A.
	Tool       string   `json:"tool,omitempty"`
	Language   string   `json:"language,omitempty"`
	Invocation string   `json:"invocation,omitempty"`
	Cantrips   []string `json:"cantrips,omitempty"`
	Book       []string `json:"book,omitempty"`
	Prepared   []string `json:"prepared,omitempty"`
}

// CreationOption is one thing a player can pick.
type CreationOption struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Summary string `json:"summary,omitempty"`
}

// CreationPick is one choice: Count different options, saved in the
// StartingChoices field named Field. List tells a list from a single name.
type CreationPick struct {
	Field   string           `json:"field"`
	Label   string           `json:"label"`
	Count   int              `json:"count"`
	List    bool             `json:"list"`
	Options []CreationOption `json:"options"`
	// Within names another list field: only what was picked there can be
	// picked here. For Expertise the background's and the species' skills count
	// as picked too.
	Within string `json:"within,omitempty"`
	// Extra raises Count when the player chose Extra.Option as their order.
	Extra *CreationExtra `json:"extra,omitempty"`
}

// CreationExtra is one more pick an order gives.
type CreationExtra struct {
	Option string `json:"option"`
	Count  int    `json:"count"`
}

// ClassCreation is what creation offers for one class.
type ClassCreation struct {
	ID         string         `json:"id"`
	Name       string         `json:"name"`
	HitDie     int            `json:"hit_die"`
	Background string         `json:"background"`
	Abilities  map[string]int `json:"abilities"`
	Summary    string         `json:"summary"`
	Picks      []CreationPick `json:"picks"`
}

// SpeciesCreation is what creation offers for one species. Its picks come
// before the class's. Spells are the ones it always has prepared at level 1, by
// lineage, or under "" for every lineage: the class can't choose them again.
type SpeciesCreation struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Summary string `json:"summary"`
	// HitPoints is what the species adds to the level 1 Hit Point maximum.
	HitPoints int                 `json:"hit_points,omitempty"`
	Picks     []CreationPick      `json:"picks"`
	Spells    map[string][]string `json:"spells,omitempty"`
}

// BackgroundCreation is one background: its two skills, the tool it would make
// a duplicate Monk choice, and the three abilities it raises by 1.
type BackgroundCreation struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Skills    []string `json:"skills"`
	Tool      string   `json:"tool,omitempty"`
	Abilities []string `json:"abilities"`
}

// CreationCatalogue is everything a client needs to offer guided creation.
type CreationCatalogue struct {
	Species     []SpeciesCreation    `json:"species"`
	Classes     []ClassCreation      `json:"classes"`
	Backgrounds []BackgroundCreation `json:"backgrounds"`
	Alignments  []CreationOption     `json:"alignments"`
	// HumanSkills is the order the Human's four extra skills are taken in: the
	// first four the background and the class skills do not already give.
	HumanSkills []CreationOption `json:"human_skills"`
	Notes       []string         `json:"notes"`
}

type classStart struct {
	background, summary string
	scores              [6]int // in abilityNames order
}

// classStarts holds each class's suggested background, its level 1 features
// and its Standard Array order. The Fighter's and the Cleric's arrays are the
// ones their fixed builds use.
var classStarts = map[string]classStart{
	"barbarian": {"soldier", "Rage, Unarmored Defense and Weapon Mastery.", [6]int{15, 13, 14, 10, 12, 8}},
	"bard":      {"acolyte", "Bardic Inspiration and Charisma spellcasting.", [6]int{8, 14, 12, 13, 10, 15}},
	"cleric":    {"acolyte", "Divine Order and Wisdom spellcasting.", [6]int{10, 12, 14, 8, 15, 13}},
	"druid":     {"acolyte", "Druidic, Primal Order and Wisdom spellcasting. Speak with Animals is always prepared.", [6]int{8, 12, 14, 13, 15, 10}},
	"fighter":   {"soldier", "Fighting Style, Second Wind and Weapon Mastery.", [6]int{15, 14, 13, 8, 10, 12}},
	"monk":      {"criminal", "Martial Arts and Unarmored Defense.", [6]int{12, 15, 13, 10, 14, 8}},
	"paladin":   {"soldier", "Lay On Hands, Charisma spellcasting and Weapon Mastery.", [6]int{15, 10, 13, 8, 12, 14}},
	"ranger":    {"soldier", "Favored Enemy, Wisdom spellcasting and Weapon Mastery. Hunter's Mark is always prepared.", [6]int{12, 15, 13, 8, 14, 10}},
	"rogue":     {"criminal", "Expertise, Sneak Attack, Thieves' Cant and Weapon Mastery.", [6]int{12, 15, 13, 14, 10, 8}},
	"sorcerer":  {"acolyte", "Innate Sorcery and Charisma spellcasting.", [6]int{10, 13, 14, 8, 12, 15}},
	"warlock":   {"soldier", "One Eldritch Invocation and Charisma Pact Magic.", [6]int{8, 14, 13, 10, 12, 15}},
	"wizard":    {"sage", "Arcane Recovery, Ritual Adept, a spellbook and Intelligence spellcasting.", [6]int{8, 12, 13, 15, 14, 10}},
}

// humanSkillOrder is the order the Human's Skillful trait and Skilled feat take
// skills in.
var humanSkillOrder = strings.Fields("insight animal-handling medicine survival perception nature history performance investigation acrobatics athletics stealth persuasion religion arcana deception intimidation sleight-of-hand")

// startingLanguages are the two languages every guided character knows besides
// Common.
var startingLanguages = []LanguageStep{{Language: "Dwarvish"}, {Language: "Elvish"}}

var creationNotes = []string{
	"Your character is level 1 with the class's recommended Standard Array. The background adds 1 to each of its three abilities.",
	"A Human gains one skill of its own and three from the Skilled feat. They are picked for you, after your background and class skills.",
	"You know Common, Dwarvish and Elvish.",
	"The background gives its feat: Alert for a Criminal and Savage Attacker for a Soldier. An Acolyte or a Sage gets Magic Initiate, and you choose its spells on the character sheet after the starting equipment.",
	"The background's own tool and equipment are not part of play yet, so your character does not get them.",
	"You choose one starting equipment package on the character sheet when the campaign starts.",
}

// creationOrders names each Divine and Primal Order.
var creationOrders = map[string]string{
	DivineOrderProtector: "Protector", DivineOrderThaumaturge: "Thaumaturge",
	PrimalOrderMagician: "Magician", PrimalOrderWarden: "Warden",
}

// creationInvocations are the invocations open to a level 1 Warlock. Pact of
// the Tome is not listed: it needs its own five spell choices, which creation
// does not ask for.
var creationInvocations = []CreationOption{
	{ID: FeatureArmorOfShadows, Name: "Armor of Shadows"}, {ID: FeatureEldritchMind, Name: "Eldritch Mind"},
	{ID: FeaturePactOfTheBlade, Name: "Pact of the Blade"}, {ID: FeaturePactOfTheChain, Name: "Pact of the Chain"},
}

// CreationOptions returns the shared catalogue; callers must not change it.
var CreationOptions = sync.OnceValue(func() *CreationCatalogue {
	c := &CreationCatalogue{HumanSkills: skillOptions(humanSkillOrder), Notes: creationNotes}
	for _, name := range alignments {
		if AlignmentAllowed(name, false) {
			c.Alignments = append(c.Alignments, CreationOption{ID: name, Name: name})
		}
	}
	for _, id := range sortedKeys(speciesTable) {
		entry := speciesTable[id]
		c.Species = append(c.Species, SpeciesCreation{ID: id, Name: entry.name, Summary: entry.summary, HitPoints: entry.hpPerLevel, Picks: entry.picks(), Spells: entry.startingSpells()})
	}
	for _, id := range sortedKeys(originBackgrounds) {
		bg, raised := originBackgrounds[id], backgroundAbilities[id]
		c.Backgrounds = append(c.Backgrounds, BackgroundCreation{id, proficiencyName(id), bg.skills[:], bg.tool, raised[:]})
	}
	for _, id := range sortedKeys(classStarts) {
		start := classStarts[id]
		c.Classes = append(c.Classes, ClassCreation{ID: id, Name: featureClassLabels[id], HitDie: classTraitTable[id].hitDie, Background: start.background, Abilities: start.assignment(start.background).Base, Summary: start.summary, Picks: startingPicks(id)})
	}
	return c
})

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

func (s classStart) assignment(background string) AbilityRecord {
	a := AbilityRecord{Method: "standard", Background: background, Base: map[string]int{}, Increases: map[string]int{}}
	for i, name := range abilityNames {
		a.Base[name] = s.scores[i]
	}
	for _, name := range backgroundAbilities[background] {
		a.Increases[name] = 1
	}
	return a
}

func skillOptions(ids []string) []CreationOption {
	out := make([]CreationOption, len(ids))
	for i, id := range ids {
		out[i] = CreationOption{ID: id, Name: proficiencyName(id)}
	}
	return out
}

func namedOptions(names []string) []CreationOption {
	out := make([]CreationOption, len(names))
	for i, name := range names {
		out[i] = CreationOption{ID: name, Name: name}
	}
	return out
}

func toolOptions(ids []string) []CreationOption {
	out := make([]CreationOption, len(ids))
	for i, id := range ids {
		out[i] = CreationOption{ID: id, Name: toolName(id)}
	}
	return out
}

// ClassSpell is one spell printed on a class's list.
type ClassSpell struct {
	ID, Name string
	Level    int
}

// ClassSpellList is the printed list of any spellcasting class, or nil.
func ClassSpellList(class string) []ClassSpell {
	var out []ClassSpell
	switch class {
	case "bard":
		for _, s := range BardSpellList() {
			out = append(out, ClassSpell{s.ID, s.Name, s.Level})
		}
	case "cleric":
		for _, s := range ClericSpellList() {
			out = append(out, ClassSpell{s.ID, s.Name, s.Level})
		}
	case "druid":
		for _, s := range DruidSpellList() {
			out = append(out, ClassSpell{s.ID, s.Name, s.Level})
		}
	case "paladin":
		for _, s := range PaladinSpellList() {
			out = append(out, ClassSpell{s.ID, s.Name, s.Level})
		}
	case "ranger":
		for _, s := range RangerSpellList() {
			out = append(out, ClassSpell{s.ID, s.Name, s.Level})
		}
	case "sorcerer":
		list, _ := sorcererSpells()
		for _, id := range sortedKeys(list) {
			out = append(out, ClassSpell{id, list[id].Name, list[id].Level})
		}
	case "warlock":
		for _, s := range WarlockSpellList() {
			out = append(out, ClassSpell{s.ID, s.Name, s.Level})
		}
	case "wizard":
		for _, s := range WizardSpellList() {
			out = append(out, ClassSpell{s.ID, s.Name, s.Level})
		}
	}
	return out
}

// startingSpells are the class's cantrips and level 1 spells a new character
// can choose: printed on its list, castable in Edda and not always prepared.
func startingSpells(class string) (cantrips, leveled []CreationOption) {
	for _, s := range ClassSpellList(class) {
		if s.ID == SpeakWithAnimalsSpell && class == "druid" || s.ID == HuntersMarkSpell && class == "ranger" || s.Level > 1 {
			continue // always prepared, or not a level 1 choice
		}
		holder := &Build{Class: class, Features: &FeatureFixture{Spellbook: &WizardSpellbook{Prepared: []string{s.ID}}}, Casting: &CastingBuild{SpellCohort: &SpellCohortFixture{Spells: []string{s.ID}}}}
		if !CohortEntitledAt(holder, 1, s.ID) && (s.ID != BlessSpell || class != "paladin" && class != "cleric") {
			continue
		}
		if s.Level == 0 {
			cantrips = append(cantrips, CreationOption{ID: s.ID, Name: s.Name})
		} else {
			leveled = append(leveled, CreationOption{ID: s.ID, Name: s.Name})
		}
	}
	return cantrips, leveled
}

// startingPicks lists the class's level 1 choices in the order a form shows
// them.
func startingPicks(class string) []CreationPick {
	traits := classTraitTable[class]
	picks := []CreationPick{
		{Field: "class_skills", Label: "class skills", Count: traits.classSkillCount(), List: true, Options: skillOptions(traits.skills)},
	}
	add := func(field, label string, count int, options []CreationOption) *CreationPick {
		list := !slices.Contains([]string{"style", "order", "tool", "language", "invocation"}, field)
		picks = append(picks, CreationPick{Field: field, Label: label, Count: count, List: list, Options: options})
		return &picks[len(picks)-1]
	}
	masteries := func(count int, weapons []string) {
		add("masteries", "weapons to master", count, namedOptions(weapons))
	}
	spells := func(cantrips, prepared int, extraFor string) {
		known, leveled := startingSpells(class)
		if cantrips > 0 {
			p := add("cantrips", "cantrips", cantrips, known)
			if extraFor != "" {
				p.Extra = &CreationExtra{extraFor, traits.orders[extraFor].extraCantrips}
			}
		}
		within := ""
		if class == "wizard" {
			add("book", "level 1 spells for your spellbook", InitialBookSize, leveled)
			within = "book"
		}
		add("prepared", "prepared level 1 spells", prepared, leveled).Within = within
	}
	if len(traits.orders) > 0 {
		orders := sortedKeys(traits.orders)
		options := make([]CreationOption, len(orders))
		for i, id := range orders {
			options[i] = CreationOption{ID: id, Name: creationOrders[id]}
		}
		label := "Divine Order"
		if class == "druid" {
			label = "Primal Order"
		}
		add("order", label, 1, options)
	}
	switch class {
	case "barbarian":
		masteries(BarbarianMasteryKinds(1), slices.DeleteFunc(masteryWeapons(class), func(name string) bool { _, err := barbarianMasteryWeapon(name); return err != nil }))
	case "bard":
		add("instruments", "musical instruments you are proficient with", 3, toolOptions(bardInstruments))
		add("tool", "instrument in equipment package A", 1, toolOptions(bardInstruments))
		spells(BardCantrips(1), BardPreparedCount(1), "")
	case "cleric":
		spells(ClericCantrips(1), ClericPreparedCount(1), DivineOrderThaumaturge)
	case "druid":
		spells(DruidCantrips(1), DruidPreparedCount(1), PrimalOrderMagician)
	case "fighter":
		styles := []CreationOption{}
		for _, f := range feats {
			if f.category == FeatFightingStyle {
				styles = append(styles, CreationOption{ID: f.id, Name: f.name})
			}
		}
		add("style", "Fighting Style", 1, styles)
		masteries(fighterMasteryCount(1), FighterMasteryWeapons())
	case "monk":
		add("tool", "Artisan's Tools or musical instrument", 1, toolOptions(monkTools))
	case "paladin":
		masteries(2, PaladinMasteryWeapons())
		spells(0, PaladinPreparedCount(1), "")
	case "ranger":
		masteries(2, RangerMasteryWeapons())
		spells(0, RangerPreparedCount(1), "")
	case "rogue":
		add("expertise", "skills for Expertise", rogueExpertisePerLevel, skillOptions(humanSkillOrder)).Within = "class_skills"
		masteries(RogueMasteryKinds, slices.DeleteFunc(masteryWeapons(class), func(name string) bool { _, err := rogueMasteryWeapon(name); return err != nil }))
		add("language", "language besides Thieves' Cant", 1, namedOptions(rogueStartingLanguages()))
	case "sorcerer":
		spells(sorcererCantrips(1), SorcererPreparedCount(1), "")
	case "warlock":
		add("invocation", "Eldritch Invocation", 1, creationInvocations)
		spells(WarlockCantrips(1), WarlockPreparedCount(1), "")
	case "wizard":
		spells(wizardCantrips(1), WizardPreparedCount(1), "")
	}
	return picks
}

// rogueStartingLanguages are the languages a new Rogue can add.
func rogueStartingLanguages() []string {
	known := []string{"Common", ThievesCant}
	for _, step := range startingLanguages {
		known = append(known, step.Language)
	}
	return slices.DeleteFunc(slices.Concat(StandardLanguages, RareLanguages), func(name string) bool { return slices.Contains(known, name) })
}

// Class returns what creation offers for a class ID.
func (c *CreationCatalogue) Class(id string) (*ClassCreation, bool) {
	i := slices.IndexFunc(c.Classes, func(o ClassCreation) bool { return o.ID == id })
	if i < 0 {
		return nil, false
	}
	return &c.Classes[i], true
}

// HumanSkillsFor are the four skills the Human gets beside a background's and
// the chosen class skills.
func HumanSkillsFor(background string, classSkills []string) []string {
	bg := originBackgrounds[background]
	out := slices.DeleteFunc(slices.Clone(humanSkillOrder), func(id string) bool {
		return slices.Contains(bg.skills[:], id) || slices.Contains(classSkills, id)
	})
	return out[:4]
}

// species is the chosen species' record.
func (c *StartingChoices) species() SpeciesRecord {
	id := c.Species
	if id == "" {
		id = speciesHuman
	}
	return SpeciesRecord{ID: id, Lineage: c.Lineage, Ability: c.SpellAbility}
}

// speciesSkills are the skills the species gives beside the background's and
// the chosen class skills.
func (c *StartingChoices) speciesSkills(background string) []string {
	switch {
	case c.species().ID == speciesHuman:
		return HumanSkillsFor(background, c.ClassSkills)
	case c.SpeciesSkill != "":
		return []string{c.SpeciesSkill}
	}
	return nil
}

// single returns the address of a one-name field, or nil.
func (c *StartingChoices) single(field string) *string {
	switch field {
	case "lineage":
		return &c.Lineage
	case "species_skill":
		return &c.SpeciesSkill
	case "spell_ability":
		return &c.SpellAbility
	case "size":
		return &c.Size
	case "style":
		return &c.Style
	case "order":
		return &c.Order
	case "tool":
		return &c.Tool
	case "language":
		return &c.Language
	case "invocation":
		return &c.Invocation
	}
	return nil
}

// list returns the address of a list field, or nil.
func (c *StartingChoices) list(field string) *[]string {
	switch field {
	case "class_skills":
		return &c.ClassSkills
	case "masteries":
		return &c.Masteries
	case "expertise":
		return &c.Expertise
	case "instruments":
		return &c.Instruments
	case "cantrips":
		return &c.Cantrips
	case "book":
		return &c.Book
	case "prepared":
		return &c.Prepared
	}
	return nil
}

var startingChoiceFields = strings.Fields("lineage species_skill spell_ability size class_skills style masteries expertise order instruments tool language invocation cantrips book prepared")

// Picked returns what the choices hold for a pick's field.
func (c *StartingChoices) Picked(field string) []string {
	if one := c.single(field); one != nil {
		if *one == "" {
			return nil
		}
		return []string{*one}
	}
	if many := c.list(field); many != nil {
		return *many
	}
	return nil
}

// Pick stores ids in a pick's field.
func (c *StartingChoices) Pick(field string, ids []string) {
	if one := c.single(field); one != nil {
		*one = strings.Join(ids, "")
	} else if many := c.list(field); many != nil {
		*many = ids
	}
}

// Required is how many options the player picks, given the chosen order.
func (p CreationPick) Required(c *StartingChoices) int {
	if p.Extra != nil && c.Order == p.Extra.Option {
		return p.Count + p.Extra.Count
	}
	return p.Count
}

// Summary describes one option, or is "".
func (p CreationPick) Summary(id string) string {
	for _, o := range p.Options {
		if o.ID == id {
			return o.Summary
		}
	}
	return ""
}

// Offered are the options still open beside the background and the choices
// made so far.
func (p CreationPick) Offered(background string, c *StartingChoices) []CreationOption {
	bg := originBackgrounds[background]
	within := c.Picked(p.Within)
	if p.Field == "expertise" {
		within = slices.Concat(within, bg.skills[:], c.speciesSkills(background))
	}
	var known []string
	if p.Field == "cantrips" || p.Field == "prepared" {
		for _, s := range c.species().spells(1) {
			known = append(known, s.id)
		}
	}
	return slices.DeleteFunc(slices.Clone(p.Options), func(o CreationOption) bool {
		return (p.Field == "class_skills" || p.Field == "species_skill") && slices.Contains(bg.skills[:], o.ID) ||
			p.Field == "class_skills" && c.SpeciesSkill == o.ID ||
			slices.Contains(known, o.ID) ||
			p.Field == "tool" && !p.List && o.ID == bg.tool ||
			p.Within != "" && !slices.Contains(within, o.ID)
	})
}

// Picks are a species' choices and then a class's, in the order a form shows
// them. An empty species is Human.
func (c *CreationCatalogue) Picks(species, class string) []CreationPick {
	if species == "" {
		species = speciesHuman
	}
	var picks []CreationPick
	if i := slices.IndexFunc(c.Species, func(s SpeciesCreation) bool { return s.ID == species }); i >= 0 {
		picks = append(picks, c.Species[i].Picks...)
	}
	if o, ok := c.Class(class); ok {
		picks = append(picks, o.Picks...)
	}
	return picks
}

// check refuses a wrong count, a repeated or unlisted option, and a choice
// neither the species nor the class makes. name is both of them.
func (c *StartingChoices) check(name, background string, picks []CreationPick) error {
	for _, field := range startingChoiceFields {
		if len(c.Picked(field)) > 0 && !slices.ContainsFunc(picks, func(p CreationPick) bool { return p.Field == field }) {
			return fmt.Errorf("a level 1 %s makes no %s choice", name, strings.ReplaceAll(field, "_", " "))
		}
	}
	for _, p := range picks {
		picked, count := c.Picked(p.Field), p.Required(c)
		if len(picked) != count {
			return fmt.Errorf("choose %d for your %s: %s", count, name, p.Label)
		}
		offered := p.Offered(background, c)
		for i, id := range picked {
			if slices.Contains(picked[:i], id) {
				return fmt.Errorf("choose different options for %s: %q repeats", p.Label, id)
			}
			if !slices.ContainsFunc(offered, func(option CreationOption) bool { return option.ID == id }) {
				return fmt.Errorf("%q is not open to your %s for %s", id, name, p.Label)
			}
		}
	}
	return nil
}

// SupportedBuildForChoices validates one guided character. Nothing is filled in
// for the player: a missing, repeated or unlisted choice is refused.
func SupportedBuildForChoices(class, background string, c StartingChoices) (*SupportedBuild, error) {
	class, background = strings.ToLower(strings.TrimSpace(class)), strings.ToLower(strings.TrimSpace(background))
	catalogue := CreationOptions()
	options, ok := catalogue.Class(class)
	if !ok {
		return nil, fmt.Errorf("unknown class %q: choose one of the twelve SRD classes", class)
	}
	if _, ok := originBackgrounds[background]; !ok {
		return nil, fmt.Errorf("unknown background %q: choose Acolyte, Criminal, Sage or Soldier", background)
	}
	species := c.species()
	if species.entry().name == "" {
		return nil, fmt.Errorf("unknown species %q: choose one of the nine SRD species", c.Species)
	}
	if err := c.check(species.entry().name+" "+options.Name, background, catalogue.Picks(species.ID, class)); err != nil {
		return nil, err
	}
	if sizes := species.entry().sizes; len(sizes) == 1 {
		c.Size = sizes[0]
	}
	return pendingBuild(class, background, c)
}

// startingAlignment reads "Lawful Good", "lawful-good" or "True Neutral".
func startingAlignment(name string) (string, error) {
	alignment := strings.ToLower(strings.Join(strings.Fields(name), "-"))
	if alignment == "true-neutral" {
		alignment = "neutral"
	}
	chosen := AlignmentChoice("alignment-" + alignment)
	if !AlignmentAllowed(chosen, false) {
		return "", fmt.Errorf("choose a Good or Neutral alignment")
	}
	return chosen, nil
}

// pendingBuild stages the class's admission on the origin every guided
// character shares, and proves the whole level 1 build is lawful.
func pendingBuild(class, background string, c StartingChoices) (*SupportedBuild, error) {
	alignment, err := startingAlignment(c.Alignment)
	if err != nil {
		return nil, err
	}
	c.Alignment = alignment
	species, speciesSkills := c.species(), c.speciesSkills(background)
	origin := ClassOrigin{Class: class, Species: species.ID, Background: background, ClassSkills: c.ClassSkills, Order: c.Order}
	if len(speciesSkills) > 0 {
		origin.SpeciesSkill, origin.SkilledFeat = speciesSkills[0], speciesSkills[1:]
	}
	if class == "monk" {
		origin.Tool = c.Tool
	}
	p, err := PreviewClassOrigin(origin)
	if err != nil {
		return nil, err
	}
	scores := classStarts[class].assignment(background)
	abilities, err := scores.Scores()
	if err != nil {
		return nil, err
	}
	languages, _, err := CreationLanguages(startingLanguages)
	if err != nil {
		return nil, err
	}
	record := &OriginRecord{Version: "5.2.1", Background: background, Alignment: alignment, Method: scores.Method, Adjustment: scores.Increases, History: startingLanguages, Languages: languages}
	for _, name := range abilityNames {
		record.Assigned = append(record.Assigned, scores.Base[name])
	}
	f := &CreationChoiceFixture{Origin: record, Entitled: true, Profile: CreationChoiceFixtureProfile}
	spells := slices.Concat(c.Cantrips, c.Prepared)
	switch class {
	case "barbarian":
		f.BarbarianAdmission = &BarbarianAdmission{origin, c.Masteries}
	case "bard":
		f.Tool = c.Tool
		f.BardAdmission = &BardAdmission{origin, c.Instruments, c.Tool, spells}
	case "cleric":
		f.ClericAdmission = &ClericAdmission{origin, spells}
	case "druid":
		f.DruidAdmission = &DruidAdmission{origin, spells}
	case "fighter":
		f.FighterAdmission = &FighterAdmission{origin, c.Style, c.Masteries}
	case "monk":
		f.Tool = c.Tool
		f.MonkAdmission = &MonkStartingAdmission{origin}
	case "paladin":
		f.PaladinAdmission = &PaladinAdmission{origin, spells, c.Masteries}
	case "ranger":
		f.RangerAdmission = &RangerAdmission{origin, spells, c.Masteries}
	case "rogue":
		f.RogueAdmission = &RogueAdmission{origin, c.Expertise, c.Language, c.Masteries}
	case "sorcerer":
		f.SorcererAdmission = &SorcererAdmission{origin, spells}
	case "warlock":
		f.WarlockAdmission = &WarlockAdmission{origin, WarlockStartingChoices{alignment, c.ClassSkills, c.Invocation, c.Cantrips, c.Prepared}}
		if _, _, err := f.WarlockAdmission.native(abilities); err != nil {
			return nil, err
		}
	case "wizard":
		f.WizardAdmission = &WizardAdmission{origin, c.Cantrips, c.Book, c.Prepared}
	}
	mechanics := &Build{Class: class, Abilities: abilities, Armor: "none", HitDice: 1, CreationChoices: f, Species: &species}
	for _, skill := range p.Skills {
		mechanics.Skills = append(mechanics.Skills, skill.Skill)
	}
	if !f.validAdmission(mechanics, 1) {
		return nil, fmt.Errorf("these choices do not make a level 1 %s", featureClassLabels[class])
	}
	feat := ""
	if species.ID == speciesHuman {
		skilled := make([]string, 0, 3)
		for _, skill := range origin.SkilledFeat {
			skilled = append(skilled, proficiencyName(skill))
		}
		feat = "Skilled (" + strings.Join(skilled, ", ") + ")"
	}
	return &SupportedBuild{
		Origin: species.entry().name, Class: featureClassLabels[class], Background: proficiencyName(background),
		Abilities: abilities, Proficiencies: mechanics.Skills, SpeciesFeat: feat,
		pending: mechanics, scores: scores, size: c.Size,
	}, nil
}

// Pending reports a guided build that still takes its starting equipment on
// the character sheet.
func (b *SupportedBuild) Pending() bool { return b != nil && b.pending != nil }

// StartingHP is a pending build's Hit Die maximum plus its Constitution
// modifier and what its species adds.
func (b *SupportedBuild) StartingHP() int {
	return classTraitTable[b.pending.Class].hitDie + abilityModifier(b.Abilities["constitution"]) + speciesHP(b.pending, 1)
}

func (b *SupportedBuild) pendingStats() ([]byte, error) {
	if b.ScorePolicy.Standard || b.ScorePolicy.PointCost || b.ScorePolicy.Random {
		return nil, fmt.Errorf("a guided character uses its class's fixed standard array")
	}
	creation := map[string]any{
		"origin": b.Origin, "background": b.Background, "pending_class": b.pending.Class,
		"ability_scores": startingScores{Method: b.scores.Method, Base: b.scores.Base, Increases: b.scores.Increases, Source: b.scores.adjustmentSource()},
	}
	if a := b.pending.CreationChoices.MonkAdmission; a != nil {
		creation["tool"] = toolName(a.Origin.Tool)
	}
	stats := map[string]any{"srd521": b.pending, "srd521_creation": creation}
	if b.size != "" {
		stats[SizeKey] = b.size
	}
	return json.Marshal(stats)
}
