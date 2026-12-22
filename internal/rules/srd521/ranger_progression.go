package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// The Ranger's level gains (SRD 5.2.1 PDF pp. 57-61; adapted, see
// Attribution). The isolated casting Ranger takes each level's own row through
// the shared advancement confirmation: its newly prepared spells, the Hunter
// subclass and Hunter's Prey at level 3, Defensive Tactics at level 7 and the
// two Expertise skills at level 9. Deft Explorer and the Fighting Style keep
// their own level 2 choices, and feats their own fixture.

// projectRangerProgression lists the level's feat rows and offers the next
// level's choices once its XP is earned.
func projectRangerProgression(sheet *CharacterSheet, b *Build, level, xp int) {
	for _, l := range asiLevels("ranger") {
		if level >= l {
			sheet.Capabilities = append(sheet.Capabilities, Capability{fmt.Sprintf("ability-score-improvement-%d", l), fmt.Sprintf("Ability Score Improvement or qualified feat (Ranger %d)", l), subclassCatalogue + "feature/ranger/ability-score-improvement", false})
		}
	}
	if level >= 19 {
		sheet.Capabilities = append(sheet.Capabilities, Capability{"epic-boon", "Epic Boon or qualified feat", subclassCatalogue + "feature/ranger/epic-boon", false})
	}
	if b.Advancement == nil && level < 20 && xp >= clericLevelXP[level+1] && completeRangerRow(b, level) {
		sheet.RangerLevelChoices = rangerLevelChoices(b, level+1)
	}
}

// completeRangerRow reports a casting Ranger that made every choice of its
// level, so it can take the next one.
func completeRangerRow(b *Build, level int) bool {
	if !isRangerCaster(b) || level < 1 || level > 20 || !b.Features.Entitled || b.Features.Profile != FeatureFixtureProfile ||
		b.Multiclass != nil || b.CreationChoices != nil || b.FeatSelection != nil || b.Monk != nil || b.Bard != nil || b.Barbarian != nil {
		return false
	}
	f := b.Features
	hunter := level >= subclassLevel
	if hunter != (f.Subclass == Hunter) || hunter != (f.HuntersPrey != "") || (level >= DefensiveTacticsLevel) != (f.DefensiveTactics != "") {
		return false
	}
	if level >= deftExplorerLevelMin && (b.Casting.SpellCohort.FightingStyle == "" || len(b.Expertise) == 0) {
		return false
	}
	if level >= expertiseLevelMin && len(b.Expertise) != 3 {
		return false
	}
	return len(rangerHeld(b.Casting.SpellCohort.Spells)) == RangerPreparedCount(level) && validateRangerCasting(b, level) == nil
}

// rangerSpellOptions are the cohort spells a Ranger of level may newly
// prepare.
func rangerSpellOptions(b *Build, level int) []string {
	var options []string
	for _, s := range RangerSpellList() {
		if s.Level > 0 && s.ID != HuntersMarkSpell && !slices.Contains(b.Casting.SpellCohort.Spells, s.ID) && rangerChoosable(s.ID, level) == nil {
			options = append(options, s.ID)
		}
	}
	return options
}

func rangerLevelChoices(b *Build, level int) []CasterLevelChoice {
	// Empty rather than nil: a level with nothing to choose is still offered.
	groups := []CasterLevelChoice{}
	add := func(verb, label string, count int, options []string) {
		if count > 0 {
			groups = append(groups, CasterLevelChoice{Verb: verb, Label: label, Count: count, Options: options})
		}
	}
	switch level {
	case subclassLevel:
		add("subclass", "Ranger subclass", 1, []string{Hunter})
		add("prey", "Hunter's Prey", 1, []string{FeatureColossusSlayer, FeatureHordeBreaker})
	case DefensiveTacticsLevel:
		add("tactics", defensiveTacticsLabel, 1, DefensiveTacticsOptions())
	case expertiseLevelMin:
		add("expertise", "Expertise", 2, slices.DeleteFunc(slices.Clone(b.Skills), func(skill string) bool { return slices.Contains(b.Expertise, skill) }))
	}
	add("spell", "New prepared spell", RangerPreparedCount(level)-len(rangerHeld(b.Casting.SpellCohort.Spells)), rangerSpellOptions(b, level))
	return groups
}

// rangerLevelFeatures are the class features each Ranger level adds, without
// the Hunter's own.
var rangerLevelFeatures = map[int][]string{
	2: {"deft-explorer", "fighting-style"}, 4: {"ability-score-improvement"}, 5: {"extra-attack"}, 6: {"roving"},
	8: {"ability-score-improvement"}, 9: {"expertise"}, 10: {"tireless"}, 12: {"ability-score-improvement"},
	13: {"relentless-hunter"}, 14: {"natures-veil"}, 16: {"ability-score-improvement"}, 17: {"precise-hunter"},
	18: {"feral-senses"}, 19: {"epic-boon"}, 20: {"foe-slayer"},
}

func bindRangerStep(b *Build, from int, entries []string) error {
	b.casterStep = nil
	level := from + 1
	if level < 2 || level > 20 {
		return fmt.Errorf("this fixture cannot advance to Ranger level %d", level)
	}
	if b.Advancement != nil || !completeRangerRow(b, from) {
		return fmt.Errorf("complete the current Ranger level's spells, Deft Explorer, Fighting Style and Hunter choices before advancing")
	}
	next := cloneWarlockBuild(b)
	next.Expertise = slices.Clone(b.Expertise)
	groups := rangerLevelChoices(next, level)
	used := map[string]int{}
	var details []string
	for _, entry := range entries {
		verb, rest, ok := strings.Cut(entry, "/")
		i := slices.IndexFunc(groups, func(g CasterLevelChoice) bool { return g.Verb == verb })
		if !ok || i < 0 {
			return fmt.Errorf("choose only options offered for Ranger level %d", level)
		}
		group := groups[i]
		picked := []string{rest}
		if verb == "expertise" {
			picked = strings.Split(rest, "/")
		}
		for _, value := range picked {
			if used[verb]++; used[verb] > group.Count {
				return fmt.Errorf("too many choices for %s", group.Label)
			}
			if !slices.Contains(group.Options, value) {
				return fmt.Errorf("choose an eligible option for %s", group.Label)
			}
			switch verb {
			case "subclass":
				next.Features.Subclass = value
			case "prey":
				next.Features.HuntersPrey = value
			case "tactics":
				next.Features.DefensiveTactics = value
			case "expertise":
				if slices.Contains(next.Expertise, value) {
					return fmt.Errorf("choose two distinct skills for Expertise")
				}
				next.Expertise = append(next.Expertise, value)
			case "spell":
				if slices.Contains(next.Casting.SpellCohort.Spells, value) {
					return fmt.Errorf("you already prepare %s", value)
				}
				next.Casting.SpellCohort.Spells = append(next.Casting.SpellCohort.Spells, value)
			}
		}
		details = append(details, group.Label+" — "+strings.Join(picked, ", "))
	}
	for _, g := range groups {
		if used[g.Verb] != g.Count {
			return fmt.Errorf("choose %d for %s at Ranger level %d (%s)", g.Count, g.Label, level, g.Verb)
		}
	}
	// Deft Explorer and the Fighting Style are chosen on the level 2 Ranger.
	if level != deftExplorerLevelMin && !completeRangerRow(next, level) {
		return fmt.Errorf("complete all Ranger level %d choices", level)
	}
	if err := validateRangerCasting(next, level); err != nil {
		return err
	}
	step := &casterStep{from: from, after: next, sources: []string{fmt.Sprintf("%slevel/ranger/%d", subclassCatalogue, level)}}
	for _, id := range rangerLevelFeatures[level] {
		step.sources = append(step.sources, subclassCatalogue+"feature/ranger/"+id)
		details = append(details, strings.ReplaceAll(id, "-", " "))
	}
	if subclass, ok := classSubclass("ranger"); ok && next.Features.Subclass == subclass.ID {
		for _, feature := range subclass.Features {
			if feature.Level == level {
				step.sources = append(step.sources, subclass.FeatureSourceID(feature.ID))
				details = append(details, strings.ReplaceAll(feature.ID, "-", " "))
			}
		}
	}
	if level == deftExplorerLevelMin {
		details = append(details, "Choose Deft Explorer and a Fighting Style before the next level")
	}
	if uses := FavoredEnemyUses(level); uses != FavoredEnemyUses(from) {
		details = append(details, fmt.Sprintf("Favored Enemy uses %d → %d", FavoredEnemyUses(from), uses))
	}
	if RangerSlots(level) != RangerSlots(from) {
		details = append(details, fmt.Sprintf("Spell slots by level %v → %v", rangerSlotList(from), rangerSlotList(level)))
	}
	step.summary = fmt.Sprintf("Ranger level %d requires %d XP. %d prepared spells besides Hunter's Mark. %s.", level, clericLevelXP[level], RangerPreparedCount(level), strings.Join(details, ". "))
	b.casterStep = step
	return nil
}

// rangerSlotList are the Ranger's slots of spell levels 1 to 5.
func rangerSlotList(level int) []int {
	slots := RangerSlots(level)
	return slots[:5]
}
