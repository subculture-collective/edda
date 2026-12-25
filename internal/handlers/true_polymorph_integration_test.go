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
)

const (
	truePolymorph = srd521.TruePolymorphSpell
	trueCreature  = truePolymorph + ":" + srd521.TrueCreature
	trueAnimate   = truePolymorph + ":" + srd521.TrueAnimate
	trueObject    = truePolymorph + ":" + srd521.TrueObject
)

// turns answers what True Polymorph does and casts it on a creature. Every d20 shows face.
func (s sceneTable) turns(entry, name string, face int, values game.SceneAnswers) string {
	s.t.Helper()
	s.says(entry, values)
	return s.at(entry, 9, name, face)
}

// says answers what True Polymorph does.
func (s sceneTable) says(entry string, values game.SceneAnswers) {
	s.t.Helper()
	form := s.shown(castIntent(entry, 9)).SceneForm
	if form == nil {
		s.t.Fatalf("%s asks nothing", entry)
	}
	s.must(s.answer(form, values))
}

// comes puts Ash and Bram 20 feet from the caster.
func (s sceneTable) comes() {
	s.t.Helper()
	s.must(s.answer(s.form(companySubject), game.SceneAnswers{"here": {"Ash", "Bram"}, "distance_feet": {"20"}, s.block("Bram"): {"Wight"}}))
}

// made is a creature that the spell made of an object.
func (s sceneTable) made(name string) string {
	s.t.Helper()
	s.names[name] = uuid.MustParse(s.text(`SELECT id::text FROM npcs WHERE campaign_id=$1 AND name=$2 ORDER BY created_at DESC LIMIT 1`, s.campaign, name))
	return name
}

// True Polymorph makes a creature another one of its level or lower (#1639). It keeps its
// Hit Points, its armor doesn't help it (#1640), and once its caster has concentrated for
// the whole hour it stays that way until the spell is dispelled (#1638).
func TestIntegrationTruePolymorphOnACreature(t *testing.T) {
	s := travelTable(t, "wizard", truePolymorph, srd521.DispelMagicLow)
	s.comes()
	s.exec(`UPDATE player_characters SET hp=20 WHERE id=$1`, s.names["Ash"])
	cast := castIntent(trueCreature, 9)
	s.refused(cast, "Say which creature the target becomes.")
	form := s.shown(cast).SceneForm
	if form == nil || !form.Needed || !slices.Contains(form.StatBlocks, "Owl") || slices.Contains(form.StatBlocks, "Tarrasque") || len(form.Fields) != 1 || !form.Fields[0].Player {
		t.Fatalf("%+v", form)
	}
	s.mustRefuse(form, game.SceneAnswers{"what": {"Hill Dwarf"}}, "Hill Dwarf")
	// Bram's Wight has Challenge Rating 3.
	s.says(trueCreature, game.SceneAnswers{"what": {"Mammoth"}})
	p := s.previewIntent(cast)
	has(t, strings.Join(p.Options, " "), "Mammoth: Huge, Challenge Rating 6", "Bram can't become a Mammoth, which has Challenge Rating 6: 3 is the highest for it.")
	if slices.ContainsFunc(p.Targets, func(o game.ActionTarget) bool { return o.ID == s.names["Bram"] }) {
		t.Fatalf("%+v", p.Targets)
	}
	has(t, s.turns(trueCreature, "Ash", 3, game.SceneAnswers{"what": {"Owl"}}), "Ash: becomes an Owl and has 1 Temporary Hit Points")
	if s.formOf("Ash") != "owl" || s.tempOf("Ash") != "1" || s.number(`SELECT hp FROM player_characters WHERE id=$1`, s.names["Ash"]) != 20 {
		t.Fatalf("a %q with %s", s.formOf("Ash"), s.tempOf("Ash"))
	}
	if c := s.concentrationOf(); c == nil || c.Spell != truePolymorph || c.ExpiresAt-c.StartedAt != 3600 || len(s.storyMagic()) != 1 || s.slotsSpent(9) != 1 {
		t.Fatalf("%+v under %+v", c, s.storyMagic())
	}
	s.mustTell("creatures in the shape that True Polymorph gave them: Ash, now an owl, for another 1 hour at most. Each keeps its personality")
	// The next casting is another choice.
	s.refill()
	s.refused(cast, "Say which creature the target becomes.")
	// It doesn't last without the whole hour.
	s.passes(3540)
	s.featureTable.act(srd521.EndConcentration, "", uuid.Nil)
	if s.formOf("Ash") != "" || s.tempOf("Ash") != "0" || len(s.storyMagic()) != 0 {
		t.Fatalf("still a %q under %+v", s.formOf("Ash"), s.storyMagic())
	}
	s.turns(trueCreature, "Ash", 3, game.SceneAnswers{"what": {"Owl"}})
	s.passes(3600)
	if s.formOf("Ash") != "owl" || s.concentrationOf() != nil || len(s.storyMagic()) != 0 {
		t.Fatalf("a %q under %+v", s.formOf("Ash"), s.concentrationOf())
	}
	s.mustTell("Ash, now an owl, until it is dispelled")
	s.passes(48 * 3600)
	if s.formOf("Ash") != "owl" {
		t.Fatalf("a %q", s.formOf("Ash"))
	}
	// Another casting goes on beside it.
	s.refill()
	s.comes()
	has(t, s.turns(trueCreature, "Bram", 1, game.SceneAnswers{"what": {"Frog"}}), "Bram: becomes a Frog and has 1 Temporary Hit Points")
	s.passes(3600)
	if s.formOf("Ash") != "owl" || s.formOf("Bram") != "frog" {
		t.Fatalf("a %q and a %q", s.formOf("Ash"), s.formOf("Bram"))
	}
	s.refill()
	s.comes()
	has(t, s.dispels(9, "Ash", 1), "Ash: ")
	if s.formOf("Ash") != "" || s.formOf("Bram") != "frog" {
		t.Fatalf("a %q and a %q", s.formOf("Ash"), s.formOf("Bram"))
	}
	story := game.NewStoryService(testPool)
	if _, err := story.EndMagic(t.Context(), s.campaign, s.actor, tools.MagicEnd{Spell: "True Polymorph", Which: "Bram", Reason: "a kiss"}); err != nil {
		t.Fatal(err)
	}
	if s.formOf("Bram") != "" {
		t.Fatalf("a %q", s.formOf("Bram"))
	}
}

// An unwilling creature saves, and a success keeps its shape. The caster can turn itself,
// and is that creature with its own Hit Points and none of its armor (#1640).
func TestIntegrationTruePolymorphOnTheCaster(t *testing.T) {
	s := travelTable(t, "wizard", truePolymorph)
	s.near(20, "Bram")
	has(t, s.turns(trueCreature, "Bram", 20, game.SceneAnswers{"what": {"Frog"}}), "Bram: succeeds on its Wisdom save and keeps its shape")
	if s.formOf("Bram") != "" || s.concentrationOf() != nil || len(s.storyMagic()) != 0 || s.slotsSpent(9) != 1 {
		t.Fatalf("a %q under %+v", s.formOf("Bram"), s.storyMagic())
	}
	s.refill()
	own := s.sheet()
	has(t, s.turns(trueCreature, "me", 3, game.SceneAnswers{"what": {"Young White Dragon"}}), "New Wizard: becomes a Young White Dragon and has 123 Temporary Hit Points")
	sheet := s.sheet()
	if sheet.Defenses["armor-class"].Value != 17 || sheet.HP.Value != own.HP.Value || sheet.TemporaryHP != 123 || len(sheet.Spellcasting.Spells) != 0 || sheet.Size != "large" {
		t.Fatalf("%+v", sheet)
	}
	s.refused(castIntent(trueCreature, 9), "You are a Young White Dragon: you can't speak or cast spells until True Polymorph ends.")
	s.featureTable.act(srd521.EndConcentration, "", uuid.Nil)
	if after := s.sheet(); after.Defenses["armor-class"].Value != own.Defenses["armor-class"].Value || after.TemporaryHP != 0 || len(after.Spellcasting.Spells) != len(own.Spellcasting.Spells) {
		t.Fatalf("%+v", after)
	}
}

// True Polymorph brings an object to life as a creature no larger than itself, of
// Challenge Rating 9 or lower (#1641). It obeys for an hour, and stays a creature until the
// spell is dispelled.
func TestIntegrationTruePolymorphOnAnObject(t *testing.T) {
	s := travelTable(t, "wizard", truePolymorph, srd521.DispelMagicLow)
	s.near(20, "Bram")
	cast := castIntent(trueAnimate, 9)
	s.refused(cast, "Name the object and the creature it becomes, and ask the storyteller what the object is.")
	form := s.shown(cast).SceneForm
	if form == nil || !form.Needed || !slices.Contains(form.StatBlocks, "Owl") || slices.Contains(form.StatBlocks, "Tarrasque") || len(form.Fields) != 4 {
		t.Fatalf("%+v", form)
	}
	be := func(what, is, feet string) game.SceneAnswers {
		return game.SceneAnswers{"thing": {"a glass bottle"}, "what": {what}, "is": {is}, "feet": {feet}}
	}
	s.mustRefuse(form, be("Purple Worm", "gargantuan", "5"), "Purple Worm has Challenge Rating 15, and an object can become a creature of 9 at most.")
	s.says(trueAnimate, be("Goblin Warrior", "tiny", "5"))
	s.refused(cast, "The storyteller says that can't be done: Goblin Warrior is larger than the object: a Tiny object can become a Tiny creature at most.")
	s.says(trueAnimate, game.SceneAnswers{"thing": {"a glass bottle"}, "what": {"Owl"}, "is": {"held"}})
	s.refused(cast, "The storyteller says that can't be done: Somebody is wearing or carrying it.")
	has(t, s.turns(trueAnimate, "me", 3, be("Owl", "tiny", "15")), "Owl (glass bottle): comes to life 15 feet from you with AC 11 and 1 Hit Points")
	owl := s.made("Owl (glass bottle)")
	if s.hp(s.names[owl]) != 1 || s.concentrationOf() == nil || len(s.storyMagic()) != 1 {
		t.Fatalf("%d Hit Points under %+v", s.hp(s.names[owl]), s.storyMagic())
	}
	s.mustTell("Owl (glass bottle), once a glass bottle, for another 1 hour at most")
	s.mustTell("creatures it made of objects, which obey it and fight on its side: Owl (glass bottle)")
	s.passes(3600)
	s.mustTell("Owl (glass bottle), once a glass bottle, until it is dispelled")
	if strings.Contains(s.tells(), "which obey it") {
		t.Fatal(s.tells())
	}
	if s.hp(s.names[owl]) != 1 || s.concentrationOf() != nil {
		t.Fatalf("%d Hit Points under %+v", s.hp(s.names[owl]), s.concentrationOf())
	}
	s.refill()
	s.near(20, "Bram", owl)
	has(t, s.dispels(9, owl, 1), owl+": ")
	if s.number(`SELECT count(*) FROM npcs WHERE id=$1 AND alive`, s.names[owl]) != 0 {
		t.Fatal("still a creature")
	}
	// Losing Concentration within the hour makes it the object again too.
	s.refill()
	s.turns(trueAnimate, "me", 3, be("Owl", "tiny", "15"))
	owl = s.made(owl)
	s.featureTable.act(srd521.EndConcentration, "", uuid.Nil)
	if s.number(`SELECT count(*) FROM npcs WHERE id=$1 AND alive`, s.names[owl]) != 0 {
		t.Fatal("still a creature")
	}
}

// True Polymorph makes an object no larger than itself of a creature, with everything it
// wears and carries (#1642). Nothing but Dispel Magic can target it then.
func TestIntegrationTruePolymorphIntoAnObject(t *testing.T) {
	s := travelTable(t, "wizard", truePolymorph, srd521.DispelMagicLow, srd521.FireBoltSpell, polymorph)
	s.comes()
	cast := castIntent(trueObject, 9)
	s.refused(cast, "Say which object the target becomes, and ask the storyteller which Armor Class and Hit Points it has.")
	form := s.shown(cast).SceneForm
	if form == nil || !form.Needed || len(form.Fields) != 6 {
		t.Fatalf("%+v", form)
	}
	if size := form.Fields[1]; size.ID != "size" || len(size.Options) != 3 {
		t.Fatalf("%+v", size)
	}
	bottle := game.SceneAnswers{"thing": {"a glass bottle"}, "size": {"tiny"}, "possible": {"yes"}, "ac": {"13"}, "hp": {"2"}}
	s.must(s.answer(form, game.SceneAnswers{"thing": {"a magic sword"}, "size": {"small"}, "possible": {"no"}, "why": {"The object must be nonmagical"}}))
	s.refused(cast, "The storyteller says that can't be done: The object must be nonmagical.")
	s.says(trueObject, bottle)
	p := s.previewIntent(cast)
	if len(p.Targets) != 1 || p.Targets[0].ID != s.names["Bram"] {
		t.Fatalf("%+v", p.Targets)
	}
	has(t, strings.Join(p.Options, " "), "Edda can't play a character as an object")
	has(t, s.turns(trueObject, "Bram", 1, bottle), "Bram: becomes a glass bottle (Tiny, AC 13, 2 Hit Points), with everything it wears and carries")
	s.mustTell("creatures that True Polymorph made objects of: Bram, now a glass bottle (Tiny, AC 13, 2 Hit Points), for another 1 hour at most")
	s.refill()
	p = s.previewIntent(castIntent(polymorph+":frog", 4))
	if slices.ContainsFunc(p.Targets, func(o game.ActionTarget) bool { return o.ID == s.names["Bram"] }) {
		t.Fatalf("%+v", p.Targets)
	}
	s.passes(3600)
	s.mustTell("Bram, now a glass bottle (Tiny, AC 13, 2 Hit Points), until it is dispelled")
	s.refill()
	has(t, s.dispels(9, "Bram (a glass bottle)", 1), "Bram (a glass bottle): ")
	if s.text(`SELECT COALESCE(properties->>'srd521_polymorph','none') FROM npcs WHERE id=$1`, s.names["Bram"]) != "none" {
		t.Fatal("still an object")
	}
}

// In a fight the target fights as the creature it is, a creature made of an object obeys
// its caster right after the caster's turn, and an object takes no part.
func TestIntegrationTruePolymorphInAFight(t *testing.T) {
	s := shapeTable(t, "brown-bear", 30, truePolymorph)
	s.refused(castIntent(trueObject, 9), "Say which object the target becomes")
	has(t, s.turns(trueCreature, "Foe", 1, game.SceneAnswers{"what": {"Giant Toad"}}), "Foe: becomes a Giant Toad and has 39 Temporary Hit Points")
	if s.shape("Foe") != "giant-toad" || s.concentrationOf() == nil {
		t.Fatalf("a %q", s.shape("Foe"))
	}
	s.misses()
	s.refill()
	// A new casting ends the earlier one before its target saves.
	owl := "Owl (glass bottle)"
	has(t, s.turns(trueAnimate, "me", 3, game.SceneAnswers{"thing": {"glass bottle"}, "what": {"Owl"}, "is": {"tiny"}, "feet": {"10"}}), owl+": comes to life")
	if s.shape("Foe") != "" || !s.encounter().IsAlly(s.names[s.made(owl)]) {
		t.Fatalf("a %q beside %+v", s.shape("Foe"), s.encounter().Actors)
	}
	order := game.ActionIntent{Kind: combat.EncounterCommandUndead, EntryID: truePolymorph + ":attack"}
	has(t, s.featureTable.act(order.Kind, order.EntryID, uuid.Nil).Narrative, "Owl (glass bottle)")
	s.misses()
	if s.actor2(s.names[owl]).Speed != 60 || s.hp(s.names[owl]) != 1 {
		t.Fatalf("%+v", s.actor2(s.names[owl]))
	}
	s.refill()
	bottle := game.SceneAnswers{"thing": {"glass bottle"}, "size": {"tiny"}, "possible": {"yes"}, "ac": {"13"}, "hp": {"2"}}
	has(t, s.turns(trueObject, "Foe", 1, bottle), "Foe: becomes a glass bottle (Tiny, AC 13, 2 Hit Points)")
	if a := s.actor2(s.names[owl]); a.HP != 0 || s.number(`SELECT count(*) FROM npcs WHERE id=$1 AND alive`, s.names[owl]) != 0 {
		t.Fatalf("%+v", a)
	}
	if !s.encounter().Away(s.names["Foe"]) {
		t.Fatalf("%+v", s.actor2(s.names["Foe"]))
	}
	s.refused(castIntent(srd521.FireBoltSpell, 0), "")
	has(t, s.featureTable.act(srd521.EndConcentration, "", uuid.Nil).Narrative, "True Polymorph on Foe ends: it is no longer a glass bottle.")
	if s.encounter().Away(s.names["Foe"]) || s.encounter().Status != "active" {
		t.Fatalf("%+v", s.encounter())
	}
	s.misses()
	s.refill()
	s.turns(trueObject, "Foe", 1, bottle)
	has(t, s.featureTable.act(combat.EncounterStandDown, "", uuid.Nil).Narrative, "Nobody left standing fights you. The fight is over.")
	if s.hp(s.names["Foe"]) == 0 || s.concentrationOf() == nil {
		t.Fatalf("%d Hit Points", s.hp(s.names["Foe"]))
	}
	s.mustTell("Foe, now a glass bottle")
}

// A casting that takes longer than an action breaks the caster's Concentration when it
// begins. No shape or Wall of Stone stays for good because its time ran out during one.
func TestIntegrationLongCastingBreaksConcentrationFirst(t *testing.T) {
	s := travelTable(t, "wizard", truePolymorph, srd521.WallOfStoneSpell, srd521.TinyHutSpell)
	hut := srd521.TinyHutSpell + ":" + srd521.CohortRitual
	s.comes()
	s.turns(trueCreature, "Ash", 3, game.SceneAnswers{"what": {"Owl"}})
	s.passes(3500)
	has(t, s.at(hut, 0, "me", 3), "True Polymorph on Ash ends: it is no longer an Owl.")
	if s.formOf("Ash") != "" || !slices.Equal(s.lasting(), []string{srd521.TinyHutSpell}) {
		t.Fatalf("a %q under %v", s.formOf("Ash"), s.lasting())
	}
	s.wall(srd521.WallOfStoneSpell+":"+srd521.StoneThin, 5, game.SceneAnswers{"who": {"Bram"}, "around": {"between"}})
	s.at(hut, 0, "me", 3)
	if !slices.Equal(s.lasting(), []string{srd521.TinyHutSpell}) {
		t.Fatalf("standing: %v", s.lasting())
	}
	// One that has lasted its hour is out of the caster's hands.
	s.refill()
	s.comes()
	s.turns(trueCreature, "Ash", 3, game.SceneAnswers{"what": {"Owl"}})
	s.passes(3600)
	s.at(hut, 0, "me", 3)
	if s.formOf("Ash") != "owl" {
		t.Fatalf("a %q", s.formOf("Ash"))
	}
}
