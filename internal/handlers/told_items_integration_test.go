//go:build integration

package handlers_test

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// plays uses an item's power that the storyteller plays, or a spell that the item casts
// in its own way. It returns what came of it, and the whole receipt as players read it.
func (s sceneTable) plays(entry string, item uuid.UUID, values game.SceneAnswers, faces ...int) string {
	s.t.Helper()
	intent := chargeIntent(entry, item, 0)
	if item == uuid.Nil {
		intent = castIntent(entry, 0)
	}
	if values != nil {
		form := s.shown(intent).SceneForm
		if form == nil {
			s.t.Fatalf("%s asks nothing: %+v", entry, s.shown(intent))
		}
		s.must(s.answer(form, values))
	}
	p := s.previewIntent(intent)
	if !p.Available || len(p.Targets) == 0 {
		s.t.Fatalf("%s: %q", entry, p.Reason)
	}
	result := s.roll(s.request(p, p.Targets[0].ID), faces...)
	return outcomes(receiptAs[srd521.CohortCastReceipt](s.t, result)) + "\n" + result.Narrative
}

func TestIntegrationGreaterCrystalBalls(t *testing.T) {
	s := travelTable(t, "fighter")
	word := func(text string) []string { return []string{text} }
	scry := game.SceneAnswers{"what": word("The Baron"), "possible": {"yes"}, "known": {"extensive"}, "tie": {"none"}, "save": {"0"}, "tells": word("The Baron sits at his desk")}

	minds := s.spellItem(srd521.CrystalBallOfMindsID)
	thoughts := chargeIntent(srd521.SensorThoughts, minds, 0)
	s.refused(thoughts, "works through your Scrying")
	has(t, s.plays(srd521.ScryingSpell, minds, scry, 1), "The Baron")
	read := game.SceneAnswers{"what": word("The Baron"), "possible": {"yes"}, "tells": word("Where the key is")}
	has(t, s.plays(srd521.SensorThoughts, minds, read), "Where the key is", "ends with the Scrying")
	has(t, s.tells(), "Detect Thoughts through the sensor")
	probe := game.SceneAnswers{"save": {"3"}, "resists": {"no"}, "tells": word("He fears his brother")}
	has(t, s.plays(srd521.SensorThoughts+":"+srd521.CohortProbeThoughts, uuid.Nil, probe, 13), "fails its Wisdom saving throw", "He fears his brother")
	// Its end is the end of both.
	s.featureTable.act(srd521.EndConcentration, "", uuid.Nil)
	if strings.Contains(s.tells(), "Detect Thoughts") {
		t.Fatal(s.tells())
	}

	truth := s.spellItem(srd521.CrystalBallOfTruthID)
	s.plays(srd521.ScryingSpell, truth, scry, 1)
	has(t, s.tells(), "The caster has Truesight with a range of 120 feet centered on its sensor")

	far := s.spellItem(srd521.CrystalBallOfTelepathID)
	s.plays(srd521.ScryingSpell, far, scry, 1)
	has(t, s.tells(), "The caster can speak by telepathy")
	sway := game.SceneAnswers{"what": word("The Baron: open the gate"), "possible": {"yes"}, "save": {"3"}}
	has(t, s.plays(srd521.SensorSuggestion, far, sway, 14), "succeeds on a Wisdom saving throw (17 against DC 17)", "It isn't swayed")
	s.refused(chargeIntent(srd521.SensorSuggestion, far, 0), "until the next dawn")
	s.advance(24, 0)
	s.plays(srd521.ScryingSpell, far, scry, 1)
	has(t, s.plays(srd521.SensorSuggestion, far, sway, 13), "fails a Wisdom saving throw (16 against DC 17)", "Charmed condition for 8 hours")
	has(t, s.tells(), "open the gate")
}

func TestIntegrationSendingStones(t *testing.T) {
	s := travelTable(t, "fighter")
	stones := s.spellItem(srd521.SendingStonesID)
	word := func(text string) []string { return []string{text} }
	send := chargeIntent(srd521.StoneSending, stones, 0)
	// The character knows at once when nobody bears the other one, and casts nothing.
	s.must(s.answer(s.shown(send).SceneForm, game.SceneAnswers{"what": word("Mara"), "message": word("Come home"), "possible": {"no"}, "why": word("The stone lies in a river")}))
	s.refused(send, "The stone lies in a river")
	said := game.SceneAnswers{"what": word("Mara"), "message": word("Come home"), "possible": {"yes"}, "elsewhere": {"no"}, "tells": word("Tomorrow")}
	has(t, s.plays(srd521.StoneSending, stones, said), "Come home", "Tomorrow")
	s.refused(send, "until the next dawn")
}

func TestIntegrationSecretAndEnemyWands(t *testing.T) {
	s := travelTable(t, "fighter")
	word := func(text string) []string { return []string{text} }
	secrets := s.spellItem(srd521.WandOfSecretsID)
	has(t, s.plays(srd521.WandOfSecretsID, secrets, game.SceneAnswers{"tells": word("It points at the bookcase")}), "It points at the bookcase")
	if left := s.charges(secrets); left != 2 {
		t.Fatalf("%d charges left", left)
	}

	enemies := s.spellItem(srd521.WandOfEnemyDetectionID)
	has(t, s.plays(srd521.WandOfEnemyDetectionID, enemies, game.SceneAnswers{"tells": word("North, behind the wall")}), "North, behind the wall")
	if left := s.charges(enemies); left != 6 {
		t.Fatalf("%d charges left", left)
	}
	has(t, s.tells(), "Enemy-finding")
	again := srd521.WandOfEnemyDetectionID + ":" + srd521.CohortSense
	has(t, s.plays(again, uuid.Nil, game.SceneAnswers{"tells": word("West now")}), "West now")
	// It ends when the wand is put away.
	away := s.roll(s.request(s.previewIntent(game.ActionIntent{Kind: srd521.EquipmentRemove, EntryID: enemies.String()}), uuid.Nil))
	has(t, away.Narrative, "no longer holds the Wand of Enemy Detection, and its Enemy-finding ends")
	if strings.Contains(s.tells(), "Enemy-finding") {
		t.Fatal(s.tells())
	}
}

// In a fight the wand takes the action, and following it again takes none.
func TestIntegrationEnemyWandInAFight(t *testing.T) {
	s := storyMagicTable(t, "fighter")
	wand := s.spellItem(srd521.WandOfEnemyDetectionID)
	s.meets("Bones")
	s.against(30, map[string]string{"Bones": "wolf"})
	has(t, s.plays(srd521.WandOfEnemyDetectionID, wand, game.SceneAnswers{"tells": {"Straight ahead"}}), "Straight ahead")
	if s.encounter().Budget.Action {
		t.Fatal("the wand took no action")
	}
	again := srd521.WandOfEnemyDetectionID + ":" + srd521.CohortSense
	has(t, s.plays(again, uuid.Nil, game.SceneAnswers{"tells": {"To the left"}}), "To the left")
	if !s.encounter().Budget.BonusAction {
		t.Fatal("following it took a Bonus Action")
	}
}
