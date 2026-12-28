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
)

func (f *featureTable) iounStone(variant string) uuid.UUID {
	f.t.Helper()
	return f.magic(srd521.ItemLabel(srd521.IounStoneID)+" ("+variant+")", "misc", "rare", boughtMagic(srd521.IounStoneID, variant, ""))
}

func (f *featureTable) attuned(item uuid.UUID, attuned bool) {
	f.t.Helper()
	f.exec(`UPDATE items SET properties=properties||jsonb_build_object('srd521_attuned',$2::boolean) WHERE id=$1`, item, attuned)
}

// #2357 I48: in a fight an Ioun Stone goes up with a Magic action, and one Utilize action
// takes down any number of them. It orbits nobody who isn't attuned to it.
func TestIntegrationIounStonesInAFight(t *testing.T) {
	s := storyMagicTable(t, "wizard")
	guard, mastery := s.iounStone("protection"), s.iounStone("mastery")
	up := func(stone uuid.UUID) game.ActionIntent {
		return game.ActionIntent{Kind: srd521.EquipmentEquip, EntryID: stone.String()}
	}
	down := func(stone uuid.UUID) game.ActionIntent {
		return game.ActionIntent{Kind: srd521.EquipmentRemove, EntryID: stone.String()}
	}
	s.refused(up(guard), "attuned to it")
	s.attuned(guard, true)
	s.attuned(mastery, true)
	plain := s.sheet()
	if p := s.previewIntent(up(guard)); !p.Available || len(p.Costs) != 0 {
		t.Fatalf("outside a fight: %+v", p)
	}
	s.meets("Bram")
	s.against(60, map[string]string{"Bram": "guard"})
	s.sturdy("Bram")

	p := s.previewIntent(up(guard))
	if !p.Available || !slices.Equal(p.Costs, []game.ActionCost{{ResourceID: "magic-action", Amount: 1}}) {
		t.Fatalf("up: %+v", p)
	}
	has(t, strings.Join(p.Options, " "), "Toss up the", "It takes a Magic action.")
	request := s.request(p, uuid.Nil)
	s.rollsBack(request, nil, itemStages...)
	request, result := s.races(request)
	s.replays(request, result)
	has(t, result.Narrative, "into the air, and it orbits your head")
	if e := s.encounter(); e.Budget.Action || s.sheet().Defenses["armor-class"].Value != plain.Defenses["armor-class"].Value+1 {
		t.Fatalf("%+v, AC %d", e.Budget, s.sheet().Defenses["armor-class"].Value)
	}
	if again := s.previewIntent(up(mastery)); again.Available {
		t.Fatalf("a second Magic action: %+v", again)
	}
	s.round(1)
	s.featureTable.act(srd521.EquipmentEquip, mastery.String(), uuid.Nil)
	if sheet := s.sheet(); sheet.Proficiency.Value != plain.Proficiency.Value+1 || srd521.SpellSaveDC(sheet) != srd521.SpellSaveDC(plain)+1 {
		t.Fatalf("mastery: %+v, DC %d", sheet.Proficiency, srd521.SpellSaveDC(sheet))
	}
	s.round(1)

	p = s.previewIntent(down(guard))
	if !p.Available || !slices.Equal(p.Costs, []game.ActionCost{{ResourceID: "utilize-action", Amount: 1}}) {
		t.Fatalf("down: %+v", p)
	}
	has(t, s.confirm(s.request(p, uuid.Nil), 1).Narrative, "You seize the", "and stow it")
	p = s.previewIntent(down(mastery))
	if s.encounter().Budget.Action || !p.Available || len(p.Costs) != 0 {
		t.Fatalf("the second stone: %+v", p)
	}
	s.confirm(s.request(p, uuid.Nil), 1)
	if sheet := s.sheet(); sheet.Proficiency.Value != plain.Proficiency.Value || sheet.Defenses["armor-class"].Value != plain.Defenses["armor-class"].Value {
		t.Fatalf("both down: %+v", sheet.Proficiency)
	}
	s.round(1)

	// Once the Attunement ends, whatever ended it, the stone falls.
	s.featureTable.act(srd521.EquipmentEquip, guard.String(), uuid.Nil)
	s.attuned(guard, false)
	has(t, s.round(1), "falls out of its orbit, because the Attunement to it has ended")
	if s.number(`SELECT count(*) FROM items WHERE id=$1 AND NOT equipped`, guard) != 1 {
		t.Fatal("the stone still orbits")
	}
}

// orbits puts an Ioun Stone in orbit around Mira's head.
func (e *circleEnv) orbits(variant string, absorbed int) uuid.UUID {
	e.t.Helper()
	id := uuid.New()
	e.exec(`INSERT INTO items(id,campaign_id,player_character_id,name,item_type,rarity,equipped,properties) VALUES($1,$2,$3,'Ioun Stone','misc','rare',true,$4::jsonb||jsonb_build_object('srd521_attuned',true,'srd521_absorbed',$5::int))`, id, e.campaign, e.mira, boughtMagic(srd521.IounStoneID, variant, ""), absorbed)
	return id
}

// #2357 I48: an Ioun Stone of Absorption cancels a Night Hag's Magic Missile (level 4) as a
// Reaction, without a slot or a spell, until it has canceled 20 levels.
func TestIntegrationIounStoneOfAbsorption(t *testing.T) {
	e := newCircleEnv(t, "Absorption")
	stone := e.orbits("greater-absorption", 0)
	e.startRoster("Hag", "night-hag", 112, 30)
	absorb := game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterAbsorb}
	e.denied(absorb, "")
	hp, slots := e.playerHP(), e.slotsLeft()
	turn, story := e.turnWith(3)
	enc := e.encounter()
	want := combat.FoeSpellTrigger{Spell: srd521.MagicMissileSpell, Uncountered: true, Stone: "Ioun Stone of Greater Absorption", Level: 4}
	if len(turn.NPC) != 0 || !enc.FoeSpellPending() || *enc.Reaction.Pending.FoeSpell != want {
		t.Fatalf("window: %+v; %s", enc.Reaction, story)
	}
	has(t, story, "Hag is casting Magic Missile at you. Answer with the Ioun Stone of Greater Absorption or decline")
	p := e.prepare(absorb)
	if !p.Available || !slices.Equal(p.Costs, []game.ActionCost{{ResourceID: "reaction", Amount: 1}}) {
		t.Fatalf("preview: %+v", p)
	}
	has(t, strings.Join(p.Options, " "), "The Ioun Stone of Greater Absorption cancels it (Reaction)", "4 of the 20 levels")
	request, calls := e.request(absorb), e.dice.calls
	e.failsWhole(request, [2]string{"items", "UPDATE"}, [2]string{"session_logs", "INSERT"})
	result := e.confirmTwice(request)
	t.Log(result.Narrative)
	has(t, result.Narrative, "Hag casts Magic Missile at Mira. The Ioun Stone of Greater Absorption cancels it: it has no effect, and its Action is wasted.", "has canceled 4 of its 20 levels")
	if e.playerHP() != hp || e.slotsLeft() != slots || e.dice.calls != calls || e.scalar(`SELECT properties->>'srd521_absorbed' FROM items WHERE id=$1`, stone) != "4" || !e.encounter().Active().Player {
		t.Fatalf("%d Hit Points lost; %s", hp-e.playerHP(), result.Narrative)
	}

	// Declined, the darts strike.
	e.turnWith(3)
	declined := e.confirmTwice(e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterDecline}))
	if e.playerHP() >= hp {
		t.Fatalf("declined: %s", declined.Narrative)
	}

	// The lesser stone goes first, and burns out at 20 levels.
	lesser := e.orbits("absorption", 17)
	e.turnWith(3)
	result = e.confirm(e.request(absorb))
	t.Log(result.Narrative)
	has(t, result.Narrative, "The Ioun Stone of Absorption cancels it", "has canceled 21 levels of spells: it burns out, turns dull gray and falls")
	if got := e.scalar(`SELECT name||' '||equipped||' '||properties::text FROM items WHERE id=$1`, lesser); got != "Dull gray stone false {}" {
		t.Fatalf("burned out: %s", got)
	}
}

// Whoever has an Ioun Stone of Sustenance in orbit goes a week without food or drink, and
// is not a day hungrier when it comes down.
func TestIntegrationIounStoneOfSustenance(t *testing.T) {
	f, _, _ := nutritionFixture(t, "medium")
	stone := f.iounStone("sustenance")
	f.exec(`UPDATE items SET equipped=true,properties=properties||'{"srd521_attuned":true}' WHERE id=$1`, stone)
	eng := f.featureEngine()
	day := func() *game.NutritionReceipt {
		t.Helper()
		scene, err := eng.RulingScene(t.Context(), f.campaign, testUserID, f.actor)
		f.must(err)
		none, whole := 0, true
		d := game.NutritionDeclaration{Actor: f.actor, Location: *scene.Location, Revision: scene.Nutrition.Revision, Quarters: &none, WholeDay: &whole, Water: &game.WaterDeclaration{Pints: &none}}
		f.faces.faces, f.faces.calls = nil, 0
		r, err := eng.DeclareNutritionDay(t.Context(), f.campaign, testUserID, d)
		f.must(err)
		return r
	}
	for n := 1; n <= 7; n++ {
		r := day()
		if !r.Sustained || r.ZeroStreak != 0 || r.Exhaustion != nil || r.Check != nil || r.Water.Exhaustion != nil || !strings.Contains(r.Reason, "Ioun Stone of Sustenance: going without food") || !strings.Contains(r.Water.Reason, "Ioun Stone of Sustenance: going without drink") {
			t.Fatalf("day %d: %+v %+v", n, r, r.Water)
		}
	}
	f.exec(`UPDATE items SET equipped=false WHERE id=$1`, stone)
	if r := day(); r.Sustained || r.ZeroStreak != 1 || r.Exhaustion != nil || r.Water.Exhaustion == nil {
		t.Fatalf("the first hungry day: %+v %+v", r, r.Water)
	}
}
