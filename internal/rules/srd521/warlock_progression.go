package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// The Warlock's level gains (SRD 5.2.1 PDF pp. 71–76; adapted, see
// Attribution). The isolated casting Warlock takes each level's own row
// through the shared advancement confirmation: its Eldritch Invocations,
// cantrips, prepared spells and Mystic Arcanum, the Fiend Patron at level 3,
// and one optional replacement of each kind.

// projectWarlockProgression lists the level's feat rows and offers the next
// level's choices once its XP is earned.
func projectWarlockProgression(sheet *CharacterSheet, b *Build, level, xp int) {
	for _, l := range asiLevels("warlock") {
		if level >= l {
			sheet.Capabilities = append(sheet.Capabilities, Capability{fmt.Sprintf("ability-score-improvement-%d", l), fmt.Sprintf("Ability Score Improvement or qualified feat (Warlock %d)", l), subclassCatalogue + "feature/warlock/ability-score-improvement", false})
		}
	}
	if level >= 19 {
		sheet.Capabilities = append(sheet.Capabilities, Capability{"epic-boon", "Epic Boon or qualified feat", subclassCatalogue + "feature/warlock/epic-boon", false})
	}
	if b.Advancement == nil && level < 20 && xp >= clericLevelXP[level+1] && completeWarlockRow(b, level) {
		sheet.WarlockLevelChoices = warlockLevelChoices(b, level+1)
	}
}

// completeWarlockRow reports a casting Warlock that made every choice of its
// level, so it can take the next one.
func completeWarlockRow(b *Build, level int) bool {
	if !isWarlockCaster(b) || level < 1 || level > 20 || !b.Features.Entitled || b.Features.Profile != FeatureFixtureProfile ||
		b.Multiclass != nil || b.CreationChoices != nil || b.FeatSelection != nil || b.Monk != nil || b.Bard != nil || b.Barbarian != nil {
		return false
	}
	f := b.Features
	if (level >= subclassLevel) != (f.Subclass == FiendPatron) || validateWarlockFeatures(b, level) != nil || validateWarlockCasting(b, level) != nil {
		return false
	}
	cantrips, prepared := warlockHeld(b, level)
	return len(f.Invocations) == InvocationCount(level) && len(cantrips) == WarlockCantrips(level) &&
		len(prepared) == WarlockPreparedCount(level) && len(f.MysticArcanum) == arcanumLevels(level)
}

// warlockHeld are the cantrips and spells that count against the Warlock
// table, without those another source always prepares.
func warlockHeld(b *Build, level int) (cantrips, spells []string) {
	always := warlockAlwaysPrepared(b, level)
	for _, id := range b.Casting.SpellCohort.Spells {
		if slices.Contains(always, id) {
			continue
		}
		if listed, _ := WarlockListSpell(id); listed.Level == 0 {
			cantrips = append(cantrips, id)
		} else {
			spells = append(spells, id)
		}
	}
	return cantrips, spells
}

// warlockStepInvocations are the invocations a level choice may name: each
// one the draft qualifies for and doesn't hold. Pact of the Tome is left out:
// its entry names its book with "+", so it is chosen from the sheet's menu.
func warlockStepInvocations(b *Build, level int) []string {
	ids := []string{FeatureArmorOfShadows, FeaturePactOfTheBlade, FeaturePactOfTheChain, FeatureGazeTwoMinds, FeatureDistantRealms,
		FeatureMyriadForms, FeatureMistyVisions, FeatureMaskOfManyFaces, FeatureOtherworldlyLeap, FeatureWhispersGrave,
		FeatureEldritchMind, FeatureDevilsSight, FeatureFiendishVigor, FeatureThirsting, FeatureDevouring, FeatureEldritchSmite,
		FeatureWitchSight, FeatureOneWithShadows, FeatureGiftOfTheDepths, FeatureGiftOfTheProtectors, FeatureInvestment,
		FeatureLessons + ":" + FeatAlert, FeatureLessons + ":" + FeatSavageAttacker}
	for _, kind := range LifedrinkerTypes {
		ids = append(ids, FeatureLifedrinker+":"+kind)
	}
	cantrips, _ := warlockHeld(b, level)
	for _, id := range cantrips {
		ids = append(ids, FeatureAgonizingBlast+":"+id, FeatureEldritchSpear+":"+id, FeatureRepelling+":"+id)
	}
	ids = slices.DeleteFunc(ids, func(id string) bool {
		return slices.Contains(b.Features.Invocations, id) || lessonHeld(b.Features.Invocations, id) || invocationReason(b, level, id) != ""
	})
	if skilledLessonOpen(b, level) {
		ids = append(ids, skilledLesson)
	}
	return ids
}

// warlockSpellOptions are the cohort cantrips, spells and Mystic Arcanum
// spells a Warlock of level may newly choose.
func warlockSpellOptions(b *Build, level int) (cantrips, spells, arcana []string) {
	tier := 6 + len(b.Features.MysticArcanum)
	for _, s := range WarlockSpellList() {
		if _, ready := CohortSpellByID(s.ID); !ready || warlockHasPrepared(b, level, s.ID) {
			continue
		}
		switch {
		case s.Level == 0:
			cantrips = append(cantrips, s.ID)
		case s.Level <= PactSlotLevel(level):
			spells = append(spells, s.ID)
		case s.Level == tier && len(b.Features.MysticArcanum) < arcanumLevels(level):
			arcana = append(arcana, s.ID)
		}
	}
	return cantrips, spells, arcana
}

func warlockLevelChoices(b *Build, level int) []CasterLevelChoice {
	var groups []CasterLevelChoice
	add := func(verb, label string, count int, options, replace []string) {
		if count > 0 && (replace == nil || (len(replace) > 0 && len(options) > 0)) {
			groups = append(groups, CasterLevelChoice{verb, label, count, options, replace})
		}
	}
	if level == subclassLevel {
		add("subclass", "Warlock subclass", 1, []string{FiendPatron}, nil)
		b = cloneWarlockBuild(b)
		b.Features.Subclass = FiendPatron
	}
	heldCantrips, heldSpells := warlockHeld(b, level)
	cantrips, spells, arcana := warlockSpellOptions(b, level)
	invocations := warlockStepInvocations(b, level)
	add("cantrip", "New cantrip", WarlockCantrips(level)-len(heldCantrips), cantrips, nil)
	add("spell", "New prepared spell", WarlockPreparedCount(level)-len(heldSpells), spells, nil)
	add("invocation", "New Eldritch Invocation", InvocationCount(level)-len(b.Features.Invocations), invocations, nil)
	add("arcanum", "Mystic Arcanum", arcanumLevels(level)-len(b.Features.MysticArcanum), arcana, nil)
	add("replace-cantrip", "Replace a cantrip", 1, cantrips, heldCantrips)
	add("replace-spell", "Replace a prepared spell", 1, spells, heldSpells)
	add("replace-invocation", "Replace an invocation", 1, invocations, b.Features.Invocations)
	var oldArcana, sameTier []string
	for i, id := range b.Features.MysticArcanum {
		for _, s := range WarlockSpellList() {
			if _, ready := CohortSpellByID(s.ID); ready && s.Level == 6+i && s.ID != id {
				oldArcana, sameTier = append(oldArcana, id), append(sameTier, s.ID)
			}
		}
	}
	if len(oldArcana) == 0 {
		return groups
	}
	slices.Sort(sameTier)
	add("replace-arcanum", "Replace a Mystic Arcanum", 1, sameTier, slices.Compact(oldArcana))
	return groups
}

func bindWarlockStep(b *Build, from int, entries []string) error {
	b.casterStep = nil
	level := from + 1
	if level < 2 || level > 20 {
		return fmt.Errorf("this fixture cannot advance to Warlock level %d", level)
	}
	if b.Advancement != nil || !completeWarlockRow(b, from) {
		return fmt.Errorf("complete the current Warlock level's invocations, spells and subclass choices before advancing")
	}
	next := cloneWarlockBuild(b)
	if level == subclassLevel {
		// Bind the only supported patron first, so the counts don't depend on
		// the order of the submitted choices. A spell it always prepares
		// vacates its ordinary place.
		next.Features.Subclass = FiendPatron
		always := warlockAlwaysPrepared(next, level)
		next.Casting.SpellCohort.Spells = slices.DeleteFunc(next.Casting.SpellCohort.Spells, func(id string) bool { return slices.Contains(always, id) })
	}
	groups := warlockLevelChoices(b, level)
	used := map[string]int{}
	var details []string
	for _, entry := range entries {
		verb, rest, ok := strings.Cut(entry, "/")
		i := slices.IndexFunc(groups, func(g CasterLevelChoice) bool { return g.Verb == verb })
		if !ok || i < 0 {
			return fmt.Errorf("choose only options offered for Warlock level %d", level)
		}
		group := groups[i]
		if used[verb]++; used[verb] > group.Count {
			return fmt.Errorf("too many choices for %s", group.Label)
		}
		if verb == "subclass" { // Bound above and required exactly once below.
			if rest != FiendPatron {
				return fmt.Errorf("choose an eligible option for %s", group.Label)
			}
		} else {
			// A choice may rest on an earlier one of the same level, such as a
			// new cantrip for Agonizing Blast, so the Warlock rules judge it.
			updated, _, err := ApplyWarlockChoice(next, level, entry)
			if err != nil {
				return err
			}
			next = updated
		}
		details = append(details, group.Label+" — "+strings.ReplaceAll(rest, "/", ", "))
	}
	for _, g := range groups {
		if g.Replace == nil && used[g.Verb] != g.Count {
			return fmt.Errorf("choose %d for %s at Warlock level %d (%s)", g.Count, g.Label, level, g.Verb)
		}
	}
	if !completeWarlockRow(next, level) {
		return fmt.Errorf("complete all Warlock level %d choices", level)
	}
	step := &casterStep{from: from, after: next, sources: []string{fmt.Sprintf("%slevel/warlock/%d", subclassCatalogue, level)}}
	for _, id := range warlockLevelFeatures[level] {
		if id == "subclass-feature" { // The patron's own feature is below.
			continue
		}
		step.sources = append(step.sources, subclassCatalogue+"feature/warlock/"+id)
		details = append(details, strings.ReplaceAll(id, "-", " "))
	}
	if next.Features.Subclass == FiendPatron {
		for _, feature := range fiendPatron.Features {
			if feature.Level == level {
				step.sources = append(step.sources, fiendPatron.FeatureSourceID(feature.ID))
				details = append(details, strings.ReplaceAll(feature.ID, "-", " "))
			}
		}
		for _, id := range FiendSpells(level) {
			if level == subclassLevel || !slices.Contains(FiendSpells(from), id) {
				details = append(details, id+" becomes always prepared")
			}
		}
	}
	if level == ContactPatronLevel {
		details = append(details, ContactOtherPlaneSpell+" becomes always prepared")
	}
	if slices.Contains(asiLevels("warlock"), level) || level == 19 {
		details = append(details, "Select a feat on the separate feat fixture")
	}
	if PactSlots(level) != PactSlots(from) || PactSlotLevel(level) != PactSlotLevel(from) {
		details = append(details, fmt.Sprintf("Pact Magic slots %d of level %d → %d of level %d", PactSlots(from), PactSlotLevel(from), PactSlots(level), PactSlotLevel(level)))
	}
	step.summary = fmt.Sprintf("Warlock level %d requires %d XP. %d Eldritch Invocations, %d cantrips, %d prepared spells, %d Pact Magic slots of level %d. %s.", level, clericLevelXP[level], InvocationCount(level), WarlockCantrips(level), WarlockPreparedCount(level), PactSlots(level), PactSlotLevel(level), strings.Join(details, ". "))
	b.casterStep = step
	return nil
}
