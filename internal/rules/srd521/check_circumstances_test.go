package srd521

import (
	"slices"
	"strings"
	"testing"
)

func TestCircumstances(t *testing.T) {
	for _, tc := range []struct {
		kind string
		said Circumstances
		fail string
	}{
		{AbilityCheck, Circumstances{Involves: CheckInvolves(), Gear: "Rope", Advantage: "a friend helps"}, ""},
		{SavingThrow, Circumstances{Against: ConditionPoisoned, Disadvantage: "the smoke is thick"}, ""},
		{SavingThrow, Circumstances{Involves: []string{InvolvesSight}}, "involves is for"},
		{AbilityCheck, Circumstances{Involves: []string{"singing"}}, "involves can't"},
		{AbilityCheck, Circumstances{Against: ConditionCharmed}, "against is for"},
		{SavingThrow, Circumstances{Against: ConditionProne}, "against can't"},
		{AbilityCheck, Circumstances{Advantage: strings.Repeat("x", CircumstanceLimit+1)}, "at most"},
	} {
		if err := tc.said.Validate(tc.kind); (err == nil) != (tc.fail == "") || err != nil && !strings.Contains(err.Error(), tc.fail) {
			t.Errorf("%+v: %v", tc.said, err)
		}
	}
	lines := Circumstances{Involves: []string{InvolvesClimbing, InvolvesHearing}, Gear: "Crowbar", Advantage: "a friend helps.", Disadvantage: "it is dark"}.Lines()
	if want := []string{"Advantage: a friend helps", "Disadvantage: it is dark", "You use: Crowbar", "It relies on hearing"}; !slices.Equal(lines, want) {
		t.Errorf("lines = %q", lines)
	}
	if (Circumstances{}).Any() || !(Circumstances{Involves: []string{InvolvesClimbing}}).Any() || !(Circumstances{Against: ConditionCharmed}).Any() {
		t.Error("Any")
	}
}

// Every item with a rule for checks is in the catalogue.
func TestCheckGearIsListed(t *testing.T) {
	for key := range checkGear {
		id := toolPrefix + key
		_, magic := MagicListingFor(id)
		if _, err := EquipmentListingFor(id); err != nil && magic != nil {
			t.Errorf("%s: %v", id, err)
		}
	}
}

// #2357 I12, I16, I34, I36: what the storyteller says about a check meets what the
// character wears and carries.
func TestRuledChecks(t *testing.T) {
	f := resourceBuild(t, "rogue", 5, 10)
	item := func(slug string) string { return EquipmentIdentityForSlug(slug) }
	athletics := Check{Kind: AbilityCheck, Ability: "strength", Skill: "athletics"}
	gloves := magicRecord(t, GlovesOfSwimmingID, "standard", "", true)
	belt := magicRecord(t, BeltOfDwarvenkindID, "standard", "", true)
	eyes := magicRecord(t, EyesOfMinuteSeeingID, "standard", "", false)
	eagle := magicRecord(t, EyesOfTheEagleID, "standard", "", false)
	for name, tc := range map[string]struct {
		check Check
		said  Circumstances
		gear  string
		worn  []byte
		helps []Term
		// more is what the modifier gains, mode the roll and note what the preview
		// says.
		more       int
		mode, note string
	}{
		"plain":                  {check: athletics, worn: gloves, mode: "ordinary"},
		"gloves climbing":        {check: athletics, said: Circumstances{Involves: []string{InvolvesClimbing}}, worn: gloves, more: 5, mode: "ordinary"},
		"gloves, climb and swim": {check: athletics, said: Circumstances{Involves: []string{InvolvesClimbing, InvolvesSwimming}}, worn: gloves, more: 5, mode: "ordinary"},
		"gloves by sight":        {check: athletics, said: Circumstances{Involves: []string{InvolvesSight}}, worn: gloves, mode: "ordinary"},
		"potion":                 {check: athletics, said: Circumstances{Involves: []string{InvolvesClimbing}}, helps: []Term{{Label: "Potion of Climbing"}}, mode: "advantage", note: "Advantage on this roll (Potion of Climbing)"},
		"belt with dwarves":      {check: Check{Kind: AbilityCheck, Ability: "charisma", Skill: "persuasion"}, said: Circumstances{Involves: []string{InvolvesDwarves}}, worn: belt, mode: "advantage", note: "Advantage on this roll (Belt of Dwarvenkind)"},
		"belt with others":       {check: Check{Kind: AbilityCheck, Ability: "charisma", Skill: "persuasion"}, worn: belt, mode: "ordinary"},
		"belt, deceiving":        {check: Check{Kind: AbilityCheck, Ability: "charisma", Skill: "deception"}, said: Circumstances{Involves: []string{InvolvesDwarves}}, worn: belt, mode: "ordinary"},
		"close look":             {check: Check{Kind: AbilityCheck, Ability: "intelligence", Skill: "investigation"}, said: Circumstances{Involves: []string{InvolvesCloseLook}}, worn: eyes, mode: "advantage", note: "Advantage on this roll (Eyes of Minute Seeing)"},
		"far look":               {check: Check{Kind: AbilityCheck, Ability: "intelligence", Skill: "investigation"}, worn: eyes, mode: "ordinary"},
		"eagle eyes":             {check: Check{Kind: AbilityCheck, Ability: "wisdom", Skill: "perception"}, said: Circumstances{Involves: []string{InvolvesSight}}, worn: eagle, mode: "advantage", note: "Advantage on this roll (Eyes of the Eagle)"},
		"eagle ears":             {check: Check{Kind: AbilityCheck, Ability: "wisdom", Skill: "perception"}, said: Circumstances{Involves: []string{InvolvesHearing}}, worn: eagle, mode: "ordinary"},
		"reasons":                {check: athletics, said: Circumstances{Advantage: "a friend helps"}, mode: "advantage", note: "Advantage on this roll (a friend helps)"},
		"hindered":               {check: athletics, said: Circumstances{Disadvantage: "the wall is wet."}, mode: "disadvantage", note: "Disadvantage on this roll (the wall is wet)"},
		"both":                   {check: athletics, said: Circumstances{Advantage: "a friend helps", Disadvantage: "the wall is wet"}, mode: "ordinary"},
		"save":                   {check: Check{Kind: SavingThrow, Ability: "wisdom"}, said: Circumstances{Advantage: "a friend's voice"}, mode: "advantage"},
		"crowbar":                {check: Check{Kind: AbilityCheck, Ability: "strength"}, gear: item("crowbar"), mode: "advantage", note: "Advantage on this roll (Crowbar)"},
		"map":                    {check: Check{Kind: AbilityCheck, Ability: "wisdom", Skill: "survival"}, gear: item("map"), more: 5, mode: "ordinary"},
		"book":                   {check: Check{Kind: AbilityCheck, Ability: "intelligence", Skill: "history"}, gear: item("book"), more: 5, mode: "ordinary"},
		"ram":                    {check: Check{Kind: AbilityCheck, Ability: "strength"}, gear: item("ram-portable"), more: 4, mode: "ordinary"},
		"blanket":                {check: Check{Kind: SavingThrow, Ability: "constitution"}, gear: item("blanket"), mode: "advantage"},
		// The gear helps only the check its rule names.
		"map for a lock": {check: Check{Kind: AbilityCheck, Ability: "dexterity"}, gear: item("map"), mode: "ordinary"},
	} {
		t.Run(name, func(t *testing.T) {
			sheet, stats := f.sheet(), f.stats(nil)
			if tc.worn != nil {
				sheet, stats = f.wornSheet(tc.worn), f.wearingStats(tc.worn)
			}
			var gear *CheckGear
			if tc.gear != "" {
				listing, err := EquipmentListingFor(tc.gear)
				if err != nil {
					t.Fatal(err)
				}
				found, ok := CheckGearFor(tc.gear, listing.Name, stats)
				if !ok {
					t.Fatal(tc.gear)
				}
				gear = &found
			}
			before, _, err := CheckModifier(sheet, tc.check)
			if err != nil {
				t.Fatal(err)
			}
			check := tc.said.Rule(tc.check, gear, tc.helps)
			notes, _ := RulingNotes(sheet, check)
			check.Conditions = &Conditions{}
			r, err := ResolveCheck(sheet, check, Difficulty{Value: 10}, &zeroFaces{10, 10})
			if err != nil {
				t.Fatal(err)
			}
			got := r.PlayerReceipt()
			if got.Mode != tc.mode || got.Modifier.Value-before.Value != tc.more {
				t.Errorf("%s, %+d: %+v", got.Mode, got.Modifier.Value-before.Value, got.Modifier)
			}
			if tc.note != "" && !slices.ContainsFunc(notes, func(n string) bool { return strings.HasPrefix(n, tc.note) }) {
				t.Errorf("notes = %q", notes)
			}
		})
	}
}

// SRD 5.2.1 p. 93: a character proficient with a tool adds the Proficiency Bonus
// once, and has Advantage when also proficient in the skill the check uses.
func TestToolWithASkill(t *testing.T) {
	f := resourceBuild(t, "rogue", 5, 10)
	sheet := f.sheet()
	check := func(skill string, proficient bool) (Value, []Term) {
		c := Check{Kind: AbilityCheck, Ability: "dexterity", Skill: skill}
		gear, ok := CheckGearFor(EquipmentIdentityForSlug("thieves-tools"), "Thieves' Tools", f.stats(nil))
		if !ok || !gear.Proficient || gear.Refusal(c) != "" {
			t.Fatalf("%+v, %q", gear, gear.Refusal(c))
		}
		gear.Proficient = proficient
		c = Circumstances{}.Rule(c, &gear, nil)
		value, _, err := CheckModifier(sheet, c)
		if err != nil {
			t.Fatal(err)
		}
		return value, rulingAdvantage(sheet, c)
	}
	bonus := sheet.Proficiency.Value
	for _, skill := range []string{"", "acrobatics", "sleight-of-hand", "stealth"} {
		own := sheet.Abilities["dexterity"].Modifier
		if skill != "" {
			own = sheet.Skills[skill]
		}
		trained := skill != "" && skillProficient(sheet, skill)
		want := own.Value + bonus
		if trained {
			want = own.Value
		}
		if got, helps := check(skill, true); got.Value != want || len(helps) > 0 != trained {
			t.Errorf("%q: %d (want %d), %+v", skill, got.Value, want, helps)
		}
		if got, helps := check(skill, false); got.Value != own.Value || len(helps) > 0 {
			t.Errorf("%q without training: %d, %+v", skill, got.Value, helps)
		}
	}
	gear, _ := CheckGearFor(EquipmentIdentityForSlug("thieves-tools"), "Thieves' Tools", f.stats(nil))
	if gear.Refusal(Check{Kind: AbilityCheck, Ability: "strength"}) == "" || gear.Refusal(Check{Kind: SavingThrow, Ability: "dexterity"}) == "" {
		t.Error("the tools helped with another ability or a save")
	}
	if _, ok := CheckGearFor(EquipmentIdentityForSlug("torch"), "Torch", f.stats(nil)); ok {
		t.Error("a Torch helped a check")
	}
	// Half a bonus for a skill without proficiency doesn't join a whole one.
	bard := resourceBuild(t, "bard", 5, 10)
	c := Circumstances{}.Rule(Check{Kind: AbilityCheck, Ability: "dexterity", Skill: "acrobatics"}, &CheckGear{Identity: EquipmentIdentityForSlug("thieves-tools"), Proficient: true}, nil)
	value, _, err := CheckModifier(bard.sheet(), c)
	if err != nil || hasTerm(value, jackOfAllTradesSource) || value.Value != bard.sheet().Abilities["dexterity"].Modifier.Value+bard.sheet().Proficiency.Value {
		t.Errorf("%+v, %v", value, err)
	}
}
