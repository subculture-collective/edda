package character

import (
	"errors"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// viewOf is the whole sheet of character, tall enough that nothing is scrolled
// out of view.
func viewOf(character *game.CharacterRecord) string {
	m := New()
	m.SetSize(100, 200)
	m.Show(character)
	return m.View()
}

func crunchCharacter(allocations *game.Allocations) *game.CharacterRecord {
	return &game.CharacterRecord{
		PlayerCharacter: domain.PlayerCharacter{Name: "Mara", Level: 1, HP: 7, MaxHP: 10, Status: "active"},
		RulesVersion:    "legacy",
		Crunch:          allocations,
	}
}

func TestCrunchSheetShowsFeatsAndSkillPoints(t *testing.T) {
	allocations := &game.Allocations{
		Feats: []game.CharacterFeat{
			{Name: "Alert", Description: "Never surprised.", BonusType: "initiative", BonusValue: 5},
			{Name: "Cursed", Description: "Bad luck.", BonusType: "luck", BonusValue: -2},
			{Name: "Storyteller"},
		},
		Skills: []game.CharacterSkill{
			{Name: "Perception", Description: "Notice things.", BaseAbility: "wisdom", Points: 3},
			{Name: "Whittling", Points: 1},
		},
	}
	// The web shows them beside any sheet: free-form, derived or unavailable.
	freeform := crunchCharacter(allocations)
	derived := crunchCharacter(allocations)
	derived.RulesVersion, derived.Sheet = rulesVersionSRD, &srd521.CharacterSheet{}
	unavailable := crunchCharacter(allocations)
	unavailable.RulesVersion, unavailable.SheetError = rulesVersionSRD, errors.New("unsupported build")
	for name, character := range map[string]*game.CharacterRecord{"free-form": freeform, "derived": derived, "unavailable": unavailable} {
		t.Run(name, func(t *testing.T) {
			view := viewOf(character)
			for _, want := range []string{
				"Feats",
				"◆ Alert (+5 initiative): Never surprised.",
				"◆ Cursed (-2 luck): Bad luck.",
				"◆ Storyteller",
				"Skill points",
				"Perception 3 (Wisdom): Notice things.",
				"Whittling 1",
			} {
				if !strings.Contains(view, want) {
					t.Errorf("missing %q:\n%s", want, view)
				}
			}
			for _, unwanted := range []string{"Storyteller (", "Storyteller:", "Whittling 1 (", "Whittling 1:", "No feats", "No skill points"} {
				if strings.Contains(view, unwanted) {
					t.Errorf("unexpected %q:\n%s", unwanted, view)
				}
			}
		})
	}

	// The note about partial support stays last on a derived sheet.
	view := viewOf(derived)
	if footer, feats := strings.Index(view, "SRD 5.2.1 support is partial"), strings.Index(view, "Skill points"); footer < feats {
		t.Errorf("the support note is above the skill points:\n%s", view)
	}
}

func TestCrunchSheetSaysWhenNothingIsAllocated(t *testing.T) {
	view := viewOf(crunchCharacter(&game.Allocations{}))
	for _, want := range []string{"No feats have been granted yet.", "No skill points have been allocated yet."} {
		if !strings.Contains(view, want) {
			t.Errorf("missing %q:\n%s", want, view)
		}
	}
}

func TestSheetOutsideCrunchModeShowsNoFeats(t *testing.T) {
	view := viewOf(crunchCharacter(nil))
	for _, unwanted := range []string{"Feats", "Skill points", "No feats"} {
		if strings.Contains(view, unwanted) {
			t.Errorf("unexpected %q:\n%s", unwanted, view)
		}
	}
}
