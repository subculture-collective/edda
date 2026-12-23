package srd521

import "testing"

func TestCheckLabel(t *testing.T) {
	for _, tt := range []struct{ kind, ability, skill, want string }{
		{AbilityCheck, "dexterity", "stealth", "Dexterity (Stealth) check"},
		{AbilityCheck, "dexterity", "sleight-of-hand", "Dexterity (Sleight of Hand) check"},
		{AbilityCheck, "wisdom", "animal-handling", "Wisdom (Animal Handling) check"},
		{AbilityCheck, "strength", "", "Strength check"},
		{SavingThrow, "wisdom", "", "Wisdom saving throw"},
	} {
		if got := CheckLabel(tt.kind, tt.ability, tt.skill); got != tt.want {
			t.Errorf("CheckLabel(%s, %s, %s) = %q, want %q", tt.kind, tt.ability, tt.skill, got, tt.want)
		}
	}
	if skills := SkillNames(); len(skills) != 18 || skills[0] != "acrobatics" {
		t.Errorf("SkillNames = %v", skills)
	}
}
