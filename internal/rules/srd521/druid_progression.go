package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// The Druid's level gains (SRD 5.2.1 PDF pp. 41-46; adapted, see
// Attribution). The isolated casting Druid takes each level's own row through
// the shared advancement confirmation: its cantrips and prepared spells, the
// Wild Shape forms Edda runs, the Circle of the Land at level 3, Elemental
// Fury at level 7 and one optional cantrip replacement.

// druidLevelFeatures are the Druid table's features by level (PDF p. 41).
var druidLevelFeatures = map[int][]string{
	1: {"spellcasting", "druidic", "primal-order"}, 2: {"wild-shape", "wild-companion"}, 3: {"druid-subclass"},
	4: {"ability-score-improvement"}, 5: {"wild-resurgence"}, 7: {"elemental-fury"}, 8: {"ability-score-improvement"},
	12: {"ability-score-improvement"}, 15: {"improved-elemental-fury"}, 16: {"ability-score-improvement"},
	18: {"beast-spells"}, 19: {"epic-boon"}, 20: {"archdruid"},
}

// druidRowSources names one Druid level's catalogue records.
func druidRowSources(level int) []string {
	sources := []string{fmt.Sprintf("%slevel/druid/%d", subclassCatalogue, level)}
	for _, id := range druidLevelFeatures[level] {
		sources = append(sources, subclassCatalogue+"feature/druid/"+id)
	}
	return sources
}

// projectDruidProgression lists the level's feat rows and offers the next
// level's choices once its XP is earned.
func projectDruidProgression(sheet *CharacterSheet, b *Build, level, xp int) {
	for _, l := range asiLevels("druid") {
		if level >= l {
			sheet.Capabilities = append(sheet.Capabilities, Capability{fmt.Sprintf("ability-score-improvement-%d", l), fmt.Sprintf("Ability Score Improvement or qualified feat (Druid %d)", l), subclassCatalogue + "feature/druid/ability-score-improvement", false})
		}
	}
	if level >= 19 {
		sheet.Capabilities = append(sheet.Capabilities, Capability{"epic-boon", "Epic Boon or qualified feat", subclassCatalogue + "feature/druid/epic-boon", false})
	}
	if b.Advancement == nil && level < 20 && xp >= clericLevelXP[level+1] && completeDruidRow(b, level) {
		sheet.DruidLevelChoices = druidLevelChoices(b, level+1)
	}
}

// completeDruidRow reports a casting Druid that made every choice of its
// level, so it can take the next one. Wild Shape forms are not required: the
// next level asks for any still open.
func completeDruidRow(b *Build, level int) bool {
	if !isDruidCaster(b) || level < 1 || level > 20 || !b.Features.Entitled || b.Features.Profile != FeatureFixtureProfile ||
		b.Multiclass != nil || b.CreationChoices != nil || b.FeatSelection != nil || b.Monk != nil || b.Bard != nil || b.Barbarian != nil {
		return false
	}
	f := b.Features
	if (level >= subclassLevel) != (f.Subclass == CircleOfTheLand) || (level >= ElementalFuryLevel) != (f.ElementalFury != "") ||
		validateDruidCasting(b, level) != nil || validateElementalFury(b.Class, level, f) != nil || validateWildShape(b.Class, level, f) != nil {
		return false
	}
	cantrips, prepared := druidHeld(b.Casting.SpellCohort.Spells, druidPreparedGrants(b, level))
	return cantrips == DruidCantrips(level)+druidExtraCantrips(b) && prepared == DruidPreparedCount(level)
}

// openDruidForms are the Beast forms a Druid of level may still learn, and how
// many of them it learns now.
func openDruidForms(f *FeatureFixture, level int) ([]string, int) {
	var open []string
	for form := range wildShapeForms {
		if wildShapeEligible(form, level) == "" && !slices.Contains(f.KnownForms, form) {
			open = append(open, form)
		}
	}
	slices.Sort(open)
	limit, _, _, _ := WildShapeLimits(level)
	return open, max(0, min(limit-len(f.KnownForms), len(open)))
}

// druidStepSpells removes the spells a new level makes always prepared from
// the Druid's own list, so their places open again.
func druidStepSpells(b *Build, level int) *Build {
	next := cloneWarlockBuild(b)
	always := druidPreparedGrants(next, level)
	next.Casting.SpellCohort.Spells = slices.DeleteFunc(next.Casting.SpellCohort.Spells, func(id string) bool { return slices.Contains(always, id) })
	return next
}

func druidLevelChoices(b *Build, level int) []CasterLevelChoice {
	var groups []CasterLevelChoice
	add := func(verb, label string, count int, options, replace []string) {
		if count > 0 && len(options) > 0 && (replace == nil || len(replace) > 0) {
			groups = append(groups, CasterLevelChoice{verb, label, count, options, replace})
		}
	}
	next := druidStepSpells(b, level)
	if level == subclassLevel {
		add("subclass", "Druid subclass", 1, []string{CircleOfTheLand}, nil)
	}
	if level == ElementalFuryLevel {
		add("fury", "Elemental Fury", 1, []string{ElementalFuryPotent, ElementalFuryPrimal}, nil)
	}
	forms, open := openDruidForms(next.Features, level)
	add("form", "Known Wild Shape form", open, forms, nil)
	held := next.Casting.SpellCohort.Spells
	circle := druidPreparedGrants(next, level)
	var cantrips, spells, heldCantrips []string
	for _, s := range DruidSpellList() {
		switch {
		case slices.Contains(circle, s.ID):
		case slices.Contains(held, s.ID):
			if s.Level == 0 {
				heldCantrips = append(heldCantrips, s.ID)
			}
		case druidChoosable(s.ID, level, circle, s.Level == 0) != nil:
		case s.Level == 0:
			cantrips = append(cantrips, s.ID)
		default:
			spells = append(spells, s.ID)
		}
	}
	cantripCount, preparedCount := druidHeld(held, circle)
	add("cantrip", "New cantrip", DruidCantrips(level)+druidExtraCantrips(b)-cantripCount, cantrips, nil)
	add("spell", "New prepared spell", DruidPreparedCount(level)-preparedCount, spells, nil)
	add("replace-cantrip", "Replace a cantrip", 1, cantrips, heldCantrips)
	return groups
}

// bindDruidStep validates the player's choices for the next Druid level and
// stages the resulting build on the request's private copy.
func bindDruidStep(b *Build, from int, entries []string) error {
	b.casterStep = nil
	level := from + 1
	if level < 2 || level > 20 {
		return fmt.Errorf("this fixture cannot advance to Druid level %d", level)
	}
	if b.Advancement != nil || !completeDruidRow(b, from) {
		return fmt.Errorf("complete the current Druid level's spells, subclass and Elemental Fury choices before advancing")
	}
	groups := druidLevelChoices(b, level)
	next := druidStepSpells(b, level)
	f := next.Features
	held := &next.Casting.SpellCohort.Spells
	used := map[string]int{}
	var details []string
	for _, entry := range entries {
		verb, rest, ok := strings.Cut(entry, "/")
		i := slices.IndexFunc(groups, func(g CasterLevelChoice) bool { return g.Verb == verb })
		if !ok || i < 0 {
			return fmt.Errorf("choose only options offered for Druid level %d", level)
		}
		group := groups[i]
		picks := strings.Split(rest, "/")
		if group.Replace != nil {
			// "replace-cantrip/old/new"
			if len(picks) != 2 || !slices.Contains(group.Replace, picks[0]) {
				return fmt.Errorf("choose an eligible option for %s", group.Label)
			}
			used[verb]++
		} else {
			// The web joins several forms in one entry.
			used[verb] += len(picks)
		}
		if used[verb] > group.Count {
			return fmt.Errorf("too many choices for %s", group.Label)
		}
		added := picks
		if group.Replace != nil {
			added = picks[1:]
		}
		for _, id := range added {
			if !slices.Contains(group.Options, id) || (verb != "subclass" && verb != "fury" && (slices.Contains(*held, id) || slices.Contains(f.KnownForms, id))) {
				return fmt.Errorf("choose an eligible option for %s", group.Label)
			}
			switch verb {
			case "subclass":
				f.Subclass = id
			case "fury":
				f.ElementalFury = id
			case "form":
				f.KnownForms = append(f.KnownForms, id)
			case "cantrip", "spell":
				*held = append(*held, id)
			case "replace-cantrip":
				at := slices.Index(*held, picks[0])
				if at < 0 {
					return fmt.Errorf("choose an eligible option for %s", group.Label)
				}
				(*held)[at] = id
				f.DruidCantripReplacedAt = level
			}
		}
		details = append(details, group.Label+" — "+strings.Join(picks, ", "))
	}
	for _, g := range groups {
		if g.Replace == nil && used[g.Verb] != g.Count {
			return fmt.Errorf("choose %d for %s at Druid level %d (%s)", g.Count, g.Label, level, g.Verb)
		}
	}
	if !completeDruidRow(next, level) {
		return fmt.Errorf("complete all Druid level %d choices", level)
	}
	step := &casterStep{from: from, after: next, sources: druidRowSources(level)}
	for _, id := range druidLevelFeatures[level] {
		details = append(details, strings.ReplaceAll(id, "-", " "))
	}
	if next.Features.Subclass == CircleOfTheLand {
		circle, _ := classSubclass("druid")
		for _, feature := range circle.Features {
			if feature.Level == level {
				step.sources = append(step.sources, circle.FeatureSourceID(feature.ID))
				details = append(details, feature.Name)
			}
		}
		for _, id := range CircleLandSpells(f.Land, level) {
			if !slices.Contains(CircleLandSpells(f.Land, from), id) {
				details = append(details, id+" becomes always prepared")
			}
		}
	}
	if slices.Contains(asiLevels("druid"), level) || level == 19 {
		details = append(details, "Select a feat on the separate feat fixture")
	}
	step.summary = fmt.Sprintf("Druid level %d requires %d XP. %d cantrips, %d prepared spells, %d Wild Shape uses, spell slots %s. %s.", level, clericLevelXP[level], DruidCantrips(level)+druidExtraCantrips(b), DruidPreparedCount(level), WildShapeUses(level), slotSummary(FullCasterSlots(level)), strings.Join(details, ". "))
	b.casterStep = step
	return nil
}

// slotSummary is a slot table as "4/3/2", from level 1 up.
func slotSummary(slots [9]int) string {
	var parts []string
	for _, n := range slots {
		if n > 0 {
			parts = append(parts, fmt.Sprint(n))
		}
	}
	return strings.Join(parts, "/")
}
