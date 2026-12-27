//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// druidOf is a level 20 Druid with a companion and a guard, who knows these Beasts.
func druidOf(t *testing.T, forms ...string) sceneTable {
	t.Helper()
	s := travelTable(t, "druid")
	s.spend(map[string]any{"known_forms": forms, "fate_spent": true})
	s.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, s.actor)
	return s
}

func wild(entry string) game.ActionIntent {
	return game.ActionIntent{Kind: combat.EncounterWildShape, EntryID: entry}
}

// wildShapes puts the Druid in a form with its use of Wild Shape.
func (s sceneTable) wildShapes(form string) string {
	s.t.Helper()
	return s.featureTable.act(combat.EncounterWildShape, form, uuid.Nil).Narrative
}

// Outside a fight a Druid takes a form with no Bonus Action to count. Its checks use the
// Beast's scores and skills, the storyteller knows what it is, and it leaves the form or
// loses it when its hours are over (#636, #644).
func TestIntegrationWildShapeOutsideAFight(t *testing.T) {
	s := druidOf(t, "cat", "giant-badger")
	own := s.sheet()
	p := s.previewIntent(wild("cat"))
	if !p.Available || len(p.Costs) != 1 || p.Costs[0].ResourceID != srd521.FeatureWildShape {
		t.Fatalf("preview: %+v", p)
	}
	has(t, strings.Join(p.Options, " "), "become a Cat for 10 hours", "Cat: Tiny, Challenge Rating 0, Armor Class 12", "Your equipment merges into the form")
	s.refused(wild("rat"), "You don't know that Beast form")
	s.refused(wild(srd521.WildShapeEndEntry), "not in a Wild Shape form")
	has(t, s.wildShapes("cat"), "Cat")
	sheet := s.sheet()
	if sheet.Size != "tiny" || sheet.Defenses["armor-class"].Value != 12 || sheet.WalkingSpeed() != 40 || sheet.ClimbSpeed != 40 || sheet.Abilities["strength"].Score != 3 || sheet.HP.Value != own.HP.Value || sheet.TemporaryHP != 20 {
		t.Fatalf("%s, Armor Class %d, Speeds %d and %d, Strength %d, %d Hit Points and %d temporary ones", sheet.Size, sheet.Defenses["armor-class"].Value, sheet.WalkingSpeed(), sheet.ClimbSpeed, sheet.Abilities["strength"].Score, sheet.HP.Value, sheet.TemporaryHP)
	}
	stealth := s.previewIntent(game.ActionIntent{Kind: srd521.AbilityCheck, Skill: "stealth"})
	if !stealth.Available || stealth.Modifier == nil || stealth.Modifier.Value != 4 {
		t.Fatalf("stealth: %+v", stealth)
	}
	s.mustTell("is in the shape of a Cat (Wild Shape, 10 hours left): a tiny Beast that walks 40 feet a turn and climbs 40")
	// Another form takes another use.
	s.wildShapes("giant-badger")
	if sheet := s.sheet(); sheet.Size != "medium" || !slices.ContainsFunc(sheet.Resistances, func(r srd521.ResistanceSource) bool { return r.DamageType == "poison" }) || s.ledger().WildShapeSpent != 2 {
		t.Fatalf("%+v", sheet)
	}
	s.featureTable.act(combat.EncounterWildShape, srd521.WildShapeEndEntry, uuid.Nil)
	if sheet := s.sheet(); s.ledger().WildShape != nil || sheet.Size != own.Size || sheet.Abilities["strength"].Score != own.Abilities["strength"].Score {
		t.Fatalf("%+v", sheet)
	}
	s.wildShapes("cat")
	s.passes(9 * 3600)
	s.mustTell("Wild Shape, 1 hour left")
	s.passes(3600)
	if s.ledger().WildShape != nil || s.sheet().Size != own.Size || strings.Contains(s.tells(), "Wild Shape") {
		t.Fatalf("still a cat: %s", s.tells())
	}
}

// A fight finds the Druid as the Beast it is: its Initiative, size, Speeds and attacks.
// Allies help a pack hunter, and it strikes at a creature that leaves its reach.
func TestIntegrationWildShapeInAFight(t *testing.T) {
	s := druidOf(t, "dire-wolf", "owl", "pteranodon")
	s.wildShapes("dire-wolf")
	told := s.against(5, map[string]string{"Bram": "skeleton"})
	bram := s.names["Bram"]
	s.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, bram)
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.SetHP(bram, 100); return nil })
	me := s.actor2(s.actor)
	if me.Shape == nil || me.Shape.Form != "dire-wolf" || !me.Shape.Wild || me.Speed != 50 {
		t.Fatalf("%s: %+v", told, me)
	}
	bite := s.previewIntent(wild(formAttack + "bite"))
	has(t, strings.Join(bite.Options, " "), "Bite. Melee Attack Roll: +5")
	has(t, s.attacks("bite", "Bram", 15, 1), "Dire Wolf Bite against Bram: hit (total 20)", "Bram has the Prone condition.")
	// Exhaustion takes from the wolf's attack roll as from any other.
	s.misses()
	s.exec(`UPDATE player_characters SET stats=stats||'{"srd521_exhaustion":{"levels":[{"id":"heat","source":"srd-5.2.1:content/test/heat"}]}}' WHERE id=$1`, s.actor)
	has(t, strings.Join(s.previewIntent(wild(formAttack+"bite")).Options, " "), "Exhaustion level 1: -2 from each attack roll.")
	has(t, s.attacks("bite", "Bram", 15, 1), "Dire Wolf Bite against Bram: hit (total 18)")
	s.exec(`UPDATE player_characters SET stats=stats-'srd521_exhaustion' WHERE id=$1`, s.actor)
	// The skeleton steps away for its sword, and the wolf bites at it.
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		weapon := *e.Wields(bram)
		weapon.Feet = 20
		e.Wrest(bram, weapon)
		return nil
	})
	s.misses()
	if trigger := s.encounter().Reaction.Pending; trigger == nil || trigger.Form != formAttack+"bite" {
		t.Fatalf("no Opportunity Attack: %+v", trigger)
	}
	has(t, s.featureTable.act(combat.EncounterReact, formAttack+"bite", bram, 15, 1, 1, 1).Narrative, "Dire Wolf Bite against Bram: hit (total 20)")
	// An owl flies past a skeleton without an answer.
	s.wildShapes("owl")
	if me := s.actor2(s.actor); me.Shape.Form != "owl" || me.Speed != 60 || me.Size != "tiny" || s.sheet().Size != "tiny" {
		t.Fatalf("%+v", me)
	}
	// Its hours can run out in the middle of the fight.
	s.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,wild_shape,until}',to_jsonb($2::int)) WHERE id=$1`, s.actor, s.clock()+6)
	has(t, s.misses(), "Your Wild Shape has run out: you are no longer an Owl.")
	if me := s.actor2(s.actor); me.Shape != nil || me.Size == "tiny" || me.Speed == 60 || s.ledger().WildShape != nil {
		t.Fatalf("%+v", me)
	}
}

// The storyteller says which of the Druid's magic items a Beast can wear. Those go on
// working in the form, and the rest merges (#647).
func TestIntegrationWildShapeWearsWhatTheStorytellerAllows(t *testing.T) {
	s := druidOf(t, "cat", "dire-wolf")
	offers := func(entry string) bool {
		return slices.ContainsFunc(s.sheet().ClassActions, func(a srd521.ClassAction) bool {
			return a.Kind == combat.EncounterWildShape && a.EntryID == entry
		})
	}
	if s.refused(wild("cat:wear"), "You wear no magic item"); offers("cat:wear") {
		t.Fatal("offered with nothing to wear")
	}
	ring := s.ring(srd521.RingOfProtectionID)
	cloak := s.magic("Cloak", "misc", "uncommon", boughtMagic(srd521.CloakOfProtectionID, "standard", ""))
	s.featureTable.act(srd521.EquipmentEquip, cloak.String(), uuid.Nil)
	s.featureTable.act(srd521.ItemAttune, cloak.String(), uuid.Nil)
	own := s.sheet()

	p := s.offered(wild("cat:wear"))
	if !offers("cat:wear") || p.Available || p.SceneForm == nil || !p.SceneForm.Needed || len(p.SceneForm.Fields) != 1 || len(p.SceneForm.Fields[0].Options) != 2 {
		t.Fatalf("%+v", p)
	}
	has(t, p.Reason, "which of your magic items a Cat can wear")
	has(t, p.SceneForm.Help, "A Cat is a tiny Beast.")
	s.must(s.answer(p.SceneForm, game.SceneAnswers{"worn": {}}))
	s.refused(wild("cat:wear"), "Nothing you wear fits a Cat")
	s.must(s.answer(s.form(p.SceneForm.SceneSubject), game.SceneAnswers{"worn": {ring.String()}}))
	// The ruling is about the cat, not the wolf.
	s.refused(wild("dire-wolf:wear"), "which of your magic items a Dire Wolf can wear")

	p = s.offered(wild("cat:wear"))
	if !p.Available {
		t.Fatal(p.Reason)
	}
	has(t, strings.Join(p.Options, " "), "The form wears your Ring of Protection, with all its effects. The rest of your equipment merges")
	has(t, s.wildShapes("cat:wear"), "The form wears your Ring of Protection, and the rest of your equipment merges into it.")
	if ac := s.sheet().Defenses["armor-class"].Value; ac != 13 {
		t.Fatalf("Armor Class %d", ac)
	}
	s.mustTell("it still wears Ring of Protection, while the rest of its gear is out of use")
	// A fight has the same Armor Class: a total of 12 misses.
	s.against(5, map[string]string{"Bram": "skeleton"})
	s.sturdy("Bram")
	has(t, s.round(7), "Shortsword: miss (d20 7 + 5 = 12)")
	has(t, s.round(8), "Shortsword: hit (d20 8 + 5 = 13)")
	s.breaksOff()
	s.featureTable.act(combat.EncounterWildShape, srd521.WildShapeEndEntry, uuid.Nil)
	if sheet := s.sheet(); sheet.Defenses["armor-class"].Value != own.Defenses["armor-class"].Value {
		t.Fatalf("Armor Class %d, %d before", sheet.Defenses["armor-class"].Value, own.Defenses["armor-class"].Value)
	}
	has(t, s.wildShapes("cat"), "Your equipment merges into the form.")
	if ac := s.sheet().Defenses["armor-class"].Value; ac != 12 {
		t.Fatalf("Armor Class %d with everything merged", ac)
	}
}

// Taking a form keeps the Druid's Concentration (#648). At 0 Hit Points both end (#649).
func TestIntegrationWildShapeConcentrationAndZeroHitPoints(t *testing.T) {
	s := druidOf(t, "cat")
	s.hold(srd521.FaerieFireSpell)
	s.against(5, map[string]string{"Bram": "skeleton"})
	s.sturdy("Bram")
	s.spend(map[string]any{"fate_spent": true})
	s.lands(srd521.FaerieFireSpell, 1, game.SceneAnswers{"inside": {"Bram"}}, 1)
	concentrates := func() bool {
		c := s.sheet().Concentration
		return c != nil && c.Spell == srd521.FaerieFireSpell
	}
	if !concentrates() {
		t.Fatalf("%+v", s.sheet().Concentration)
	}
	s.wildShapes("cat")
	if s.ledger().WildShape == nil || !concentrates() {
		t.Fatalf("the form ended the spell: %+v", s.sheet().Concentration)
	}
	s.refused(castIntent(srd521.FaerieFireSpell, 1), "")
	s.exec(`UPDATE player_characters SET hp=1,stats=stats-'srd521_temp_hp' WHERE id=$1`, s.actor)
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.SetHP(s.actor, 1); return nil })
	has(t, s.round(15), "Shortsword: hit")
	if s.featureTable.hp() != 0 || s.ledger().WildShape != nil || concentrates() || s.actor2(s.actor).Shape != nil {
		t.Fatalf("%d Hit Points, %+v, %+v", s.featureTable.hp(), s.ledger().WildShape, s.sheet().Concentration)
	}
}
