package srd521

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// Feat selection (SRD 5.2.1 PDF pp. 87-88; adapted, see Attribution). An
// explicitly entitled, isolated fixture holds the feat grants its own class
// levels, background and species give, and saves each feat chosen for one of
// them with that grant. Selection validates category, prerequisites,
// repeatability and choices; only the Ability Score Improvement pattern and
// the +1 increases of Grappler and the Epic Boons change the sheet. No
// creation, advancement or catalogue path writes the fixture, and it grants no
// class eligibility.

const (
	// SelectFeat takes the feat an entry ID names for its grant:
	// "<grant>/<feat>" or "<grant>/<feat>/<increases>", where increases is
	// "strength+2" or "strength+1,dexterity+1".
	SelectFeat = "select-feat"

	// FeatSelectionFixtureProfile names the only stored builds that have it.
	FeatSelectionFixtureProfile = "feat-selection-isolated-v1"

	featSelectionScopeSuffix = "-feat-selection-isolated-fixture"
	featCatalogue            = "srd-5.2.1:character/feat/"

	// The Feat categories (PDF p. 87). An empty grant category takes any
	// feat whose prerequisites the character meets.
	FeatOrigin        = "origin"
	FeatGeneral       = "general"
	FeatFightingStyle = "fighting-style"
	FeatEpicBoon      = "epic-boon"
)

// FeatSelectionFixture is the isolated entitlement and the feats saved on it.
// Background is one of the four SRD backgrounds, whose origin feat is fixed;
// a Human Species adds Versatile's origin feat of choice (PDF pp. 83 and 86).
type FeatSelectionFixture struct {
	HumanChoice      *HumanChoice      `json:"human_choice,omitempty"`
	BackgroundChoice *BackgroundChoice `json:"background_choice,omitempty"`
	Profile          string            `json:"profile"`
	Entitled         bool              `json:"isolated_entitlement"`
	Background       string            `json:"background,omitempty"`
	Species          string            `json:"species,omitempty"`
	// Armor is the worn armor's srd521_id and Shield says a Shield is carried;
	// both are the fixture's own, saved with the entitlement.
	Armor  string         `json:"armor,omitempty"`
	Shield bool           `json:"shield,omitempty"`
	Feats  []SelectedFeat `json:"feats,omitempty"`
	// LastLongRest is when the fixture's last completed Long Rest finished,
	// as campaign seconds; the fixture rests only through the shared rest
	// (short_rest.go).
	LastLongRest *int `json:"last_long_rest,omitempty"`
	// FateSpent says Boon of Fate's Improve Fate is spent until Initiative or
	// a completed rest (boon_fate.go).
	FateSpent bool `json:"fate_spent,omitempty"`
}

// SelectedFeat is one saved feat and the grant it used.
type SelectedFeat struct {
	Grant     string         `json:"grant"`
	Feat      string         `json:"feat"`
	Increases map[string]int `json:"increases,omitempty"`
	// Proficiencies are the three skills or tools a Skilled selection grants.
	Proficiencies []string `json:"proficiencies,omitempty"`
	// Spells is a Magic Initiate selection's list, ability and spells.
	Spells *MagicInitiateChoice `json:"magic_initiate,omitempty"`
	// Wished is the character level at which a Wish gave the feat in place of the one
	// that the grant gave (wish_learning.go), or 0.
	Wished int `json:"wished_at_level,omitempty"`
	// Taken is the character level at which the spells of a Magic Initiate lesson were
	// chosen (warlock_lessons.go), or 0 for a grant that names its own level.
	Taken int `json:"taken_at_level,omitempty"`
}

// feat is one catalogue feat. Repeatable feats may be taken more than once;
// cap and abilities bound its ability score increase, when it has one.
type feat struct {
	id, name, category string
	repeatable         bool
	// minLevel is the character level prerequisite; strOrDex13 Grappler's
	// ability prerequisite. fightingStyle and spellcasting require the
	// named class feature.
	minLevel                    int
	strOrDex13                  bool
	fightingStyle, spellcasting bool
	// increase is the +1 an ability score takes, or 0; asi takes the Ability
	// Score Improvement patterns instead.
	increase, cap int
	asi           bool
	abilities     []string
	// multi names the feat whose several linked choices the entry's third part
	// carries (feat_choices.go).
	multi string
	// effect says what the feat does on the sheet or in play, or "" when its
	// benefits are only recorded.
	effect string
}

var everyAbility = abilityNames

// feats are the seventeen SRD feats (PDF pp. 87-88).
var feats = []feat{
	{id: "alert", name: "Alert", category: FeatOrigin, effect: "Your Proficiency Bonus is added to your Initiative. After Initiative is rolled you can swap yours with a willing ally in the same fight."},
	{id: "magic-initiate", name: "Magic Initiate", category: FeatOrigin, repeatable: true, multi: magicInitiateFeat, effect: "The three spells are always prepared and use the ability you chose. You cast the cantrips at will and the level 1 spell once without a slot until a Long Rest; a class with spell slots can also cast it with a slot. You can change one of the spells each time you gain a level."},
	{id: "savage-attacker", name: "Savage Attacker", category: FeatOrigin, effect: "Once per turn when you hit with a weapon, you roll its damage dice twice and use either roll."},
	{id: "skilled", name: "Skilled", category: FeatOrigin, repeatable: true, multi: skilledFeat, effect: "Its three proficiencies are added to the sheet."},
	{id: "ability-score-improvement", name: "Ability Score Improvement", category: FeatGeneral, repeatable: true, minLevel: 4, asi: true, cap: 20, abilities: everyAbility},
	{id: "grappler", name: "Grappler", category: FeatGeneral, minLevel: 4, strOrDex13: true, increase: 1, cap: 20, abilities: []string{"strength", "dexterity"}, effect: "Your Bludgeoning, Piercing and Slashing damage ignores Resistance, and a 20 on an attack roll can add the ability score as damage."},
	{id: "archery", name: "Archery", category: FeatFightingStyle, fightingStyle: true, effect: "Attack rolls with Ranged weapons get +2."},
	{id: "defense", name: "Defense", category: FeatFightingStyle, fightingStyle: true, effect: "Armor Class gets +1 while you wear armor."},
	{id: "great-weapon-fighting", name: "Great Weapon Fighting", category: FeatFightingStyle, fightingStyle: true},
	{id: "two-weapon-fighting", name: "Two-Weapon Fighting", category: FeatFightingStyle, fightingStyle: true, effect: "The Light property's extra attack adds your ability modifier to its damage."},
	{id: "boon-of-combat-prowess", name: "Boon of Combat Prowess", category: FeatEpicBoon, minLevel: 19, increase: 1, cap: 30, abilities: everyAbility, effect: "Peerless Aim turns a missed attack into a hit, once until the start of your next turn."},
	{id: "boon-of-dimensional-travel", name: "Boon of Dimensional Travel", category: FeatEpicBoon, minLevel: 19, increase: 1, cap: 30, abilities: everyAbility, effect: "Blink Steps teleport you up to 30 feet right after an Attack or Magic action."},
	{id: "boon-of-fate", name: "Boon of Fate", category: FeatEpicBoon, minLevel: 19, increase: 1, cap: 30, abilities: everyAbility, effect: "Improve Fate adds 2d4 to a failed roll of yours or of an ally within 60 feet, or subtracts it from a foe's success there, once until you roll Initiative or finish a Short or Long Rest."},
	{id: "boon-of-irresistible-offense", name: "Boon of Irresistible Offense", category: FeatEpicBoon, minLevel: 19, increase: 1, cap: 30, abilities: []string{"strength", "dexterity"}, effect: "Your Bludgeoning, Piercing and Slashing damage ignores Resistance, and a 20 on the d20 of an attack roll adds the increased ability score to its damage."},
	{id: "boon-of-spell-recall", name: "Boon of Spell Recall", category: FeatEpicBoon, minLevel: 19, spellcasting: true, increase: 1, cap: 30, abilities: []string{"intelligence", "wisdom", "charisma"}, effect: "Each cast with a level 1 to 4 spell slot rolls a d4; the slot is not expended if it shows the slot's level."},
	{id: "boon-of-the-night-spirit", name: "Boon of the Night Spirit", category: FeatEpicBoon, minLevel: 19, increase: 1, cap: 30, abilities: everyAbility, effect: "In Dim Light or Darkness you can merge with the shadows with a Bonus Action and resist all damage but Psychic and Radiant."},
	{id: "boon-of-truesight", name: "Boon of Truesight", category: FeatEpicBoon, minLevel: 19, increase: 1, cap: 30, abilities: everyAbility},
}

func featByID(id string) (feat, bool) {
	i := slices.IndexFunc(feats, func(f feat) bool { return f.id == id })
	if i < 0 {
		return feat{}, false
	}
	return feats[i], true
}

// SourceID is the feat's catalogue record.
func (f feat) SourceID() string { return featCatalogue + f.id }

// FeatGrant is one authoritative opportunity to gain a feat: an origin feat
// from the background or Versatile, the Fighting Style feature, an Ability
// Score Improvement class level or the level 19 Epic Boon.
type FeatGrant struct {
	ID, Label string
	// Category limits the feat; empty means any feat the character qualifies
	// for. Feat fixes the feat itself, as a background does.
	Category, Feat string
	SourceID       string
	// wished says that a Wish gives the feat, which the grant's limits don't bind.
	wished bool
}

// asiLevels are the class levels whose Ability Score Improvement feature
// grants a feat (PDF pp. 28-80): every class at 4, 8, 12 and 16, the Fighter
// also at 6 and 14, the Rogue also at 10.
func asiLevels(class string) []int {
	levels := []int{4, 8, 12, 16}
	switch class {
	case "fighter":
		levels = []int{4, 6, 8, 12, 14, 16}
	case "rogue":
		levels = []int{4, 8, 10, 12, 16}
	}
	return levels
}

// fightingStyleLevel is the class level of the Fighting Style feature, or 0.
var fightingStyleLevel = map[string]int{"fighter": 1, "paladin": 2, "ranger": 2}

// spellcastingClasses have the Spellcasting feature from level 1.
var spellcastingClasses = []string{"bard", "cleric", "druid", "paladin", "ranger", "sorcerer", "wizard"}

// warlockFeatClass lets the feat fixture hold a Warlock, which has no creation
// choice fixture (PDF p. 70: d8 Hit Die, Wisdom and Charisma saves).
var warlockFeatClass = creationChoiceClass{"Warlock", 8, 5, []string{"wisdom", "charisma"}}

// featClass is a class the feat selection fixture may hold.
func featClass(class string) (creationChoiceClass, bool) {
	if class == "warlock" {
		return warlockFeatClass, true
	}
	c, ok := creationChoiceClasses[class]
	return c, ok
}

func featClasses(class string) creationChoiceClass {
	c, _ := featClass(class)
	return c
}

// featGrants lists the fixture's grants in the order they are gained.
func featGrants(class string, level int, f *FeatSelectionFixture) []FeatGrant {
	var grants []FeatGrant
	if c := f.BackgroundChoice; c != nil && c.Campaign != nil && c.Campaign.Definition != nil {
		grants = append(grants, FeatGrant{"background", "Campaign background origin feat", FeatOrigin, c.Campaign.Definition.Feat, c.Campaign.source(), false})
	} else if grant, ok := backgroundFeatGrant(f.Background); ok {
		grants = append(grants, grant)
	}
	if f.Species == "human" {
		grants = append(grants, FeatGrant{"versatile", "Human Versatile origin feat", FeatOrigin, "", subclassCatalogue + "species/human/versatile", false})
	}
	label := featClasses(class).label
	if l := fightingStyleLevel[class]; l > 0 && level >= l {
		grants = append(grants, FeatGrant{"fighting-style", fmt.Sprintf("%s level %d Fighting Style", label, l), FeatFightingStyle, "", subclassCatalogue + "feature/" + class + "/fighting-style", false})
	}
	return append(grants, classLevelFeatGrants(class, level)...)
}

// backgroundFeatGrant is the one Origin feat an SRD background gives.
func backgroundFeatGrant(background string) (FeatGrant, bool) {
	bg, ok := originBackgrounds[background]
	if !ok {
		return FeatGrant{}, false
	}
	id, _, _ := strings.Cut(bg.feat, "/")
	return FeatGrant{"background", "Background origin feat (" + titleWord(background) + ")", FeatOrigin, id, subclassCatalogue + "origin/" + background, false}, true
}

// classLevelFeatGrants are the feats a class's own levels give.
func classLevelFeatGrants(class string, level int) []FeatGrant {
	var grants []FeatGrant
	label := featClasses(class).label
	for _, l := range asiLevels(class) {
		if level >= l {
			grants = append(grants, FeatGrant{fmt.Sprintf("level-%d", l), fmt.Sprintf("%s level %d Ability Score Improvement", label, l), "", "", subclassCatalogue + "feature/" + class + "/ability-score-improvement", false})
		}
	}
	if level >= 19 {
		grants = append(grants, FeatGrant{"level-19", label + " level 19 Epic Boon", "", "", subclassCatalogue + "feature/" + class + "/epic-boon", false})
	}
	return grants
}

// featState is what the prerequisites read: the character's class and level
// and its scores after every feat already saved.
type featState struct {
	class string
	level int
	// classes are the character's classes and the level in each. Without them
	// class is its only one.
	classes []ClassLevel
	scores  map[string]int
	taken   []SelectedFeat
	// proficient holds every skill and tool the character is already
	// proficient in, so Skilled never adds one twice.
	proficient map[string]bool
	// classRecord marks a class record's own levels (class_feats.go).
	classRecord bool
}

// any reports a class of the character that met holds for.
func (s featState) any(met func(ClassLevel) bool) bool {
	return len(s.classes) == 0 && met(ClassLevel{s.class, s.level}) || slices.ContainsFunc(s.classes, met)
}

// eligible returns why f can't be taken for grant, or "".
func (s featState) eligible(grant FeatGrant, f feat) string {
	switch {
	case s.classRecord && f.category == FeatFightingStyle && !grant.wished:
		return "A Fighting Style feat comes from your class's Fighting Style feature here."
	case grant.Feat != "" && grant.Feat != f.id && !grant.wished:
		return "This grant gives one fixed feat."
	case grant.Category != "" && grant.Category != f.category && !grant.wished:
		return fmt.Sprintf("This grant takes a %s feat.", strings.ReplaceAll(grant.Category, "-", " "))
	case f.minLevel > s.level:
		return fmt.Sprintf("%s requires level %d.", f.name, f.minLevel)
	case f.strOrDex13 && s.scores["strength"] < 13 && s.scores["dexterity"] < 13:
		return f.name + " requires Strength or Dexterity 13."
	case f.fightingStyle && !s.any(func(l ClassLevel) bool {
		return fightingStyleLevel[l.Class] > 0 && l.Level >= fightingStyleLevel[l.Class]
	}):
		return f.name + " requires the Fighting Style feature."
	case f.spellcasting && !s.any(func(l ClassLevel) bool { return slices.Contains(spellcastingClasses, l.Class) }):
		return f.name + " requires the Spellcasting feature."
	case !f.repeatable && slices.ContainsFunc(s.taken, func(t SelectedFeat) bool { return t.Feat == f.id }):
		return f.name + " can be taken only once."
	}
	return ""
}

// increaseOptions are the increases f allows from the current scores, each
// as its entry suffix.
func (s featState) increaseOptions(f feat) []string {
	var options []string
	switch {
	case f.asi:
		for _, a := range f.abilities {
			if s.scores[a]+2 <= f.cap {
				options = append(options, a+"+2")
			}
		}
		for i, a := range f.abilities {
			for _, b := range f.abilities[i+1:] {
				if s.scores[a]+1 <= f.cap && s.scores[b]+1 <= f.cap {
					options = append(options, a+"+1,"+b+"+1")
				}
			}
		}
	case f.increase > 0:
		for _, a := range f.abilities {
			if s.scores[a]+f.increase <= f.cap {
				options = append(options, a+"+1")
			}
		}
	default:
		options = []string{""}
	}
	return options
}

// ParseIncreases reads "strength+2" or "strength+1,dexterity+1".
func ParseIncreases(text string) (map[string]int, bool) {
	increases := map[string]int{}
	for _, part := range strings.Split(text, ",") {
		ability, amount, ok := strings.Cut(part, "+")
		n, err := strconv.Atoi(amount)
		if !ok || err != nil || !slices.Contains(abilityNames, ability) || increases[ability] != 0 {
			return nil, false
		}
		increases[ability] = n
	}
	return increases, true
}

// FormatIncreases writes increases the way ParseIncreases reads them.
func FormatIncreases(increases map[string]int) string {
	parts := []string{}
	for _, a := range abilityNames {
		if n := increases[a]; n != 0 {
			parts = append(parts, fmt.Sprintf("%s+%d", a, n))
		}
	}
	return strings.Join(parts, ",")
}

// choose validates one selection against the state and returns the feat.
func (s featState) choose(grants []FeatGrant, chosen SelectedFeat) (FeatGrant, feat, error) {
	gi := slices.IndexFunc(grants, func(g FeatGrant) bool { return g.ID == chosen.Grant })
	if gi < 0 || slices.ContainsFunc(s.taken, func(t SelectedFeat) bool { return t.Grant == chosen.Grant }) {
		return FeatGrant{}, feat{}, fmt.Errorf("no open feat grant %q", chosen.Grant)
	}
	f, ok := featByID(chosen.Feat)
	if !ok {
		return FeatGrant{}, feat{}, fmt.Errorf("unknown feat %q", chosen.Feat)
	}
	if min(chosen.Wished, chosen.Taken) < 0 || max(chosen.Wished, chosen.Taken) > s.level {
		return FeatGrant{}, feat{}, fmt.Errorf("invalid level of a wished feat")
	}
	grant := grants[gi]
	grant.wished = chosen.Wished > 0
	if reason := s.eligible(grant, f); reason != "" {
		return FeatGrant{}, feat{}, fmt.Errorf("%s", reason)
	}
	if !slices.Contains(s.increaseOptions(f), FormatIncreases(chosen.Increases)) {
		return FeatGrant{}, feat{}, fmt.Errorf("%s does not allow those ability score increases", f.name)
	}
	if f.multi == "" && (len(chosen.Proficiencies) > 0 || chosen.Spells != nil) {
		return FeatGrant{}, feat{}, fmt.Errorf("%s takes no further choice", f.name)
	}
	if err := s.validateChoice(f, chosen); err != nil {
		return FeatGrant{}, feat{}, err
	}
	return grant, f, nil
}

// The source of the increase sets its cap. Feat choices have already been
// checked against it. A class feature can grant a smaller increase at the cap.
func increaseAbility(score, amount, limit int) int {
	return max(score, min(score+amount, limit))
}

// apply records a validated selection on the state.
func (s *featState) apply(chosen SelectedFeat) {
	f, _ := featByID(chosen.Feat)
	for a, n := range chosen.Increases {
		s.scores[a] = increaseAbility(s.scores[a], n, f.cap)
	}
	for _, p := range chosen.Proficiencies {
		s.proficient[p] = true
	}
	s.taken = append(s.taken, chosen)
}

// replayFeats validates every saved selection in order and returns the
// resulting state. Base scores come from the build.
func replayFeats(b *Build, level int) (featState, error) {
	s := featState{class: b.Class, level: level, scores: maps.Clone(b.Abilities), proficient: map[string]bool{}}
	if s.scores == nil {
		s.scores = map[string]int{}
	}
	for _, skill := range b.Skills {
		s.proficient[skill] = true
	}
	for _, tool := range classTraitTable[b.Class].tools {
		s.proficient[tool] = true
	}
	if h := b.FeatSelection.HumanChoice; h != nil && h.Skill != nil {
		s.proficient[h.Skill.ID] = true
	}
	if c := b.FeatSelection.BackgroundChoice; c != nil {
		for _, g := range c.Grants {
			s.proficient[g.ID] = true
		}
	}
	if bg, ok := originBackgrounds[b.FeatSelection.Background]; ok {
		s.proficient[bg.tool] = bg.tool != ""
		// The Soldier's tool is a Gaming Set.
		s.proficient["gaming-set"] = s.proficient["gaming-set"] || b.FeatSelection.Background == "soldier"
	}
	grants := featGrants(b.Class, level, b.FeatSelection)
	for _, chosen := range b.FeatSelection.Feats {
		if _, _, err := s.choose(grants, chosen); err != nil {
			return featState{}, fmt.Errorf("invalid saved feat: %w", err)
		}
		s.apply(chosen)
	}
	return s, nil
}

// FeatGrantStatus is one grant on the sheet: the feat saved for it, or why
// none can be chosen.
type FeatGrantStatus struct {
	Grant    string `json:"grant"`
	Label    string `json:"label"`
	Feat     string `json:"feat,omitempty"`
	Name     string `json:"name,omitempty"`
	Category string `json:"category,omitempty"`
	// Increases are the saved ability score increases, as "strength+1".
	Increases string `json:"increases,omitempty"`
	// Detail is a saved multi-part choice in words: Skilled's proficiencies or
	// Magic Initiate's list, ability and spells.
	Detail   string `json:"detail,omitempty"`
	SourceID string `json:"source_id"`
	// Compose lists the entries of an open grant's multi-part feats, which the
	// terminal's /choose takes as typed.
	Compose []string `json:"compose,omitempty"`
	// InitiateSpells are the spells a class record may choose with Magic
	// Initiate for this grant, or change one of its spells to, by list.
	InitiateSpells []InitiateOptions `json:"initiate_spells,omitempty"`
	Unavailable    string            `json:"unavailable,omitempty"`
}

// IsFeatSelectionFixture reports a sheet projected from this fixture.
func IsFeatSelectionFixture(sheet *CharacterSheet) bool {
	return sheet != nil && strings.HasSuffix(sheet.Scope, featSelectionScopeSuffix)
}

// projectFeatSelectionFixture derives the isolated sheet with every saved
// feat's increases, and lists the options of the first open grant that has
// any.
func projectFeatSelectionFixture(sheet *CharacterSheet, b *Build, level, hp, maxHP, xp int) (*CharacterSheet, error) {
	f := b.FeatSelection
	class, known := featClass(b.Class)
	_, background := originBackgrounds[f.Background]
	if c := f.BackgroundChoice; c != nil && c.Campaign != nil {
		scores := c.Campaign.Assignment.Base
		if c.Entry != "" {
			_, adjusted, _, err := c.Campaign.resolve(c.Entry)
			if err != nil {
				return nil, err
			}
			scores = adjusted
			background = true
		}
		if !maps.Equal(scores, b.Abilities) {
			return nil, ErrAuthoredBackground
		}
	}
	if !f.backgroundValid(level) || !known || level < 1 || level > 20 || f.Profile != FeatSelectionFixtureProfile || !f.Entitled || (f.Background != "" && !background) || (f.Species != "" && f.Species != "human") || b.CreationChoices != nil || b.Bard != nil || b.Barbarian != nil || featFixtureConflicts(b) || b.Armor != "none" || len(b.Expertise) > 0 {
		return nil, fmt.Errorf("supported feat selection projection: the entitled isolated feat selection fixture only")
	}
	state, err := replayFeats(b, level)
	if err != nil {
		return nil, err
	}
	raised := func(name string, _ int) int { return state.scores[name] }
	table := classFixtureLevel{ProficiencyBonus(level), experienceByLevel[level-1], experienceByLevel[min(level, 19)]}
	shared := classFixture{class: b.Class, label: class.label, hitDie: class.hitDie, perLevel: class.perLevel, saves: class.saves, levels: map[int]classFixtureLevel{level: table}, raise: raised}
	projected := *b
	if c := f.BackgroundChoice; c != nil {
		projected.Skills = trainedCreationSkills(b.Skills, c.Grants)
	}
	if h := f.HumanChoice; h != nil && h.Skill != nil {
		projected.Skills = trainedCreationSkills(projected.Skills, []CreationGrant{*h.Skill})
	}
	if err := shared.project(sheet, &projected, level, hp, maxHP, xp); err != nil {
		return nil, err
	}
	sheet.Scope = fmt.Sprintf("%s-%d%s", b.Class, level, featSelectionScopeSuffix)
	grants := featGrants(b.Class, level, f)
	if c := f.BackgroundChoice; c != nil && c.Entry == "" {
		if c.Campaign == nil {
			sheet.CreationChoices = backgroundChoices()
		}
		grants = nil
	} else if h := f.HumanChoice; h != nil && h.Skill == nil {
		sheet.CreationChoices = humanChoices()
		grants = nil
	}
	projectFeatGrants(sheet, state, grants, f.Feats, f)
	if err := applyFeatEffects(sheet, b); err != nil {
		return nil, err
	}
	if b.Casting != nil {
		if err := projectInitiateCasting(sheet, b, level); err != nil {
			return nil, err
		}
	}
	return sheet, nil
}

// projectFeatGrants lists every grant with its saved feat, and the options of
// the first open grant that has any.
func projectFeatGrants(sheet *CharacterSheet, state featState, grants []FeatGrant, saved []SelectedFeat, f *FeatSelectionFixture) {
	offered := false
	for _, grant := range grants {
		status := FeatGrantStatus{Grant: grant.ID, Label: grant.Label, SourceID: grant.SourceID}
		if i := slices.IndexFunc(saved, func(t SelectedFeat) bool { return t.Grant == grant.ID }); i >= 0 {
			saved := saved[i]
			if saved.Wished > 0 {
				status.Label += ", replaced by a Wish"
			}
			chosen, _ := featByID(saved.Feat)
			status.Feat, status.Name, status.Category, status.Increases, status.Detail = chosen.id, chosen.name, chosen.category, FormatIncreases(saved.Increases), savedDetail(saved)
			sheet.Capabilities = append(sheet.Capabilities, Capability{"feat-" + chosen.id, "Feat: " + chosen.name, chosen.SourceID(), false})
			if saved.Spells != nil && initiateReplaceReason(saved, state.level) == "" {
				status.Compose = append(status.Compose, fmt.Sprintf("%s/%s/%s=%s+drop=ID+add=ID", InitiateReplaceGrant, magicInitiateFeat, miList, saved.Spells.List))
			}
			sheet.FeatGrants = append(sheet.FeatGrants, status)
			continue
		}
		options, compose := state.options(grant), state.composable(grant)
		switch {
		case len(options) == 0 && len(compose) == 0:
			status.Unavailable = state.unavailable(grant)
		case offered:
			status.Unavailable = "Choose the earlier open feat first."
		default:
			offered = true
			sheet.CreationChoices = append(sheet.CreationChoices, options...)
			for _, c := range compose {
				status.Compose = append(status.Compose, grant.ID+"/"+c.id+"/"+f.choiceTemplate(grant.ID, c))
			}
		}
		sheet.FeatGrants = append(sheet.FeatGrants, status)
	}
}

// featFixtureConflicts reports a build that carries another class's state.
// The cast entitlement of Magic Initiate (feat_initiate.go) is the only
// casting state the fixture may hold.
func featFixtureConflicts(b *Build) bool {
	other := *b
	other.Casting = nil
	return martialOrCasterFields(&other) || (b.Casting != nil && !isInitiateCaster(b))
}

// options are the selections grant offers now.
func (s featState) options(grant FeatGrant) []CreationChoice {
	var options []CreationChoice
	for _, f := range feats {
		if s.classRecord && slices.ContainsFunc(s.composable(grant), func(c feat) bool { return c.id == f.id }) {
			// An outline: the player adds the linked choices.
			adds := "add three skills or tools"
			if f.multi == magicInitiateFeat {
				adds = "choose its ability and spells"
			}
			options = append(options, CreationChoice{SelectFeat, grant.ID + "/" + f.id, grant.Label + ": " + f.name + " (" + adds + ")", ""})
		}
		if f.multi != "" || s.eligible(grant, f) != "" {
			continue
		}
		for _, inc := range s.increaseOptions(f) {
			entry, label := grant.ID+"/"+f.id, f.name
			if inc != "" {
				entry += "/" + inc
				label += " (" + increaseLabel(inc) + ")"
			}
			options = append(options, CreationChoice{SelectFeat, entry, grant.Label + ": " + label, ""})
		}
	}
	return options
}

// composable lists the multi-part feats grant offers now, each taken with an
// entry the player composes.
func (s featState) composable(grant FeatGrant) []feat {
	var out []feat
	for _, f := range feats {
		if f.multi == "" || s.eligible(grant, f) != "" {
			continue
		}
		if f.multi == magicInitiateFeat && s.magicInitiateLists() >= len(magicInitiateLists) {
			continue
		}
		out = append(out, f)
	}
	return out
}

// magicInitiateLists counts the spell lists the saved selections use.
func (s featState) magicInitiateLists() int {
	n := 0
	for _, t := range s.taken {
		if t.Spells != nil {
			n++
		}
	}
	return n
}

// firstOpen is the grant whose feat is chosen next: the first without a saved
// feat that offers any option.
func (s featState) firstOpen(grants []FeatGrant) (FeatGrant, bool) {
	for _, g := range grants {
		if slices.ContainsFunc(s.taken, func(t SelectedFeat) bool { return t.Grant == g.ID }) {
			continue
		}
		if len(s.options(g)) > 0 || len(s.composable(g)) > 0 {
			return g, true
		}
	}
	return FeatGrant{}, false
}

// unavailable explains a grant with no option: a fixed feat that can't be
// taken, or an empty list.
func (s featState) unavailable(grant FeatGrant) string {
	if f, ok := featByID(grant.Feat); ok {
		return s.eligible(grant, f)
	}
	return "No feat qualifies for this grant now."
}

// increaseLabel shows "strength+1,dexterity+1" as "Strength +1, Dexterity +1".
func increaseLabel(text string) string {
	parts := strings.Split(text, ",")
	for i, p := range parts {
		a, n, _ := strings.Cut(p, "+")
		parts[i] = strings.ToUpper(a[:1]) + a[1:] + " +" + n
	}
	return strings.Join(parts, ", ")
}

// FeatSelection is what a confirmed feat selection saves and shows.
type FeatSelection struct {
	Grant      string         `json:"grant"`
	GrantLabel string         `json:"grant_label"`
	Feat       string         `json:"feat"`
	Category   string         `json:"category"`
	Increases  map[string]int `json:"increases,omitempty"`
	// Proficiencies and Spells are Skilled's and Magic Initiate's choices.
	Proficiencies []string             `json:"proficiencies,omitempty"`
	Spells        *MagicInitiateChoice `json:"magic_initiate,omitempty"`
	// ScoresBefore and ScoresAfter are the increased abilities only.
	// Replacement is a Magic Initiate spell change, which takes no grant.
	Replacement  *InitiateReplacement `json:"replacement,omitempty"`
	ScoresBefore map[string]int       `json:"scores_before,omitempty"`
	ScoresAfter  map[string]int       `json:"scores_after,omitempty"`
	MaxHPBefore  int                  `json:"max_hp_before"`
	MaxHPAfter   int                  `json:"max_hp_after"`
}

// ResolveFeatSelection describes the selection an open option names. It
// writes nothing; the caller saves Selected on the build and the new maximum
// Hit Points.
func ResolveFeatSelection(b *Build, sheet *CharacterSheet, level int, entry string) (*CreationChoiceReceipt, *SelectedFeat, error) {
	// A class record has only its background here.
	fixture := &FeatSelectionFixture{}
	record := IsClassFeatureFixture(sheet) && classFeats(b) != nil
	switch {
	case record:
		fixture.Background = sheet.background
	case !IsFeatSelectionFixture(sheet) || b == nil || b.FeatSelection == nil:
		return nil, nil, fmt.Errorf("unavailable feat selection")
	default:
		fixture = b.FeatSelection
	}
	if h := fixture.HumanChoice; h != nil && h.Skill == nil {
		return nil, nil, fmt.Errorf("choose size and Skillful first")
	}
	if c := fixture.BackgroundChoice; c != nil && c.Entry == "" {
		return nil, nil, fmt.Errorf("choose a background first")
	}
	parts := strings.Split(entry, "/")
	if len(parts) < 2 || len(parts) > 3 {
		return nil, nil, fmt.Errorf("unavailable feat selection")
	}
	if parts[0] == InitiateReplaceGrant {
		return resolveInitiateReplacement(b, sheet, level, parts)
	}
	named, known := featByID(parts[1])
	multi := known && named.multi != ""
	if !multi && !slices.ContainsFunc(sheet.CreationChoices, func(c CreationChoice) bool { return c.Kind == SelectFeat && c.EntryID == entry }) {
		return nil, nil, fmt.Errorf("unavailable feat selection")
	}
	chosen := SelectedFeat{Grant: parts[0], Feat: parts[1]}
	switch {
	case multi && len(parts) == 3:
		if err := parseFeatChoice(named, parts[2], &chosen); err != nil {
			return nil, nil, err
		}
	case multi:
		return nil, nil, fmt.Errorf("%s needs its choices: %s", named.name, fixture.choiceTemplate(chosen.Grant, named))
	case len(parts) == 3:
		increases, ok := ParseIncreases(parts[2])
		if !ok {
			return nil, nil, fmt.Errorf("invalid ability score increases")
		}
		chosen.Increases = increases
	}
	var state featState
	var grants []FeatGrant
	var err error
	if record {
		grants = classRecordGrants(b, level, fixture.Background)
		state, err = classFeatState(b, level, grants)
	} else {
		grants = featGrants(b.Class, level, fixture)
		state, err = replayFeats(b, level)
	}
	if err != nil {
		return nil, nil, err
	}
	grant, f, err := state.choose(grants, chosen)
	if err != nil {
		return nil, nil, err
	}
	for a, n := range chosen.Increases {
		if studied := sheet.studied[a]; studied > 0 && state.scores[a]+studied+n > f.cap {
			return nil, nil, fmt.Errorf("the magic book you studied has your %s at %d already, and %s raises a score to %d at most", abilityLabels[a], state.scores[a]+studied, f.name, f.cap)
		}
	}
	if list := fixture.fixedInitiateList(grant.ID); list != "" && (chosen.Spells == nil || chosen.Spells.List != list) {
		return nil, nil, fmt.Errorf("this background requires the %s spell list", list)
	}
	if record && chosen.Spells != nil {
		for _, id := range append(slices.Clone(chosen.Spells.Cantrips), chosen.Spells.Spell) {
			if reason := initiateUncastable(b, level, id); reason != "" {
				return nil, nil, fmt.Errorf("%s", reason)
			}
		}
	}
	// Feats are taken in grant order, as the sheet lists them.
	if open, ok := state.firstOpen(grants); !ok || open.ID != grant.ID {
		return nil, nil, fmt.Errorf("choose the earlier open feat first")
	}
	selection := &FeatSelection{Grant: grant.ID, GrantLabel: grant.Label, Feat: f.id, Category: f.category, Increases: chosen.Increases, Proficiencies: chosen.Proficiencies, Spells: chosen.Spells, MaxHPBefore: sheet.MaxHP.Value, MaxHPAfter: sheet.MaxHP.Value}
	if len(chosen.Increases) > 0 {
		selection.ScoresBefore, selection.ScoresAfter = map[string]int{}, map[string]int{}
		for a, n := range chosen.Increases {
			selection.ScoresBefore[a], selection.ScoresAfter[a] = state.scores[a], state.scores[a]+n
		}
	}
	if n := chosen.Increases["constitution"]; n > 0 {
		// Every level's Hit Points take the new modifier, without healing. A
		// maximum that Aid or a reduction adjusts is refused.
		before, err := featHitPoints(b, level, state.scores["constitution"])
		if err != nil || before+sheet.itemHitPoints != sheet.MaxHP.Value {
			return nil, nil, fmt.Errorf("an adjusted Hit Point maximum")
		}
		after, err := featHitPoints(b, level, state.scores["constitution"]+n)
		if err != nil {
			return nil, nil, err
		}
		selection.MaxHPAfter = after + sheet.itemHitPoints
	}
	label := featClasses(b.Class).label
	reason := fmt.Sprintf("%s for %s.", f.name, grant.Label)
	if len(chosen.Increases) > 0 {
		reason = fmt.Sprintf("%s for %s: %s.", f.name, grant.Label, increaseLabel(FormatIncreases(chosen.Increases)))
		if selection.MaxHPAfter != selection.MaxHPBefore {
			reason += fmt.Sprintf(" Maximum HP %d to %d for every level; current HP unchanged.", selection.MaxHPBefore, selection.MaxHPAfter)
		}
	}
	if detail := savedDetail(chosen); detail != "" {
		reason = fmt.Sprintf("%s for %s: %s.", f.name, grant.Label, detail)
	}
	switch {
	case f.asi:
	case f.effect != "":
		reason += " " + f.effect
	default:
		reason += " Its benefits are recorded on the sheet and aren't playable yet."
	}
	if grant.ID == lessonsGrant {
		chosen.Taken = level
		reason += " You keep the feat for as long as you have the invocation."
	} else {
		reason += " The feat is saved with its grant and can't be changed."
	}
	receipt := &CreationChoiceReceipt{RulesVersion: "srd-5.2.1", Kind: SelectFeat, Class: b.Class, ClassLevel: level, Choice: entry, Name: label + " feat: " + f.name, SourceIDs: []string{grant.SourceID, f.SourceID()}, Reason: reason, Feat: selection}
	return receipt, &chosen, nil
}

// savedDetail puts a multi-part choice in words, or "".
func savedDetail(chosen SelectedFeat) string {
	switch {
	case len(chosen.Proficiencies) > 0:
		names := make([]string, len(chosen.Proficiencies))
		for i, p := range chosen.Proficiencies {
			names[i] = proficiencyName(p)
		}
		return "proficiency in " + strings.Join(names, ", ")
	case chosen.Spells != nil:
		m := chosen.Spells
		return fmt.Sprintf("%s list, %s; cantrips %s and %s; level 1 %s; always prepared", strings.ToUpper(m.List[:1])+m.List[1:], strings.ToUpper(m.Ability[:1])+m.Ability[1:], magicInitiateName(m.List, 0, m.Cantrips[0]), magicInitiateName(m.List, 0, m.Cantrips[1]), magicInitiateName(m.List, 1, m.Spell))
	}
	return ""
}

// proficiencyName shows "sleight-of-hand" as "Sleight of Hand".
func proficiencyName(id string) string {
	words := strings.Split(id, "-")
	for i, w := range words {
		if i == 0 || !slices.Contains([]string{"of", "and"}, w) {
			words[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	return strings.Join(words, " ")
}
