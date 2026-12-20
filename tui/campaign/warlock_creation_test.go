package campaign

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/world"
	"github.com/charmbracelet/huh"
)

func TestTrustedWarlockGuidedProfile(t *testing.T) {
	m := NewCharFormModel()
	m.result.Name, m.result.Race, m.result.Class, m.result.Background, m.result.Alignment = "Tarin", "Human", "Warlock", "Soldier", "Lawful Good"
	m.result.Rules, m.result.Skill1, m.result.Skill2, m.result.Invocation = "srd", "arcana", "deception", "armor-of-shadows"
	m.result.Cantrip1, m.result.Cantrip2, m.result.Spell1, m.result.Spell2 = "eldritch-blast", "mage-hand", "expeditious-retreat", "charm-person"
	m.warlockStage = 2
	m.form.State = huh.StateCompleted
	_, command := m.Update(nil)
	ready, ok := command().(CharacterReadyMsg)
	if !ok || ready.Profile.RulesChoices == nil || ready.Profile.RulesChoices.Warlock == nil {
		t.Fatalf("trusted profile %#v", ready)
	}
	build, err := world.ValidateRulesCharacter(&ready.Profile)
	if err != nil || build.Class != "Warlock" {
		t.Fatalf("native creation: %+v %v", build, err)
	}
}
