//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// sheetOf is the character sheet of one of the owner's characters.
func (s sceneTable) sheetOf(name string) *srd521.CharacterSheet {
	s.t.Helper()
	pc, err := statedb.New(testPool).GetPlayerCharacterByID(s.t.Context(), db.ToPgUUID(s.names[name]))
	s.must(err)
	sheet, err := game.ProjectCharacterSheet(s.t.Context(), testPool, pc)
	s.must(err)
	return sheet
}

// revive casts a spell on one of the dead with these dice, and tells what came of it.
func (s sceneTable) revive(entry string, slot int, name string, faces ...int) string {
	s.t.Helper()
	s.refill()
	p := s.previewIntent(castIntent(entry, slot))
	if !p.Available || !slices.ContainsFunc(p.Targets, func(t game.ActionTarget) bool { return t.ID == s.names[name] }) {
		s.t.Fatalf("%s on %s: %+v", entry, name, p)
	}
	return outcomes(receiptAs[srd521.CohortCastReceipt](s.t, s.roll(s.request(p, s.names[name]), faces...)))
}

// Reincarnate makes a new body: a d10 or the storyteller chooses its species, and the
// player what that species leaves to them.
func TestIntegrationReincarnate(t *testing.T) {
	s := travelTable(t, "druid", srd521.ReincarnateSpell)
	s.passes(30 * day)
	for _, name := range []string{"Hound", "Bram"} {
		s.died(name, "npcs", "properties", 3*day)
	}
	s.died("Ash", "player_characters", "stats", 9*day)
	s.exec(`UPDATE npcs SET properties=properties-'srd521_summon' WHERE id=$1`, s.names["Hound"])
	cast := castIntent(srd521.ReincarnateSpell, 5)

	form := s.shown(cast).SceneForm
	if form == nil || !form.Needed {
		t.Fatalf("the form is %+v", form)
	}
	answers := game.SceneAnswers{"touch": {"Ash", "Bram", "Hound"}, "spirit": {"Ash", "Bram", "Hound"}, "species": {"d10"},
		"body_elf_lineage": {"high-elf"}, "body_elf_species_skill": {"perception"}, "body_spell_ability": {"wisdom"}, "body_dwarf_lineage": nil,
		s.block("Bram"): {"commoner"}, s.block("Hound"): {"wolf"}}
	for _, f := range form.Fields {
		if strings.HasPrefix(f.ID, "body_") && !f.Player {
			t.Errorf("the storyteller is asked %q", f.Label)
		}
		if strings.HasPrefix(f.ID, "body_") && len(answers[f.ID]) == 0 {
			answers[f.ID] = f.Value
		}
	}
	delete(answers, "body_dwarf_lineage")
	s.must(s.answer(form, answers))
	s.refused(cast, "rare oils")
	oils := s.component(srd521.RareOilsID, srd521.RareOilsMinGP)
	s.exec(`UPDATE items SET quantity=3 WHERE id=$1`, oils)
	if s.offers(srd521.ReincarnateSpell, 5, "Hound") {
		t.Error("a Beast can get a new body")
	}

	// A 1 is rolled again, and a 4 is an Elf.
	whole := s.sheetOf("Ash").MaxHP.Value
	s.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_conditions}',$2::jsonb) WHERE id=$1`, s.names["Ash"], threeConditions)
	told := s.revive(srd521.ReincarnateSpell, 5, "Ash", 1, 4)
	has(t, told, "new body", "an Elf (High Elf) now (d10 1, then 4)", "gains proficiency in Perception", "rare oils are consumed")
	sheet := s.sheetOf("Ash")
	if sheet.HP.Value != whole || sheet.MaxHP.Value != whole || s.left(srd521.RareOilsID) != 2 {
		t.Fatalf("%d of %d Hit Points, was %d; %d oils", sheet.HP.Value, sheet.MaxHP.Value, whole, s.left(srd521.RareOilsID))
	}
	if got := s.text(`SELECT concat_ws(' ',stats->>'srd521_death',stats->>'srd521_new_body',stats->>'srd521_resurrection',stats#>>'{srd521_conditions,instances,0}',stats->>'srd521_raise_dead_penalty') FROM player_characters WHERE id=$1`, s.names["Ash"]); got != "" {
		t.Errorf("left on Ash: %s", got)
	}

	// The storyteller chooses for the next one: a Dwarf has a Hit Point more for each level.
	s.died("Ash", "player_characters", "stats", 60)
	form = s.shown(cast).SceneForm
	if form == nil || !form.Needed {
		t.Fatal("the new death asks nothing about the new body")
	}
	again := game.SceneAnswers{"touch": {"Ash", "Bram"}, "spirit": {"Ash", "Bram"}, "species": {"dwarf"}, s.block("Bram"): {"commoner"}}
	for _, f := range form.Fields {
		if strings.HasPrefix(f.ID, "body_") {
			again[f.ID] = f.Value
		}
	}
	s.must(s.answer(form, again))
	has(t, s.revive(srd521.ReincarnateSpell, 5, "Ash"), "a Dwarf now (the GM chose the species)", "loses proficiency in Perception")
	if got := s.sheetOf("Ash").MaxHP.Value; got != whole+20 {
		t.Errorf("a Dwarf has %d Hit Points, an Elf had %d", got, whole)
	}

	has(t, s.revive(srd521.ReincarnateSpell, 5, "Bram"), "It is a Dwarf now")
	if got := s.text(`SELECT alive::text||' '||hp||' '||description FROM npcs WHERE id=$1`, s.names["Bram"]); !strings.HasPrefix(got, "true 4 ") || !strings.HasSuffix(got, "Reincarnate gave them a new body: they are a Dwarf now.") {
		t.Errorf("Bram is %q", got)
	}

	// After 10 days no soul comes back this way.
	s.died("Bram", "npcs", "properties", 11*day)
	if s.offers(srd521.ReincarnateSpell, 5, "Bram") {
		t.Error("Bram died too long ago")
	}
}

// True Resurrection needs no body: it makes a new one beside the caster for somebody
// who died elsewhere.
func TestIntegrationTrueResurrectionWithoutABody(t *testing.T) {
	s := travelTable(t, "druid", srd521.TrueResurrectionSpell)
	s.passes(30 * day)
	s.died("Ash", "player_characters", "stats", 9*day)
	s.died("Bram", "npcs", "properties", 9*day)
	s.goesTo(s.names["Ash"], "The moor")
	s.exec(`UPDATE npcs SET location_id=(SELECT current_location_id FROM player_characters WHERE id=$2) WHERE id=$1`, s.names["Bram"], s.names["Ash"])
	s.exec(`UPDATE items SET quantity=2 WHERE id=$1`, s.component(srd521.RevivifyDiamondID, 25000))
	cast := castIntent(srd521.TrueResurrectionSpell, 9)
	form := s.shown(cast).SceneForm
	if form == nil || !form.Needed || len(form.Fields) == 0 || form.Fields[0].ID != "lost" {
		t.Fatalf("the form is %+v", form)
	}
	s.must(s.answer(form, game.SceneAnswers{"lost": {"Ash", "Bram"}, s.block("Bram"): {"commoner"}}))
	home := s.whereabouts()
	for _, name := range []string{"Ash", "Bram"} {
		has(t, s.revive(srd521.TrueResurrectionSpell, 9, name), name+": returns to life beside you in a new body")
		if at := s.whereabouts(name); at != home+", "+name+strings.TrimPrefix(home, "me") {
			t.Errorf("%s is elsewhere: %s", name, at)
		}
	}
	if got := s.text(`SELECT concat_ws(' ',stats->>'srd521_death',stats->>'srd521_lost_body') FROM player_characters WHERE id=$1`, s.names["Ash"]); got != "" || s.sheetOf("Ash").HP.Value == 0 {
		t.Errorf("left on Ash: %s", got)
	}
	if p := s.previewIntent(cast); p.Available {
		t.Errorf("nobody is dead now: %+v", p)
	}
}

// Raising somebody a year dead strains the caster until they finish a Long Rest.
func TestIntegrationResurrectionStrainsTheCaster(t *testing.T) {
	s := travelTable(t, "cleric", srd521.ResurrectionSpell, srd521.RegenerateSpell)
	s.passes(500 * day)
	s.component(srd521.RevivifyDiamondID, 1000)
	s.died("Bram", "npcs", "properties", 365*day)
	form := s.shown(castIntent(srd521.ResurrectionSpell, 7)).SceneForm
	s.must(s.answer(form, game.SceneAnswers{"touch": {"Bram"}, "spirit": {"Bram"}, s.block("Bram"): {"commoner"}}))
	has(t, s.revive(srd521.ResurrectionSpell, 7, "Bram"), "Bram: returns to life", "is strained by raising the long dead")
	if sheet := s.sheet(); sheet.Strain == "" || len(sheet.Hindered("wisdom", "")) != 1 {
		t.Fatalf("the strain is %q", sheet.Strain)
	}
	s.refused(castIntent(srd521.RegenerateSpell, 7), "until you finish a Long Rest")
	s.passes(day)
	s.featureTable.act(srd521.LongRest, "", uuid.Nil)
	if sheet := s.sheet(); sheet.Strain != "" {
		t.Fatalf("after a Long Rest: %q", sheet.Strain)
	}

	// The storyteller hears whose severed parts regrow.
	s.held(srd521.RegenerateSpell, 7, 3, "me")
	s.mustTell("Regenerate works on the character: any severed body part grows back after 2 minutes")
}
