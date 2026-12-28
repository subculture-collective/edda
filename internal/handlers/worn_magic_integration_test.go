//go:build integration

package handlers_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// wearsMagic gives the character a magic item that it has on, or in hand, and is
// attuned to. base is the weapon, armor or Shield it is made from, or "".
func (f *featureTable) wearsMagic(family, base string) uuid.UUID {
	f.t.Helper()
	kind := "misc"
	if base != "" {
		kind = "weapon"
		if srd521.IsWearable(base) {
			kind = "armor"
		}
	}
	id := f.magic(srd521.ItemLabel(family), kind, "rare", boughtMagic(family, "standard", base))
	f.exec(`UPDATE items SET equipped=true,properties=properties||'{"srd521_attuned":true}' WHERE id=$1`, id)
	return id
}

// #2357 I36: a creature searching for whoever hides in a Cloak of Elvenkind rolls its
// Perception check with Disadvantage.
func TestIntegrationCloakOfElvenkindHides(t *testing.T) {
	f, _ := newRogueTable(t, 5)
	f.wearsMagic(srd521.CloakOfElvenkindID, "")
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.behind("total", false)
	f.act(combat.EncounterHide, "", uuid.Nil, 15, 9) // Advantage of its own
	f.waitsFor("a Wisdom (Perception) check with Disadvantage (Cloak of Elvenkind)")
	missed := f.act(combat.EncounterEndTurn, "", uuid.Nil, 20, 2)
	if !strings.Contains(missed.Narrative, "Wisdom (Perception) 7 with Disadvantage (Cloak of Elvenkind)") || f.playerActor().Hidden == nil {
		t.Fatalf("the search: %s", missed.Narrative)
	}
}

// #2357 I36: a Lantern of Revealing is a lit lantern whose Bright Light shows what is
// Invisible, until its hood comes down with a Utilize action.
func TestIntegrationLanternOfRevealing(t *testing.T) {
	f, dagger := newRogueTable(t, 5)
	lantern := f.magic("Lantern of Revealing", "misc", "uncommon", boughtMagic(srd521.LanternOfRevealingID, "standard", ""))
	f.gear("Tinderbox", 1)
	f.gear("Oil", 2)
	lamp := func(mode string) game.ActionIntent {
		return game.ActionIntent{Kind: srd521.ItemUse, EntryID: lantern.String() + ":lamp-" + mode}
	}
	lit := f.previewIntent(lamp("ignite"))
	if !lit.Available || !strings.Contains(strings.Join(lit.Options, " "), "Invisible creatures and objects in its Bright Light are visible.") {
		t.Fatalf("lighting it: %s %q", lit.Reason, lit.Options)
	}
	if r := f.act(srd521.ItemUse, lamp("ignite").EntryID, uuid.Nil); !strings.Contains(r.Narrative, "The Lantern of Revealing is lit") {
		t.Fatal(r.Narrative)
	}
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		foe := &e.Actors[slices.IndexFunc(e.Actors, func(a combat.EncounterActor) bool { return a.ID == f.target })]
		conditions, _ := foe.Conditions.WithInstance(srd521.ConditionInstance{ID: "unseen", Condition: srd521.ConditionInvisible, Source: "srd-5.2.1:content/spells/invisibility"})
		foe.Conditions = conditions
		return nil
	})
	again := func() { f.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.Budget.Action = true; return nil }) }
	f.act(srd521.MartialAttack, dagger.String(), f.target, 2) // one d20: seen in its light
	again()
	hood := f.previewIntent(lamp("lower"))
	if !hood.Available || len(hood.Costs) != 1 || hood.Costs[0].ResourceID != "utilize-action" {
		t.Fatalf("the hood: %s %+v", hood.Reason, hood.Costs)
	}
	if r := f.act(srd521.ItemUse, lamp("lower").EntryID, uuid.Nil); !strings.Contains(r.Narrative, "The Lantern of Revealing hood is lowered (Utilize action)") || f.encounter().Budget.Action {
		t.Fatal(r.Narrative)
	}
	again()
	f.act(srd521.MartialAttack, dagger.String(), f.target, 2, 3) // two: Invisible again
}

// #2357 I19: a Weapon of Warning gives its owner and the allies within 30 feet Advantage
// on Initiative, even in the sheath, and nothing once it is packed away.
func TestIntegrationWeaponOfWarning(t *testing.T) {
	s := storyMagicTable(t, "cleric")
	s.meets("Bram", "Mara")
	s.befriends(map[string]string{"Mara": "guard"})
	s.disclose("Bram")
	s.admit("guard", s.names["Bram"], 20, "none")
	weapon := s.magic("Spear of Warning", "weapon", "uncommon", boughtMagic(srd521.WeaponOfWarningID, "standard", "spear"))
	warned := func() bool {
		return strings.Contains(strings.Join(s.previewIntent(game.ActionIntent{Kind: combat.EncounterStart}).Options, " "), "Spear of Warning: you and your allies within 30 feet have Advantage on Initiative rolls.")
	}
	if warned() {
		t.Fatal("without attunement")
	}
	s.exec(`UPDATE items SET properties=properties||'{"srd521_attuned":true}' WHERE id=$1`, weapon)
	s.item("Backpack", fmt.Sprintf(`{"srd521_item":%q,"srd521_backpack_contents":[%q]}`, srd521.BackpackIdentity, weapon), false)
	s.exec(`UPDATE items SET rarity='common' WHERE campaign_id=$1 AND name='Backpack'`, s.campaign)
	if warned() {
		t.Fatal("in the pack")
	}
	s.exec(`DELETE FROM items WHERE campaign_id=$1 AND name='Backpack'`, s.campaign)
	if !warned() {
		t.Fatal("no Advantage from the sheathed spear")
	}
	// Two dice each for the character and its ally, one for the foe.
	s.featureTable.act(combat.EncounterStart, "", s.names["Bram"], 3, 18, 5, 4, 17)
	e := s.encounter()
	for _, a := range e.Actors {
		if a.ID == s.names["Mara"] && a.InitiativeDie != 17 || a.ID == s.names["Bram"] && a.InitiativeDie != 5 || a.Player && (a.InitiativeDie != 18 || !slices.Contains(a.InitiativeRoll.Advantage, "Spear of Warning")) {
			t.Errorf("%s rolled %d: %+v", a.Name, a.InitiativeDie, a.InitiativeRoll)
		}
	}
}

// #2357 I36, I28: the Gem of Seeing gives Truesight for ten minutes, and a Ring of Mind
// Shielding can be made imperceptible and perceptible again.
func TestIntegrationGemOfSeeingAndMindShielding(t *testing.T) {
	f, _ := newRogueTable(t, 5)
	gem, ring := f.wearsMagic(srd521.GemOfSeeingID, ""), f.wearsMagic(srd521.RingOfMindShieldingID, "")
	truesight := func() int {
		feet := 0
		for _, s := range f.sheet().Senses {
			if s.ID == srd521.TruesightSense {
				feet = s.Feet
			}
		}
		return feet
	}
	if truesight() != 0 {
		t.Fatal("before the gem is used")
	}
	if r := f.act(srd521.ItemUse, gem.String(), uuid.Nil); !strings.Contains(r.Narrative, "Charges left: 2.") || truesight() != 120 {
		t.Fatalf("%s: %d feet", r.Narrative, truesight())
	}
	f.advance(0, 11)
	if truesight() != 0 {
		t.Fatal("ten minutes later")
	}
	if r := f.act(srd521.ItemUse, ring.String(), uuid.Nil); !strings.Contains(r.Narrative, "make the ring imperceptible") {
		t.Fatal(r.Narrative)
	}
	if r := f.act(srd521.ItemUse, ring.String(), uuid.Nil); !strings.Contains(r.Narrative, "the ring can be perceived again") {
		t.Fatal(r.Narrative)
	}
}

// #2357 I34: Boots of the Winterlands keep ice and snow from slowing whoever wears them.
func TestIntegrationBootsOfTheWinterlands(t *testing.T) {
	f, _ := newRogueTable(t, 5)
	boots := f.wearsMagic(srd521.BootsOfWinterlandsID, "")
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	slow := func() bool {
		var difficult bool
		f.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
			e.Hail = &combat.SpellHail{CasterID: f.target, Round: 9, Members: []uuid.UUID{f.actor}}
			difficult = e.Difficult(f.actor)
			e.Hail = nil
			return nil
		})
		return difficult
	}
	f.act(combat.EncounterDash, "", uuid.Nil)
	if slow() {
		t.Fatal("the hail slows the boots")
	}
	f.exec(`UPDATE items SET equipped=false WHERE id=$1`, boots)
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	if !slow() {
		t.Fatal("nothing slows bare feet")
	}
}

// #2357 I34: Boots of Speed double their wearer's Speed and hinder Opportunity Attacks,
// for ten minutes in all until a Long Rest.
func TestIntegrationBootsOfSpeed(t *testing.T) {
	f, _ := newRogueTable(t, 5)
	boots := f.wearsMagic(srd521.BootsOfSpeedID, "")
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	speed := f.encounter().Budget.Movement
	started := f.act(srd521.ItemUse, boots.String(), uuid.Nil)
	if e := f.encounter(); !strings.Contains(started.Narrative, "They work for 10 minutes more until a Long Rest.") || e.Budget.Movement != 2*speed || e.Budget.BonusAction || !e.Budget.Action {
		t.Fatalf("started: %s %+v", started.Narrative, e.Budget)
	}
	step := game.ActionIntent{Kind: combat.EncounterRetreat}
	if p := f.previewIntent(step); !strings.Contains(strings.Join(p.Options, " "), "one melee attack against you, with Disadvantage (Boots of Speed)") {
		t.Fatalf("the step away: %s %q", p.Reason, p.Options)
	}
	if away := f.act(step.Kind, "", uuid.Nil, 19, 1); !strings.Contains(away.Narrative, "Boots of Speed") && f.encounter().Budget.Movement != 2*speed-5 {
		t.Fatalf("the Opportunity Attack: %s", away.Narrative)
	}
	// The wolf comes after it, and the boots go on at the next turn.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	if e := f.encounter(); e.Budget.Movement != 2*speed {
		t.Fatalf("the next turn: %+v", e.Budget)
	}
	stopped := f.act(srd521.ItemUse, boots.String(), uuid.Nil)
	if !strings.Contains(stopped.Narrative, "your Speed is no longer doubled") || f.encounter().Budget.Movement != speed {
		t.Fatalf("stopped: %s", stopped.Narrative)
	}
	if left := f.itemProperty(boots, srd521.ItemLeftKey); left == "0" || left == "600" || left == "" {
		t.Fatalf("left: %q", left)
	}
}

// Boots of Speed that have run their ten minutes wait for a Long Rest.
func TestIntegrationBootsOfSpeedRest(t *testing.T) {
	f, _ := newRogueTable(t, 5)
	boots := f.wearsMagic(srd521.BootsOfSpeedID, "")
	use := game.ActionIntent{Kind: srd521.ItemUse, EntryID: boots.String()}
	f.act(srd521.ItemUse, boots.String(), uuid.Nil)
	f.advance(0, 4)
	f.act(srd521.ItemUse, boots.String(), uuid.Nil)
	if p := f.previewIntent(use); !p.Available || !slices.Contains(p.Options, "Left until a Long Rest: 6 minutes.") {
		t.Fatalf("after four minutes: %s %q", p.Reason, p.Options)
	}
	f.act(srd521.ItemUse, boots.String(), uuid.Nil)
	f.advance(0, 7)
	f.refused(use, "they work again once you finish a Long Rest")
	f.act(srd521.LongRest, "", uuid.Nil)
	if p := f.previewIntent(use); !p.Available || f.itemProperty(boots, srd521.ItemLeftKey) != "" {
		t.Fatalf("after the rest: %s", p.Reason)
	}
}

// #2357 I37: a Cloak of Displacement gives attackers Disadvantage until its wearer
// takes damage, and again from the start of the wearer's next turn.
func TestIntegrationCloakOfDisplacement(t *testing.T) {
	f, _ := newRogueTable(t, 4) // no Uncanny Dodge yet
	f.wearsMagic(srd521.CloakOfDisplacementID, "")
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.waitsFor("Disadvantage on the NPC's first attack roll (Cloak of Displacement).")
	missed := f.act(combat.EncounterEndTurn, "", uuid.Nil, 20, 1)
	if f.playerActor().DisplacementOff {
		t.Fatalf("a miss stops it: %s", missed.Narrative)
	}
	hit := f.act(combat.EncounterEndTurn, "", uuid.Nil, 19, 18, 1)
	// The wolf's turn is over and the wearer's has begun, so the cloak works again.
	if !strings.Contains(hit.Narrative, "Cloak of Displacement") || f.playerActor().DisplacementOff {
		t.Fatalf("hit: %s", hit.Narrative)
	}
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		e.StopDisplacement(f.actor)
		if a, err := e.IncomingAttack(); err != nil || len(a.Disadvantage) != 0 {
			t.Errorf("after damage: %+v %v", a, err)
		}
		return nil
	})
}

// #2357 I17: Glamoured Studded Leather takes another look with a Bonus Action, needs no
// attunement, and looks like itself once it is off.
func TestIntegrationGlamouredStuddedLeather(t *testing.T) {
	s := storyMagicTable(t, "cleric")
	f := s.featureTable
	armor := f.magic("Glamoured Studded Leather", "armor", "rare", boughtMagic(srd521.GlamouredLeatherID, "standard", "studded-leather-armor"))
	use := game.ActionIntent{Kind: srd521.ItemUse, EntryID: armor.String()}
	f.refused(use, "Put on the Glamoured Studded Leather")
	var old uuid.UUID
	f.must(testPool.QueryRow(context.Background(), `SELECT id FROM items WHERE player_character_id=$1 AND item_type='armor' AND equipped AND properties->>'srd521_id'<>'shield'`, f.actor).Scan(&old))
	f.act(srd521.EquipmentRemove, old.String(), uuid.Nil)
	f.act(srd521.EquipmentEquip, armor.String(), uuid.Nil)
	if p := f.previewIntent(use); !p.Available || p.Costs[0].ResourceID != "bonus-action" {
		t.Fatalf("%s %+v", p.Reason, p.Costs)
	}
	f.act(use.Kind, use.EntryID, uuid.Nil)
	look := "Glamoured Studded Leather in use: the armor has the look its wearer gave it"
	shows := func() bool {
		return slices.ContainsFunc(f.sheet().Capabilities, func(c srd521.Capability) bool { return strings.HasPrefix(c.Label, look) })
	}
	if !shows() {
		t.Fatal("no new look on the sheet")
	}
	f.act(use.Kind, use.EntryID, uuid.Nil)
	if shows() {
		t.Fatal("the look stays")
	}
}

// #2357 I37: Gloves of Missile Snaring weaken an arrow with a Reaction, when a hand is
// free.
func TestIntegrationGlovesOfMissileSnaring(t *testing.T) {
	s := storyMagicTable(t, "cleric")
	s.wearsMagic(srd521.GlovesOfSnaringID, "")
	s.meets("Bones")
	s.against(60, map[string]string{"Bones": "skeleton"})
	hit := s.featureTable.act(combat.EncounterEndTurn, "", uuid.Nil, 20, 6, 6)
	if !strings.Contains(hit.Narrative, "Use your Gloves of Missile Snaring or decline it") {
		t.Fatalf("no window: %s", hit.Narrative)
	}
	snare := game.ActionIntent{Kind: combat.EncounterSnare}
	if p := s.previewIntent(snare); !p.Available || p.Costs[0].ResourceID != "reaction" {
		t.Fatalf("%s %+v", p.Reason, p.Costs)
	}
	caught := s.featureTable.act(snare.Kind, "", uuid.Nil, 10)
	if !strings.Contains(caught.Narrative, "Gloves of Missile Snaring: d10 10 +1 (Dexterity) = 11; the damage drops from 15 to 4") || s.encounter().Reaction.Available != true {
		t.Fatal(caught.Narrative)
	}
	// The Reaction is back on its own turn. A plain hit is caught.
	s.featureTable.act(combat.EncounterEndTurn, "", uuid.Nil, 19, 1)
	if caught = s.featureTable.act(snare.Kind, "", uuid.Nil, 9); !strings.Contains(caught.Narrative, "You catch the missile in your free hand.") {
		t.Fatal(caught.Narrative)
	}
	// Without a free hand nothing waits.
	s.alsoEquip("mace", "Second Mace")
	s.alsoEquip("mace", "Third Mace")
	if hit = s.featureTable.act(combat.EncounterEndTurn, "", uuid.Nil, 19, 1); s.encounter().Reaction.Pending != nil {
		t.Fatal(hit.Narrative)
	}
}

// #2357 I17: an Arrow-Catching Shield adds 2 to the Armor Class against ranged attack
// rolls, and draws a hit on a companion beside its bearer.
func TestIntegrationArrowCatchingShield(t *testing.T) {
	s := storyMagicTable(t, "cleric")
	shield := s.magic("Arrow-Catching Shield", "armor", "rare", boughtMagic(srd521.ArrowCatchingShieldID, "standard", "shield"))
	s.exec(`UPDATE items SET properties=properties||'{"srd521_attuned":true}' WHERE id=$1`, shield)
	s.featureTable.act(srd521.EquipmentEquip, shield.String(), uuid.Nil)
	if ac := s.sheet().Defenses["armor-class"].Value; ac != 16 {
		t.Fatalf("Armor Class %d", ac)
	}
	s.meets("Bram", "Mara")
	s.befriends(map[string]string{"Mara": "guard"})
	s.against(60, map[string]string{"Bram": "bandit"})
	// A total of 17 hits an Armor Class of 16, and misses 18.
	if shot := s.featureTable.act(combat.EncounterEndTurn, "", uuid.Nil, 14); !strings.Contains(shot.Narrative, "Light Crossbow: miss (d20 14 + 3 = 17)") {
		t.Fatal(shot.Narrative)
	}
	// Bram can't see the player any more and shoots at the guard beside them: a 20 still
	// hits, and the player takes it.
	hides := func() {
		s.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
			e.Place(s.names["Mara"], 5)
			e.SpaceOf(s.names["Bram"]).Cover = "total"
			return nil
		})
	}
	hides()
	if p := s.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}); !strings.Contains(strings.Join(p.Options, " "), "shoots at Mara") {
		t.Fatalf("%q", p.Options)
	}
	hit := s.featureTable.act(combat.EncounterEndTurn, "", uuid.Nil, 19, 4)
	if want := "Take the attack on yourself with your Arrow-Catching Shield or decline"; !strings.Contains(hit.Narrative, want) || !strings.Contains(hit.Narrative, "Light Crossbow: hit on Mara (d20 19 + 3 = 22)") {
		t.Fatal(hit.Narrative)
	}
	hp := s.number(`SELECT hp FROM npcs WHERE id=$1`, s.names["Mara"])
	taken := s.featureTable.act(combat.EncounterCatchArrow, "", uuid.Nil)
	if !strings.Contains(taken.Narrative, "Arrow-Catching Shield: the attack on Mara turns to you, with its total of 22 against your Armor Class 18") {
		t.Fatal(taken.Narrative)
	}
	if now := s.number(`SELECT hp FROM npcs WHERE id=$1`, s.names["Mara"]); now != hp {
		t.Fatalf("Mara has %d of %d", now, hp)
	}
	// Declined, the guard takes it.
	hides()
	s.featureTable.act(combat.EncounterEndTurn, "", uuid.Nil, 19, 4)
	s.featureTable.act(combat.EncounterDecline, "", uuid.Nil)
	if now := s.number(`SELECT hp FROM npcs WHERE id=$1`, s.names["Mara"]); now >= hp {
		t.Fatalf("Mara has %d of %d", now, hp)
	}
}

// #2357 I37: a Scarab of Protection turns a failed save against an Undead into a success
// for a Reaction and a charge, and crumbles with its last one.
func TestIntegrationScarabOfProtection(t *testing.T) {
	s := storyMagicTable(t, "cleric")
	ac := s.sheet().Defenses["armor-class"].Value
	scarab := s.wearsMagic(srd521.ScarabOfProtectionID, "")
	if got := s.sheet().Defenses["armor-class"].Value; got != ac+1 {
		t.Fatalf("Armor Class %d, was %d", got, ac)
	}
	s.exec(`UPDATE items SET properties=properties||'{"srd521_charges":2}' WHERE id=$1`, scarab)
	s.meets("Bram")
	// The Ghast's Stench asks for a save as the fight starts.
	if told := s.against(5, map[string]string{"Bram": "ghast"}); !strings.Contains(told, "Constitution saving throw against Bram failed") {
		t.Fatal(told)
	}
	answer := game.ActionIntent{Kind: srd521.FailedSaveChoice, EntryID: srd521.FailedSaveScarab}
	if p := s.previewIntent(answer); !p.Available || p.Costs[0].ResourceID != "reaction" {
		t.Fatalf("%s %+v", p.Reason, p.Costs)
	}
	saved := s.featureTable.act(answer.Kind, answer.EntryID, uuid.Nil)
	if !strings.Contains(saved.Narrative, "Reaction: the Scarab of Protection turns the failed save") || !strings.Contains(saved.Narrative, "has 1 left") || s.itemProperty(scarab, srd521.ItemChargesKey) != "1" {
		t.Fatal(saved.Narrative)
	}
	// Without a Reaction the next failure stands. Its Claw paralyzes, and a turn later the
	// last charge stops that and destroys the scarab.
	s.featureTable.act(combat.EncounterEndTurn, "", uuid.Nil, 2)
	claw := s.featureTable.act(combat.EncounterEndTurn, "", uuid.Nil, 19, 3, 3, 1)
	if !strings.Contains(claw.Narrative, "Constitution saving throw against Bram failed") {
		t.Fatal(claw.Narrative)
	}
	last := s.featureTable.act(answer.Kind, answer.EntryID, uuid.Nil)
	if !strings.Contains(last.Narrative, "spends its last charge and crumbles into powder") || strings.Contains(last.Narrative, "Paralyzed") {
		t.Fatal(last.Narrative)
	}
	if s.number(`SELECT count(*) FROM items WHERE id=$1`, scarab) != 0 {
		t.Fatal("the scarab is still there")
	}
	if got := s.sheet().Defenses["armor-class"].Value; got != ac {
		t.Fatalf("Armor Class %d, was %d", got, ac)
	}
}

// #2357 I37: a Cloak of Arachnida gives Resistance to Poison and a Climb Speed, casts a
// Web twice as large once a day, and no web holds its wearer.
func TestIntegrationCloakOfArachnida(t *testing.T) {
	s := travelTable(t, "cleric")
	cloak := s.wearsMagic(srd521.CloakOfArachnidaID, "")
	sheet := s.sheet()
	if !slices.ContainsFunc(sheet.Resistances, func(r srd521.ResistanceSource) bool {
		return r.DamageType == "poison" && r.Name == "Cloak of Arachnida"
	}) || sheet.ClimbSpeed == 0 {
		t.Fatalf("%+v climb %d", sheet.Resistances, sheet.ClimbSpeed)
	}
	s.against(20, map[string]string{"Bram": "brown-bear"})
	cast := chargeIntent(srd521.WebSpell, cloak, 0)
	s.must(s.answer(s.shown(cast).SceneForm, game.SceneAnswers{"inside": {"Bram", "me"}, "anchor": {srd521.WebAnchored}}))
	p := s.previewIntent(cast)
	has(t, strings.Join(p.Options, " "), "two 20-foot Cubes side by side", "save DC 13")
	s.roll(s.request(p, s.actor))
	s.ends(1, 20)
	if s.playerActor().Has(srd521.ConditionRestrained) {
		t.Fatal("the webs hold the wearer")
	}
	s.refused(cast, "until the next dawn")
	// Without the cloak they do.
	s.exec(`UPDATE items SET equipped=false WHERE id=$1`, cloak)
	has(t, s.ends(1, 1, 1, 1, 1, 1), "New Cleric fails the Dexterity save against Web")
	if !s.playerActor().Has(srd521.ConditionRestrained) {
		t.Fatal("nothing holds the character")
	}
}

func TestIntegrationRobeOfEyes(t *testing.T) {
	s := travelTable(t, "cleric", srd521.DaylightSpell)
	s.hold(srd521.LightSpell)
	robe := s.wearsMagic(srd521.RobeOfEyesID, "")
	stick := s.item("Stick", `{}`, false)
	light := castIntent("light:blue", 0)
	p := s.previewIntent(light)
	has(t, strings.Join(p.Options, " "), "On Robe of Eyes: It blinds you for 1 minute", "DC 11")
	if text := s.roll(s.request(p, stick)).Narrative; strings.Contains(text, "blind") {
		t.Fatal(text)
	}
	// Outside a fight the saves of the whole minute are rolled at once.
	text := s.roll(s.request(s.previewIntent(light), robe), 1, 1, 20).Narrative
	has(t, text, "The light blinds the eyes of your robe", "for 18 seconds", "DC 11")
	blind := func() bool {
		return s.number(`SELECT count(*) FROM player_characters WHERE id=$1 AND stats->>'srd521_conditions' LIKE '%'||$2||'%'`, s.actor, srd521.RobeOfEyesSource) > 0
	}
	if !blind() {
		t.Fatal("the robe's wearer sees")
	}
	s.advance(0, 1)
	if blind() {
		t.Fatal("still blind after a minute")
	}
	// What a fight starts with ends in it.
	s.roll(s.request(s.previewIntent(light), robe), 1, 1, 1, 1, 1, 1, 1, 1, 1, 1)
	s.against(60, map[string]string{"Bram": "brown-bear"})
	if !s.playerActor().Has(srd521.ConditionBlinded) {
		t.Fatal("the fight forgot the blindness")
	}
	for round := 0; s.playerActor().Has(srd521.ConditionBlinded); round++ {
		if round > 10 {
			t.Fatal("the blindness never ends")
		}
		s.round(1)
	}
}

func TestIntegrationRobeOfEyesInDaylight(t *testing.T) {
	s := travelTable(t, "cleric", srd521.DaylightSpell)
	s.wearsMagic(srd521.RobeOfEyesID, "")
	s.against(60, map[string]string{"Bram": "brown-bear"})
	far := s.lands(srd521.DaylightSpell, 3, game.SceneAnswers{"distance_feet": {"30"}, "bright": {"me"}})
	if strings.Contains(far, "robe") {
		t.Fatal(far)
	}
	s.round(1)
	near := s.lands(srd521.DaylightSpell, 3, game.SceneAnswers{"distance_feet": {"5"}, "bright": {"me"}})
	has(t, near, "The light blinds the eyes of your robe", "DC 15")
	if !s.playerActor().Has(srd521.ConditionBlinded) {
		t.Fatal("not blinded")
	}
	has(t, s.round(1), "fails the repeated Constitution save and stays Blinded")
	has(t, s.round(20), "succeeds on the repeated Constitution save", "the glare on the Robe of Eyes ends on it")
	if s.playerActor().Has(srd521.ConditionBlinded) {
		t.Fatal("still blinded")
	}
}

func TestIntegrationPeriaptAgainstPoisonSuppresses(t *testing.T) {
	s := travelTable(t, "cleric")
	const venom = "srd-5.2.1:content/test/venom"
	if !s.featureTable.suffers(srd521.ConditionPoisoned, venom) {
		t.Fatal("nothing poisons the character")
	}
	periapt := s.wearsMagic(srd521.PeriaptAgainstPoison, "")
	if s.featureTable.suffers(srd521.ConditionPoisoned, venom) {
		t.Fatal("the wearer is poisoned")
	}
	s.exec(`UPDATE items SET equipped=false WHERE id=$1`, periapt)
	s.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_conditions}','{"instances":[{"id":"venom","condition":"poisoned","source":"srd-5.2.1:content/test/venom"}]}') WHERE id=$1`, s.actor)
	s.against(5, map[string]string{"Bram": "brown-bear"})
	unarmed := func() string {
		return strings.Join(s.previewIntent(game.ActionIntent{Kind: combat.EncounterUnarmed, EntryID: "damage"}).Options, " ")
	}
	has(t, unarmed(), "Poisoned")
	// The pendant suppresses the poison as long as it is worn.
	s.exec(`UPDATE items SET equipped=true WHERE id=$1`, periapt)
	if text := unarmed(); strings.Contains(text, "Poisoned") {
		t.Fatal(text)
	}
	s.exec(`UPDATE items SET equipped=false WHERE id=$1`, periapt)
	has(t, unarmed(), "Poisoned")
}

// #2357 I37: Divination can't be cast on whoever wears an Amulet of Proof against
// Detection and Location, and a Mantle of Spell Resistance gives its wearer Advantage
// even against its own spells.
func TestIntegrationMantleAndAmulet(t *testing.T) {
	s := storyMagicTable(t, "wizard")
	s.hold(srd521.IdentifySpell)
	s.hold("fireball")
	s.component(srd521.IdentifyPearlID, 100)
	if !s.offers(srd521.IdentifySpell, 1, "me") {
		t.Fatal("Identify can't be cast on its caster")
	}
	amulet := s.wearsMagic(srd521.AmuletAgainstMagicID, "")
	if s.offers(srd521.IdentifySpell, 1, "me") {
		t.Fatal("Identify reaches past the amulet")
	}
	s.exec(`UPDATE items SET equipped=false WHERE id=$1`, amulet)
	if !s.offers(srd521.IdentifySpell, 1, "me") {
		t.Fatal("the amulet works in the pack")
	}
	blast := game.SceneAnswers{"inside": {"me"}}
	s.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, s.actor)
	if got := s.lands("fireball", 3, blast, 1, 1, 1, 1, 1, 1, 1, 1, 2); strings.Contains(got, "Mantle") {
		t.Fatal(got)
	}
	s.refill()
	s.wearsMagic(srd521.MantleOfResistanceID, "")
	has(t, s.lands("fireball", 3, blast, 1, 1, 1, 1, 1, 1, 1, 1, 2, 20), "succeeds")
}
