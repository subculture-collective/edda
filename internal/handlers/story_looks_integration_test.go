//go:build integration

package handlers_test

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// The player says what Alter Self makes them look like, and the storyteller whether they
// keep their size and shape.
func TestIntegrationAlterSelfAsksForTheLook(t *testing.T) {
	s := storyMagicTable(t, "wizard")
	s.hold(srd521.AlterSelfSpell)
	look := castIntent(srd521.AlterSelfSpell+":"+srd521.AlterSelfAppearance, 2)
	s.refused(look, "Say what you make yourself look like first.")
	form := s.shown(look).SceneForm
	if form == nil || !form.Needed || !field(t, form, "look").Player || field(t, form, "same").Player {
		t.Fatalf("form: %+v", form)
	}
	s.mustRefuse(form, game.SceneAnswers{"look": {strings.Repeat("a", srd521.AlterSelfLookMax+1)}, "same": {"yes"}}, "300")
	s.must(s.answer(form, game.SceneAnswers{"look": {"A great red horse"}, "same": {"no"}}))
	s.refused(look, "Alter Self can't change your size or your basic shape. Describe another look.")
	form = s.shown(look).SceneForm
	if got := field(t, form, "look").Value; len(got) != 1 || got[0] != "A great red horse" {
		t.Fatalf("the form forgot the look: %+v", form)
	}
	s.must(s.answer(form, game.SceneAnswers{"look": {"An old Elf with a silver voice"}, "same": {"yes"}}))
	p := s.previewIntent(look)
	has(t, outcomes(receiptAs[srd521.CohortCastReceipt](t, s.confirm(s.request(p, s.actor), 3))), "now looks like this: “An old Elf with a silver voice”. Size, basic shape and game statistics stay the same")
	s.mustTell("looks and sounds different: “An old Elf with a silver voice” (Alter Self), for another 1 hour at most")

	// Each change asks again.
	change := castIntent(srd521.AlterSelfSpell+":change-"+srd521.AlterSelfAppearance, 0)
	s.refused(change, "Say what you make yourself look like first.")
	s.must(s.answer(s.shown(change).SceneForm, game.SceneAnswers{"look": {"A young Orc"}, "same": {"yes"}}))
	p = s.previewIntent(change)
	has(t, outcomes(receiptAs[srd521.CohortCastReceipt](t, s.confirm(s.request(p, s.actor), 3))), "“A young Orc”")
	s.mustTell("“A young Orc” (Alter Self)")

	// The other forms ask nothing.
	aquatic := castIntent(srd521.AlterSelfSpell+":change-"+srd521.AlterSelfAquatic, 0)
	if form := s.shown(aquatic).SceneForm; form != nil {
		t.Fatalf("aquatic form: %+v", form)
	}
	p = s.previewIntent(aquatic)
	s.confirm(s.request(p, s.actor), 3)
	s.mustTell("has gills and webbed fingers")
	if said := s.tells(); strings.Contains(said, "Orc") {
		t.Fatalf("the old look stays: %s", said)
	}
}

// Outside a fight Enthrall reaches everybody the storyteller placed near the caster.
func TestIntegrationEnthrallInTheStory(t *testing.T) {
	s := storyMagicTable(t, "bard")
	s.hold(srd521.EnthrallSpell)
	s.meets("Bram", "Tam", "Bones")
	cast := castIntent(srd521.EnthrallSpell, 2)
	form := s.shown(cast).SceneForm
	if form == nil || !form.Needed || form.Title != "Who is with you" {
		t.Fatalf("form: %+v", form)
	}
	s.must(s.answer(form, game.SceneAnswers{"here": {"Bram", "Tam"}, "distance_feet": {"30"}, s.block("Bram"): {"Guard"}, s.block("Tam"): {"Commoner"}}))
	p := s.previewIntent(cast)
	if !p.Available || len(p.Targets) != 2 {
		t.Fatalf("preview: %+v", p)
	}
	request := s.request(p, uuid.Nil)
	request.TargetIDs = []uuid.UUID{s.names["Bram"], s.names["Tam"]}
	s.rollsBack(request, []int{20, 1}, actionStages[1:]...)
	receipt := receiptAs[srd521.CohortCastReceipt](t, s.featureTable.roll(request, 20, 1))
	if len(receipt.EnthrallSaves) != 2 || !receipt.EnthrallSaves[0].Success || receipt.EnthrallSaves[0].Automatic || receipt.EnthrallSaves[1].Success {
		t.Fatalf("saves: %+v", receipt.EnthrallSaves)
	}
	failed, saved := receipt.Results[1].Target, receipt.Results[0].Target
	if c := s.concentrationOf(); c == nil || len(c.RecipientIDs) != 1 || c.RecipientIDs[0] != s.names[failed].String() {
		t.Fatalf("concentration: %+v", c)
	}
	s.mustTell("distracts " + failed + " with words (Enthrall), for another 1 minute at most: each has -10 to Wisdom (Perception) checks")
	if said := s.tells(); strings.Contains(said, saved) {
		t.Fatalf("%s saved: %s", saved, said)
	}
	s.passes(60)
	if said := s.tells(); strings.Contains(said, "Enthrall") {
		t.Fatalf("Enthrall is over: %s", said)
	}
}
