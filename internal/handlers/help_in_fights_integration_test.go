//go:build integration

package handlers_test

import (
	"errors"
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

// fells puts the character at 0 Hit Points in the fight, dying with one failed save, and its
// foes feet away.
func (s sceneTable) fells(feet int) {
	s.t.Helper()
	s.trusted(func(tx pgx.Tx, e *combat.Encounter) error {
		_, err := tx.Exec(s.t.Context(), `UPDATE player_characters SET hp=0,stats=stats||'{"srd521_conditions":{"unconscious":true,"prone":true},"srd521_death_saves":{"failures":1}}'::jsonb WHERE id=$1`, s.actor)
		if err != nil {
			return err
		}
		e.SetHP(s.actor, 0)
		for _, foe := range e.Foes() {
			e.Place(foe.ID, feet)
		}
		me := &e.Actors[slices.IndexFunc(e.Actors, func(a combat.EncounterActor) bool { return a.ID == s.actor })]
		me.Unconscious, me.Prone = true, true
		return nil
	})
}

// Help in a fight gives an ally Advantage on its next attack roll against the enemy (#1712).
func TestIntegrationHelpInAFight(t *testing.T) {
	s := storyMagicTable(t, "cleric")
	s.meets("Bram", "Mara")
	s.befriends(map[string]string{"Mara": "guard"})
	s.against(60, map[string]string{"Bram": "guard"})
	s.sturdy("Bram")
	help := game.ActionIntent{Kind: combat.EncounterHelp}
	s.refused(help, "within 5 feet of you")
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.Place(s.names["Bram"], 5); return nil })
	p := s.previewIntent(help)
	if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != s.names["Bram"] || len(p.Costs) != 1 || p.Costs[0].ResourceID != "action" || !strings.Contains(p.Options[0], "one of your allies (Mara)") {
		t.Fatalf("preview: %+v", p)
	}
	request := s.request(p, s.names["Bram"])
	s.rollsBack(request, nil, actionStages[1:]...)
	wrong := request
	wrong.TargetID = s.names["Mara"]
	if _, err := s.engine().ConfirmAction(t.Context(), s.campaign, wrong); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatalf("helping against an ally: %v", err)
	}
	request, result := s.races(request)
	s.replays(request, result)
	has(t, result.Narrative, "Help: you distract Bram.")
	if b := s.encounter().Budget; b.Action || !b.BonusAction {
		t.Fatalf("the budget: %+v", b)
	}
	round := s.round(3)
	has(t, round, "Mara attacks Bram: Spear", "Advantage (Help from "+s.actor2(s.actor).Name+")")
	if round = s.round(3); strings.Contains(round, "Help from") {
		t.Fatalf("one Help gave Advantage twice: %s", round)
	}
}

// A familiar told to help goes to the foe each turn; an Owl flies back out of its reach.
func TestIntegrationFamiliarHelp(t *testing.T) {
	f, owl := chained(t, "owl.fey", false)
	f.foeAt(30)
	p := f.previewIntent(familiarOrder(srd521.FamiliarHelp))
	if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != f.target || len(p.Costs) != 0 {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, f.target)
	f.rollsBack(request, nil, actionStages[1:]...)
	request, result := f.races(request)
	f.replays(request, result)
	has(t, result.Narrative, "on its turns it takes the Help action against Practice foe, until you tell it something else")
	for range 2 {
		result = f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
		has(t, result.Narrative, "(Owl, fey) distracts Practice foe: the next attack roll against it by you or an ally has Advantage. It flies back 20 feet.")
		if feet := f.encounter().DistanceTo(owl); feet != 5 {
			t.Fatalf("the Owl is %d feet away", feet)
		}
	}
	// The character's first attack uses the opening up.
	f.foeAt(5)
	p = f.previewIntent(game.ActionIntent{Kind: combat.EncounterUnarmed, EntryID: "damage"})
	has(t, f.roll(f.request(p, f.target), 2, 3).Narrative, "Help from Mira's familiar (Owl, fey)")
	// An order without a foe picks one, and any other order ends this one.
	f.roll(f.request(f.previewIntent(familiarOrder(srd521.FamiliarHelp)), uuid.Nil))
	if bond := f.actor2(owl).Foe.Summon; bond.Command != srd521.FamiliarHelp || bond.CommandFoe != "" {
		t.Fatalf("the order: %+v", bond)
	}
}

// A familiar that stays beside a foe delivers its caster's touch spells with its Reaction.
func TestIntegrationFamiliarDeliversTouches(t *testing.T) {
	f, owl := chainCaster(t, "owl.fey", false)
	f.aimWolf(30)
	f.act(combat.EncounterStart, "", f.target, 18, 1, 10)
	touch := game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.ChillTouchSpell}
	f.refused(touch, "No eligible known target")
	p := f.previewIntent(familiarOrder(srd521.FamiliarStay))
	has(t, strings.Join(p.Options, " "), "stays beside a foe and takes the Dodge action on its turns, until you tell it something else", "deliver your touch spells")
	has(t, f.roll(f.request(p, f.target)).Narrative, "on its turns it stays beside Practice foe and takes the Dodge action, until you tell it something else")
	// The foe turns on the Owl, which Dodges.
	has(t, f.act(combat.EncounterEndTurn, "", uuid.Nil, 1, 1).Narrative, "(Owl, fey) moves 15 feet to Practice foe.")
	near := []uuid.UUID{owl}
	f.foeAt(30, near...)
	if p = f.previewIntent(touch); !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != f.target || *p.Targets[0].DistanceFeet != 30 || p.Targets[0].ReachFeet != 0 {
		t.Fatalf("preview: %+v", p)
	}
	has(t, p.Targets[0].Label, "Practice foe", "touched by your familiar)")
	has(t, strings.Join(p.Options, " "), "(Owl, fey) can deliver the touch to a creature beside it. That takes its Reaction, not yours.")
	request := f.request(p, f.target)
	f.rollsBack(request, []int{15, 5, 5}, actionStages[1:]...)
	request, result := f.races(request, 15, 5, 5)
	f.replays(request, result)
	receipt := receiptAs[srd521.CohortCastReceipt](t, result)
	has(t, receipt.Reason, "(Owl, fey) delivers the touch to Practice foe with its Reaction.")
	if !slices.Contains(receipt.SourceIDs, srd521.FamiliarTouchSource) || !f.actor2(owl).ReactionSpent || f.encounter().Reaction != nil && !f.encounter().Reaction.Available {
		t.Fatalf("receipt: %+v", receipt)
	}
	// Its Reaction comes back on its turn. Without the order it would stay too, but not act.
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.Budget.Action = true; return nil })
	f.refused(touch, "No eligible known target")
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1, 1)
	if p = f.previewIntent(touch); !p.Available {
		t.Fatalf("the next round: %+v", p)
	}
}

// The touch also heals a companion and carries a spell that calls for a saving throw.
func TestIntegrationFamiliarDeliversHealingAndHarm(t *testing.T) {
	s := storyMagicTable(t, "cleric")
	s.meets("Bram", "Mara", "Hoot")
	s.befriends(map[string]string{"Mara": "guard"})
	bond, m, err := srd521.NewFamiliar("cat.fey", s.actor.String(), uuid.NewString())
	s.must(err)
	facts, err := game.SummonTargetFacts(s.actor, game.CohortTarget{Distance: 5, Cover: "none"}, nil)
	s.must(err)
	s.exec(`UPDATE npcs SET hp=$2,properties=jsonb_build_object('`+srd521.SummonKey+`',$3::jsonb,'srd521_target',$4::jsonb) WHERE id=$1`, s.names["Hoot"], m.HP.Average, encodeJSON(t, bond), string(facts))
	s.against(60, map[string]string{"Bram": "guard"})
	s.sturdy("Bram")
	hoot, mara, bram := s.names["Hoot"], s.names["Mara"], s.names["Bram"]
	stands := func(at uuid.UUID, reaction bool) {
		t.Helper()
		s.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
			e.Place(mara, 30)
			e.Place(bram, 60)
			e.Place(hoot, e.DistanceTo(at)-5)
			e.SpaceOf(mara).Near, e.SpaceOf(bram).Near = nil, nil
			e.SpaceOf(at).Near = []uuid.UUID{hoot}
			for i := range e.Actors {
				if a := &e.Actors[i]; a.ID == hoot {
					a.ReactionSpent = !reaction
				}
			}
			e.Budget.Action, e.Budget.SpellSlotSpent = true, false
			return nil
		})
	}
	cure := game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.CureWoundsSpell, SlotLevel: 1}
	harm := game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.InflictWoundsSpell, SlotLevel: 1}
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		s.exec(`UPDATE npcs SET hp=3 WHERE id=$1`, mara)
		e.SetHP(mara, 3)
		return nil
	})
	offered := func(p *game.ActionPreview, id uuid.UUID) bool {
		return slices.ContainsFunc(p.Targets, func(o game.ActionTarget) bool { return o.ID == id })
	}
	stands(bram, true)
	if p := s.previewIntent(cure); offered(p, mara) || offered(p, bram) != true {
		t.Fatalf("the cat is beside Bram: %+v", p.Targets)
	}
	stands(mara, false)
	if p := s.previewIntent(cure); offered(p, mara) {
		t.Fatalf("the cat has no Reaction left: %+v", p.Targets)
	}
	stands(mara, true)
	p := s.previewIntent(cure)
	if !offered(p, mara) || offered(p, bram) || !offered(p, s.actor) {
		t.Fatalf("the cat is beside Mara: %+v", p.Targets)
	}
	result := s.confirm(s.request(p, mara), 3)
	has(t, receiptAs[srd521.CohortCastReceipt](t, result).Reason, "Hoot delivers the touch to Mara with its Reaction.")
	if hp := s.actor2(mara).HP; hp <= 3 || !s.actor2(hoot).ReactionSpent {
		t.Fatalf("Mara has %d Hit Points", hp)
	}
	stands(bram, true)
	result = s.confirm(s.request(s.previewIntent(harm), bram), 3)
	has(t, receiptAs[srd521.CohortCastReceipt](t, result).Reason, "Hoot delivers the touch to Bram with its Reaction.")
	if hp := s.actor2(bram).HP; hp >= 200 {
		t.Fatalf("Bram has %d Hit Points", hp)
	}
}

// Companions tend a character at 0 Hit Points before they fight on (docs/help-in-fights.md).
func TestIntegrationCompanionsTendTheirPlayer(t *testing.T) {
	s := storyMagicTable(t, "cleric")
	s.meets("Bram", "Mara")
	s.befriends(map[string]string{"Mara": "guard"})
	s.against(60, map[string]string{"Bram": "guard"})
	s.sturdy("Bram")
	s.exec(`INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties) VALUES($1,$2,'Potion of Healing','consumable','common',2,'{"srd521_id":"potion-of-healing"}')`, s.campaign, s.actor)
	potions := func(want int) {
		t.Helper()
		if n := s.featureTable.number(`SELECT COALESCE(sum(quantity),0) FROM items WHERE campaign_id=$1 AND name='Potion of Healing'`, s.campaign); n != want {
			t.Fatalf("%d Potions of Healing are left, not %d", n, want)
		}
	}
	saves := func() srd521.DeathSaves {
		t.Helper()
		out, err := srd521.DecodeDeathSaves([]byte(s.text(`SELECT stats::text FROM player_characters WHERE id=$1`, s.actor)))
		s.must(err)
		return out
	}
	awake := func(hp int) {
		t.Helper()
		me := s.actor2(s.actor)
		if s.featureTable.hp() != hp || me.HP != hp || me.Has(srd521.ConditionUnconscious) || !me.Prone || saves() != (srd521.DeathSaves{}) {
			t.Fatalf("%d Hit Points in the fight, %d saved, %+v, %+v", me.HP, s.featureTable.hp(), me.Conditions, saves())
		}
	}
	away := func(feet int) {
		s.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.Place(s.names["Mara"], feet); return nil })
	}
	end := game.ActionIntent{Kind: combat.EncounterEndTurn}

	// With a potion in the pack: 2d4 + 2 with both dice at 4. Its action is left for an attack.
	s.fells(80)
	has(t, strings.Join(s.previewIntent(end).Options, " "), "a companion who can get to you tends you, with healing or with the Help action: Mara.")
	away(35)
	request := s.request(s.previewIntent(end), uuid.Nil)
	s.rollsBack(request, []int{3, 3, 3, 3, 3, 3}, actionStages[1:]...)
	result := s.confirm(request, 3)
	has(t, result.Narrative, "Mara runs 30 feet to you. Mara gives you a Potion of Healing (from your things) with a Bonus Action: you regain 10 Hit Points and wake up, still Prone.")
	awake(10)
	potions(1)
	if got := creatureActionsOf(t, result); len(got) != 1 || got[0].Action != "potion-of-healing" || got[0].Outcome != "healed" {
		t.Fatalf("receipts: %+v", got)
	}

	// From farther away it takes the Dash action, and pours when it arrives.
	s.fells(80)
	away(100)
	has(t, s.round(3), "Mara dashes 60 feet toward you. Death Saving Throw")
	if s.featureTable.hp() != 0 {
		t.Fatal("a potion was given from 40 feet away")
	}
	has(t, s.round(3), "Mara dashes 35 feet to you. Mara gives you a Potion of Healing")
	potions(0)

	// Without one it takes the Help action: DC 10, and once more after a failure.
	s.fells(80)
	away(5)
	has(t, s.round(3), "Mara takes the Help action. Help to stabilize: Wisdom (Medicine) d20 3 +0 = 3 against DC 10: failure.")
	s.fells(80)
	has(t, s.round(12), "Mara takes the Help action.", "Stable at 0 HP, still Unconscious")
	if !saves().Stable {
		t.Fatalf("saves: %+v", saves())
	}
	// A Stable character without a potion needs nothing: Mara fights on.
	round := s.round(3)
	if strings.Contains(round, "Help action") {
		t.Fatalf("tended a Stable character: %s", round)
	}

	// It drinks its own potion when Bloodied, and gives its own before one of the
	// character's.
	own := func() {
		s.exec(`INSERT INTO items(campaign_id,name,item_type,rarity,quantity,properties) VALUES($1,'Potion of Healing','consumable','common',1,jsonb_build_object('srd521_id','potion-of-healing',$2::text,$3::text))`, s.campaign, game.ItemHolderKey, s.names["Mara"].String())
	}
	own()
	s.exec(`UPDATE player_characters SET hp=30,stats=stats-'srd521_death_saves'-'srd521_conditions' WHERE id=$1`, s.actor)
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		e.SetHP(s.actor, 30)
		me := &e.Actors[slices.IndexFunc(e.Actors, func(a combat.EncounterActor) bool { return a.ID == s.actor })]
		me.Unconscious, me.Prone = false, false
		s.exec(`UPDATE npcs SET hp=5 WHERE id=$1`, s.names["Mara"])
		e.SetHP(s.names["Mara"], 5)
		return nil
	})
	has(t, s.round(3), "Mara drinks its Potion of Healing with a Bonus Action and regains 6 Hit Points.")
	if hp := s.actor2(s.names["Mara"]).HP; hp != 11 || s.featureTable.number(`SELECT hp FROM npcs WHERE id=$1`, s.names["Mara"]) != 11 {
		t.Fatalf("Mara has %d Hit Points", hp)
	}
	potions(0)
	own()
	s.fells(80)
	has(t, s.round(3), "Mara gives you a Potion of Healing (its own) with a Bonus Action: you regain 10 Hit Points")
	potions(0)

	// Under a Mummy's curse no potion helps; stabilizing does.
	s.exec(`INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties) VALUES($1,$2,'Potion of Healing','consumable','common',1,'{"srd521_id":"potion-of-healing"}')`, s.campaign, s.actor)
	s.exec(`UPDATE player_characters SET stats=stats||$2::jsonb WHERE id=$1`, s.actor, `{"`+srd521.CursesKey+`":[{"id":"`+uuid.NewString()+`","source":"`+srd521.RottingFistSource+`"}]}`)
	s.fells(80)
	away(5)
	has(t, s.round(12), "Mara takes the Help action.")
	potions(1)
}

// A Priest Acolyte casts Healing Word from up to 60 feet, once a day, on the character first
// and else on itself when Bloodied.
func TestIntegrationAnAcolyteTendsTheWounded(t *testing.T) {
	s := storyMagicTable(t, "cleric")
	s.meets("Bram", "Ode")
	s.befriends(map[string]string{"Ode": srd521.FoePriestAcolyte})
	s.against(80, map[string]string{"Bram": "guard"})
	s.sturdy("Bram")
	s.fells(80)
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.Place(s.names["Ode"], 55); return nil })
	result := s.confirm(s.request(s.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), 3)
	has(t, result.Narrative, "Ode casts Healing Word on you with a Bonus Action: you regain 10 Hit Points and wake up, still Prone.")
	if s.featureTable.hp() != 10 || s.actor2(s.actor).HP != 10 || s.actor2(s.names["Ode"]).SpentUses == nil {
		t.Fatalf("%d Hit Points, %+v", s.featureTable.hp(), s.actor2(s.names["Ode"]))
	}
	if n := s.featureTable.number(`SELECT count(*) FROM npcs WHERE id=$1 AND properties ? '`+srd521.DivineAidKey+`'`, s.names["Ode"]); n != 1 {
		t.Fatal("the day's use isn't remembered after the fight")
	}
	s.fells(80)
	if round := s.round(12); strings.Contains(round, "Healing Word") {
		t.Fatalf("a second Divine Aid: %s", round)
	}
}

func TestIntegrationABloodiedAcolyteHealsItself(t *testing.T) {
	s := storyMagicTable(t, "cleric")
	s.meets("Bram", "Ode")
	s.befriends(map[string]string{"Ode": srd521.FoePriestAcolyte})
	s.against(60, map[string]string{"Bram": "guard"})
	s.sturdy("Bram")
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		s.exec(`UPDATE npcs SET hp=2 WHERE id=$1`, s.names["Ode"])
		e.SetHP(s.names["Ode"], 2)
		return nil
	})
	has(t, s.round(3), "Ode casts Healing Word on itself with a Bonus Action: it regains 9 Hit Points.")
	if hp := s.featureTable.number(`SELECT hp FROM npcs WHERE id=$1`, s.names["Ode"]); hp != 11 || s.actor2(s.names["Ode"]).HP != 11 {
		t.Fatalf("Ode has %d Hit Points", hp)
	}
}

// When the fight ends with the character at 0 Hit Points, those who fought beside it can
// still help it, without a ruling.
func TestIntegrationCompanionsHelpAfterTheFight(t *testing.T) {
	s := storyMagicTable(t, "cleric")
	s.meets("Bram", "Grey", "Mara")
	s.befriends(map[string]string{"Grey": "wolf", "Mara": "guard"})
	s.against(60, map[string]string{"Bram": "guard"})
	s.fells(60)
	aid := game.ActionIntent{Kind: srd521.AllyAid, EntryID: srd521.AllyAidMedicine}
	s.refused(aid, "In a fight your companions tend you on their own turns. End your turn.")
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		s.exec(`UPDATE npcs SET hp=1 WHERE id=$1`, s.names["Bram"])
		e.SetHP(s.names["Bram"], 1)
		// Mara and the Wolf rolled the same Initiative: the Wolf goes first.
		at := func(id uuid.UUID) int {
			return slices.IndexFunc(e.Actors, func(a combat.EncounterActor) bool { return a.ID == id })
		}
		turns := func(i int) int { return (i - at(s.actor) + len(e.Actors)) % len(e.Actors) }
		if m, w := at(s.names["Mara"]), at(s.names["Grey"]); turns(m) < turns(w) {
			e.Actors[m], e.Actors[w] = e.Actors[w], e.Actors[m]
		}
		return nil
	})
	// It doesn't tend anybody. Its bite ends the fight.
	round := s.round(15)
	if e := s.encounter(); e == nil || e.Status == "active" || s.featureTable.hp() != 0 {
		t.Fatalf("the fight goes on: %s", round)
	}
	p := s.previewIntent(aid)
	if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != s.names["Mara"] {
		t.Fatalf("preview: %+v", p)
	}
	has(t, p.Targets[0].Label, "Mara (Wisdom (Medicine) +0; comes to you)")
	has(t, s.confirm(s.request(p, s.names["Mara"]), 12).Narrative, "Mara takes the Help action.", "Stable")

	// One who carries a Potion of Healing can give that.
	aid.EntryID = srd521.AllyAidOwnPotion
	s.refused(aid, "No companion who fought at your side carries a Potion of Healing.")
	s.exec(`INSERT INTO items(campaign_id,name,item_type,rarity,quantity,properties) VALUES($1,'Potion of Healing','consumable','common',2,jsonb_build_object('srd521_id','potion-of-healing',$2::text,$3::text))`, s.campaign, game.ItemHolderKey, s.names["Mara"].String())
	p = s.previewIntent(aid)
	if !p.Available || len(p.Targets) != 1 || len(p.Costs) != 0 {
		t.Fatalf("preview: %+v", p)
	}
	has(t, p.Targets[0].Label, "Mara (gives you its own Potion of Healing, 2d4 + 2 HP; comes to you)")
	request := s.request(p, s.names["Mara"])
	s.rollsBack(request, []int{4, 4}, actionStages[1:]...)
	has(t, s.confirm(request, 3).Narrative, "Mara administers a Potion of Healing", "regains 10 HP", "1 remain")
	if s.featureTable.hp() != 10 || s.featureTable.number(`SELECT quantity FROM items WHERE campaign_id=$1 AND properties ? '`+game.ItemHolderKey+`'`, s.campaign) != 1 {
		t.Fatalf("%d Hit Points", s.featureTable.hp())
	}
}
