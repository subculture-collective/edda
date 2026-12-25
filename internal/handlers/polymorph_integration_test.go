//go:build integration

package handlers_test

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	polymorph  = srd521.PolymorphSpell
	formAttack = srd521.FormAttackPrefix
)

// shapeTable is a level 20 Wizard with a free hand in a fight with a creature.
func shapeTable(t *testing.T, slug string, feet int, spells ...string) sceneTable {
	t.Helper()
	s := handTable(t, slug, feet, append(spells, polymorph)...)
	s.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1 AND name='Spellbook'`, s.actor)
	// Its Boon of Fate would answer every hit.
	s.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,fate_spent}','true') WHERE id=$1`, s.actor)
	s.exec(`UPDATE player_characters SET hp=60 WHERE id=$1`, s.actor)
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.SetHP(s.actor, 60); return nil })
	return s
}

// becomes turns a creature into a Beast.
func (s sceneTable) becomes(form, name string, faces ...int) string {
	s.t.Helper()
	return s.takesHold(castIntent(polymorph+":"+form, 4), name, faces...)
}

// attacks takes an action of the caster's own Beast shape.
func (s sceneTable) attacks(action string, target string, faces ...int) string {
	s.t.Helper()
	return s.featureTable.act(combat.EncounterWildShape, formAttack+action, s.names[target], faces...).Narrative
}

// shape is the Beast that a creature of the fight is, or "".
func (s sceneTable) shape(name string) string {
	s.t.Helper()
	if shape := s.encounter().ShapeOf(s.names[name]); shape != nil {
		return shape.Form
	}
	return ""
}

// turn ends the caster's turn with these dice for what follows.
func (s sceneTable) turn(faces ...int) string {
	s.t.Helper()
	return s.ends(faces...)
}

// Polymorph turns a creature that fails its Wisdom save into a Beast of its Challenge
// Rating or lower (#698). It fights as the Beast, and takes its own shape again when the
// Beast's Hit Points are gone (#724, #725).
func TestIntegrationPolymorphTurnsAFoe(t *testing.T) {
	s := shapeTable(t, "brown-bear", 30, srd521.FireBoltSpell)
	p := s.previewIntent(castIntent(polymorph+":mammoth", 4))
	has(t, strings.Join(p.Options, " "), "Mammoth: Huge, Challenge Rating 6, Armor Class 13, 126 Hit Points, Speed 50 feet.", "Foe can't become a Mammoth, which has Challenge Rating 6: 1 is the highest for it.")
	if len(p.Targets) != 1 || p.Targets[0].ID != s.actor {
		t.Fatalf("targets %+v", p.Targets)
	}
	has(t, s.becomes("dire-wolf", "Foe", 20), "Foe: succeeds on its Wisdom save and keeps its shape")
	if s.concentrationOf() != nil || s.shape("Foe") != "" || s.slotsSpent(4) != 1 {
		t.Fatalf("a %q with %+v", s.shape("Foe"), s.concentrationOf())
	}
	s.misses()
	has(t, s.becomes("dire-wolf", "Foe", 1), "Foe: becomes a Dire Wolf and has 22 Temporary Hit Points, until the spell ends or it has none left")
	if c := s.concentrationOf(); c == nil || c.ExpiresAt-c.StartedAt != 3600 || s.shape("Foe") != "dire-wolf" || s.actor2(s.names["Foe"]).Speed != 50 {
		t.Fatalf("%+v under %+v", s.actor2(s.names["Foe"]), c)
	}
	told := s.confirm(s.request(s.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), 19).Narrative
	has(t, told, "Bite: hit (d20 19 + 5 = 24), 13 piercing damage. New Wizard has the Prone condition.")
	if strings.Contains(told, "Claw") || !s.actor2(s.actor).IsProne() {
		t.Fatal(told)
	}
	s.step(combat.EncounterStand)
	hp := s.hp(s.names["Foe"])
	r := s.roll(s.request(s.previewIntent(castIntent(srd521.FireBoltSpell, 0)), s.names["Foe"]), 15, 15, 10, 9, 8, 7)
	has(t, r.Narrative, "takes 37 fire damage", "The Polymorph on Foe ends: it is no longer a Dire Wolf.")
	if s.hp(s.names["Foe"]) != hp-15 || s.concentrationOf() != nil || s.shape("Foe") != "" {
		t.Fatalf("%d of %d Hit Points: %s", s.hp(s.names["Foe"]), hp, r.Narrative)
	}
	has(t, s.misses(), "Bite: miss (d20 1 + 5 = 6)", "Claw: miss")
}

// step takes a move of the caster's.
func (s sceneTable) step(kind string) string {
	s.t.Helper()
	return s.featureTable.act(kind, "", uuid.Nil).Narrative
}

// A Beast's attacks do what its stat block says, and only for as long as the creature is
// that Beast (#724). A hit that ends the caster's Concentration ends the rest of them.
func TestIntegrationPolymorphedFoeUsesTheBeastsAttacks(t *testing.T) {
	s := shapeTable(t, "wight", 5)
	s.becomes("giant-scorpion", "Foe", 1)
	// Claw, damage and a Concentration save that fails.
	has(t, s.turn(15, 1, 1), "Claw: hit (d20 15 + 5 = 20), 4 bludgeoning damage. Concentration lost after damage.", "The Polymorph on Foe ends")
	if s.shape("Foe") != "" || s.concentrationOf() != nil || s.actor2(s.actor).Has(srd521.ConditionGrappled) {
		t.Fatalf("still a %q", s.shape("Foe"))
	}
	s.becomes("giant-scorpion", "Foe", 1)
	has(t, s.confirm(s.request(s.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), 15).Narrative,
		"Claw: hit (d20 15 + 5 = 20), 9 bludgeoning damage. New Wizard is Grappled (escape DC 13).", "It still holds New Wizard.", "Sting: hit (d20 15 + 5 = 20), 31 damage total (11 piercing + 20 poison rolled).")
	if !s.actor2(s.actor).Has(srd521.ConditionGrappled) || s.encounter().Budget.Movement != 0 {
		t.Fatalf("%+v", s.actor2(s.actor))
	}
	has(t, s.featureTable.act(srd521.EndConcentration, "", uuid.Nil).Narrative, "The Polymorph on Foe ends: it is no longer a Giant Scorpion.")
	if s.actor2(s.actor).Has(srd521.ConditionGrappled) || s.shape("Foe") != "" {
		t.Fatalf("%+v", s.actor2(s.actor))
	}
}

// The caster can turn itself into a Beast of its level or lower: it has the Beast's
// numbers and actions and nothing of its own but its Hit Points (#724).
func TestIntegrationPolymorphOnTheCaster(t *testing.T) {
	s := shapeTable(t, "brown-bear", 15, srd521.FireBoltSpell)
	s.exec(`UPDATE npcs SET hp=200 WHERE id=$1`, s.names["Foe"])
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.SetHP(s.names["Foe"], 200); return nil })
	own := s.sheet()
	has(t, s.becomes("tyrannosaurus-rex", "New Wizard (self)"), "New Wizard: becomes a Tyrannosaurus Rex and has 136 Temporary Hit Points")
	sheet := s.sheet()
	if sheet.Defenses["armor-class"].Value != 13 || sheet.Speed.Value != 50 || sheet.Size != "huge" || sheet.HP.Value != own.HP.Value || sheet.TemporaryHP != 136 || len(sheet.Spellcasting.Spells) != 0 || sheet.Abilities["intelligence"].Score != 2 {
		t.Fatalf("%+v", sheet)
	}
	bite := game.ActionIntent{Kind: combat.EncounterWildShape, EntryID: formAttack + "multiattack"}
	s.refused(castIntent(srd521.FireBoltSpell, 0), "You are a Tyrannosaurus Rex: you can't speak or cast spells")
	s.refused(game.ActionIntent{Kind: srd521.MartialAttack}, "your gear and your own abilities wait")
	s.refused(game.ActionIntent{Kind: srd521.LongRest}, "Wait for your own shape first")
	s.refused(game.ActionIntent{Kind: srd521.TempHPChoice}, "")
	s.refused(bite, "action")
	s.misses()
	has(t, strings.Join(s.previewIntent(bite).Options, " "), "Multiattack: 2 attacks.", "Tail. Melee Attack Roll: +10, reach 15 ft.")
	has(t, s.attacks("multiattack", "Foe", 10, 1, 1, 1, 1, 10, 9, 1, 1, 1, 1),
		"Tyrannosaurus Rex Tail against Foe: hit (total 20), 11 bludgeoning damage. Foe has the Prone condition.", "Foe is Grappled (escape DC 17), and Restrained while it is held.")
	foe := s.actor2(s.names["Foe"])
	if !foe.Has(srd521.ConditionRestrained) || foe.HP != 178 {
		t.Fatalf("%+v", foe)
	}
	// Its Tail can't strike what its Bite holds.
	s.misses()
	has(t, s.attacks("multiattack", "Foe", 10, 9, 1, 1, 1, 1), "Tail: it can't target the creature that its Bite holds.", "It still holds Foe.")
	// The Temporary Hit Points go first, and the shape with the last of them.
	s.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_temp_hp,amount}','5') WHERE id=$1`, s.actor)
	has(t, s.confirm(s.request(s.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), 19).Narrative, "The Polymorph on New Wizard ends: it is no longer a Tyrannosaurus Rex.")
	sheet = s.sheet()
	if sheet.TemporaryHP != 0 || sheet.Size != "medium" || sheet.HP.Value >= own.HP.Value || len(sheet.Spellcasting.Spells) == 0 || s.shape("me") != "" {
		t.Fatalf("%+v", sheet)
	}
	if s.concentrationOf() != nil || s.actor2(s.names["Foe"]).Has(srd521.ConditionGrappled) || s.actor2(s.names["Foe"]).Has(srd521.ConditionRestrained) {
		t.Fatalf("%+v still holds %+v", s.concentrationOf(), s.actor2(s.names["Foe"]))
	}
	// A new cast in the shape's place is one of its own spells again.
	if !s.previewIntent(castIntent(srd521.FireBoltSpell, 0)).Available {
		t.Fatalf("%+v", s.previewIntent(castIntent(srd521.FireBoltSpell, 0)))
	}
}

// A Beast attacks with a straight run, strikes at a creature that leaves its reach and
// spares one it means to take alive.
func TestIntegrationPolymorphedCharacterFights(t *testing.T) {
	s := shapeTable(t, "skeleton", 30)
	s.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, s.names["Foe"])
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		e.SetHP(s.names["Foe"], 100)
		return nil
	})
	s.becomes("elk", "New Wizard (self)")
	s.misses()
	s.refused(game.ActionIntent{Kind: combat.EncounterWildShape, EntryID: formAttack + "ram"}, "reach")
	s.steps(combat.EncounterApproach, s.feet("Foe")/5-1)
	// Bludgeoning damage counts twice against a skeleton.
	has(t, s.attacks("ram", "Foe", 15, 2, 2), "Elk Ram against Foe: hit (total 20), 14 bludgeoning damage. Its charge adds 2. Foe has the Prone condition.")
	// It strikes when the skeleton steps away for its sword.
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		weapon := *e.Wields(s.names["Foe"])
		weapon.Feet = 20
		e.Wrest(s.names["Foe"], weapon)
		return nil
	})
	s.misses()
	if trigger := s.encounter().Reaction.Pending; trigger == nil || trigger.Form != formAttack+"ram" || trigger.WeaponID != uuid.Nil {
		t.Fatalf("no Opportunity Attack: %+v", trigger)
	}
	s.refused(game.ActionIntent{Kind: combat.EncounterReact, EntryID: formAttack + "bite"}, "Choose one of your form's melee attacks.")
	s.exec(`UPDATE npcs SET hp=1 WHERE id=$1`, s.names["Foe"])
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.SetHP(s.names["Foe"], 1); return nil })
	has(t, s.featureTable.act(combat.EncounterReact, formAttack+"ram+"+srd521.KnockOutOption, s.names["Foe"], 15, 1).Narrative,
		"Elk Ram against Foe: hit (total 20), 8 bludgeoning damage. Knock out: Foe is Unconscious instead of dying", "encounter completed")
	// The shape outlasts the fight, and its owner can end it.
	if s.sheet().Size != "large" {
		t.Fatalf("%+v", s.sheet())
	}
	s.featureTable.act(srd521.EndConcentration, "", uuid.Nil)
	if sheet := s.sheet(); sheet.Size != "medium" || sheet.TemporaryHP != 0 {
		t.Fatalf("%+v", sheet)
	}
}

// A snake squeezes a creature that fails its Strength saving throw.
func TestIntegrationPolymorphConstricts(t *testing.T) {
	s := shapeTable(t, "bandit", 5)
	s.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, s.names["Foe"])
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.SetHP(s.names["Foe"], 100); return nil })
	s.becomes("giant-constrictor-snake", "New Wizard (self)")
	s.misses()
	has(t, s.attacks("multiattack", "Foe", 1, 1, 1, 1), "Bite against Foe: miss (total 7).", "Constrict: Foe fails its Strength saving throw against DC 14 and takes 6 bludgeoning damage. Foe is Grappled (escape DC 14).")
	if foe := s.actor2(s.names["Foe"]); foe.HP != 94 || !foe.Has(srd521.ConditionGrappled) {
		t.Fatalf("%+v", foe)
	}
	// Its coils let go when the caster has its own shape again.
	s.featureTable.act(srd521.EndConcentration, "", uuid.Nil)
	if s.actor2(s.names["Foe"]).Has(srd521.ConditionGrappled) || s.shape("me") != "" {
		t.Fatalf("%+v", s.actor2(s.names["Foe"]))
	}
	// A character flies if its Beast can.
	s.misses()
	s.becomes("pteranodon", "New Wizard (self)")
	if me := s.actor2(s.actor); me.Speed != 60 || me.WalkBeforeFlight != 10 {
		t.Fatalf("%+v", me)
	}
}

// Outside a fight the shape waits with the creature: the storyteller is told, Dispel
// Magic and an hour end it, and a fight that begins finds the Beast (#724, #725).
func TestIntegrationPolymorphInTheStory(t *testing.T) {
	s := travelTable(t, "wizard", polymorph, srd521.DispelMagicLow)
	s.meets("Guard")
	s.near(10, "Guard")
	has(t, s.becomes("ape", "Guard", 1), "Guard: becomes an Ape and has 19 Temporary Hit Points, until the spell ends or it has none left")
	if c := s.sheet().Concentration; c == nil || c.Spell != polymorph || c.Choice != "ape" {
		t.Fatalf("%+v", c)
	}
	s.mustTell("creatures that Polymorph has turned into beasts: Guard, now an ape, for another 1 hour at most. Each keeps its personality")
	has(t, s.dispels(4, "Guard", 1), "Guard: 1 spell effects ended on this target")
	if got := s.text(`SELECT COALESCE(properties->>'srd521_polymorph','') FROM npcs WHERE id=$1`, s.names["Guard"]); got != "" || s.sheet().Concentration != nil {
		t.Fatalf("still %s", got)
	}
	s.becomes("ape", "Guard", 1)
	told := s.against(5, map[string]string{"Guard": "wight"})
	has(t, told, "Fist: ")
	if s.shape("Guard") != "ape" || s.actor2(s.names["Guard"]).HP != s.hp(s.names["Guard"]) {
		t.Fatalf("%s: %+v", told, s.actor2(s.names["Guard"]))
	}
}

// The caster can turn itself or a willing companion, and can neither rest, travel nor
// use its things until it has its own shape again.
func TestIntegrationPolymorphLastsAnHour(t *testing.T) {
	s := travelTable(t, "wizard", polymorph)
	s.meets("Guard")
	s.must(s.answer(s.form(companySubject), game.SceneAnswers{"here": {"Ash", "Guard"}, "distance_feet": {"10"}, s.block("Guard"): {"Wight"}}))
	form := func(name string) string {
		return s.text(`SELECT COALESCE(stats#>>'{srd521,polymorph,form}','') FROM player_characters WHERE id=$1`, s.names[name])
	}
	has(t, s.becomes("owl", "Ash (your character)"), "becomes an Owl and has 1 Temporary Hit Points")
	if form("Ash") != "owl" {
		t.Fatalf("Ash is a %q", form("Ash"))
	}
	s.passes(3600)
	if form("Ash") != "" || s.sheet().Concentration != nil {
		t.Fatalf("Ash is still a %q", form("Ash"))
	}
	// A new cast ends the caster's earlier one.
	s.becomes("owl", "Ash (your character)")
	s.becomes("owl", "New Wizard (self)")
	if form("Ash") != "" || form("me") != "owl" {
		t.Fatalf("Ash is a %q and the caster a %q", form("Ash"), form("me"))
	}
	s.mustTell("is an owl (Polymorph, for another 1 hour at most): it keeps its personality")
	s.refused(game.ActionIntent{Kind: srd521.ShortRest}, "You are an Owl until the Polymorph ends, within the hour. Wait for your own shape first.")
	s.refused(game.ActionIntent{Kind: srd521.LongRest}, "Wait for your own shape first.")
	s.refused(game.ActionIntent{Kind: srd521.TravelHour}, "Wait for your own shape first.")
	s.passes(3540)
	if s.sheet().TemporaryHP == 0 {
		t.Fatal("over too soon")
	}
	s.passes(60)
	if sheet := s.sheet(); sheet.TemporaryHP != 0 || sheet.Concentration != nil || sheet.Size != "medium" {
		t.Fatalf("%+v", sheet)
	}
}
