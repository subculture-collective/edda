package srd521

import (
	"slices"
	"strings"
	"testing"
)

// The sheet and the storyteller read the languages chosen at creation and those
// a class gives, and the weapons a character masters.
func TestLanguagesAndMasteriesOnTheSheet(t *testing.T) {
	origin, _, err := CreationLanguages(startingLanguages)
	if err != nil {
		t.Fatal(err)
	}
	f := rogueBuild(t, 5)
	f.build.Features.Language = "Goblin"
	f.build.Expertise = []string{"stealth", "athletics"}
	stats := f.stats(map[string]any{
		"srd521_rogue_admission": map[string]any{"origin": OriginRecord{Languages: origin}},
		"srd521_creation":        map[string]any{"weapon_mastery": []string{"Dagger", "Shortbow"}},
	})
	sheet, err := Project(stats, f.level, f.hp, f.hp, f.xp)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"Common", "Dwarvish", "Elvish", ThievesCant, "Goblin"}; !slices.Equal(sheet.Languages, want) {
		t.Fatalf("languages %v, want %v", sheet.Languages, want)
	}
	for id, want := range map[string]string{
		FeatureThievesCant:    ThievesCant + " and Goblin",
		FeatureWeaponMastery:  "Weapon Mastery (Dagger, Shortbow)",
		FeatureRogueExpertise: "Expertise (Stealth, Athletics)",
	} {
		if !slices.ContainsFunc(sheet.Capabilities, func(c Capability) bool { return c.ID == id && c.Label == want }) {
			t.Errorf("no %q on the sheet: %+v", want, sheet.Capabilities)
		}
	}
	if lines := StoryLines(stats, f.level, f.hp, f.hp, f.xp); !slices.Contains(lines, "Languages: Common, Dwarvish, Elvish, "+ThievesCant+", Goblin") {
		t.Errorf("the storyteller reads %q", lines)
	}

	druid := resourceBuild(t, "druid", 2, 10).sheet()
	if !slices.Equal(druid.Languages, []string{DruidicLanguage}) {
		t.Errorf("a Druid without a creation record: %v", druid.Languages)
	}
	if fighter := resourceBuild(t, "fighter", 2, 10).sheet(); len(fighter.Languages) != 0 {
		t.Errorf("a Fighter without a creation record: %v", fighter.Languages)
	}
}

func TestRogueExpertiseAtLevelSix(t *testing.T) {
	f := rogueBuild(t, 6)
	f.build.Skills = []string{"stealth", "perception", "athletics", "insight", "acrobatics"}
	f.build.Expertise = []string{"stealth", "insight"}
	var offered []string
	for _, c := range f.sheet().CreationChoices {
		if c.Kind == ChooseRogueExpert {
			offered = append(offered, strings.TrimPrefix(c.EntryID, rogueExpertiseEntryPrefix))
		}
	}
	if !slices.Equal(offered, []string{"acrobatics/athletics", "acrobatics/perception", "athletics/perception"}) {
		t.Fatalf("offered %v", offered)
	}
	receipt, next, err := ResolveRogueExpertise(&f.build, f.sheet(), "rogue-expertise/athletics/perception")
	if err != nil || receipt.ClassLevel != 6 || !slices.Equal(next.Expertise, []string{"stealth", "insight", "athletics", "perception"}) || len(f.build.Expertise) != 2 {
		t.Fatalf("%+v, %+v, %v", receipt, next, err)
	}
	for _, entry := range []string{"", "rogue-expertise/", "rogue-expertise/athletics", "rogue-expertise/athletics/athletics", "rogue-expertise/athletics/stealth", "rogue-expertise/athletics/arcana", "rogue-expertise/athletics/perception/acrobatics"} {
		if _, _, err := ResolveRogueExpertise(&f.build, f.sheet(), entry); err == nil {
			t.Errorf("%q accepted", entry)
		}
	}
	f.build = *next
	if _, _, err := ResolveRogueExpertise(&f.build, f.sheet(), "rogue-expertise/acrobatics/perception"); err == nil {
		t.Error("a third pair accepted")
	}
}
