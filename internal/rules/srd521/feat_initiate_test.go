package srd521

import (
	"strings"
	"testing"
)

func initiateBuild() *Build {
	return &Build{Class: "cleric", FeatSelection: &FeatSelectionFixture{Feats: []SelectedFeat{
		{Grant: "background", Feat: magicInitiateFeat, Spells: &MagicInitiateChoice{List: "wizard", Ability: "intelligence", Cantrips: []string{"fire-bolt", "chill-touch"}, Spell: "magic-missile"}},
		{Grant: "level-4", Feat: magicInitiateFeat, Spells: &MagicInitiateChoice{List: "cleric", Ability: "wisdom", Cantrips: []string{"guidance", "light"}, Spell: "bless"}},
	}}}
}

func TestInitiateReplacementRules(t *testing.T) {
	b := initiateBuild()
	// The Wizard selection (grant at level 1) may change at level 2 or later;
	// the level 4 grant needs level 5.
	for _, tc := range []struct {
		entry string
		level int
		want  string
	}{
		{"list=wizard+drop=chill-touch+add=light", 1, "new level"},
		{"list=cleric+drop=light+add=mending", 4, "new level"},
		{"list=cleric+drop=bless+add=bane", 4, "new level"},
		{"list=wizard+drop=chill-touch+add=light", 2, ""},
		{"list=cleric+drop=light+add=mending", 5, ""},
		{"list=cleric+drop=bless+add=bane", 5, ""},
		{"list=wizard+drop=chill-touch+add=sleep", 2, "not another wizard cantrip"},
		{"list=wizard+drop=magic-missile+add=burning-hands", 2, ""},
		{"list=wizard+drop=magic-missile+add=magic-missile", 2, "not another level 1"},
		{"list=wizard+drop=magic-missile+add=light", 2, "not another level 1"},
		{"list=wizard+drop=fire-bolt+add=chill-touch", 2, "not another wizard cantrip"},
		{"list=wizard+drop=guidance+add=light", 2, "not a spell you chose"},
		{"list=wizard+drop=fire-bolt+add=light+add=mending", 2, "invalid"},
	} {
		_, _, err := ResolveInitiateReplacement(b, tc.level, tc.entry)
		if (err == nil) != (tc.want == "") || (err != nil && !strings.Contains(err.Error(), tc.want)) {
			t.Errorf("%s at level %d: %v, want %q", tc.entry, tc.level, err, tc.want)
		}
	}
	// A replacement is saved in place, keeps the spent use and blocks another
	// at the same level, for that selection only.
	replaced, _, err := ResolveInitiateReplacement(b, 2, "list=wizard+drop=fire-bolt+add=light")
	if err != nil {
		t.Fatal(err)
	}
	b.FeatSelection.Feats[0].Spells.Used = true
	if !ApplyInitiateReplacement(b.FeatSelection, *replaced) {
		t.Fatal("not applied")
	}
	got := b.FeatSelection.Feats[0].Spells
	if got.Cantrips[0] != "light" || !got.Used || got.ReplacedAt != 2 || len(b.FeatSelection.Feats) != 2 {
		t.Fatalf("saved %+v", got)
	}
	if _, _, err := ResolveInitiateReplacement(b, 2, "list=wizard+drop=chill-touch+add=mending"); err == nil || !strings.Contains(err.Error(), "already replaced") {
		t.Fatalf("second replacement: %v", err)
	}
	if _, _, err := ResolveInitiateReplacement(b, 3, "list=wizard+drop=chill-touch+add=mending"); err != nil {
		t.Fatalf("next level: %v", err)
	}
}

func TestInitiateFreeCastAccess(t *testing.T) {
	b := initiateBuild()
	spell, _ := CohortSpellByID("cure-wounds")
	missile := CohortSpell{ID: "magic-missile", Label: "Magic Missile", Level: 1}
	for _, tc := range []struct {
		spell  CohortSpell
		choice string
		slot   int
		want   string
	}{
		{missile, InitiateChoice("wizard"), 1, ""},
		{missile, InitiateChoice("cleric"), 1, "not the level 1 spell"},
		{missile, InitiateChoice("druid"), 1, "not the level 1 spell"},
		{missile, InitiateChoice("wizard"), 2, "without a slot"},
		{spell, InitiateChoice("wizard"), 1, "not the level 1 spell"},
		{missile, CohortSignature, 3, "no free casting"},
		{missile, "", 2, ""},
	} {
		b.Casting = &CastingBuild{SpellCohort: &SpellCohortFixture{}}
		if got := initiateAccessReason(b, 1, tc.spell, tc.choice, tc.slot); (got == "") != (tc.want == "") || !strings.Contains(got, tc.want) {
			t.Errorf("%s %q at %d: %q, want %q", tc.spell.ID, tc.choice, tc.slot, got, tc.want)
		}
	}
	b.FeatSelection.Feats[0].Spells.Used = true
	if got := initiateAccessReason(b, 1, missile, InitiateChoice("wizard"), 1); !strings.Contains(got, "since your last Long Rest") {
		t.Fatalf("a spent use: %q", got)
	}
}
