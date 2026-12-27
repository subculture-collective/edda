package srd521

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

// Control Water does one of five things, and a later Magic action has it do the same
// again or another.
func TestControlWaterEffects(t *testing.T) {
	water := wardSpell(t, ControlWaterSpell)
	cast, _ := CohortSpellByID(ControlWaterSpell)
	ids := []string{}
	for _, c := range cast.Choices() {
		ids = append(ids, c.ID)
	}
	if want := []string{WaterFlood, WaterWave, WaterPart, WaterRedirect, WaterWhirl}; !slices.Equal(ids, want) || !cast.ChoiceRequired() {
		t.Fatalf("choices %v", ids)
	}
	uses := []string{}
	for _, u := range water.Uses(false) {
		uses = append(uses, u.ID)
	}
	if len(uses) != 6 || uses[5] != StorySpring {
		t.Fatalf("uses %v", uses)
	}
	for i, id := range ids {
		if uses[i] != waterAgain+id || WaterAgain(uses[i]) != id || !StoryAgain(uses[i]) || cast.CastingFor(uses[i]) != CastingAction {
			t.Errorf("%s again is %s", id, uses[i])
		}
		if first, again := water.EffectFor(id, 4), water.EffectFor(uses[i], 4); first != again || !strings.HasPrefix(first, "The caster controls the water in a Cube of up to 100 feet on each side. ") {
			t.Errorf("%s does %q, and later %q", id, first, again)
		}
		first, again := water.CheckFor(id, 4), water.CheckFor(uses[i], 4)
		if !strings.Contains(first, "within 300 feet, with ") || !strings.HasPrefix(again, "Is that in the area you already control, with ") {
			t.Errorf("%s asks %q, and later %q", id, first, again)
		}
	}
	for _, choice := range []string{"", WaterWave, "again-", "again-boil"} {
		if WaterAgain(choice) != "" {
			t.Errorf("%q is a later use", choice)
		}
	}
}

func TestDirectedStrikes(t *testing.T) {
	for _, tc := range []struct {
		spell, choice, part string
		want                WardStrike
	}{
		{ControlWaterSpell, WaterWhirl, "", WardStrike{Ability: "strength", Damage: []DamageDice{{"bludgeoning", 2, 8}}, Half: true}},
		{ControlWaterSpell, WaterWhirl, WhirlpoolSwim, WardStrike{Ability: "strength", Check: "athletics", Told: true}},
		{ControlWaterSpell, WaterWave, "", WardStrike{Vehicles: true, Told: true}},
		{FaithfulHoundSpell, "", "", WardStrike{Ability: "dexterity", Damage: []DamageDice{{"force", 4, 8}}, One: true, Told: true}},
		{ProjectImageSpell, "", "", WardStrike{Ability: "intelligence", Check: "investigation", Told: true}},
	} {
		got, ok := wardSpell(t, tc.spell).Strike(tc.choice, 9, HeldSpell{}, tc.part)
		if !ok || got.Name == "" || got.Source != tc.spell || (got.Does != "") != (tc.want.Check != "") || got.Holds() {
			t.Errorf("%s %s %s: %+v", tc.spell, tc.choice, tc.part, got)
		}
		got.Name, got.Source, got.Does = "", "", ""
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s %s %s = %+v, want %+v", tc.spell, tc.choice, tc.part, got, tc.want)
		}
	}
	for _, tc := range []struct {
		spell, choice string
		want          []string
	}{
		{ControlWaterSpell, WaterWhirl, []string{"", WhirlpoolSwim}},
		{ControlWaterSpell, WaterWave, []string{""}},
		{ControlWaterSpell, WaterFlood, []string{}},
		{FaithfulHoundSpell, "", []string{""}},
		{ProjectImageSpell, "", []string{""}},
	} {
		if got := wardSpell(t, tc.spell).Sets(tc.choice); !slices.Equal(got, tc.want) {
			t.Errorf("%s %s is set off by %q, want %q", tc.spell, tc.choice, got, tc.want)
		}
	}
}

// Moving the hound and directing the image each take a Magic action, and belong to
// their own spell.
func TestDirectedUses(t *testing.T) {
	for id, want := range map[string][]string{FaithfulHoundSpell: {StoryHound, StoryEnd}, ProjectImageSpell: {StoryImage}} {
		got := []string{}
		for _, u := range wardSpell(t, id).Uses(false) {
			got = append(got, u.ID)
		}
		cast, _ := CohortSpellByID(id)
		if !slices.Equal(got, want) || cast.CastingFor(want[0]) != CastingAction || !FollowUp(want[0]) || len(cast.Choices()) != 0 {
			t.Errorf("%s offers %v, want %v", id, got, want)
		}
	}
	// Major Image's move is another choice, with rules of its own.
	if StoryUse(MajorImageMove) || StoryUse(SilentImageMove) || storyUseOf(FaithfulHoundSpell, StoryImage) {
		t.Error("one spell takes another's use")
	}
	if _, choice, ok := ParseCohortEntry(ProjectImageSpell + ":" + MajorImageMove); ok {
		t.Errorf("Project Image takes %s", choice)
	}
}
