package srd521

import (
	"slices"
	"testing"
)

func TestSorcererAndWizardFirstCharacterProficiencies(t *testing.T) {
	g, err := PreviewCasterEntry("sorcerer", true, []string{"arcana", "insight"}, []string{"athletics"})
	if err != nil {
		t.Fatal(err)
	}
	if g.PrimaryAbility != "charisma" || !slices.Equal(g.Saves, []string{"constitution", "charisma"}) || !slices.Equal(g.Weapons, []string{"simple"}) || len(g.ArmorTraining) != 0 {
		t.Errorf("%+v", g)
	}
	if len(g.Skills) != 2 || g.Skills[0] != (SkillProvenance{"arcana", SkillFromClass, prefix + "sorcerer/core-traits"}) {
		t.Errorf("%+v", g.Skills)
	}
	w, err := PreviewCasterEntry("wizard", true, []string{"arcana", "insight"}, nil)
	if err != nil || w.PrimaryAbility != "intelligence" || !slices.Equal(w.Saves, []string{"intelligence", "wisdom"}) || len(w.ArmorTraining) != 0 {
		t.Errorf("%v %+v", err, w)
	}
	for reason, c := range map[string]struct {
		class  string
		first  bool
		chosen []string
		known  []string
	}{
		"a Sorcerer's Athletics":     {"sorcerer", true, []string{"athletics", "insight"}, nil},
		"a Sorcerer's History":       {"sorcerer", true, []string{"arcana", "history"}, nil},
		"a duplicate Sorcerer skill": {"sorcerer", true, []string{"arcana", "arcana"}, nil},
		"one Sorcerer skill":         {"sorcerer", true, []string{"arcana"}, nil},
		"three Sorcerer skills":      {"sorcerer", true, []string{"arcana", "insight", "religion"}, nil},
		"a skill already held":       {"sorcerer", true, []string{"arcana", "insight"}, []string{"insight"}},
		"a later Sorcerer entry":     {"sorcerer", false, []string{"arcana", "insight"}, nil},
		"a Wizard's Acrobatics":      {"wizard", true, []string{"arcana", "acrobatics"}, nil},
		"a Wizard's Deception":       {"wizard", true, []string{"arcana", "deception"}, nil},
		"three Wizard skills":        {"wizard", true, []string{"arcana", "insight", "history"}, nil},
		"a duplicate Wizard skill":   {"wizard", true, []string{"history", "history"}, nil},
		"a later Wizard entry":       {"wizard", false, []string{"arcana", "insight"}, nil},
		"another class":              {"fighter", true, []string{"arcana", "insight"}, nil},
	} {
		if _, err := PreviewCasterEntry(c.class, c.first, c.chosen, c.known); err == nil {
			t.Errorf("%s was accepted", reason)
		}
	}
}
