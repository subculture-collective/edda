//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	shapechange  = srd521.ShapechangeSpell
	animalShapes = srd521.AnimalShapesSpell
)

// formOf is the shape that a character of the caster's owner has, or "".
func (s sceneTable) formOf(name string) string {
	s.t.Helper()
	return s.text(`SELECT COALESCE((SELECT stats#>>'{srd521,polymorph,form}' FROM player_characters WHERE id=$1),(SELECT properties->'srd521_polymorph'->>'form' FROM npcs WHERE id=$1),'')`, s.names[name])
}

// tempOf are the Temporary Hit Points a creature's sheet or record has.
func (s sceneTable) tempOf(name string) string {
	s.t.Helper()
	return s.text(`SELECT COALESCE((SELECT stats#>>'{srd521_temp_hp,amount}' FROM player_characters WHERE id=$1),(SELECT properties#>>'{srd521_polymorph,temp_hp}' FROM npcs WHERE id=$1),'0')`, s.names[name])
}

// shifts asks what a spell needs to know and casts it, or uses it again.
func (s sceneTable) shifts(entry string, slot int, values game.SceneAnswers) string {
	s.t.Helper()
	form := s.shown(castIntent(entry, slot)).SceneForm
	if form == nil {
		s.t.Fatalf("%s asks nothing", entry)
	}
	s.must(s.answer(form, values))
	p := s.previewIntent(castIntent(entry, slot))
	if !p.Available || len(p.Targets) == 0 || strings.Contains(strings.Join(p.Options, " "), "own rules don't use") {
		s.t.Fatalf("%s: %q %+v", entry, p.Reason, p)
	}
	return outcomes(receiptAs[srd521.CohortCastReceipt](s.t, s.confirm(s.request(p, p.Targets[0].ID), 3)))
}

// declines lets every hit that waits for a Shield through.
func (s sceneTable) declines(face int) {
	s.t.Helper()
	for s.encounter().ShieldPending() {
		s.confirm(s.request(s.previewIntent(game.ActionIntent{Kind: combat.EncounterDecline}), uuid.Nil), face)
	}
}

// Shapechange makes its caster another creature that the storyteller says it has seen
// (#1968): with that creature's statistics but its own mind and spells (#1970), its Hit
// Points as Temporary Hit Points (#1969), and gear that changes or falls (#1971).
func TestIntegrationShapechangeInAFight(t *testing.T) {
	s := shapeTable(t, "brown-bear", 5, shapechange, srd521.FireBoltSpell, srd521.ShieldSpell)
	s.exec(`UPDATE npcs SET hp=300 WHERE id=$1`, s.names["Foe"])
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.SetHP(s.names["Foe"], 300); return nil })
	cast := castIntent(shapechange, 9)
	s.refused(cast, "jade circlet")
	s.component(srd521.JadeCircletID, srd521.JadeCircletMinGP)
	s.refused(cast, "Say which creature you become, and ask the storyteller whether your character has seen one.")
	form := s.shown(cast).SceneForm
	if form == nil || !form.Needed || !slices.Contains(form.StatBlocks, "Wyvern") || slices.Contains(form.StatBlocks, "Lich") || slices.Contains(form.StatBlocks, "Tarrasque") {
		t.Fatalf("%+v", form)
	}
	be := func(name string) game.SceneAnswers {
		return game.SceneAnswers{"what": {name}, "gear": {"fits"}, "possible": {"yes"}}
	}
	s.mustRefuse(form, be("Lich"), "Lich is an Undead, and Shapechange can't give that shape.")
	s.mustRefuse(form, be("Tarrasque"), "Tarrasque has Challenge Rating 30, and yours can be 20 at most.")
	s.must(s.answer(form, game.SceneAnswers{"what": {"Wyvern"}, "gear": {"fits"}, "possible": {"no"}, "why": {"Nobody here has seen a wyvern"}}))
	s.refused(cast, "The storyteller says that can't be done: Nobody here has seen a wyvern")
	own := s.sheet()
	has(t, s.shifts(shapechange, 9, be("Wyvern")), "New Wizard: becomes a Wyvern and has 127 Temporary Hit Points")
	sheet := s.sheet()
	if sheet.Defenses["armor-class"].Value != 14 || sheet.Size != "large" || sheet.HP.Value != own.HP.Value || sheet.TemporaryHP != 127 || len(sheet.Spellcasting.Spells) == 0 ||
		sheet.Abilities["intelligence"].Score != own.Abilities["intelligence"].Score || sheet.Abilities["strength"].Score != 19 {
		t.Fatalf("%+v", sheet)
	}
	if me := s.actor2(s.actor); s.shape("me") != "wyvern" || me.Speed != 80 || me.WalkBeforeFlight != 30 {
		t.Fatalf("%+v", me)
	}
	if c := s.concentrationOf(); c == nil || c.Spell != shapechange || s.slotsSpent(9) != 1 {
		t.Fatalf("%+v", c)
	}
	s.refused(game.ActionIntent{Kind: srd521.MartialAttack}, "You are a Wyvern until Shapechange ends: you can cast your spells and act as that creature can, and your other abilities wait.")
	s.misses()
	has(t, s.attacks("multiattack", "Foe", 15, 1, 1, 1), "Bite against Foe: hit (total 22)")
	// It goes on casting, on its own turn and as a Reaction.
	s.confirm(s.request(s.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), 12)
	if !s.encounter().ShieldPending() {
		t.Fatalf("no Shield against %+v", s.encounter().Reaction)
	}
	s.declines(12)
	has(t, s.at(srd521.FireBoltSpell, 0, "Foe", 15), "fire damage")
	// Losing the Temporary Hit Points ends nothing.
	s.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_temp_hp,amount}','1') WHERE id=$1`, s.actor)
	s.all(19)
	s.declines(19)
	if s.shape("me") != "wyvern" || s.sheet().TemporaryHP != 0 || s.concentrationOf() == nil {
		t.Fatalf("a %q with %d Temporary Hit Points", s.shape("me"), s.sheet().TemporaryHP)
	}
}

// Another Magic action gives the caster of Shapechange another shape without new
// Temporary Hit Points. A creature the storyteller has allowed needs no new answer.
func TestIntegrationShapechangeAgain(t *testing.T) {
	s := travelTable(t, "wizard", shapechange, srd521.DispelMagicLow)
	s.component(srd521.JadeCircletID, srd521.JadeCircletMinGP)
	again := shapechange + ":" + srd521.StoryShift
	be := func(name, gear string) game.SceneAnswers {
		return game.SceneAnswers{"what": {name}, "gear": {gear}, "possible": {"yes"}}
	}
	other := func(name, gear string) game.SceneAnswers {
		out := be(name, gear)
		out["known"] = []string{"other"}
		return out
	}
	s.shifts(shapechange, 9, be("Wyvern", "fits"))
	s.mustTell("is a wyvern (Shapechange, for another 1 hour at most): it keeps its mind and its speech, casts its spells")
	if s.formOf("me") != "wyvern" || s.tempOf("me") != "127" {
		t.Fatalf("a %q with %s", s.formOf("me"), s.tempOf("me"))
	}
	held := s.number(`SELECT count(*) FROM items WHERE player_character_id=$1 AND equipped`, s.actor)
	s.refused(castIntent(again, 0), "Say which creature you become")
	form := s.shown(castIntent(again, 0)).SceneForm
	s.mustRefuse(form, other("Wyvern", "fits"), "You are a Wyvern already.")
	has(t, s.shifts(again, 0, other("Stone Giant", "falls")), "becomes a Stone Giant", "equipped gear falls to the ground")
	if s.formOf("me") != "stone-giant" || s.tempOf("me") != "127" || held == 0 || s.number(`SELECT count(*) FROM items WHERE player_character_id=$1 AND equipped`, s.actor) != 0 {
		t.Fatalf("a %q with %s and %d things", s.formOf("me"), s.tempOf("me"), held)
	}
	if sheet := s.sheet(); sheet.Size != "huge" && sheet.Size != "large" || sheet.Concentration == nil {
		t.Fatalf("%+v", sheet)
	}
	// The storyteller has said yes to a wyvern before.
	s.shifts(again, 0, game.SceneAnswers{"known": {"wyvern"}, "gear": {"fits"}})
	if s.formOf("me") != "wyvern" || len(s.storyMagic()) != 1 {
		t.Fatalf("a %q under %+v", s.formOf("me"), s.storyMagic())
	}
	s.refused(game.ActionIntent{Kind: srd521.LongRest}, "You are a Wyvern until Shapechange ends, within the hour.")
	s.passes(3600)
	if s.formOf("me") != "" || s.tempOf("me") != "0" || s.sheet().Concentration != nil || len(s.storyMagic()) != 0 {
		t.Fatalf("still a %q under %+v", s.formOf("me"), s.storyMagic())
	}
	// Its caster can end it, and so can Dispel Magic.
	s.refill()
	s.shifts(shapechange, 9, game.SceneAnswers{"known": {"stone-giant"}, "gear": {"fits"}})
	s.featureTable.act(srd521.EndConcentration, "", uuid.Nil)
	if s.formOf("me") != "" || len(s.storyMagic()) != 0 {
		t.Fatalf("still a %q under %+v", s.formOf("me"), s.storyMagic())
	}
	s.refill()
	s.shifts(shapechange, 9, game.SceneAnswers{"known": {"stone-giant"}, "gear": {"fits"}})
	s.dispels(3, "New Wizard", 20)
	if s.formOf("me") != "" || s.sheet().Concentration != nil || len(s.storyMagic()) != 0 {
		t.Fatalf("still a %q under %+v", s.formOf("me"), s.storyMagic())
	}
}

// Animal Shapes turns willing creatures into Beasts for a day (F08). Each can leave its
// shape by itself, and the caster can give the others new ones.
func TestIntegrationAnimalShapes(t *testing.T) {
	s := travelTable(t, "druid", animalShapes, srd521.DispelMagicLow)
	s.meets("Guard", "Prisoner")
	cast, again := castIntent(animalShapes, 8), animalShapes+":"+srd521.StoryShift
	s.must(s.answer(s.form(companySubject), game.SceneAnswers{"here": {"Ash", "Bram", "Guard", "Prisoner"}, "willing": {"Bram", "Guard"}, "distance_feet": {"10"},
		s.block("Bram"): {"Wight"}, s.block("Guard"): {"Wight"}, s.block("Prisoner"): {"Bandit"}}))
	shape := func(name string) string { return "shape:" + s.names[name].String() }
	form := s.shown(cast).SceneForm
	if form == nil || !form.Needed || slices.ContainsFunc(form.Fields, func(f game.SceneField) bool { return f.ID == shape("Prisoner") || !f.Player }) || len(form.Fields) != 4 {
		t.Fatalf("%+v", form)
	}
	s.mustRefuse(form, game.SceneAnswers{shape("Ash"): {"Wyvern"}}, "Wyvern is no Beast")
	s.mustRefuse(form, game.SceneAnswers{shape("Ash"): {"Mammoth"}}, "Mammoth is larger than Large")
	s.mustRefuse(form, game.SceneAnswers{}, "Give at least one creature another shape.")
	told := s.shifts(animalShapes, 8, game.SceneAnswers{shape("Ash"): {"Dire Wolf"}, shape("Bram"): {"Ape"}, shape("Guard"): {"Owl"}, shape("me"): {"Elk"}})
	has(t, told, "Ash: becomes a Dire Wolf and has 22 Temporary Hit Points", "Bram: becomes an Ape and has 19 Temporary Hit Points", "Guard: becomes an Owl and has 1 Temporary Hit Points", "New Druid: becomes an Elk")
	if s.formOf("Ash") != "dire-wolf" || s.formOf("Bram") != "ape" || s.formOf("me") != "elk" || s.sheet().Concentration != nil {
		t.Fatalf("%q, %q and %q", s.formOf("Ash"), s.formOf("Bram"), s.formOf("me"))
	}
	s.mustTell("creatures in the shape that Animal Shapes gave them: Ash, now a dire wolf, for another 24 hours at most")
	// An Elk can't cast, but its caster can transform them all again.
	s.refused(castIntent(srd521.DispelMagicLow, 3), "You are an Elk: you can't cast spells until Animal Shapes ends.")
	has(t, s.shifts(again, 0, game.SceneAnswers{shape("Ash"): {"Brown Bear"}, shape("Bram"): {"Ape"}, shape("Guard"): {"Owl"}, shape("me"): {"Elk"}}), "Ash: becomes a Brown Bear")
	if s.formOf("Ash") != "brown-bear" || s.tempOf("Ash") != "22" || s.formOf("Bram") != "ape" {
		t.Fatalf("Ash is a %q with %s", s.formOf("Ash"), s.tempOf("Ash"))
	}
	// The caster takes its own shape, and the others keep theirs.
	leave := game.ActionIntent{Kind: srd521.EndAnimalShape}
	has(t, strings.Join(s.previewIntent(leave).Options, " "), "End Animal Shapes on yourself with a Bonus Action")
	has(t, s.featureTable.act(srd521.EndAnimalShape, "", uuid.Nil).Narrative, "ends Animal Shapes with a Bonus Action and takes its own shape again.")
	s.refused(leave, "Animal Shapes doesn't hold you.")
	if s.formOf("me") != "" || s.tempOf("me") != "0" || s.formOf("Ash") != "brown-bear" {
		t.Fatalf("%q and %q", s.formOf("me"), s.formOf("Ash"))
	}
	if live := s.storyMagic(); len(live) != 1 || live[0].Shape == nil || len(live[0].Shape.Ones) != 3 {
		t.Fatalf("%+v", live)
	}
	// Dispel Magic frees one creature, and the story another.
	has(t, s.dispels(3, "Bram", 20), "Bram: ")
	if s.formOf("Bram") != "" || s.formOf("Guard") != "owl" {
		t.Fatalf("Bram is a %q and Guard a %q", s.formOf("Bram"), s.formOf("Guard"))
	}
	if _, err := game.NewStoryService(testPool).EndMagic(t.Context(), s.campaign, s.actor, tools.MagicEnd{Spell: "Animal Shapes", Which: "Guard", Reason: "Guard has had enough"}); err != nil {
		t.Fatal(err)
	}
	if s.formOf("Guard") != "" || s.formOf("Ash") != "brown-bear" || len(s.storyMagic()) != 1 {
		t.Fatalf("Guard is a %q under %+v", s.formOf("Guard"), s.storyMagic())
	}
	s.passes(24 * 3600)
	if s.formOf("Ash") != "" || len(s.storyMagic()) != 0 {
		t.Fatalf("Ash is a %q under %+v", s.formOf("Ash"), s.storyMagic())
	}
}

// A Beast of Animal Shapes fights as that Beast, and stays one without its Temporary Hit
// Points.
func TestIntegrationAnimalShapesInAFight(t *testing.T) {
	s := newSceneTable(t, "druid", 8, false, nil)
	s.hold(animalShapes)
	s.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1 AND properties->>'srd521_id'<>'druidic-focus'`, s.actor)
	s.besets("brown-bear", 5, 20, 1)
	s.exec(`UPDATE npcs SET hp=300 WHERE id=$1`, s.names["Foe"])
	s.exec(`UPDATE player_characters SET hp=60 WHERE id=$1`, s.actor)
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		e.SetHP(s.names["Foe"], 300)
		e.SetHP(s.actor, 60)
		return nil
	})
	s.shifts(animalShapes, 8, game.SceneAnswers{"shape:" + s.actor.String(): {"Brown Bear"}})
	if s.shape("me") != "brown-bear" || s.tempOf("me") != "22" {
		t.Fatalf("a %q with %s", s.shape("me"), s.tempOf("me"))
	}
	s.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_temp_hp,amount}','1') WHERE id=$1`, s.actor)
	s.all(19)
	if s.shape("me") != "brown-bear" || s.tempOf("me") != "0" {
		t.Fatalf("a %q with %s", s.shape("me"), s.tempOf("me"))
	}
	s.step(combat.EncounterStand)
	has(t, s.attacks("multiattack", "Foe", 15, 1, 1), "Bite against Foe: hit")
	s.featureTable.act(srd521.EndAnimalShape, "", uuid.Nil)
	if s.shape("me") != "" || s.encounter().Budget.BonusAction || len(s.storyMagic()) != 0 {
		t.Fatalf("a %q with %+v", s.shape("me"), s.encounter().Budget)
	}
}
