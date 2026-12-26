package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// BarbarianChoices holds the authorized melee weapons in acquisition order.
// Only the first BarbarianMasteryKinds(level) apply. The next choice, if any,
// is reviewed with the HP decision. The subclass and extra skill take effect
// together on reaching level 3.
type BarbarianChoices struct {
	Masteries   []string `json:"masteries"`
	PrimalSkill string   `json:"primal_skill,omitempty"`
	Berserker   bool     `json:"berserker,omitempty"`
}

const (
	FeaturePrimalChampion  = "primal-champion"
	barbarianFeatureSource = subclassCatalogue + "feature/barbarian/"
)

// Barbarian table and class features (SRD 5.2.1 pp. 28–30, adapted).
var barbarianFeatures = []struct {
	level int
	fixtureFeature
}{
	{1, rage},
	{1, fixtureFeature{FeatureUnarmoredDefense, "Unarmored Defense", "barbarian/unarmored-defense"}},
	{1, fixtureFeature{"weapon-mastery", "Weapon Mastery", "barbarian/weapon-mastery"}},
	{2, dangerSense}, {2, reckless},
	{3, primal},
	{5, extraAttack}, {5, fixtureFeature{"fast-movement", "Fast Movement", "barbarian/fast-movement"}},
	{7, feralInstinct}, {7, pounce}, {9, brutal}, {11, relentless}, {13, improved}, {15, persistent}, {17, improved17}, {18, indomitable},
	{20, fixtureFeature{FeaturePrimalChampion, "Primal Champion", "barbarian/primal-champion"}},
}

func barbarianLevelFeatures(level int) []fixtureFeature {
	var out []fixtureFeature
	for _, g := range barbarianFeatures {
		if level >= g.level {
			out = append(out, g.fixtureFeature)
		}
	}
	return out
}

func barbarianLevelTable(level int) featureFixtureLevel {
	next := 0
	if level < 20 {
		next = clericLevelXP[level+1]
	}
	return featureFixtureLevel{12, 7, ProficiencyBonus(level), clericLevelXP[level], next, barbarianClass.saves, barbarianLevelFeatures(level)}
}

func (c *BarbarianChoices) valid(b *Build, level int) bool {
	if b.Class != "barbarian" || level < 1 || level > 20 || b.Barbarian != nil || b.Monk != nil || b.Bard != nil || b.FeatSelection != nil || b.CreationChoices != nil || b.Multiclass != nil {
		return false
	}
	if a := b.Advancement; a != nil && (a.Entered != "" || a.Raised != "" || a.Level != level) {
		return false
	}
	// Validate the whole list against the current row or the one additional
	// selection allowed just before levels 4 and 10.
	masteryLevel := level
	if len(c.Masteries) > BarbarianMasteryKinds(level) {
		masteryLevel++
	}
	if ValidateBarbarianMastery(masteryLevel, c.Masteries) != nil {
		return false
	}
	switch {
	// A Wish that replaced a feat can have taken a skill that left nothing to choose.
	case c.PrimalSkill == "" && (level > 2 || c.Berserker) && len(primalSkillsLeft(b)) > 0 && !slices.ContainsFunc(savedFeats(b), func(t SelectedFeat) bool { return t.Wished > 0 }):
		return false
	case level == 2 && c.Berserker:
		if c.PrimalSkill == "" {
			return true
		}
		p := ClassProvenance{Class: b.Class}
		for _, skill := range b.Skills {
			p.Skills = append(p.Skills, SkillProvenance{Skill: skill})
		}
		_, err := PreviewPrimalKnowledgeSkill(&p, level+1, c.PrimalSkill)
		return err == nil
	case level < 3:
		return !c.Berserker && c.PrimalSkill == ""
	default:
		return !c.Berserker && b.Features.Subclass == Berserker && (c.PrimalSkill == "" || slices.Contains(BarbarianClassSkills, c.PrimalSkill) && slices.Contains(b.Skills, c.PrimalSkill))
	}
}

// primalSkillsLeft are the skills Primal Knowledge can still give. A character
// whose background, species and feats already gave every Barbarian class skill
// has none, and gains no skill from the feature.
func primalSkillsLeft(b *Build) []string {
	return slices.DeleteFunc(slices.Clone(BarbarianClassSkills), func(skill string) bool { return slices.Contains(b.Skills, skill) })
}

func primalChampion(name string, score int) int {
	if name == "strength" || name == "constitution" {
		return increaseAbility(score, 4, 25)
	}
	return score
}

func barbarianAdvance(t LevelTransition, b *Build) (LevelTransition, bool) {
	if !t.Entry {
		c := b.Features.BarbarianChoices
		if c == nil || !c.valid(b, t.From) || !b.Features.Entitled || b.Features.Profile != FeatureFixtureProfile ||
			(t.From == 2 && !c.Berserker) || ValidateBarbarianMastery(t.From+1, c.Masteries) != nil {
			return LevelTransition{}, false
		}
		t.ClassLevel = t.From + 1
	}
	t.sources = append(t.sources, fmt.Sprintf("%slevel/barbarian/%d", subclassCatalogue, t.ClassLevel))
	for _, g := range barbarianFeatures {
		if g.level != t.ClassLevel {
			continue
		}
		id := g.id
		if id == FeatureImprovedBrutalStrike {
			id += "-13"
		}
		t.sources = append(t.sources, barbarianFeatureSource+id)
	}
	if t.ClassLevel == 3 {
		t.sources = append(t.sources, barbarianFeatureSource+"barbarian-subclass")
	}
	if slices.Contains(asiLevels("barbarian"), t.ClassLevel) {
		t.sources = append(t.sources, barbarianFeatureSource+"ability-score-improvement")
	}
	if t.ClassLevel == 19 {
		t.sources = append(t.sources, barbarianFeatureSource+"epic-boon")
	}
	path, _ := classSubclass("barbarian")
	for _, grant := range path.Features {
		if grant.Level == t.ClassLevel {
			t.sources = append(t.sources, path.FeatureSourceID(grant.ID))
		}
	}
	return t, true
}

// barbarianLevelChoices lists the choices the next level still needs: the
// subclass and Primal Knowledge skill at 3, and one more mastered weapon at 4
// and 10.
func barbarianLevelChoices(b *Build, level int) []CasterLevelChoice {
	c := b.Features.BarbarianChoices
	groups := []CasterLevelChoice{}
	if level == subclassLevel && !c.Berserker {
		groups = append(groups, CasterLevelChoice{"subclass", "Subclass", 1, []string{Berserker}, nil})
		if skills := primalSkillsLeft(b); len(skills) > 0 {
			groups = append(groups, CasterLevelChoice{"primal-skill", "Primal Knowledge skill", 1, skills, nil})
		}
	}
	if BarbarianMasteryKinds(level) > len(c.Masteries) {
		groups = append(groups, CasterLevelChoice{"mastery", "New Weapon Mastery", 1, barbarianMasteryOptions(c.Masteries), nil})
	}
	return groups
}

// barbarianMasteryOptions are the weapons a Barbarian can still master, each
// with "_" for a space so an entry stays one word.
func barbarianMasteryOptions(held []string) []string {
	LookupWeapon(Dagger) // loads the table
	var out []string
	for _, w := range weaponsTable {
		if _, err := barbarianMasteryWeapon(w.Name); err == nil && !slices.Contains(held, w.Name) {
			out = append(out, strings.ReplaceAll(w.Name, " ", "_"))
		}
	}
	return out
}

// bindBarbarianStep stages the next level's choices on the request's private
// build. A build that already holds them needs no entry.
func bindBarbarianStep(b *Build, from int, entries []string) error {
	level := from + 1
	if level > 20 || !b.Features.BarbarianChoices.valid(b, from) {
		return fmt.Errorf("complete the current Barbarian level's choices before advancing")
	}
	groups := barbarianLevelChoices(b, level)
	c := *b.Features.BarbarianChoices
	c.Masteries = slices.Clone(c.Masteries)
	used := map[string]bool{}
	for _, entry := range entries {
		verb, id, _ := strings.Cut(entry, "/")
		i := slices.IndexFunc(groups, func(g CasterLevelChoice) bool { return g.Verb == verb })
		if i < 0 || used[verb] || !slices.Contains(groups[i].Options, id) {
			return fmt.Errorf("choose only options offered for Barbarian level %d", level)
		}
		used[verb] = true
		switch verb {
		case "subclass":
			c.Berserker = true
		case "primal-skill":
			c.PrimalSkill = id
		case "mastery":
			c.Masteries = append(c.Masteries, strings.ReplaceAll(id, "_", " "))
		}
	}
	for _, g := range groups {
		if !used[g.Verb] {
			return fmt.Errorf("choose 1 for %s at Barbarian level %d (%s)", g.Label, level, g.Verb)
		}
	}
	b.Features.BarbarianChoices = &c
	return nil
}

func projectBarbarianProgression(sheet *CharacterSheet, b *Build, level, hp, xp int) {
	c := b.Features.BarbarianChoices
	if level < 20 && xp >= clericLevelXP[level+1] {
		sheet.BarbarianLevelChoices = barbarianLevelChoices(b, level+1)
	}
	speed := []Term{speciesSpeedTerm(b)}
	if level >= fastMovementLevel {
		label, feet := "Fast Movement", fastMovementFeet
		if IsHeavyArmor(b.Armor) {
			label, feet = "Fast Movement withheld while wearing Heavy armor", 0
		}
		speed = append(speed, Term{label, feet, fastMovementSource})
	}
	if hp == 0 {
		speed = append(speed, term("Unconscious: Speed is 0", -derived(speed...).Value, "rules-glossary/unconscious"))
	}
	value := derived(speed...)
	sheet.Speed = &value
	for i, f := range sheet.Capabilities {
		if f.ID == "weapon-mastery" {
			sheet.Capabilities[i].Label += " (" + strings.Join(c.Masteries[:BarbarianMasteryKinds(level)], ", ") + ")"
		}
	}
	if level >= 3 && c.PrimalSkill != "" {
		skill := sheet.Skills[c.PrimalSkill]
		for i, t := range skill.Derivation {
			if t.SourceID == prefix+"character/skill-proficiencies" {
				skill.Derivation[i].SourceID = prefix + "barbarian/primal-knowledge"
				skill.Derivation[i].Label = "Primal Knowledge proficiency"
			}
		}
	}
	if level >= 3 {
		sheet.Capabilities = append(sheet.Capabilities, Capability{"barbarian-subclass", "Path of the Berserker", barbarianFeatureSource + "barbarian-subclass", false})
	}
	for _, l := range asiLevels("barbarian") {
		if level >= l {
			sheet.Capabilities = append(sheet.Capabilities, Capability{fmt.Sprintf("ability-score-improvement-%d", l), fmt.Sprintf("Ability Score Improvement or another feat (level %d)", l), barbarianFeatureSource + "ability-score-improvement", false})
		}
	}
	if level >= 19 {
		sheet.Capabilities = append(sheet.Capabilities, Capability{"epic-boon", "Epic Boon or another feat", barbarianFeatureSource + "epic-boon", false})
	}
}

// BarbarianSummary describes only the destination row for the player to confirm.
func (t LevelTransition) BarbarianSummary(b *Build) string {
	l := t.ClassLevel
	var labels []string
	for _, g := range barbarianFeatures {
		if g.level == l {
			labels = append(labels, g.label)
		}
	}
	path, _ := classSubclass("barbarian")
	for _, g := range path.Features {
		if g.Level == l {
			labels = append(labels, g.Name)
		}
	}
	s := fmt.Sprintf("Rage uses %d, Rage damage +%d, Weapon Mastery %d.", rageByLevel[l].uses, rageByLevel[l].damage, BarbarianMasteryKinds(l))
	if len(labels) > 0 {
		s += " Gain " + strings.Join(labels, ", ") + "."
	}
	switch {
	case l == 3 && b.Features.BarbarianChoices.PrimalSkill == "":
		s += " Confirm Path of the Berserker. You already have every Barbarian class skill, so Primal Knowledge adds none."
	case l == 3:
		s += " Confirm Path of the Berserker and proficiency in " + b.Features.BarbarianChoices.PrimalSkill + "."
	case l == 19:
		s += " " + chooseFeatAfter + "."
	case l == 20:
		s += " Strength and Constitution each increase by 4, to a maximum of 25. Recalculate maximum HP for all 20 levels."
	case slices.Contains(asiLevels("barbarian"), l):
		s += " " + chooseFeatAfter + "."
	}
	if t.Entry && len(b.Multiclass.Enter.Masteries) > 0 {
		s += " Master " + strings.Join(b.Multiclass.Enter.Masteries, " and ") + "."
	}
	if !t.Entry && BarbarianMasteryKinds(l) > BarbarianMasteryKinds(l-1) {
		s += " Add mastery of " + b.Features.BarbarianChoices.Masteries[BarbarianMasteryKinds(l)-1] + "."
	}
	return s
}
