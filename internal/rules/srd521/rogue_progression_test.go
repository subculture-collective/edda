package srd521

import (
	"fmt"
	"slices"
	"testing"
)

// #1098: the Rogue's own d8 or fixed 5 runs through the shared advancement
// transaction. The first level takes 8 + Constitution; each later level takes
// the roll or 5 + Constitution, never less than 1.
func TestRogueFixtureAdvancesWithTheSharedD8Transition(t *testing.T) {
	for _, tc := range []struct {
		choice               string
		die                  int
		constitution, hpGain int
	}{
		{"fixed", 0, 14, 7},
		{"roll", 6, 14, 8},
		{"roll", 1, 4, 1},
		{"fixed", 0, 4, 2},
		{"fixed", 0, 2, 1},
	} {
		f := rogueBuild(t, 1)
		f.build.Abilities["constitution"] = tc.constitution
		mod := (tc.constitution - 10) / 2
		if tc.constitution < 10 && (tc.constitution-10)%2 != 0 {
			mod--
		}
		f.hp = max(1, 8+mod)
		sheet := f.sheet()
		if sheet.MaxHP.Value != max(1, 8+mod) {
			t.Fatalf("first-level HP %d", sheet.MaxHP.Value)
		}
		sheet.Progression.CurrentXP = 300
		receipt, err := Advance(&f.build, sheet, 1, tc.choice, fixedDice(tc.die-1))
		if err != nil {
			t.Fatalf("%+v: %v", tc, err)
		}
		if receipt.Class != "rogue" || receipt.HPGain != tc.hpGain || receipt.LevelAfter != 2 || receipt.Label() != "Rogue level 2" || f.build.HitDice != 2 || receipt.MaxHPAfter != receipt.MaxHPBefore+tc.hpGain {
			t.Errorf("%+v: %+v", tc, receipt)
		}
		if tc.choice == "fixed" && receipt.Die != 5 || tc.choice == "roll" && receipt.Die != tc.die {
			t.Errorf("%+v: die %d", tc, receipt.Die)
		}
	}
	// A d10, a fixed 6, a rolled first-level 8 and a wrong level are refused.
	for name, a := range map[string]Advancement{
		"a d10":                 {Choice: "roll", Die: 10, HPGain: 12, Level: 2},
		"a fixed 6":             {Choice: "fixed", Die: 6, HPGain: 8, Level: 2},
		"the first-level 8":     {Choice: "fixed", Die: 8, HPGain: 10, Level: 2},
		"a wrong level":         {Choice: "fixed", Die: 5, HPGain: 7, Level: 3},
		"a reroll over the die": {Choice: "roll", Die: 9, HPGain: 11, Level: 2},
	} {
		g := rogueBuild(t, 2)
		saved := a
		g.build.Advancement = &saved
		if _, err := g.project(); err == nil {
			t.Errorf("%s: projected", name)
		}
	}
	// A saved roll of 8 projects and counts once.
	g := rogueBuild(t, 2)
	g.build.Advancement = &Advancement{Choice: "roll", Die: 8, HPGain: 10, Level: 2}
	g.hp = 8 + 2 + 10
	if sheet, err := g.project(); err != nil || sheet.MaxHP.Value != 20 {
		t.Errorf("%v %+v", err, sheet)
	}
	f := rogueBuild(t, 20)
	if _, err := Advance(&f.build, f.sheet(), 20, "fixed", nil); err == nil {
		t.Error("advanced past 20")
	}
	f = rogueBuild(t, 1)
	sheet := f.sheet()
	sheet.Progression.CurrentXP = 299
	if _, err := Advance(&f.build, sheet, 1, "fixed", nil); err == nil {
		t.Error("advanced without XP")
	}
	sheet.Progression.CurrentXP = 300
	for _, choice := range []string{"", "d10", "max"} {
		if _, err := Advance(&f.build, sheet, 1, choice, fixedDice(0)); err == nil {
			t.Errorf("advanced with choice %q", choice)
		}
	}
}

// #1098: a Constitution modifier change is retroactive for every level and
// does not heal.
func TestRogueConstitutionChangeIsRetroactive(t *testing.T) {
	f := rogueBuild(t, 8)
	f.build.Abilities["constitution"] = 17
	f.hp = 8 + 3 + 7*(5+3)
	before := f.sheet()
	f.build.Abilities["constitution"] = 18
	// The stored maximum is stale until it is raised by 8, one for each level.
	if _, err := f.project(); err == nil {
		t.Fatal("a stale maximum projected")
	}
	f.hp = before.MaxHP.Value + 8
	after, err := f.project()
	if err != nil || after.MaxHP.Value != before.MaxHP.Value+8 {
		t.Fatalf("%v %+v", err, after)
	}
	// Current Hit Points are stored, never healed by the projection: a
	// character below the old maximum stays below the new one.
	f.hp = 30
	if _, err := Project(f.stats(nil), 8, 30, after.MaxHP.Value, f.xp); err != nil {
		t.Fatalf("a wounded Rogue: %v", err)
	}
}

// #1100: exactly four distinct class skills, none off the list.
func TestRogueChoosesExactlyFourDistinctSkills(t *testing.T) {
	o := ClassOrigin{Class: "rogue", Species: "human", Background: "sage", SpeciesSkill: "perception", ClassSkills: []string{"acrobatics", "athletics", "deception", "insight"}}
	p, err := PreviewClassOrigin(o)
	if err != nil {
		t.Fatal(err)
	}
	for _, skill := range o.ClassSkills {
		if !slices.ContainsFunc(p.Skills, func(s SkillProvenance) bool { return s.Skill == skill && s.Source == SkillFromClass }) {
			t.Errorf("%s missing: %+v", skill, p.Skills)
		}
	}
	for name, skills := range map[string][]string{
		"three":              {"acrobatics", "athletics", "deception"},
		"five":               {"acrobatics", "athletics", "deception", "insight", "intimidation"},
		"a repeat":           {"acrobatics", "acrobatics", "deception", "insight"},
		"Survival":           {"acrobatics", "athletics", "deception", "survival"},
		"Arcana":             {"acrobatics", "athletics", "deception", "arcana"},
		"none":               {},
		"the species' skill": {"acrobatics", "athletics", "deception", "perception"},
	} {
		bad := o
		bad.ClassSkills = skills
		if _, err := PreviewClassOrigin(bad); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

// #1103: Expertise doubles the Proficiency Bonus for two proficient skills
// at level 1 and two more at level 6.
func TestRogueExpertiseChoices(t *testing.T) {
	f := rogueBuild(t, 1)
	f.build.Skills = []string{"stealth", "athletics", "acrobatics", "sleight-of-hand", "deception"}
	b := &f.build
	for name, skills := range map[string][]string{
		"one":                   {"stealth"},
		"three":                 {"stealth", "athletics", "acrobatics"},
		"a repeat":              {"stealth", "stealth"},
		"a skill not held":      {"stealth", "persuasion"},
		"Thieves’ Tools":        {"stealth", "thieves-tools"},
		"an unknown skill name": {"stealth", "lockpicking"},
	} {
		if err := ChooseRogueExpertise(b, 1, skills); err == nil || len(b.Expertise) != 0 {
			t.Errorf("%s accepted", name)
		}
	}
	if err := ChooseRogueExpertise(b, 1, []string{"sleight-of-hand", "stealth"}); err != nil || !slices.Equal(b.Expertise, []string{"sleight-of-hand", "stealth"}) {
		t.Fatalf("%v %v", err, b.Expertise)
	}
	// No second pair before level 6, none in a skill already doubled, and none
	// after four.
	if err := ChooseRogueExpertise(b, 5, []string{"athletics", "acrobatics"}); err == nil {
		t.Error("a level 5 Rogue chose again")
	}
	if err := ChooseRogueExpertise(b, 6, []string{"stealth", "acrobatics"}); err == nil {
		t.Error("doubled Stealth twice")
	}
	if err := ChooseRogueExpertise(b, 6, []string{"athletics", "acrobatics"}); err != nil || len(b.Expertise) != 4 {
		t.Fatalf("%v %v", err, b.Expertise)
	}
	if err := ChooseRogueExpertise(b, 20, []string{"deception", "athletics"}); err == nil {
		t.Error("a third selection accepted")
	}
	if err := ChooseRogueExpertise(&Build{Class: "fighter"}, 1, []string{"a", "b"}); err == nil {
		t.Error("a Fighter chose Rogue Expertise")
	}
	if !slices.Equal(RogueExpertiseRecommended, []string{"sleight-of-hand", "stealth"}) {
		t.Error("recommended skills")
	}

	// The sheet adds twice the Proficiency Bonus once: +4 at PB 2, +6 at PB 3.
	for level, bonus := range map[int]int{1: 4, 4: 4, 5: 6, 8: 6} {
		g := rogueBuild(t, level)
		g.build.Expertise = []string{"stealth", "athletics"}
		sheet := g.sheet()
		if sheet.Skills["stealth"].Value != 3+bonus || sheet.Skills["athletics"].Value != 0+bonus || !hasTerm(sheet.Skills["stealth"], prefix+"character/expertise") {
			t.Errorf("level %d: %+v", level, sheet.Skills["stealth"])
		}
	}
	// The saved count must fit the level: 0 or 2 before level 6, 0, 2 or 4 after.
	for name, tc := range map[string]struct {
		level int
		n     int
		ok    bool
	}{"two at 1": {1, 2, true}, "one at 1": {1, 1, false}, "three at 1": {1, 3, false}, "four at 5": {5, 4, false}, "four at 6": {6, 4, true}, "five at 20": {20, 5, false}} {
		g := rogueBuild(t, tc.level)
		g.build.Skills = []string{"stealth", "athletics", "acrobatics", "deception", "insight"}
		g.build.Expertise = g.build.Skills[:tc.n]
		if _, err := g.project(); (err == nil) != tc.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
	// A Fighter fixture still has no Expertise.
	h := resourceBuild(t, "fighter", 1, 10)
	h.build.Expertise = []string{"athletics"}
	if _, err := h.project(); err == nil {
		t.Error("a Fighter projected with Expertise")
	}
}

// #1105: Thieves’ Cant and one more language from the standard or rare tables.
func TestRogueLanguages(t *testing.T) {
	f := rogueBuild(t, 1)
	b := &f.build
	known := []string{"Elvish", "Dwarvish"}
	for name, language := range map[string]string{"unknown": "Klingon", "Thieves’ Cant": ThievesCant, "Common": "Common", "already known": "Elvish", "empty": ""} {
		if _, err := ChooseRogueLanguage(b, 1, language, known); err == nil || b.Features.Language != "" {
			t.Errorf("%s accepted", name)
		}
	}
	grants, err := ChooseRogueLanguage(b, 1, "Common Sign Language", known)
	if err != nil || !slices.Equal(grants, []LanguageProvenance{{ThievesCant, LanguageFromClass, thievesCantSource}, {"Common Sign Language", LanguageFromClass, languageTableSource}}) {
		t.Fatalf("%v %+v", err, grants)
	}
	if _, err := ChooseRogueLanguage(b, 1, "Draconic", known); err == nil || b.Features.Language != "Common Sign Language" {
		t.Error("a second extra language accepted")
	}
	// A rare language works, and the saved choice replays through the projection.
	g := rogueBuild(t, 1)
	if _, err := ChooseRogueLanguage(&g.build, 1, "Deep Speech", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := g.project(); err != nil {
		t.Fatal(err)
	}
	g.build.Features.Language = "Klingon"
	if _, err := g.project(); err == nil {
		t.Error("a forged language projected")
	}
	h := resourceBuild(t, "fighter", 1, 10)
	h.build.Features.Language = "Elvish"
	if _, err := h.project(); err == nil {
		t.Error("a Fighter projected with a Rogue language")
	}
	if len(StandardLanguages) != 10 || len(RareLanguages) != 9 || !slices.Contains(RareLanguages, ThievesCant) {
		t.Error("language tables")
	}
	if got := RogueLanguages(""); len(got) != 1 || got[0].Language != ThievesCant {
		t.Errorf("%+v", got)
	}
}

// #1106: two mastered weapons the Rogue is proficient with; a finished Long
// Rest may replace one. The property comes from the Weapons table.
func TestRogueWeaponMastery(t *testing.T) {
	if err := ValidateRogueMastery([]string{"Dagger", "Shortbow"}); err != nil {
		t.Fatal(err)
	}
	for name, choices := range map[string][]string{
		"none":                 nil,
		"one":                  {"Dagger"},
		"three":                {"Dagger", "Shortbow", "Rapier"},
		"a duplicate":          {"Dagger", "Dagger"},
		"a Longsword":          {"Dagger", "Longsword"},
		"a Greatsword (heavy)": {"Greatsword", "Dagger"},
		"an unknown weapon":    {"Dagger", "Lightsaber"},
		"a lowercase id":       {"dagger", "shortbow"},
	} {
		if ValidateRogueMastery(choices) == nil {
			t.Errorf("%s accepted", name)
		}
	}
	current := []string{"Dagger", "Shortbow"}
	master := rogueBuild(t, 1).sheet()
	next, source, err := SelectMastery(master, current, "", "Shortbow>Rapier", true)
	if err != nil || source != rogueMasterySource || !slices.Equal(next, []string{"Dagger", "Rapier"}) || !slices.Equal(current, []string{"Dagger", "Shortbow"}) {
		t.Fatalf("%v %v %v %v", err, next, source, current)
	}
	for name, choice := range map[string]string{
		"a weapon not mastered": "Rapier>Shortsword", "a duplicate": "Shortbow>Dagger", "an unproficient add": "Shortbow>Longsword",
	} {
		if _, _, err := SelectMastery(master, current, "", choice, true); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	// An older Rogue without a recorded choice makes it once.
	if first, _, err := SelectMastery(master, nil, RogueMasteryChoice, "Dagger>Shortbow", false); err != nil || !slices.Equal(first, current) {
		t.Errorf("first choice: %v %v", first, err)
	}
	if _, _, err := SelectMastery(master, current, RogueMasteryChoice, "Rapier>Shortbow", false); err == nil {
		t.Error("the first choice was made twice")
	}

	// The Rogue sheet has the feature, and the shared lookup applies the
	// property of a chosen weapon only.
	f := rogueBuild(t, 1)
	sheet := f.sheet()
	stats := f.stats(map[string]any{"srd521_creation": map[string]any{"weapon_mastery": []string{"Dagger", "Shortbow"}}})
	for weapon, want := range map[string]string{"dagger": MasteryNick, "shortbow": MasteryVex, "shortsword": "", "rapier": ""} {
		if got, err := WeaponMastery(sheet, stats, weapon); err != nil || got != want {
			t.Errorf("%s: %q %v", weapon, got, err)
		}
	}
	if !HasFeature(sheet, FeatureWeaponMastery) {
		t.Error("the Rogue has no Weapon Mastery")
	}
}

// #1169's witness: Fighter 4 entering Rogue 1 is character level 5, 6,500 XP
// and Proficiency Bonus +3, with the Rogue's own d8 or fixed 5 plus
// Constitution (never the first-level 8) and no saving throw, weapon or
// starting equipment grant.
func TestFighterFourEntersRogueOne(t *testing.T) {
	b := multiclassBuild("rogue", ClassLevel{"fighter", 4})
	b.Abilities["constitution"] = 4
	sheet, err := projectMulticlass(b, 4, 10-3+3*max(1, 6-3), clericLevelXP[5])
	if err != nil {
		t.Fatal(err)
	}
	if sheet.Progression.NextLevelXP != 6500 {
		t.Fatalf("next level XP %d", sheet.Progression.NextLevelXP)
	}
	// #1169: 6499 XP, the Rogue table's 300, is not enough for total level 5.
	sheet.Progression.CurrentXP = 6499
	if _, err := Advance(&b, sheet, 4, "fixed", nil); err == nil {
		t.Fatal("entered below 6500 XP")
	}
	sheet.Progression.CurrentXP = 6500
	r, err := Advance(&b, sheet, 4, "fixed", nil)
	// Fixed 5 + Constitution -3 is 2, and a roll of 1 is at least 1.
	if err != nil || r.HPGain != 2 || r.Entered != "rogue" || r.LevelAfter != 5 {
		t.Fatalf("%v %+v", err, r)
	}
	after, err := projectMulticlass(b, 5, sheet.MaxHP.Value+2, 6500)
	if err != nil {
		t.Fatal(err)
	}
	if after.Proficiency.Value != 3 || after.Progression.LevelXP != 6500 || after.Progression.CurrentXP != 6500 {
		t.Errorf("level 5: %+v %+v", after.Proficiency, after.Progression)
	}
	// #1169: every Rogue level 1 feature comes with the entry.
	for _, id := range []string{FeatureRogueExpertise, FeatureSneakAttack, FeatureThievesCant, FeatureWeaponMastery} {
		if !slices.Contains(capabilityIDs(after), id) {
			t.Errorf("missing %s: %v", id, capabilityIDs(after))
		}
	}
	// Dexterity and Intelligence saves are not proficient; the Fighter's first-class ones are.
	if after.Saves["intelligence"].Value != after.Abilities["intelligence"].Modifier.Value || after.Saves["strength"].Value <= after.Abilities["strength"].Modifier.Value {
		t.Errorf("saves %+v", after.Saves)
	}
	// A roll of 1 with Constitution -3 still gains 1.
	c := multiclassBuild("rogue", ClassLevel{"fighter", 4})
	c.Abilities["constitution"] = 4
	again, _ := projectMulticlass(c, 4, sheet.MaxHP.Value, 6500)
	if r, err := Advance(&c, again, 4, "roll", fixedDice(0)); err != nil || r.HPGain != 1 {
		t.Errorf("%v %+v", err, r)
	}
	// Total level 21, a missing own eligibility and 0 XP are refused.
	full := multiclassBuild("rogue", ClassLevel{"fighter", 20})
	fullSheet, err := projectMulticlass(full, 20, 20+19*8+0, clericLevelXP[20])
	if err == nil {
		if _, ok := SupportedTransition(&full, fullSheet, 20); ok {
			t.Error("entered at level 20")
		}
	}
	dex := multiclassBuild("rogue", ClassLevel{"fighter", 4})
	dex.Abilities["dexterity"], dex.Abilities["strength"] = 12, 14
	if s, err := projectMulticlass(dex, 4, 10+2+3*8, 6500); err == nil {
		if _, ok := SupportedTransition(&dex, s, 4); ok {
			t.Error("entered with Dexterity 12")
		}
	}
}

// #1149 (#2158): the first-character Rogue 1 row. Total level 1, 0 XP and
// Proficiency Bonus 2 from the total, the four level 1 features and 1d6 Sneak
// Attack, 8 + Constitution Hit Points (10 with Constitution 14), and a fixed
// 5 + 2 at the next level. A negative XP total is refused.
func TestRogueLevelOneRow(t *testing.T) {
	f := rogueBuild(t, 1)
	f.build.Abilities["constitution"] = 14
	f.hp, f.xp = 10, 0
	sheet := f.sheet()
	if sheet.Proficiency.Value != 2 || sheet.Progression.CurrentXP != 0 || sheet.Progression.NextLevelXP != 300 || sheet.MaxHP.Value != 10 || SneakAttackDice(RogueLevel(sheet)) != 1 {
		t.Fatalf("level 1: PB %d XP %+v HP %d", sheet.Proficiency.Value, sheet.Progression, sheet.MaxHP.Value)
	}
	if got := capabilityIDs(sheet); !slices.Equal(got, []string{FeatureRogueExpertise, FeatureSneakAttack, FeatureThievesCant, FeatureWeaponMastery}) {
		t.Fatalf("features %v", got)
	}
	if _, err := Project(f.stats(nil), 1, 10, 10, -1); err == nil {
		t.Fatal("projected -1 XP")
	}
	sheet.Progression.CurrentXP = 300
	if r, err := Advance(&f.build, sheet, 1, "fixed", nil); err != nil || r.HPGain != 7 || r.LevelAfter != 2 {
		t.Fatalf("%v %+v", err, r)
	}
}

// #1150 and #1151 (#2158): the Rogue 1 to 2 and 2 to 3 rows, as a first class
// and as a later class. XP and the live Proficiency Bonus follow the total
// character level after the transition, never the Rogue's own row; the Hit Die
// and features follow the Rogue level.
func TestRogueLevelTwoAndThreeRows(t *testing.T) {
	for _, tc := range []struct {
		from, xp int
		feature  string
	}{{1, 300, FeatureCunningAction}, {2, 900, FeatureSteadyAim}} {
		// Pure-class witness: total level from+1, PB 2, fixed 5 + 2.
		f := rogueBuild(t, tc.from)
		sheet := f.sheet()
		sheet.Progression.CurrentXP = tc.xp - 1
		if _, err := Advance(&f.build, sheet, tc.from, "fixed", nil); err == nil {
			t.Fatalf("Rogue %d advanced at %d XP", tc.from, tc.xp-1)
		}
		sheet.Progression.CurrentXP = tc.xp
		r, err := Advance(&f.build, sheet, tc.from, "fixed", nil)
		if err != nil || r.HPGain != 7 || r.LevelAfter != tc.from+1 || r.Raised != "" {
			t.Fatalf("Rogue %d: %v %+v", tc.from, err, r)
		}
		f.level, f.hp, f.xp = tc.from+1, f.hp+7, tc.xp
		after := f.sheet()
		if after.Proficiency.Value != 2 || after.Progression.LevelXP != tc.xp || !HasFeature(after, tc.feature) || SneakAttackDice(RogueLevel(after)) != (tc.from+2)/2 {
			t.Errorf("Rogue %d: PB %d %+v %v", tc.from+1, after.Proficiency.Value, after.Progression, capabilityIDs(after))
		}
	}

	// Later-class witnesses: Fighter 4 / Rogue 1 to Rogue 2 is total level 6
	// (14,000 XP, PB 3); Fighter 4 / Rogue 2 to Rogue 3 is total level 7
	// (23,000 XP, PB 3). Fighter 1 first-level 10 + 2, three Fighter levels
	// of 6 + 2, and 5 + 2 for each Rogue level.
	for _, tc := range []struct {
		rogue, xp int
		feature   string
	}{{1, 14000, FeatureCunningAction}, {2, 23000, FeatureSteadyAim}} {
		level, hp := 4+tc.rogue, 12+3*8+tc.rogue*7
		b := multiclassBuild("rogue", ClassLevel{"fighter", 4}, ClassLevel{"rogue", tc.rogue})
		b.Multiclass.Enter.Skill = ""
		sheet, err := projectMulticlass(b, level, hp, clericLevelXP[level])
		if err != nil {
			t.Fatal(err)
		}
		if sheet.Progression.NextLevelXP != tc.xp {
			t.Fatalf("next XP %d", sheet.Progression.NextLevelXP)
		}
		// The Rogue table's own XP is not the character's.
		sheet.Progression.CurrentXP = tc.xp - 1
		if _, err := Advance(&b, sheet, level, "fixed", nil); err == nil {
			t.Fatalf("Rogue %d raised below %d XP", tc.rogue, tc.xp)
		}
		sheet.Progression.CurrentXP = tc.xp
		r, err := Advance(&b, sheet, level, "fixed", nil)
		if err != nil || r.HPGain != 7 || r.Raised != "rogue" || r.Entered != "" || r.ClassLevel != tc.rogue+1 || r.LevelAfter != level+1 || b.HitDice != level+1 {
			t.Fatalf("%v %+v", err, r)
		}
		if want := fmt.Sprintf("Rogue level %d (character level %d)", tc.rogue+1, level+1); r.Label() != want {
			t.Errorf("label %q", r.Label())
		}
		after, err := projectMulticlass(b, level+1, hp+7, tc.xp)
		if err != nil {
			t.Fatal(err)
		}
		if after.Proficiency.Value != 3 || after.Progression.LevelXP != tc.xp || resourceMax(after, "hit-dice-d8") != tc.rogue+1 || resourceMax(after, "hit-dice-d10") != 4 || !slices.Contains(capabilityIDs(after), tc.feature) {
			t.Errorf("Rogue %d: PB %d %+v %v", tc.rogue+1, after.Proficiency.Value, after.Progression, capabilityIDs(after))
		}
		// The saved advancement is the Rogue's, not a second entry.
		if _, ok := SupportedTransition(&b, after, level+1); ok {
			t.Error("advanced twice")
		}
		// A saved raise labelled as an entry, or a raise past the
		// transition, does not project.
		forged := b
		saved := *b.Advancement
		saved.Entered, saved.Raised = "rogue", ""
		forged.Advancement = &saved
		if _, err := projectMulticlass(forged, level+1, hp+7, tc.xp); err == nil {
			t.Error("a raise saved as an entry projected")
		}
	}

	// The later class consumes its own admission: Dexterity 12 refuses the
	// raise and the fixture itself.
	b := multiclassBuild("rogue", ClassLevel{"fighter", 4}, ClassLevel{"rogue", 1})
	b.Multiclass.Enter.Skill = ""
	b.Abilities["dexterity"] = 12
	if _, err := projectMulticlass(b, 5, 12+24+7, 14000); err == nil {
		t.Error("Rogue levels without Dexterity 13 projected")
	}
	// A rolled raise uses the Rogue's d8, never the Fighter's d10.
	c := multiclassBuild("rogue", ClassLevel{"fighter", 4}, ClassLevel{"rogue", 1})
	c.Multiclass.Enter.Skill = ""
	s, err := projectMulticlass(c, 5, 43, 14000)
	if err != nil {
		t.Fatal(err)
	}
	if r, err := Advance(&c, s, 5, "roll", fixedDice(7)); err != nil || r.Die != 8 || r.HPGain != 10 {
		t.Errorf("%v %+v", err, r)
	}
	if _, err := projectMulticlass(c, 6, 53, 14000); err != nil {
		t.Errorf("rolled 8: %v", err)
	}
}

// Raising the first class on the multiclass fixture: Fighter 4 / Rogue 1 to
// Fighter 5 gains the Fighter's d10 and Extra Attack from Fighter level 5.
func TestMulticlassRaisesTheFirstClass(t *testing.T) {
	b := multiclassBuild("fighter", ClassLevel{"fighter", 4}, ClassLevel{"rogue", 1})
	sheet, err := projectMulticlass(b, 5, 43, 14000)
	if err != nil {
		t.Fatal(err)
	}
	r, err := Advance(&b, sheet, 5, "fixed", nil)
	if err != nil || r.Raised != "fighter" || r.HPGain != 8 || r.Label() != "Fighter level 5 (character level 6)" {
		t.Fatalf("%v %+v", err, r)
	}
	after, err := projectMulticlass(b, 6, 51, 14000)
	if err != nil {
		t.Fatal(err)
	}
	if resourceMax(after, "hit-dice-d10") != 5 || !slices.Contains(capabilityIDs(after), FeatureExtraAttack) || slices.Contains(capabilityIDs(after), FeatureCunningAction) {
		t.Errorf("%+v %v", after.Resources, capabilityIDs(after))
	}
}

// #1152-#1168 (#2158): the Rogue 3 to 4 through 19 to 20 rows, each as a first
// class and, where the total stays at most 20, as a later class after Fighter
// levels. XP and the live Proficiency Bonus follow the total character level
// after the transition, the Hit Die (d8, fixed 5 + 2) and features the Rogue
// level. The Ability Score Improvement and Epic Boon rows grant their feat
// through the shared feat selection (TestClassFeatGrantsAndEpicBoons).
func TestRogueLevelRowsFourThroughTwenty(t *testing.T) {
	gained := map[int][]string{5: {FeatureCunningStrike, FeatureUncannyDodge}, 7: {FeatureEvasion, FeatureReliableTalent}, 11: {FeatureImprovedCunningStrike}, 14: {FeatureDeviousStrikes}, 15: {FeatureSlipperyMind}, 18: {FeatureElusive}, 20: {FeatureStrokeOfLuck}}
	for _, tc := range []struct {
		from, xp, pb             int
		fighter, laterXP, latePB int
	}{
		{3, 2700, 2, 4, 34000, 3}, {4, 6500, 3, 4, 48000, 4}, {5, 14000, 3, 4, 64000, 4}, {6, 23000, 3, 4, 85000, 4},
		{7, 34000, 3, 4, 100000, 4}, {8, 48000, 4, 4, 120000, 5}, {9, 64000, 4, 4, 140000, 5}, {10, 85000, 4, 4, 165000, 5},
		{11, 100000, 4, 4, 195000, 5}, {12, 120000, 5, 4, 225000, 6}, {13, 140000, 5, 4, 265000, 6}, {14, 165000, 5, 4, 305000, 6},
		{15, 195000, 5, 4, 355000, 6}, {16, 225000, 6, 1, 265000, 6}, {17, 265000, 6, 1, 305000, 6}, {18, 305000, 6, 1, 355000, 6},
		{19, 355000, 6, 0, 0, 0},
	} {
		to := tc.from + 1
		// Pure-class witness.
		f := rogueBuild(t, tc.from)
		sheet := f.sheet()
		sheet.Progression.CurrentXP = tc.xp - 1
		if _, err := Advance(&f.build, sheet, tc.from, "fixed", nil); err == nil {
			t.Fatalf("Rogue %d advanced at %d XP", tc.from, tc.xp-1)
		}
		sheet.Progression.CurrentXP = tc.xp
		r, err := Advance(&f.build, sheet, tc.from, "fixed", nil)
		if err != nil || r.HPGain != 7 || r.LevelAfter != to || r.Raised != "" {
			t.Fatalf("Rogue %d: %v %+v", tc.from, err, r)
		}
		f.level, f.hp, f.xp = to, f.hp+7, tc.xp
		after := f.sheet()
		if after.Proficiency.Value != tc.pb || after.Progression.LevelXP != tc.xp || SneakAttackDice(RogueLevel(after)) != (to+1)/2 {
			t.Errorf("Rogue %d: PB %d %+v", to, after.Proficiency.Value, after.Progression)
		}
		for _, feature := range gained[to] {
			if !HasFeature(after, feature) || HasFeature(sheet, feature) {
				t.Errorf("Rogue %d: %s", to, feature)
			}
		}
		// A forged Proficiency Bonus is not the live one.
		if _, err := Project(f.stats(nil), to, f.hp, f.hp, tc.xp-1); err == nil {
			t.Errorf("Rogue %d projected below its XP", to)
		}

		// Later-class witness: Fighter levels first (Fighter 1 at 10 + 2,
		// later Fighter levels at 6 + 2), then the Rogue levels.
		if tc.fighter == 0 {
			// Any other class plus Rogue 20 passes 20: Fighter 1 / Rogue 19
			// can't advance.
			b := multiclassBuild("rogue", ClassLevel{"fighter", 1}, ClassLevel{"rogue", 19})
			b.Multiclass.Enter.Skill = ""
			s, err := projectMulticlass(b, 20, 12+19*7, 355000)
			if err != nil {
				t.Fatal(err)
			}
			s.Progression.CurrentXP = 355000
			if _, ok := SupportedTransition(&b, s, 20); ok {
				t.Error("Fighter 1 / Rogue 19 advanced past level 20")
			}
			continue
		}
		level, hp := tc.fighter+tc.from, 12+(tc.fighter-1)*8+tc.from*7
		b := multiclassBuild("rogue", ClassLevel{"fighter", tc.fighter}, ClassLevel{"rogue", tc.from})
		b.Multiclass.Enter.Skill = ""
		s, err := projectMulticlass(b, level, hp, clericLevelXP[level])
		if err != nil {
			t.Fatalf("Fighter %d / Rogue %d: %v", tc.fighter, tc.from, err)
		}
		if s.Progression.NextLevelXP != tc.laterXP {
			t.Fatalf("Fighter %d / Rogue %d: next XP %d", tc.fighter, tc.from, s.Progression.NextLevelXP)
		}
		s.Progression.CurrentXP = tc.laterXP - 1
		if _, err := Advance(&b, s, level, "fixed", nil); err == nil {
			t.Fatalf("Rogue %d raised below %d XP", tc.from, tc.laterXP)
		}
		s.Progression.CurrentXP = tc.laterXP
		r, err = Advance(&b, s, level, "fixed", nil)
		if err != nil || r.HPGain != 7 || r.Raised != "rogue" || r.ClassLevel != to || r.LevelAfter != level+1 {
			t.Fatalf("Fighter %d / Rogue %d: %v %+v", tc.fighter, tc.from, err, r)
		}
		later, err := projectMulticlass(b, level+1, hp+7, tc.laterXP)
		if err != nil {
			t.Fatal(err)
		}
		if later.Proficiency.Value != tc.latePB || later.Progression.LevelXP != tc.laterXP || resourceMax(later, "hit-dice-d8") != to || resourceMax(later, "hit-dice-d10") != tc.fighter {
			t.Errorf("Fighter %d / Rogue %d: PB %d %+v", tc.fighter, to, later.Proficiency.Value, later.Progression)
		}
		for _, feature := range gained[to] {
			if !slices.Contains(capabilityIDs(later), feature) {
				t.Errorf("Fighter %d / Rogue %d: %s", tc.fighter, to, feature)
			}
		}
		// The later class consumes its own admission: Dexterity 12 refuses it.
		noDex := multiclassBuild("rogue", ClassLevel{"fighter", tc.fighter}, ClassLevel{"rogue", tc.from})
		noDex.Multiclass.Enter.Skill = ""
		noDex.Abilities["dexterity"] = 12
		if _, err := projectMulticlass(noDex, level, hp, clericLevelXP[level]); err == nil {
			t.Errorf("Fighter %d / Rogue %d without Dexterity 13 projected", tc.fighter, tc.from)
		}
	}
}
