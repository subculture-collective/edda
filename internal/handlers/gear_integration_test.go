//go:build integration

package handlers_test

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// gear gives the character pieces of plain gear, as a purchase would.
func (f *featureTable) gear(name string, quantity int) uuid.UUID {
	f.t.Helper()
	listing, err := srd521.EquipmentNamed(name)
	f.must(err)
	var id uuid.UUID
	f.must(testPool.QueryRow(f.t.Context(), `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties)VALUES($1,$2,$3,'misc','common',$4,jsonb_build_object('srd521_item',$5::text))RETURNING id`,
		f.campaign, f.actor, name, quantity, listing.Identity).Scan(&id))
	return id
}

func useGear(item uuid.UUID, use string) game.ActionIntent {
	return game.ActionIntent{Kind: srd521.GearUse, EntryID: item.String() + ":" + use}
}

// uses confirms a use of gear with these dice.
func (f *featureTable) uses(intent game.ActionIntent, target uuid.UUID, faces ...int) *engine.TurnResult {
	f.t.Helper()
	p := f.previewIntent(intent)
	if !p.Available {
		f.t.Fatalf("%s: %s", intent.EntryID, p.Reason)
	}
	return f.roll(f.request(p, target), faces...)
}

// toughens gives the foe of a fight 200 Hit Points.
func (f *featureTable) toughens() {
	f.t.Helper()
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		f.exec(`UPDATE npcs SET hp=200 WHERE id=$1`, f.target)
		e.SetHP(f.target, 200)
		return nil
	})
}

// leftGear is what the character's gear does out of its hands.
func (f *featureTable) leftGear() []srd521.LeftGear {
	f.t.Helper()
	var stats []byte
	f.must(testPool.QueryRow(f.t.Context(), `SELECT stats FROM player_characters WHERE id=$1`, f.actor).Scan(&stats))
	left, err := srd521.DecodeLeftGear(stats)
	f.must(err)
	return left
}

// Acid, Alchemist's Fire, Holy Water and the Net are thrown in place of an attack (I08).
func TestIntegrationThrownGear(t *testing.T) {
	f, _ := newRogueTable(t, 20)
	acid, fire, water, net := f.gear("Acid", 2), f.gear("Alchemist's Fire", 1), f.gear("Holy Water", 1), f.gear("Net", 1)
	f.refused(useGear(acid, "throw"), "You see nothing to throw it at within 20 feet.")
	f.refused(useGear(net, "throw"), "Throwing that takes an enemy in a fight.")
	f.refused(useGear(acid, "drink"), "isn't used like that")
	f.refused(useGear(uuid.New(), "throw"), "You don't have that at hand.")
	f.spellWolf(5)
	f.toughens()
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(useGear(acid, "throw"))
	if campaignSnapshot(t, f.campaign) != before {
		t.Fatal("a preview changed something")
	}
	request := f.request(p, f.target)
	f.rollsBack(request, []int{2, 3, 4}, actionStages[1:]...)
	request, result := f.races(request, 2, 3, 4)
	f.replays(request, result)
	has(t, result.Narrative, "You throw the Acid at Practice foe, which fails its DC 16 Dexterity save and takes 7 Acid damage (3 + 4).")
	if r := receiptAs[srd521.GearReceipt](t, result); r.Damage != 7 || r.Left != 1 || r.Save == nil || r.Save.Success {
		t.Fatalf("receipt: %+v", r)
	}
	if f.quantity(acid) != 1 || f.foeHP() != 193 {
		t.Fatalf("acid %d, foe %d", f.quantity(acid), f.foeHP())
	}
	f.refused(useGear(acid, "throw"), "")
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	has(t, f.uses(useGear(water, "throw"), f.target, 2).Narrative, "Holy Water hurts only a Fiend or an Undead")
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)

	// The fire burns at the start of each of its turns. It rolls the fire out when the
	// next burn could be its last.
	has(t, f.uses(useGear(fire, "throw"), f.target, 2, 3).Narrative, "takes 3 Fire damage (3). Practice foe starts burning.")
	has(t, f.act(combat.EncounterEndTurn, "", uuid.Nil, 4, 1).Narrative, "Practice foe burns and takes 4 Fire damage (4).", "Bite")
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		f.exec(`UPDATE npcs SET hp=6 WHERE id=$1`, f.target)
		e.SetHP(f.target, 6)
		return nil
	})
	has(t, f.act(combat.EncounterEndTurn, "", uuid.Nil, 2).Narrative, "Practice foe burns and takes 2 Fire damage (2). Practice foe takes its action to drop down and roll on the ground, which puts the fire out.")
	f.toughens()

	// The Net holds until its target gets out, and lies there afterwards.
	has(t, f.uses(useGear(net, "throw"), f.target, 2).Narrative, "it has the Restrained condition until it escapes")
	if left := f.leftGear(); len(left) != 1 || left[0].Holder != "Practice foe" || f.quantity(net) != 0 {
		t.Fatalf("the Net: %+v", left)
	}
	has(t, f.act(combat.EncounterEndTurn, "", uuid.Nil, 2).Narrative, "takes its action to get out of your Net and fails the DC 10 Strength (Athletics) check.")
	has(t, f.act(combat.EncounterEndTurn, "", uuid.Nil, 15).Narrative, "takes its action and gets out of the Net with a DC 10 Strength (Athletics) check.")
	left := f.leftGear()
	if len(left) != 1 || left[0].Holds != "" {
		t.Fatalf("the Net afterwards: %+v", left)
	}
	if foe := f.encounter().Foes()[0]; foe.Has(srd521.ConditionRestrained) {
		t.Fatalf("the foe is still Restrained: %+v", foe.Conditions)
	}
	f.refused(useGear(uuid.MustParse(left[0].ID), srd521.GearTakeBack), "Pick it up when the fight is over.")
}

// Rope, Chain and Manacles go on a creature that can't help it, and hold it in a fight (I08).
func TestIntegrationBindingGear(t *testing.T) {
	f, dagger := newRogueTable(t, 6)
	rope, chain, manacles, spikes := f.gear("Rope", 1), f.gear("Chain", 1), f.gear("Manacles", 1), f.gear("Iron Spikes", 1)
	f.refused(useGear(rope, "bind"), "No Unconscious creature is within 5 feet.")
	f.weapon = dagger
	f.exec(`UPDATE npcs SET hp=1 WHERE id=$1`, f.target)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.roll(f.request(f.previewIntent(f.knockOutAttack()), f.target), 15, 3)
	f.asleep(f.target, srd521.KnockOutResting)
	has(t, f.uses(useGear(rope, "bind"), f.target, 1).Narrative, "You don't get the Rope on Practice foe.")
	has(t, f.uses(useGear(rope, "bind"), f.target, 15).Narrative, "You bind Practice foe with the Rope. It has the Restrained condition until it escapes.")
	has(t, f.uses(useGear(manacles, "bind"), f.target, 15).Narrative, "You put the Manacles on Practice foe and keep the key.")
	f.refused(useGear(spikes, "fix"), "Hammering in a spike takes something blunt, such as a Light Hammer.")
	f.gear("Light Hammer", 1)
	has(t, f.uses(useGear(spikes, "fix"), f.target).Narrative, "fasten the Manacles of Practice foe to it")
	f.refused(useGear(spikes, "fix"), "No creature within 5 feet wears your Manacles.")
	if f.number(`SELECT (properties->>'srd521_uses_left')::int FROM items WHERE id=$1`, spikes) != 9 || f.quantity(spikes) != 1 {
		t.Fatal("the bundle should have 9 Iron Spikes left")
	}
	if p := f.previewIntent(useGear(chain, "bind")); !p.Available || len(p.Targets) != 1 {
		t.Fatalf("the Chain: %+v", p)
	}

	// Awake again, it starts the next fight bound, and its turns go on getting free.
	f.exec(`UPDATE npcs SET hp=40,properties=properties-'srd521_conditions'-'srd521_knock_out' WHERE id=$1`, f.target)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	if foe := f.encounter().Foes()[0]; len(foe.Instances) != 3 || !foe.Has(srd521.ConditionRestrained) || !foe.Has(srd521.ConditionManacled) {
		t.Fatalf("the bound foe: %+v", foe.Conditions)
	}
	has(t, f.act(combat.EncounterEndTurn, "", uuid.Nil, 1).Narrative, "takes its action to get out of your Rope and fails the DC 15 Dexterity (Acrobatics) check.")
	has(t, f.act(combat.EncounterEndTurn, "", uuid.Nil, 20).Narrative, "takes its action and slips out of the Rope")
	left := f.leftGear()
	if len(left) != 2 || left[0].Holds != "" || !left[1].Fixed || !f.encounter().Foes()[0].Has(srd521.ConditionRestrained) {
		t.Fatalf("Rope and Manacles: %+v", left)
	}
	has(t, f.uses(useGear(uuid.MustParse(left[1].ID), srd521.GearTakeBack), uuid.Nil).Narrative, "You take the Manacles off Practice foe, who is free.")
	if foe := f.encounter().Foes()[0]; len(foe.Instances) != 0 || f.quantity(manacles) != 1 || len(f.leftGear()) != 1 {
		t.Fatalf("still bound: %+v", foe.Conditions)
	}
}

// Gear on the ground catches whoever comes into it (I08, I09).
func TestIntegrationGroundGear(t *testing.T) {
	f, _ := newRogueTable(t, 4)
	bearings, caltrops, trap := f.gear("Ball Bearings", 1), f.gear("Caltrops", 1), f.gear("Hunting Trap", 1)
	oil, tinder := f.gear("Oil", 1), f.gear("Tinderbox", 1)
	f.aimWolf(40)
	end := func(faces ...int) string {
		return f.act(combat.EncounterEndTurn, "", uuid.Nil, faces...).Narrative
	}

	// Set before the fight, the trap waits for whoever comes. It holds its prey, which
	// hurts itself on it, and lies there sprung afterwards.
	has(t, f.uses(useGear(trap, "set"), uuid.Nil).Narrative, "You set the Hunting Trap in the 5-foot square in front of you")
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.toughens()
	has(t, end(1, 3, 1), "comes into the Hunting Trap and fails its DC 13 Dexterity save: it takes 3 Piercing damage and has a Speed of 0 until its next turn. The trap's chain holds it.")
	if left := f.leftGear(); len(left) != 1 || left[0].Laid || left[0].Holder != "Practice foe" {
		t.Fatalf("the trap: %+v", left)
	}
	has(t, end(1), "fails the DC 13 Strength (Athletics) check. The trap deals it 1 Piercing damage.")
	has(t, end(19), "breaks free of the Hunting Trap")

	f.uses(useGear(caltrops, "spread"), uuid.Nil)
	f.foeAt(40)
	has(t, end(1, 1), "comes into the Caltrops and fails its DC 15 Dexterity save: it takes 1 Piercing damage and has a Speed of 0 until its next turn.")
	// It stays where it is, so nothing strikes it again.
	if text := end(1); strings.Contains(text, "Caltrops") {
		t.Fatal(text)
	}
	f.foeAt(40)
	f.uses(useGear(bearings, "spill"), uuid.Nil)
	has(t, end(1, 20, 1, 1), "comes into the Ball Bearings and fails its DC 10 Dexterity save: it has the Prone condition.", "comes into the Caltrops and succeeds on its DC 15 Dexterity save.")

	// Lit Oil burns for two rounds.
	f.refused(useGear(tinder, "light-oil"), "You have no poured Oil to light here.")
	f.uses(useGear(oil, "pour"), uuid.Nil)
	has(t, f.uses(useGear(tinder, "light-oil"), uuid.Nil).Narrative, "the poured Oil burns")
	has(t, end(1), "Practice foe ends its turn in the burning Oil and takes 5 Fire damage.")
	has(t, end(1), "Practice foe ends its turn in the burning Oil and takes 5 Fire damage.")
	has(t, end(1), "The poured Oil burns out.")
	if text := end(1); strings.Contains(text, "Oil") {
		t.Fatal(text)
	}

	// After the fight everything but the Oil can be gathered up.
	f.exec(`UPDATE npcs SET hp=0,alive=false WHERE id=$1`, f.target)
	f.exec(`UPDATE session_logs SET tool_calls=jsonb_set(tool_calls,'{0,Result,encounter,status}','"completed"') WHERE campaign_id=$1 AND tool_calls->0->'Result' ? 'encounter'`, f.campaign)
	left := f.leftGear()
	if len(left) != 3 {
		t.Fatalf("left: %+v", left)
	}
	before := f.clock()
	for _, g := range left {
		result := f.uses(useGear(uuid.MustParse(g.ID), srd521.GearTakeBack), uuid.Nil)
		if g.Slug == "caltrops" {
			has(t, result.Narrative, "You gather the Caltrops, which takes 10 minutes.")
		}
	}
	if after := f.clock(); after != before+1200 || len(f.leftGear()) != 0 || f.quantity(trap) != 1 || f.quantity(caltrops) != 1 || f.quantity(bearings) != 1 || f.quantity(oil) != 0 {
		t.Fatalf("gathered in %d seconds, left %+v", after-before, f.leftGear())
	}
}

// A character that gets into its own trap needs an action and a check to get out (I08).
func TestIntegrationOwnHuntingTrap(t *testing.T) {
	f, _ := newRogueTable(t, 4)
	trap := f.gear("Hunting Trap", 1)
	f.uses(useGear(trap, "set"), uuid.Nil)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.toughens()
	held := f.leftGear()[0].ID
	hold, _ := srd521.GearHoldOf("hunting-trap")
	f.trusted(func(tx pgx.Tx, e *combat.Encounter) error {
		_, err := engine.ApplyConditionInstance(t.Context(), tx, f.campaign, f.actor, e, hold.Instance(held), nil)
		e.LaidGearOf(held).Spent = true
		return err
	})
	f.exec(`UPDATE player_characters SET stats=jsonb_set(jsonb_set(stats,'{srd521_left_gear,0,holds}',to_jsonb($1::text)),'{srd521_left_gear,0,laid}','false') WHERE id=$2`, f.actor.String(), f.actor)
	f.refused(game.ActionIntent{Kind: combat.EncounterApproach}, "")
	escape := game.ActionIntent{Kind: combat.EncounterEscape, Skill: "athletics"}
	hp := f.number(`SELECT hp FROM player_characters WHERE id=$1`, f.actor)
	has(t, f.roll(f.request(f.previewIntent(escape), uuid.Nil), 2).Narrative, "you are still held. The Hunting Trap deals you 1 Piercing damage.")
	if now := f.number(`SELECT hp FROM player_characters WHERE id=$1`, f.actor); now != hp-1 {
		t.Fatalf("Hit Points %d, before %d", now, hp)
	}
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	has(t, f.roll(f.request(f.previewIntent(escape), uuid.Nil), 20).Narrative, "you get free")
	if left := f.leftGear(); left[0].Holds != "" || len(f.encounter().Active().Instances) != 0 {
		t.Fatalf("still held: %+v", left)
	}
}

// Basic Poison goes on a weapon or on three arrows, and Antitoxin helps against it (I08).
func TestIntegrationBasicPoison(t *testing.T) {
	f, dagger := newRogueTable(t, 4)
	poison := f.gear("Basic Poison", 2)
	bow := f.equip("shortbow", "Shortbow")
	f.ammunition("arrows", "Arrows", 5)
	p := f.previewIntent(useGear(poison, "coat"))
	if len(p.Targets) != 3 {
		t.Fatalf("what the poison goes on: %+v", p.Targets)
	}
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.toughens()
	has(t, f.uses(useGear(poison, "coat"), dagger).Narrative, "You coat your Dagger with the poison.")
	f.refused(useGear(poison, "coat"), "")
	hit := f.act(srd521.MartialAttack, attackIntent(dagger).EntryID, f.target, 15, 2, 3)
	has(t, hit.Narrative, "The poison on your Dagger adds 3 (3) Poison damage; it takes 3.")
	if r := receiptAs[srd521.AttackReceipt](t, hit); r.Poison == nil || r.Poison.Damage != 3 {
		t.Fatalf("receipt: %+v", r)
	}
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	if r := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, attackIntent(dagger).EntryID, f.target, 15, 2)); r.Poison != nil {
		t.Fatalf("the poison was gone: %+v", r)
	}
	var arrows uuid.UUID
	f.must(testPool.QueryRow(t.Context(), `SELECT id FROM items WHERE player_character_id=$1 AND name='Arrows'`, f.actor).Scan(&arrows))
	has(t, f.uses(useGear(poison, "coat"), arrows).Narrative, "You coat 3 of your Arrows with the poison.")
	f.foeAt(30)
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	f.foeAt(30)
	f.exec(`UPDATE items SET equipped=false WHERE id=$1`, dagger)
	// A miss loses the arrow and its poison.
	miss := f.act(srd521.MartialAttack, attackIntent(bow).EntryID, f.target, 2)
	has(t, miss.Narrative, "miss")
	if left := f.number(`SELECT (properties->'srd521_poison'->>'left')::int FROM items WHERE id=$1`, arrows); left != 2 {
		t.Fatalf("%d poisoned arrows left", left)
	}
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	f.foeAt(30)
	has(t, f.act(srd521.MartialAttack, attackIntent(bow).EntryID, f.target, 15, 2, 4).Narrative, "The poison on your Arrows adds 4 (4) Poison damage")
}

// Antitoxin, Perfume and the Climber's Kit work on the character itself (I08, I09, I11).
func TestIntegrationGearOnYourself(t *testing.T) {
	f, _ := newRogueTable(t, 4)
	antitoxin, perfume, kit := f.gear("Antitoxin", 2), f.gear("Perfume", 1), f.gear("Climber's Kit", 1)
	has(t, f.uses(useGear(antitoxin, "drink"), uuid.Nil).Narrative, "You use the Antitoxin.")
	has(t, f.uses(useGear(perfume, "apply"), uuid.Nil).Narrative, "You use the Perfume.")
	if p := f.previewIntent(useGear(antitoxin, "drink")); !p.Available || !strings.Contains(strings.Join(p.Options, " "), "It still works on you.") {
		t.Fatalf("a second dose: %+v", p)
	}

	// The kit ties the character to its anchor until it is undone.
	has(t, f.uses(useGear(kit, "anchor"), uuid.Nil).Narrative, "You anchor yourself with the Climber's Kit.")
	f.refused(useGear(kit, "anchor"), "You are anchored already.")
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.toughens()
	f.foeAt(30)
	for range 5 {
		f.act(combat.EncounterRetreat, "", uuid.Nil)
	}
	f.refused(game.ActionIntent{Kind: combat.EncounterRetreat}, "Your Climber's Kit holds you within 25 feet of its anchor. Undo the anchor as a Bonus Action first.")
	f.uses(useGear(kit, "undo"), uuid.Nil)
	f.act(combat.EncounterEndTurn, "", uuid.Nil)
	f.refused(useGear(kit, "undo"), "You aren't anchored here.")
	if f.quantity(kit) != 1 || f.encounter().Anchor != nil {
		t.Fatal("the kit isn't used up, and its anchor is gone")
	}
}

// A Healer's Kit stabilizes a companion without a check (I11).
func TestIntegrationHealersKitOnACompanion(t *testing.T) {
	s := newSceneTable(t, "paladin", 10, false, nil)
	kit := s.gear("Healer's Kit", 1)
	s.party("Ash", 0, 40)
	s.exec(`UPDATE player_characters SET stats=stats||$2::jsonb WHERE id=$1`, s.names["Ash"], dying)
	s.featureTable.refused(useGear(kit, "stabilize"), "No Unconscious character with 0 Hit Points is within 5 feet.")
	s.near(5, "Ash")
	has(t, s.featureTable.uses(useGear(kit, "stabilize"), s.names["Ash"]).Narrative, "Ash is Stable at 0 Hit Points.")
	if uses := s.number(`SELECT (properties->>'srd521_healers_kit_uses')::int FROM items WHERE id=$1`, kit); uses != 9 {
		t.Fatalf("%d uses left", uses)
	}
	s.featureTable.refused(useGear(kit, "stabilize"), "No Unconscious character")
}

// Acid also eats at a thing of the scene, which fails its save, and a creature that would
// rather cut the Net than break out of it does so (I08).
func TestIntegrationThrownGearOnThings(t *testing.T) {
	f, _ := newRogueTable(t, 4)
	acid := f.gear("Acid", 1)
	chest := f.things(aThing("Oak chest", "wood", "small", false, 15, nil))["Oak chest"]
	has(t, f.uses(useGear(acid, "throw"), chest, 5, 6).Narrative, "You throw the Acid at the Oak chest (5 + 6), which takes 11 acid damage; it breaks.")
	if f.quantity(acid) != 0 {
		t.Fatal("the vial is still there")
	}

	table := ruledTable{f}
	net := f.gear("Net", 1)
	scout := table.ruled("scout", 5, "Wick")[0]
	f.act(combat.EncounterStart, "", scout, 18, 1)
	has(t, f.uses(useGear(net, "throw"), scout, 2).Narrative, "it has the Restrained condition until it escapes")
	has(t, f.act(combat.EncounterEndTurn, "", uuid.Nil, 18, 17, 3).Narrative, "Wick attacks the Net that it is in", "which cuts it open. Wick is free.")
	if left := f.leftGear(); len(left) != 0 {
		t.Fatalf("the Net is ruined: %+v", left)
	}
}

// A Thief uses gear as a Bonus Action, and the Climber's Kit ends a long fall (I08, I09).
func TestIntegrationFastGearAndAnchoredFall(t *testing.T) {
	f := newThiefTable(t, 4, true)
	bearings, kit := f.gear("Ball Bearings", 1), f.gear("Climber's Kit", 1)
	f.uses(useGear(kit, "anchor"), uuid.Nil)
	no, height := false, 80
	fall, err := f.featureEngine().DeclareFall(t.Context(), f.campaign, testUserID, f.actor, game.DeclaredFall{Landing: srd521.FallWater, Flying: &no, OntoCreature: &no, FallPrevention: &no, HeightFeet: &height})
	f.must(err)
	p := f.previewIntent(game.ActionIntent{Kind: srd521.FallResolve, EntryID: fall.ID})
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "The anchor of your Climber's Kit stops the fall after 25 feet.") {
		t.Fatalf("the fall: %s %q", p.Reason, p.Options)
	}
	if r := receiptAs[srd521.FallReceipt](t, f.roll(f.request(p, uuid.Nil), 1, 1)); r.HeightFeet != 25 || r.Damage != 2 || r.Landing != srd521.FallSolid {
		t.Fatalf("fell: %+v", r)
	}
	f.uses(useGear(kit, "undo"), uuid.Nil)

	f.exec(`UPDATE player_characters SET hp=max_hp,stats=stats-'srd521_conditions' WHERE id=$1`, f.actor)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.refused(useGear(bearings, "spill:handy"), "")
	f.uses(useGear(bearings, "spill:"+srd521.FastHandsEntry), uuid.Nil)
	if b := f.encounter().Budget; !b.Action || b.BonusAction {
		t.Fatalf("budget: %+v", b)
	}
}

// Every vessel holds water, a full one holds nothing else, and a container holds things (I13).
func TestIntegrationVessels(t *testing.T) {
	f, _ := newRogueTable(t, 4)
	bucket, torch, chest := f.gear("Bucket", 1), f.gear("Torch", 3), f.gear("Chest", 1)
	pack := func(bag uuid.UUID, items ...uuid.UUID) game.ActionIntent {
		return game.ActionIntent{Kind: srd521.BackpackStore, EntryID: bag.String(), Load: &game.LoadSelection{Items: items, Animals: []uuid.UUID{}}}
	}
	f.refused(useGear(bucket, "pour-out"), "")
	has(t, f.uses(useGear(bucket, "fill"), uuid.Nil).Narrative, "Bucket", "half a cubic foot")
	f.refused(useGear(bucket, "fill"), "")
	f.refused(pack(bucket, torch), "Pour the water out of the Bucket first.")
	f.refused(pack(chest, bucket), "Empty the Bucket before you pack it.")
	has(t, f.uses(useGear(bucket, "pour-out"), uuid.Nil).Narrative, "Bucket")
	has(t, f.uses(pack(chest, bucket, torch), uuid.Nil).Narrative, "You pack the Chest: ")
	f.refused(useGear(bucket, "fill"), "You don't have that at hand.")
	has(t, f.uses(pack(chest), uuid.Nil).Narrative, "You empty the Chest.")
}

// What a check, a noise or some time settles goes to the storyteller (I08, I10).
func TestIntegrationToldGear(t *testing.T) {
	f, _ := newRogueTable(t, 4)
	hook, rope, bell, shovel, tackle := f.gear("Grappling Hook", 1), f.gear("Rope", 1), f.gear("Bell", 1), f.gear("Shovel", 1), f.gear("Block and Tackle", 1)
	has(t, f.uses(useGear(hook, "hook"), uuid.Nil, 15).Narrative, "The Grappling Hook catches on, up to 50 feet away. The Rope tied to it can be climbed.")
	has(t, f.uses(useGear(hook, "hook"), uuid.Nil, 1).Narrative, "The Grappling Hook doesn't catch.")
	has(t, f.uses(useGear(rope, "knot"), uuid.Nil, 15).Narrative, "You tie the Rope in a knot that holds.")
	has(t, f.uses(useGear(bell, "ring"), uuid.Nil).Narrative, "You ring the Bell.")
	before := f.clock()
	has(t, f.uses(useGear(shovel, "dig"), uuid.Nil).Narrative, "You dig for 1 hour.")
	if after := f.clock(); after != before+3600 {
		t.Fatalf("the hole took %d seconds", after-before)
	}
	has(t, f.uses(useGear(tackle, "hoist"), uuid.Nil).Narrative, "you can hoist up to")
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.refused(useGear(shovel, "dig"), "There is no time for that in a fight.")
	f.uses(useGear(bell, "ring"), uuid.Nil)
	f.refused(useGear(hook, "hook"), "")
}

// One Torch comes off its stack, burns for an hour in all, and is a weapon for as long
// as it does (I10).
func TestIntegrationTorchesAndLanterns(t *testing.T) {
	f, dagger := newRogueTable(t, 5)
	f.gear("Tinderbox", 1)
	torches, lantern := f.gear("Torch", 10), f.gear("Lantern, Hooded", 1)
	f.exec(`UPDATE items SET equipped=false WHERE id=$1`, dagger)
	emitter := func() *game.LightEmitter {
		t.Helper()
		_, pc, err := game.ReadActionSnapshot(t.Context(), testPool, f.campaign, f.actor, testUserID, false)
		f.must(err)
		e, err := game.ReadCarriedIllumination(t.Context(), testPool, f.campaign, pc, f.clock(), false)
		f.must(err)
		return e
	}
	later := func(minutes int) {
		t.Helper()
		f.exec(`UPDATE campaign_time SET hour=hour+(minute+$2::int)/60,minute=(minute+$2::int)%60 WHERE campaign_id=$1`, f.campaign, minutes)
	}
	f.exec(`INSERT INTO campaign_time(campaign_id,day,hour,minute,second) VALUES($1,1,8,0,0) ON CONFLICT(campaign_id) DO UPDATE SET day=1,hour=8,minute=0,second=0`, f.campaign)

	f.refused(lampIntent(torches, false), "")
	p := f.previewIntent(lampIntent(torches, true))
	has(t, strings.Join(p.Options, " "), "Light the Torch with the Tinderbox as a Bonus Action: Bright Light for 20 feet and Dim Light for 20 feet more. It burns for 1 hour.", "1 Fire damage on a hit", "The other 9 stay unlit.")
	f.rollsBack(f.request(p, uuid.Nil), nil, [2]string{"items", "INSERT"}, [2]string{"items", "UPDATE"}, [2]string{"session_logs", "INSERT"})
	request, result := f.races(f.request(p, uuid.Nil))
	f.replays(request, result)
	var torch uuid.UUID
	f.must(testPool.QueryRow(t.Context(), `SELECT id FROM items WHERE campaign_id=$1 AND name='Torch' AND quantity=1`, f.campaign).Scan(&torch))
	if e := emitter(); f.quantity(torches) != 9 || e == nil || e.BrightFeet != 20 || e.DimFeet != 20 {
		t.Fatalf("%d torches left, light %+v", f.quantity(torches), e)
	}
	f.refused(lampIntent(torch, true), "It is already burning.")
	later(40)
	has(t, f.uses(lampIntent(torch, false), uuid.Nil).Narrative, "The Torch is out")
	later(120)
	if emitter() != nil {
		t.Fatal("a Torch that is out gives light")
	}
	has(t, strings.Join(f.previewIntent(lampIntent(torch, true)).Options, " "), "It burns for 20 minutes.")
	f.refused(attackIntent(torch), "")
	f.uses(lampIntent(torch, true), uuid.Nil)

	// The Hooded Lantern as the catalogue names it.
	f.refused(lampIntent(lantern, true), "needs one flask of Oil")
	f.gear("Oil", 1)
	f.uses(lampIntent(lantern, true), uuid.Nil)
	if e := emitter(); e == nil || e.BrightFeet != 30 || e.DimFeet != 30 {
		t.Fatalf("lantern light %+v", e)
	}

	f.spellWolf(5)
	f.toughens()
	attack := f.previewIntent(attackIntent(torch))
	has(t, strings.Join(attack.Options, " "), "Torch, one hand, melee, reach 5 feet: 1 fire, and no more on a critical hit.")
	hit := receiptAs[srd521.AttackReceipt](t, f.roll(f.request(attack, f.target), 15))
	if hit.Damage != 1 || hit.DamageType != "fire" || f.foeHP() != 199 {
		t.Fatalf("a Torch's hit: %+v, foe at %d", hit, f.foeHP())
	}
	later(20)
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	f.refused(attackIntent(torch), "The Torch isn't burning")
	f.refused(lampIntent(torch, true), "It has burnt out.")
}
