//go:build integration

package handlers_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// dragonSpace writes a ruled space for a Draconic Spirit, feet away.
func (f *featureTable) dragonSpace(feet int) {
	f.t.Helper()
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_dragon_space}',jsonb_build_object('profile','srd521-dragon-space-v1','location_id',current_location_id,'distance_feet',$2::int,'line_of_sight',true,'unoccupied',true)) WHERE id=$1`, f.actor, feet)
}

// dragonTable is a level 20 Wizard with Summon Dragon and the engraved object.
func dragonTable(t *testing.T) sceneTable {
	t.Helper()
	s := newSceneTable(t, "wizard", 6, false, nil)
	s.hold(srd521.SummonDragonSpell)
	s.emptyHands()
	s.component(srd521.SummonDragonComponentID, srd521.SummonDragonComponentGP)
	return s
}

// calls rules a space feet away and casts Summon Dragon there. The spirit is known as
// "spirit" afterwards.
func (s sceneTable) calls(choice string, slot, feet int) srd521.CohortCastReceipt {
	s.t.Helper()
	cast := castIntent(srd521.SummonDragonSpell+":"+choice, slot)
	s.must(s.answer(s.form(game.SceneFormSubject(cast)), game.SceneAnswers{"distance_feet": {fmt.Sprint(feet)}}))
	p := s.previewIntent(cast)
	if !p.Available {
		s.t.Fatal(p.Reason)
	}
	r := receiptAs[srd521.CohortCastReceipt](s.t, s.confirm(s.request(p, p.Targets[0].ID), 3))
	s.names["spirit"] = uuid.MustParse(r.Results[0].TargetID)
	return r
}

// dragonOrder is the spoken order to a Draconic Spirit.
func dragonOrder(what string) game.ActionIntent {
	return game.ActionIntent{Kind: combat.EncounterCommandUndead, EntryID: srd521.SummonDragonSpell + ":" + what}
}

// orders tells the Draconic Spirit to attack.
func (s sceneTable) orders(what string) {
	s.t.Helper()
	s.featureTable.act(combat.EncounterCommandUndead, srd521.SummonDragonSpell+":"+what, uuid.Nil)
}

// Summon Dragon calls a Draconic Spirit for an hour of Concentration (#1437 to #1443). It
// needs a free space within reach and an engraved object worth 500 GP, which the caster
// keeps.
func TestIntegrationSummonDragonInTheStory(t *testing.T) {
	s := newSceneTable(t, "wizard", 6, false, nil)
	s.hold(srd521.SummonDragonSpell)
	s.emptyHands()
	cast := castIntent(srd521.SummonDragonSpell+":cold-fire", 6)
	s.refused(castIntent(srd521.SummonDragonSpell, 6), "")
	s.refused(cast, "Summon Dragon needs a Large unoccupied space within 60 feet that you can see, ruled by the GM.")
	form := s.form(game.SceneFormSubject(cast))
	s.mustRefuse(form, game.SceneAnswers{"distance_feet": {"61"}}, "60")
	s.must(s.answer(form, game.SceneAnswers{"distance_feet": {"60"}}))
	const poor = "Summon Dragon needs an object engraved with a dragon, worth at least 500 GP."
	s.refused(cast, poor)
	object := s.component(srd521.SummonDragonComponentID, 499)
	s.refused(cast, poor)
	s.exec(`UPDATE items SET properties=jsonb_set(properties,'{value_gp}','500') WHERE id=$1`, object)
	// Nobody else sees through a wall or takes a filled space.
	for _, fact := range []string{"line_of_sight", "unoccupied"} {
		s.exec(`UPDATE player_characters SET stats=jsonb_set(stats,ARRAY['srd521_dragon_space',$2::text],'false') WHERE id=$1`, s.actor, fact)
		s.refused(cast, "Summon Dragon needs a Large unoccupied space")
		s.dragonSpace(60)
	}
	before := campaignSnapshot(t, s.campaign)
	p := s.previewIntent(cast)
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "spell-slot-6", Amount: 1}) || len(p.Targets) != 1 || campaignSnapshot(t, s.campaign) != before {
		t.Fatalf("%+v", p)
	}
	has(t, strings.Join(p.Options, " "), "The spirit stays for up to one hour with Concentration.", "You keep your object with the engraved dragon.", "You have Resistance to cold damage until the spell ends, and it breathes fire.")
	request := s.request(p, p.Targets[0].ID)
	s.rollsBack(request, nil, append(actionStages, [2]string{"npcs", "INSERT"})...)
	request, done := s.races(request)
	s.replays(request, done)
	r := receiptAs[srd521.CohortCastReceipt](t, done)
	has(t, outcomes(r), "New Wizard's Draconic Spirit: appears 60 feet from you with AC 20 and 60 Hit Points; it fights on your side, takes its turn right after yours and follows your spoken orders. You have Resistance to cold damage until the spell ends")
	if r.After == nil || r.After.ExpiresAt-r.After.StartedAt != 3600 || r.SlotsBefore-r.SlotsAfter != 1 || s.left(srd521.SummonDragonComponentID) != 1 {
		t.Fatalf("%+v", r)
	}
	s.names["spirit"] = uuid.MustParse(r.Results[0].TargetID)
	if got := s.object("spirit"); got != "t 60 here animated" {
		t.Fatal(got)
	}
	if got := s.undead(); got != "Your Draconic Spirit: New Wizard's Draconic Spirit (1 hour left)" {
		t.Fatal(got)
	}
	s.mustTell("a Draconic Spirit it called, a Large Dragon that obeys its spoken orders, knows Draconic and the languages it knows, flies, and fights on its side, for another 1 hour at most: New Wizard's Draconic Spirit")
	// The space is used up. Another casting ends the first.
	s.refused(cast, "Summon Dragon needs a Large unoccupied space")
	first := s.names["spirit"]
	has(t, outcomes(s.calls("fire-acid", 5, 10)), "appears 10 feet from you with AC 19 and 50 Hit Points")
	s.names["first"] = first
	if got := s.object("first"); got != "f 0 gone" {
		t.Fatal(got)
	}
	s.passes(3540)
	if got := s.object("spirit"); got != "t 50 here animated" {
		t.Fatal(got)
	}
	s.passes(60)
	if got := s.object("spirit"); got != "f 0 gone" || s.concentrationOf() != nil || s.undead() != "" || strings.Contains(s.tells(), "Draconic") {
		t.Fatalf("after an hour: %s; %s; %s", got, s.undead(), s.tells())
	}
	// It also leaves when the caster stops concentrating.
	s.calls("cold-fire", 5, 10)
	s.featureTable.act(srd521.EndConcentration, "", uuid.Nil)
	if got := s.object("spirit"); got != "f 0 gone" {
		t.Fatal(got)
	}
}

// The spirit acts right after its caster and dodges until it is told to attack, which costs
// no action. It flies to within 10 feet of a foe, makes half as many Rends as the spell's
// level and breathes in the same turn.
func TestIntegrationDraconicSpiritFights(t *testing.T) {
	s := dragonTable(t)
	s.besets("brown-bear", 60, 20, 1)
	s.sturdy("Foe")
	s.calls("cold-fire", 5, 10)
	if a := s.encounter().Actors; a[1].ID != s.names["spirit"] || a[1].Initiative != a[0].Initiative || a[1].Size != "large" || a[1].Speed != 60 {
		t.Fatalf("%+v", a)
	}
	has(t, s.ends(), "New Wizard's Draconic Spirit takes the Dodge action")
	if p := s.previewIntent(dragonOrder("attack")); !p.Available || len(p.Costs) != 0 {
		t.Fatalf("%+v", p)
	}
	s.orders("dodge")
	s.orders("attack")
	// The bear is 20 feet away, 10 feet from the spirit. Two Rends of 1d6 + 9, then 2d6 for
	// a failed Dexterity save.
	told := s.ends(10, 3, 1, 2, 3, 1, 1, 1)
	has(t, told, "New Wizard's Draconic Spirit attacks Foe: Rend: hit", "12 piercing damage", "Rend: miss", "New Wizard's Draconic Spirit breathes fire in a 30-foot Cone (DC ", "Foe fails the Dexterity save and takes 5 fire damage.")
	if got := s.hp(s.names["Foe"]); got != 200-12-5 {
		t.Fatalf("%d Hit Points: %s", got, told)
	}
}

// One breath reaches every foe on the side it is aimed at within 30 feet, and none on the
// other side.
func TestIntegrationDraconicSpiritBreathesOnSeveralFoes(t *testing.T) {
	s := dragonTable(t)
	s.meets("Bo", "Cy", "Di", "Ed")
	for name, feet := range map[string]int{"Bo": 40, "Cy": 60, "Di": 5, "Ed": 30} {
		s.admit("skeleton", s.names[name], feet, "none")
	}
	s.fight(s.names["Ed"])
	s.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,fate_spent}','true') WHERE id=$1`, s.actor)
	s.sturdy("Bo", "Cy", "Di", "Ed")
	s.calls("cold-fire", 5, 20)
	s.orders("attack")
	mine := s.myHP()
	told := s.all(1)
	has(t, told, "New Wizard's Draconic Spirit attacks Ed: Rend: miss", "Rend: miss (d20 1 + 9 = 10), 0 piercing damage. New Wizard's Draconic Spirit breathes fire in a 30-foot Cone (DC 17): Ed fails the Dexterity save and takes 12 fire damage; Bo fails the Dexterity save and takes 12 fire damage. Ed:")
	if s.myHP() != mine {
		t.Fatalf("the breath reached its caster: %s", told)
	}
	// Ed falls to the first Rends, and the spirit still breathes at whoever is left near it.
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.SetHP(s.names["Ed"], 1); return nil })
	s.exec(`UPDATE npcs SET hp=1 WHERE id=$1`, s.names["Ed"])
	s.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, s.actor)
	has(t, s.all(15), "New Wizard's Draconic Spirit attacks Ed: Rend: hit (d20 15 + 9 = 24), 15 piercing damage. New Wizard's Draconic Spirit breathes fire in a 30-foot Cone (DC 17): Bo succeeds on the Dexterity save and takes 6 fire damage.")
}

// Without a foe in reach of a Rend, the spirit breathes from 30 feet. Farther away it dashes.
func TestIntegrationDraconicSpiritBreathesFromAfar(t *testing.T) {
	s := dragonTable(t)
	s.besets("skeleton", 80, 20, 1)
	s.sturdy("Foe")
	s.calls("cold-fire", 5, 5)
	s.orders("attack")
	has(t, s.all(1), "New Wizard's Draconic Spirit moves 60 feet toward Foe. New Wizard's Draconic Spirit breathes fire in a 30-foot Cone (DC 17): Foe fails the Dexterity save and takes 12 fire damage.")
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		e.Place(s.names["spirit"], 5)
		e.Place(s.names["Foe"], 105)
		return nil
	})
	if told := s.all(1); !strings.Contains(told, "New Wizard's Draconic Spirit dashes 90 feet to Foe.") || strings.Contains(told, "breathes") {
		t.Fatal(told)
	}
}

// The spirit disappears at 0 Hit Points, but its caster keeps the Resistance they chose until
// the spell ends. A fight that starts later takes a living spirit along.
func TestIntegrationDraconicSpiritFalls(t *testing.T) {
	s := dragonTable(t)
	s.calls("poison-fire", 5, 10)
	has(t, s.besets("imp", 5, 20, 1), "Turn order: New Wizard (21), New Wizard's Draconic Spirit (21), Foe")
	s.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,fate_spent}','true') WHERE id=$1`, s.actor)
	s.sturdy("Foe")
	if l := s.encounter().Light; l == nil || l.Blindsight[s.names["spirit"]] != 30 || l.Darkvision[s.names["spirit"]] != 60 {
		t.Fatalf("%+v", l)
	}
	stung := func(want string) {
		t.Helper()
		s.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, s.actor)
		has(t, s.all(15), want)
	}
	stung("15 damage total (9 piercing + 12 poison rolled). Resistance to Poison damage (Summon Dragon) halves 12 to 6, rounded down.")
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.SetHP(s.names["spirit"], 0); return nil })
	s.exec(`UPDATE npcs SET hp=0,alive=false WHERE id=$1`, s.names["spirit"])
	stung("15 damage total (9 piercing + 12 poison rolled). Resistance to Poison damage (Summon Dragon) halves 12 to 6, rounded down.")
	if got := s.object("spirit"); got != "f 0 gone" || s.concentrationOf() == nil {
		t.Fatalf("%s; %+v", got, s.concentrationOf())
	}
	s.featureTable.act(srd521.EndConcentration, "", uuid.Nil)
	stung("21 damage total (9 piercing + 12 poison rolled). Round")
}

// The spirit resists what its stat block says when a foe strikes it, and can't be
// Charmed, Frightened or Poisoned.
func TestIntegrationDraconicSpiritIsStruck(t *testing.T) {
	s := dragonTable(t)
	s.calls("cold-fire", 5, 40)
	s.besets("fire-elemental", 40, 20, 1)
	s.trusted(func(tx pgx.Tx, e *combat.Encounter) error {
		for _, condition := range []string{srd521.ConditionCharmed, srd521.ConditionFrightened, srd521.ConditionPoisoned} {
			i := srd521.ConditionInstance{ID: "test:" + condition, Condition: condition, Source: "srd-5.2.1:test"}
			if condition != srd521.ConditionPoisoned {
				i.Creator = s.names["Foe"].String()
			}
			got, err := engine.ApplyConditionInstance(t.Context(), tx, s.campaign, s.names["spirit"], e, i, powerDice{d20: 1, other: 1})
			if err != nil || got.Applied {
				t.Errorf("%s: %+v, %v", condition, got, err)
			}
		}
		return nil
	})
	s.orders("attack")
	has(t, s.all(18), "Foe attacks New Wizard's Draconic Spirit: Burn: hit (d20 18 + 6 = 24), 7 fire damage. Resistance to Fire damage (Draconic Spirit Resistance) halves 15 to 7")
	if hp := s.hp(s.names["spirit"]); hp != 50-7-7 {
		t.Fatalf("spirit has %d Hit Points", hp)
	}
}
