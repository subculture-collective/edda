//go:build integration

package handlers_test

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// trains gives the creature with this name its Training, as the storyteller does.
func (s sceneTable) trains(name, skill string) {
	s.t.Helper()
	s.exec(`UPDATE npcs SET properties=COALESCE(properties,'{}')||jsonb_build_object('`+srd521.TrainingKey+`',$2::text) WHERE id=$1`, s.names[name], skill)
}

// The storyteller names the one skill a Commoner is trained in, once (#2002). The player
// isn't told, and a fight reads it.
func TestIntegrationStorytellerTrainsACommoner(t *testing.T) {
	f := newStoryFixture(t)
	trained := func(foe map[string]any, skill string) map[string]any {
		foe["training"] = skill
		return foe
	}
	f.refused(stages(trained(newFoe("Reed Wolf", "wolf"), "athletics")))
	f.refused(stages(trained(newFoe("Harl Venn", "commoner"), "strength")))
	turn := f.say("I step onto the bridge.", tells("A ferryman lifts his club.", stages(trained(newFoe("Harl Venn", "commoner"), "Animal Handling"))))
	foe := resultOf(t, turn, domain.StageFightTool)["foes"].([]any)[0].(map[string]any)
	id := foe["npc_id"].(string)
	if foe["training"] != "animal-handling" {
		t.Fatalf("staged: %v", foe)
	}
	for _, change := range turn.StateChanges {
		if strings.Contains(string(change.NewValue), "training") {
			t.Errorf("a state change tells the training: %s", change.NewValue)
		}
	}
	if _, body := f.response(t); strings.Contains(body, srd521.TrainingKey) || strings.Contains(body, `"training"`) {
		t.Error("the character response tells the training")
	}
	// The choice is made once.
	again := map[string]any{"npc_id": id, "stat_block": "commoner"}
	f.refused(stages(trained(map[string]any{"npc_id": id, "stat_block": "commoner"}, "stealth")))
	f.say("I wait.", tells("The ferryman waits too.", stages(again)))

	preview, err := f.storyEngine().PreviewFight(t.Context(), f.campaign, game.ActionIntent{Kind: combat.EncounterStart})
	f.must(err)
	f.faces.faces, f.faces.calls = []int{20, 5}, 0
	_, err = f.storyEngine().ConfirmAction(t.Context(), f.campaign, engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: preview.ExpectedRevision, Intent: preview.Intent, TargetID: uuid.MustParse(id)})
	f.must(err)
	encounter, err := game.ReadEncounter(t.Context(), testPool, f.campaign)
	f.must(err)
	check, ok := game.FoeCheck(encounter, uuid.MustParse(id), "animal-handling", "wis")
	if want := (game.CreatureCheck{Modifier: 2, Advantage: true}); !ok || check != want {
		t.Fatalf("the check in the fight: %+v, %v", check, ok)
	}
	if check, ok = game.FoeCheck(encounter, uuid.MustParse(id), "athletics", "str"); !ok || check != (game.CreatureCheck{}) {
		t.Fatalf("an untrained check: %+v, %v", check, ok)
	}
}

// A trained Commoner adds its Proficiency Bonus and rolls twice when a check uses its
// skill, and only then.
func TestIntegrationCommonerTrainingInAFight(t *testing.T) {
	t.Run("Investigation", func(t *testing.T) {
		s := travelTable(t, "wizard", phantasmalForce)
		s.here("Commoner", 20, "Bram")
		s.trains("Bram", "investigation")
		s.against(20, map[string]string{"Bram": "commoner"})
		s.asked(phantasmalForce, 2, cage("harmless", "studies"), 1, "Bram")
		// The better of 3 and 15, and 2 more, is the DC of 17.
		has(t, s.ends(3, 15), "Bram takes a Study action to examine the phantasm, an Intelligence (Investigation) check, and knows it for an illusion. Phantasmal Force ends.")
	})
	for skill, want := range map[string]string{
		"athletics": "Foe takes its action and escapes the hand with a Strength (Athletics) check.",
		"stealth":   "Foe takes its action to escape the hand with a Strength (Athletics) check and fails.",
	} {
		t.Run("Escape with "+skill, func(t *testing.T) {
			s := travelTable(t, "wizard", arcaneHand)
			s.meets("Foe")
			s.trains("Foe", skill)
			s.against(30, map[string]string{"Foe": "commoner"})
			has(t, s.hands(arcaneHand+":"+srd521.HandGrasp, 5, 1), "the hand grapples it")
			faces := []int{15, 4}
			if skill == "stealth" {
				faces = faces[:1]
			}
			has(t, s.ends(faces...), want)
		})
	}
}
