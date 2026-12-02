package srd521

import (
	"slices"
	"testing"
)

// bardBuild is the isolated Bard feature fixture with four proficient skills.
func bardBuild(t *testing.T, level int) *featureBuild {
	t.Helper()
	f := resourceBuild(t, "bard", level, 16)
	f.build.Skills = []string{"performance", "persuasion", "deception", "insight"}
	return f
}

func TestBardExpertiseTwoThenTwoMore(t *testing.T) {
	if f := bardBuild(t, 1); HasFeature(f.sheet(), FeatureBardExpertise) || ChooseBardExpertise(&f.build, 1, []string{"performance", "persuasion"}) == nil {
		t.Fatal("a level 1 Bard chose Expertise")
	}
	f := bardBuild(t, 8)
	if !HasFeature(f.sheet(), FeatureBardExpertise) {
		t.Fatal("level 8 lacks Expertise")
	}
	for name, skills := range map[string][]string{"unproficient": {"performance", "arcana"}, "duplicate": {"performance", "performance"}, "one": {"performance"}, "three": {"performance", "persuasion", "insight"}} {
		if err := ChooseBardExpertise(&f.build, 8, skills); err == nil || len(f.build.Expertise) != 0 {
			t.Errorf("%s accepted: %v", name, f.build.Expertise)
		}
	}
	// Proficiency Bonus 3 at level 8 contributes 6, never 9 or 12.
	if err := ChooseBardExpertise(&f.build, 8, []string{"performance", "persuasion"}); err != nil {
		t.Fatal(err)
	}
	sheet := f.sheet()
	charisma := sheet.Abilities["charisma"].Modifier.Value
	if got := sheet.Skills["performance"].Value; got != charisma+6 {
		t.Fatalf("performance %d, want %d", got, charisma+6)
	}
	if got := sheet.Skills["deception"].Value; got != charisma+3 {
		t.Fatalf("deception %d", got)
	}
	// The next two wait for level 9.
	if err := ChooseBardExpertise(&f.build, 8, []string{"deception", "insight"}); err == nil {
		t.Fatal("a premature second pair")
	}
	nine := bardBuild(t, 9)
	nine.build.Expertise = []string{"performance", "persuasion"}
	for name, skills := range map[string][]string{"doubled again": {"performance", "deception"}, "unproficient": {"deception", "arcana"}} {
		if err := ChooseBardExpertise(&nine.build, 9, skills); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if err := ChooseBardExpertise(&nine.build, 9, []string{"deception", "insight"}); err != nil || len(nine.build.Expertise) != 4 {
		t.Fatalf("level 9: %v %v", nine.build.Expertise, err)
	}
	if s := nine.sheet(); s.Skills["insight"].Value != s.Abilities["wisdom"].Modifier.Value+8 {
		t.Fatalf("level 9 insight %d", s.Skills["insight"].Value)
	}
	if err := ChooseBardExpertise(&nine.build, 9, []string{"athletics", "history"}); err == nil {
		t.Fatal("a fifth Expertise skill")
	}
	// A saved count the level does not allow is refused: three, or four
	// before level 9.
	for _, c := range []struct {
		level     int
		expertise []string
	}{{8, []string{"performance", "persuasion", "insight"}}, {8, []string{"performance", "persuasion", "insight", "deception"}}, {1, []string{"performance", "persuasion"}}} {
		g := bardBuild(t, c.level)
		g.build.Expertise = c.expertise
		if _, err := g.project(); err == nil {
			t.Errorf("level %d with %v projected", c.level, c.expertise)
		}
	}
	if !slices.Equal(BardExpertiseRecommended, []string{"performance", "persuasion"}) {
		t.Fatal("recommendation")
	}
}

func TestLoreBonusProficienciesThreeSkills(t *testing.T) {
	f := bardBuild(t, 3)
	f.build.Features.Subclass = CollegeOfLore
	if !HasFeature(f.sheet(), FeatureLoreProficiencies) {
		t.Fatal("Lore 3 lacks Bonus Proficiencies")
	}
	for name, skills := range map[string][]string{"two": {"arcana", "history"}, "duplicate": {"arcana", "arcana", "history"}, "already proficient": {"arcana", "history", "insight"}, "unknown": {"arcana", "history", "cooking"}} {
		if _, err := ChooseLoreBonusSkills(&f.build, 3, skills); err == nil || len(f.build.Features.LoreSkills) != 0 {
			t.Errorf("%s accepted", name)
		}
	}
	provenance, err := ChooseLoreBonusSkills(&f.build, 3, []string{"arcana", "history", "nature"})
	if err != nil || len(provenance) != 3 || provenance[0] != (SkillProvenance{"arcana", SkillFromSubclass, loreProficienciesSource}) {
		t.Fatalf("choice: %+v %v", provenance, err)
	}
	// Each adds the Proficiency Bonus once, from Bonus Proficiencies.
	sheet := f.sheet()
	arcana := sheet.Skills["arcana"]
	if arcana.Value != sheet.Abilities["intelligence"].Modifier.Value+2 || !slices.ContainsFunc(arcana.Derivation, func(t Term) bool { return t.SourceID == loreProficienciesSource && t.Value == 2 }) {
		t.Fatalf("arcana: %+v", arcana)
	}
	if _, err := ChooseLoreBonusSkills(&f.build, 3, []string{"medicine", "religion", "survival"}); err == nil {
		t.Fatal("chosen twice")
	}
	// A Lore skill can take Expertise: it counts as proficient.
	f.build.Expertise = nil
	two := bardBuild(t, 3)
	two.build.Features.Subclass = CollegeOfLore
	two.build.Features.LoreSkills = []string{"arcana", "history", "nature"}
	if err := ChooseBardExpertise(&two.build, 3, []string{"arcana", "performance"}); err != nil || two.sheet().Skills["arcana"].Value != two.sheet().Abilities["intelligence"].Modifier.Value+4 {
		t.Fatalf("Lore skill Expertise: %v", err)
	}
	// Missing Lore or level 3, and a saved list the rules refuse.
	plain := bardBuild(t, 3)
	if _, err := ChooseLoreBonusSkills(&plain.build, 3, []string{"arcana", "history", "nature"}); err == nil {
		t.Fatal("a Bard without the College of Lore chose")
	}
	for name, g := range map[string]func(*featureBuild){
		"no subclass":   func(g *featureBuild) { g.build.Features.Subclass = "" },
		"two skills":    func(g *featureBuild) { g.build.Features.LoreSkills = []string{"arcana", "history"} },
		"duplicate":     func(g *featureBuild) { g.build.Features.LoreSkills = []string{"arcana", "history", "insight"} },
		"another class": func(g *featureBuild) { g.build.Class = "cleric"; g.build.Features.Subclass = "" },
	} {
		h := bardBuild(t, 3)
		h.build.Features.Subclass = CollegeOfLore
		h.build.Features.LoreSkills = []string{"arcana", "history", "nature"}
		g(h)
		if _, err := h.project(); err == nil {
			t.Errorf("%s projected", name)
		}
	}
}
