//go:build integration

package handlers_test

import (
	"fmt"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// strikes uses an item's power on the creatures, with every die showing face, and returns
// what happened to each.
func (s sceneTable) strikes(entry string, item uuid.UUID, level, face int, names ...string) string {
	s.t.Helper()
	p := s.previewIntent(chargeIntent(entry, item, level))
	if !p.Available || len(p.Targets) == 0 {
		s.t.Fatalf("%s: %q %+v", entry, p.Reason, p.SceneForm)
	}
	request := s.request(p, uuid.Nil)
	for _, name := range names {
		request.TargetIDs = append(request.TargetIDs, s.names[name])
	}
	switch {
	case len(names) == 0:
		request.TargetID, request.TargetIDs = p.Targets[0].ID, nil
	case len(names) == 1 && p.MaxTargets <= 1:
		request.TargetID, request.TargetIDs = request.TargetIDs[0], nil
	}
	return outcomes(receiptAs[srd521.CohortCastReceipt](s.t, s.confirm(request, face)))
}

// strikeTable is a level 20 fighter in a fight with these wolves, who have plenty of Hit
// Points.
func strikeTable(t *testing.T, feet int, names ...string) sceneTable {
	t.Helper()
	return strikesAs(t, "fighter", feet, names...)
}

func strikesAs(t *testing.T, class string, feet int, names ...string) sceneTable {
	t.Helper()
	s := storyMagicTable(t, class)
	s.meets(names...)
	slugs := map[string]string{}
	for _, name := range names {
		slugs[name] = "wolf"
	}
	s.against(feet, slugs)
	s.sturdy(names...)
	return s
}

// #2357 I42: the Gem of Brightness blinds, and shines until it is used for something else.
func TestIntegrationGemOfBrightness(t *testing.T) {
	s := strikeTable(t, 20, "Fang")
	gem := s.holdsWonder(srd521.GemOfBrightnessID, 6, true)
	has(t, s.strikes("gem-beam", gem, 0, 1, "Fang"), "Fang", "Blinded")
	if !s.suffers("Fang", "blinded") {
		t.Fatal("Fang sees")
	}
	if s.charges(gem) != 5 {
		t.Fatal(s.charges(gem), "charges")
	}
	s.round(20)
	has(t, s.strikes("gem-beam", gem, 0, 20, "Fang"), "Fang", "succeeds")
	if s.charges(gem) != 4 {
		t.Fatal(s.charges(gem), "charges")
	}
	s.round(2)

	// Its command word lights it with a Magic action and puts it out with a Bonus Action.
	s.shines(0)
	has(t, s.featureTable.act(srd521.ItemUse, gem.String(), uuid.Nil).Narrative, "sheds Bright Light in a 30-foot radius")
	if b := s.encounter().Budget; b.Action || !b.BonusAction {
		t.Fatalf("lighting the gem: %+v", b)
	}
	s.shines(30)
	has(t, s.featureTable.act(srd521.ItemUse, gem.String(), uuid.Nil).Narrative, "goes out")
	if s.encounter().Budget.BonusAction {
		t.Fatal("putting the gem out took no Bonus Action")
	}
	s.shines(0)
	s.round(2)
	// Its beam puts the light out as well.
	s.featureTable.act(srd521.ItemUse, gem.String(), uuid.Nil)
	s.round(2)
	s.strikes("gem-beam", gem, 0, 20, "Fang")
	s.shines(0)

	// Without its last charge it is a jewel.
	s.round(2)
	s.exec(`UPDATE items SET properties=properties||'{"srd521_charges":1}' WHERE id=$1`, gem)
	s.strikes("gem-beam", gem, 0, 20, "Fang")
	if got := s.word(`SELECT name||': '||description FROM items WHERE id=$1`, gem); got != "Jewel: A jewel worth 50 GP. It was a Gem of Brightness, and its magic is gone." {
		t.Errorf("spent: %q", got)
	}
}

// Pipes, mace and rod: whoever they choose saves or is held.
func TestIntegrationFrighteningItems(t *testing.T) {
	s := strikeTable(t, 20, "Fang", "Grim")
	pipes := s.holdsWonder("pipes-of-haunting", 0, false)
	has(t, s.strikes("pipes-of-haunting", pipes, 0, 1, "Fang", "Grim"), "Fang: fails", "Grim: fails", "Frightened of you")
	has(t, s.round(20), "Fang succeeds on the repeated Wisdom save", "it is immune to that for 24 hours")
	has(t, s.strikes("pipes-of-haunting", pipes, 0, 1, "Fang", "Grim"), "Fang: is still immune to it: no effect", "Grim: is still immune to it: no effect")
	if s.charges(pipes) != 1 {
		t.Fatal(s.charges(pipes), "charges")
	}
	// It is still immune in the next fight on the same day.
	s.breaksOffFight()
	s.exec(`UPDATE npcs SET hp=NULL,properties=jsonb_build_object($2::text,properties->$2::text) WHERE campaign_id=$1 AND properties ? $2::text`, s.campaign, srd521.SparedKey)
	s.against(20, map[string]string{"Fang": "wolf", "Grim": "wolf"})
	s.sturdy("Fang", "Grim")
	has(t, s.strikes("pipes-of-haunting", pipes, 0, 1, "Fang", "Grim"), "Fang: is still immune to it: no effect", "Grim: is still immune to it: no effect")
	s.round(2)

	// Whoever the mace terrifies runs, and comes back only once it has saved.
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		e.Place(s.names["Fang"], 20)
		e.Place(s.names["Grim"], 20)
		return nil
	})
	mace := s.magic("Mace of Terror", "weapon", "rare", boughtMagic("mace-of-terror", "standard", "mace"))
	s.exec(`UPDATE items SET equipped=true,properties=properties||'{"srd521_attuned":true}' WHERE id=$1`, mace)
	has(t, s.strikes("mace-of-terror", mace, 0, 1, "Fang", "Grim"), "Fang: fails", "Grim: fails", "must flee from you")
	has(t, s.round(2), "Fang is frightened of you and must take the Dash action and move away", "Fang fails the repeated Wisdom save and Wave of Terror stays on it")
	if feet := s.feet("Fang"); feet != 100 {
		t.Fatal(feet, "feet away")
	}
	rod := s.holdsWonder("rod-of-rulership", 0, true)
	has(t, s.strikes("rod-of-rulership", rod, 0, 1, "Fang", "Grim"), "Fang: fails", "Charmed by you for 8 hours", "trusted leader")
	s.round(2)
	s.refused(chargeIntent("rod-of-rulership", rod, 0), "dawn")
}

// Blasts, pushes, motes and hues in a fight.
func TestIntegrationBlastingItems(t *testing.T) {
	s := strikeTable(t, 10, "Fang")
	horn := s.holdsWonder("horn-of-blasting", 0, false)
	// Everybody hears it, so nobody who blows it stays hidden.
	s.featureTable.behind("three-quarters", false)
	s.featureTable.act(combat.EncounterHide, "", uuid.Nil, 20, 20)
	s.featureTable.behind("none", true)
	s.featureTable.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		e.Budget.Action = true
		return nil
	})
	has(t, s.strikes("horn-of-blasting", horn, 0, 8), "Fang: fails the Constitution save: takes 40 thunder damage", "deafened condition for 1 minute", "You: hold on to the Horn of Blasting (d100 100")
	if s.featureTable.playerActor().Hidden != nil {
		t.Fatal("nobody heard the horn")
	}
	s.round(2)

	// Three charges hit for 6d10 and push 15 feet.
	ram := s.holdsWonder("ring-of-the-ram", 0, true)
	has(t, s.strikes("ring-of-the-ram", ram, 3, 10, "Fang"), "takes 60 force damage", "pushed 15 feet away from you: the distance is now 20 feet")
	if s.charges(ram) != 0 {
		t.Fatal(s.charges(ram), "charges")
	}
	s.sturdy("Fang")
	s.round(2)

	// One Magic action launches up to three motes.
	stars := s.holdsWonder("ring-of-shooting-stars", 0, true)
	for range srd521.MotesPerAction {
		has(t, s.strikes("shooting-stars", stars, 0, 4), "Fang: fails the Dexterity save: takes 20 radiant damage")
	}
	s.refused(chargeIntent("shooting-stars", stars, 0), "action")
	if s.charges(stars) != 3 {
		t.Fatal(s.charges(stars), "charges")
	}
	s.round(2)

	// The hues last until the end of the next turn, and dazzle whoever attacks.
	robe := s.holdsWonder("robe-of-scintillating-colors", 0, true)
	has(t, s.strikes("robe-of-scintillating-colors", robe, 0, 20), "Fang: succeeds")
	has(t, s.round(2), "Bite", "Disadvantage", srd521.ShimmerDisadvantage)
	if after := s.round(2); strings.Contains(after, srd521.ShimmerDisadvantage) {
		t.Fatal(after)
	}
	has(t, s.strikes("robe-of-scintillating-colors", robe, 0, 1), "Fang: fails the Wisdom save: it has the stunned condition until the end of your next turn")
	if quiet := s.round(2); strings.Contains(quiet, "Bite") {
		t.Fatal(quiet)
	}
	has(t, s.round(2), "The stunned condition from Robe of Scintillating Colors ends", "Bite")

	s.sturdy("Fang")
	beads := s.holdsWonder("necklace-of-fireballs", 6, false)
	has(t, s.strikes("fireball", beads, 5, 3), "Fang: fails the Dexterity save: takes 60 fire damage")
	if s.charges(beads) != 3 {
		t.Fatal(s.charges(beads), "beads")
	}
	s.sturdy("Fang")
	s.round(2)
	decanter := s.holdsWonder("decanter-of-endless-water", 0, true)
	has(t, s.strikes("geyser", decanter, 0, 1, "Fang"), "Fang: fails the Strength save: takes 4 bludgeoning damage", "it falls Prone")
	s.round(2)
	dust := s.holdsWonder("dust-of-dryness", 5, false)
	has(t, s.strikes("dust-parches", dust, 0, 1, "Fang"), "Fang: is no Elemental: no effect")
	if s.charges(dust) != 4 {
		t.Fatal(s.charges(dust), "pinches")
	}
}

// The horn can explode, and the beans catch whoever dumps them out.
func TestIntegrationItemsThatHurtTheirUser(t *testing.T) {
	s := storyMagicTable(t, "fighter")
	s.meets("Bram", "Hound")
	s.near(10, "Bram", "Hound")
	s.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, s.actor)
	horn := s.holdsWonder("horn-of-blasting", 0, false)
	blast := chargeIntent("horn-of-blasting", horn, 0)
	s.must(s.answer(s.shown(blast).SceneForm, game.SceneAnswers{"inside": {"Bram"}}))
	p := s.previewIntent(blast)
	hp := s.number(`SELECT hp FROM player_characters WHERE id=$1`, s.actor)
	// 5d8 Thunder, Bram's save, the d100 and 10d6 Force.
	said := outcomes(receiptAs[srd521.CohortCastReceipt](t, s.roll(s.request(p, p.Targets[0].ID), 1, 1, 1, 1, 1, 20, 20, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1)))
	has(t, said, "Bram: succeeds", "You: see the Horn of Blasting explode (d100 20) and take 10 Force damage")
	if now := s.number(`SELECT hp FROM player_characters WHERE id=$1`, s.actor); now != hp-10 || s.number(`SELECT count(*) FROM items WHERE id=$1 AND quantity>0`, horn) != 0 {
		t.Fatal(hp, now, "horn left")
	}
	beans := s.holdsWonder("bag-of-beans", 5, false)
	dump := chargeIntent("beans-burst", beans, 0)
	s.must(s.answer(s.shown(dump).SceneForm, game.SceneAnswers{"inside": {"Hound"}}))
	has(t, s.strikes("beans-burst", beans, 0, 20), "Hound: succeeds", "takes 10 force damage", "New Fighter")
	if now := s.number(`SELECT hp FROM player_characters WHERE id=$1`, s.actor); now != hp-20 || s.charges(beans) != 4 {
		t.Fatal(hp, now, s.charges(beans))
	}
}

// releases presses the button that lets go of a creature or calls the item back.
func (s sceneTable) releases(want string, item string) game.ActionPreview {
	s.t.Helper()
	left := s.leftGear()
	if len(left) != 1 || !left[0].Kept || left[0].ItemID != item {
		s.t.Fatalf("%+v", left)
	}
	intent := game.ActionIntent{Kind: srd521.GearUse, EntryID: left[0].ID + ":" + srd521.GearTakeBack}
	p := s.previewIntent(intent)
	if !p.Available {
		s.t.Fatal(p.Reason)
	}
	has(s.t, s.roll(s.request(p, uuid.Nil)).Narrative, want)
	return *p
}

// #2357 I43: the rope holds a creature until it gets out, until its user releases it with a
// Bonus Action or lets go, and a Reaction calls it back.
func TestIntegrationRopeOfEntanglement(t *testing.T) {
	s := strikeTable(t, 20, "Fang")
	rope := s.holdsWonder(srd521.EntanglingRopeID, 0, true)
	entangle := chargeIntent(srd521.EntanglingRopeID, rope, 0)
	has(t, s.strikes(srd521.EntanglingRopeID, rope, 0, 20, "Fang"), "Fang: succeeds on the Dexterity save: no effect")
	s.round(2)
	has(t, s.strikes(srd521.EntanglingRopeID, rope, 0, 1, "Fang"), "Fang: fails the Dexterity save: it has the Restrained condition until it gets out or you release it")
	if !s.suffers("Fang", "restrained") {
		t.Fatal("Fang is free")
	}
	s.refused(entangle, "holds Fang. Release it first.")
	has(t, s.round(2), "Fang takes its action to get out of your Rope of Entanglement and fails the DC 15 Dexterity (Acrobatics) check")
	p := s.releases("release Fang from the Rope of Entanglement", rope.String())
	if len(p.Costs) != 1 || p.Costs[0].ResourceID != "bonus-action" || s.suffers("Fang", "restrained") {
		t.Fatalf("%+v, restrained %v", p.Costs, s.suffers("Fang", "restrained"))
	}
	has(t, s.strikes(srd521.EntanglingRopeID, rope, 0, 1, "Fang"), "Fang: fails")
	has(t, s.round(20), "Fang takes its action and slips out of the Rope of Entanglement with a DC 15 Dexterity (Acrobatics) check")
	s.refused(entangle, "Call it back first.")
	if p = s.releases("the Rope of Entanglement coils up in your hand", rope.String()); len(p.Costs) != 1 || p.Costs[0].ResourceID != "reaction" {
		t.Fatalf("%+v", p.Costs)
	}
	if s.encounter().Reaction.Available {
		t.Fatal("the rope came back for nothing")
	}
	// Whoever puts the rope away lets go of what it holds.
	has(t, s.strikes(srd521.EntanglingRopeID, rope, 0, 1, "Fang"), "Fang: fails")
	s.exec(`UPDATE items SET equipped=false WHERE id=$1`, rope)
	has(t, s.round(2), "The Rope of Entanglement lets go of Fang.")
	if s.suffers("Fang", "restrained") || len(s.leftGear()) != 0 {
		t.Fatalf("%+v", s.leftGear())
	}
}

// The Iron Bands hit with Dexterity, hold until they are released or broken, and whoever
// fails to break them has a day to wait.
func TestIntegrationIronBands(t *testing.T) {
	s := strikeTable(t, 20, "Fang")
	bands := s.holdsWonder(srd521.IronBandsID, 0, false)
	throw := chargeIntent(srd521.IronBandsID, bands, 0)
	sheet := s.featureTable.sheet()
	bonus := sheet.Proficiency.Value + sheet.Abilities["dexterity"].Modifier.Value
	has(t, s.strikes(srd521.IronBandsID, bands, 0, 1, "Fang"), "Fang: miss", "the bands contract into a sphere again")
	s.round(2)
	s.refused(throw, "can't do that again until the next dawn")
	rested := func() { s.exec(`UPDATE items SET properties=properties-'srd521_spent' WHERE id=$1`, bands) }
	rested()
	has(t, s.strikes(srd521.IronBandsID, bands, 0, 19, "Fang"), fmt.Sprintf("total %d", 19+bonus), "Restrained condition until it gets out or you release it")
	has(t, s.round(2), "Fang takes its action to get out of your Iron Bands and fails the DC 20 Strength (Athletics) check", "can't try again for 24 hours")
	if again := s.round(20); strings.Contains(again, "get out of your Iron Bands") || !strings.Contains(again, "Bite") && !s.suffers("Fang", "restrained") {
		t.Fatal(again)
	}
	s.releases("release Fang from the Iron Bands", bands.String())
	if s.suffers("Fang", "restrained") {
		t.Fatal("Fang is held")
	}

	// A creature that breaks them destroys them.
	s.exec(`UPDATE npcs SET properties=properties-'srd521_spared' WHERE id=$1`, s.names["Fang"])
	rested()
	s.round(2)
	has(t, s.strikes(srd521.IronBandsID, bands, 0, 19, "Fang"), "Restrained condition")
	has(t, s.round(20), "Fang takes its action and breaks the Iron Bands with a DC 20 Strength (Athletics) check")
	if s.number(`SELECT count(*) FROM items WHERE id=$1`, bands) != 0 || len(s.leftGear()) != 0 || s.suffers("Fang", "restrained") {
		t.Fatalf("%+v", s.leftGear())
	}
}

// A Bead of Force hurts whoever fails and holds them in a sphere, through which nothing
// gets for a minute.
func TestIntegrationBeadOfForce(t *testing.T) {
	s := strikeTable(t, 20, "Fang")
	beads := s.holdsWonder(srd521.BeadOfForceID, 5, false)
	has(t, s.strikes(srd521.BeadOfForceID, beads, 0, 20), "Fang: succeeds on the Dexterity save: no damage; it is pushed out of the area")
	has(t, s.round(2), "Bite: miss")
	has(t, s.strikes(srd521.BeadOfForceID, beads, 0, 1), "Fang: fails the Dexterity save: takes 20 force damage; a sphere of force holds it for 1 minute")
	if s.charges(beads) != 3 {
		t.Fatalf("%d beads are left", s.charges(beads))
	}
	s.mustTell("has made a Sphere of Force with a Bead of Force, which lasts 1 minute more")
	s.mustTell("Inside it: Fang")
	for range 10 {
		has(t, s.round(2), "The Sphere of Force keeps Fang from you.")
	}
	has(t, s.round(2), "Bite: miss")
	if s.tells() != "" {
		t.Fatalf("the sphere is still there: %s", s.tells())
	}

	// Who throws a bead at their own feet can roll the sphere that holds them.
	s = storyMagicTable(t, "wizard")
	s.meets("Bones")
	s.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, s.actor)
	s.near(5, "Bones")
	beads = s.holdsWonder(srd521.BeadOfForceID, 1, false)
	throw := chargeIntent(srd521.BeadOfForceID, beads, 0)
	s.must(s.answer(s.shown(throw).SceneForm, game.SceneAnswers{"inside": {"Bones", "me"}}))
	s.strikes(srd521.BeadOfForceID, beads, 0, 1)
	s.mustTell("Inside it: Bones and New Wizard")
	if n := s.number(`SELECT count(*) FROM items WHERE id=$1`, beads); n != 0 {
		t.Fatal("the last bead is still there")
	}
	has(t, s.follow(srd521.BeadOfForceID+":"+srd521.StoryRoll), "it rolls with you")
}

// Only who controls the Sphere of Annihilation moves it into a creature, and whoever it kills
// leaves nothing but what it carried.
func TestIntegrationSphereStrikes(t *testing.T) {
	s := strikesAs(t, "wizard", 20, "Fang", "Grim")
	sphere := s.holdsWonder("sphere-of-annihilation", 0, false)
	s.refused(chargeIntent("sphere-strikes", sphere, 0), "Take control of the sphere first.")
	control := chargeIntent("sphere-of-annihilation", sphere, 0)
	s.must(s.answer(s.shown(control).SceneForm, said("Beside the well")))
	has(t, s.strikes("sphere-of-annihilation", sphere, 0, 20), "controls the sphere until the start of their next turn")
	has(t, s.strikes("sphere-strikes", sphere, 0, 1, "Fang"), "Fang: fails the Dexterity save: takes 80 force damage")
	s.refused(chargeIntent("sphere-strikes", sphere, 0), "bonus action")
	s.round(2)
	s.refused(chargeIntent("sphere-strikes", sphere, 0), "Take control of the sphere first.")
	s.must(s.answer(s.shown(control).SceneForm, said("Beside the well")))
	s.strikes("sphere-of-annihilation", sphere, 0, 20)
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		s.exec(`UPDATE npcs SET hp=5 WHERE id=$1`, s.names["Grim"])
		e.SetHP(s.names["Grim"], 5)
		return nil
	})
	has(t, s.strikes("sphere-strikes", sphere, 0, 1, "Grim"), "Grim: fails", "it is obliterated, and only its possessions are left")
}

// #2357 I44: a Talisman of Pure Good destroys whoever fails its save, hurts whoever succeeds,
// and is gone with its last charge.
func TestIntegrationTalismanOfPureGood(t *testing.T) {
	const talisman = "talisman-of-pure-good"
	s := storyMagicTable(t, "cleric")
	s.meets("Fang", "Bones")
	s.against(60, map[string]string{"Fang": "wolf", "Bones": "skeleton"})
	s.sturdy("Fang", "Bones")
	symbol := s.holdsWonder(talisman, 3, true)
	has(t, s.strikes(talisman, symbol, 0, 20, "Fang"), "Fang: succeeds on the Dexterity save: takes 24 psychic damage")
	s.ends(1, 1)
	// An Undead has Disadvantage.
	p := s.previewIntent(chargeIntent(talisman, symbol, 0))
	request := s.request(p, s.names["Bones"])
	got := outcomes(receiptAs[srd521.CohortCastReceipt](t, s.roll(request, 1, 1, 1, 1, 20, 2)))
	has(t, got, "Bones: fails the Dexterity save: it falls into the fissure and is destroyed, and nothing of it remains")
	if s.hp(s.names["Bones"]) != 0 || s.word(`SELECT properties#>>'{srd521_death,cause}' FROM npcs WHERE id=$1`, s.names["Bones"]) != srd521.DeathByDust {
		t.Fatal(s.word(`SELECT properties::text FROM npcs WHERE id=$1`, s.names["Bones"]))
	}
	s.ends(1)
	p = s.previewIntent(chargeIntent(talisman, symbol, 0))
	has(t, strings.Join(p.Options, " "), "That is the last of them: the Talisman of Pure Good then scatters into motes of light and is destroyed.")
	has(t, s.strikes(talisman, symbol, 0, 1, "Fang"), "Fang: fails the Dexterity save: it falls into the fissure")
	if n := s.number(`SELECT count(*) FROM items WHERE id=$1 AND quantity>0`, symbol); n != 0 {
		t.Fatalf("the talisman is still there: %s", s.word(`SELECT properties::text FROM items WHERE id=$1`, symbol))
	}
	if s.encounter().Status == "active" {
		t.Fatal("the fight goes on without a foe")
	}
}

// A Talisman of Pure Good is a Holy Symbol for the Cleric attuned to it.
func TestIntegrationTalismanIsAHolySymbol(t *testing.T) {
	p := newPlaythrough(t, "cleric")
	p.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,spell_cohort,spells}','["sanctuary"]') WHERE id=$1`, p.actor)
	p.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1`, p.actor)
	p.exec(`DELETE FROM items WHERE player_character_id=$1 AND name='Holy Symbol'`, p.actor)
	talisman := p.item("Talisman of Pure Good", "misc", boughtMagic("talisman-of-pure-good", "standard", ""), true)
	p.exec(`UPDATE items SET rarity='legendary' WHERE id=$1`, talisman)
	sanctuary := game.ActionIntent{Kind: srd521.SpellCast, EntryID: "sanctuary", SlotLevel: 1}
	has(t, p.prepare(sanctuary).Reason, "carry a Holy Symbol or a Component Pouch first.")
	p.exec(`UPDATE items SET properties=properties||'{"srd521_attuned":true}' WHERE id=$1`, talisman)
	preview := p.prepare(sanctuary)
	has(t, preview.Reason+strings.Join(preview.Options, " "), "Your Talisman of Pure Good is your Spellcasting Focus and replaces the unpriced Material component.")
}

// Nobody can carry a Talisman of Ultimate Evil, so no shop sells one.
func TestIntegrationNobodyBuysATalismanOfUltimateEvil(t *testing.T) {
	f := newCoinFixture(t, fighterStats(t), `{"srd521_gold":90000}`)
	f.rule("magic-item-policy", `{}`)
	offer := f.rule("offers", `{"location_id":%q,"direction":"sells","identity":%q,"price_cp":400000}`, f.market, itemVariant("talisman-of-ultimate-evil", "standard"))
	f.unavailable(coinQuery(srd521.TradeBuy, offer.String(), "paid", "4000gp"), "takes 8d6 Necrotic damage at the touch of a Talisman of Ultimate Evil")
}

// #2357 I29: a Ring of Shooting Stars makes up to four lightning spheres, which a Bonus Action
// sends at creatures while the wearer concentrates.
func TestIntegrationLightningSpheres(t *testing.T) {
	s := strikesAs(t, "wizard", 40, "Fang", "Rex")
	ring := s.holdsWonder("ring-of-shooting-stars", 5, true)
	send := chargeIntent(srd521.SpheresStrike, ring, 0)
	s.refused(send, "Create lightning spheres with the ring first.")
	creates := func(choice string) {
		t.Helper()
		p := s.previewIntent(chargeIntent(srd521.LightningSpheresID+":"+choice, ring, 0))
		if !p.Available {
			t.Fatal(p.Reason)
		}
		has(t, strings.Join(p.Options, " "), "It lasts up to 1 minute while you concentrate.")
		s.plays(srd521.LightningSpheresID+":"+choice, ring, nil)
	}
	creates("spheres-3")
	if s.charges(ring) != 3 {
		t.Fatalf("%d charges", s.charges(ring))
	}
	s.mustTell("It has 3 spheres left")
	has(t, s.shownMagic(srd521.LightningSpheresID), "3 spheres left")

	sends := func(faces []int, names ...string) string {
		t.Helper()
		p := s.previewIntent(send)
		if !p.Available {
			t.Fatal(p.Reason)
		}
		has(t, strings.Join(p.Options, " "), "Each deals 2d6 Lightning damage.")
		request := s.request(p, uuid.Nil)
		for _, name := range names {
			request.TargetIDs = append(request.TargetIDs, s.names[name])
		}
		if len(names) == 1 {
			request.TargetID, request.TargetIDs = request.TargetIDs[0], nil
		}
		return outcomes(receiptAs[srd521.CohortCastReceipt](t, s.roll(request, faces...)))
	}
	has(t, sends([]int{6, 5, 1, 4, 3, 20}, "Fang", "Rex"),
		"Fang: a sphere discharges at it. It fails the Dexterity save: takes 11 lightning damage",
		"Rex: a sphere discharges at it. It succeeds on the Dexterity save: takes 3 lightning damage",
		"Lightning spheres: 1 sphere left")
	s.mustTell("It has 1 sphere left")
	s.refused(send, "bonus action")
	s.round(2)
	has(t, sends([]int{6, 6, 1}, "Rex"), "takes 12 lightning damage", "Lightning spheres: none is left, and your Concentration ends")
	if s.concentrationOf() != nil {
		t.Fatal("still concentrating")
	}
	if s.tells() != "" {
		t.Fatalf("the spheres are still there: %s", s.tells())
	}
	s.round(2)
	creates("spheres-1")
	has(t, strings.Join(s.previewIntent(send).Options, " "), "You have 1 sphere left. Each deals 4d12 Lightning damage.")
	s.featureTable.act(srd521.EndConcentration, "", uuid.Nil)
	s.refused(send, "Create lightning spheres with the ring first.")
}

// #2357 I29: whoever is chosen alone takes every sphere that is left.
func TestIntegrationLightningSpheresAtOneCreature(t *testing.T) {
	s := strikesAs(t, "wizard", 40, "Fang", "Rex")
	ring := s.holdsWonder("ring-of-shooting-stars", 5, true)
	s.plays(srd521.LightningSpheresID+":spheres-2", ring, nil)
	got := s.strikes(srd521.SpheresStrike, ring, 0, 1, "Fang")
	if strings.Count(got, "Fang: a sphere discharges at it. It fails the Dexterity save: takes 20 lightning damage") != 2 {
		t.Fatal(got)
	}
	has(t, got, "none is left")
}

// #2357 I43: the token's whip lashes near where it was thrown, follows whom it lashed at, and
// is used up once it vanishes.
func TestIntegrationFeatherTokenWhip(t *testing.T) {
	s := strikesAs(t, "wizard", 20, "Fang", "Rex")
	s.moveTo("Rex", 40)
	token := s.holdsWonder("feather-token/whip", 0, false)
	lash := chargeIntent(srd521.WhipStrike, token, 0)
	s.refused(lash, "Throw the token first")
	has(t, s.plays(srd521.WhipID, token, nil), "a whip floats at a point within 10 feet")
	s.refused(chargeIntent(srd521.WhipID, token, 0), "at work already")
	s.mustTell("has used the Feather Token (Whip): Whip, which lasts 1 hour more")
	p := s.previewIntent(lash)
	if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != s.names["Fang"] {
		t.Fatalf("%q %+v", p.Reason, p.Targets)
	}
	has(t, strings.Join(p.Options, " "), "+9 to hit")
	before := s.hp(s.names["Fang"])
	s.roll(s.request(p, s.names["Fang"]), 9, 4)
	if got := before - s.hp(s.names["Fang"]); got != 9 {
		t.Fatalf("the whip dealt %d", got)
	}
	s.refused(lash, "bonus action")
	s.round(2)
	s.moveTo("Fang", 45)
	s.moveTo("Rex", 60)
	if n := len(s.previewIntent(lash).Targets); n != 2 {
		t.Fatalf("the whip reaches %d creatures", n)
	}
	has(t, s.strikes(srd521.WhipStrike, token, 0, 20, "Rex"), "takes 17 force damage")
	s.round(2)
	s.moveTo("Rex", 100)
	s.moveTo("Fang", 5)
	if targets := s.previewIntent(lash).Targets; len(targets) != 1 || targets[0].ID != s.names["Rex"] {
		t.Fatalf("the whip flies too far: %+v", targets)
	}
	has(t, s.plays(srd521.WhipID+":power-dismiss", uuid.Nil, nil), "The whip vanishes.")
	if n := s.number("SELECT count(*) FROM items WHERE id=$1", token); n != 0 {
		t.Fatal("the token is still there")
	}
	other := s.holdsWonder("feather-token/whip", 0, false)
	s.round(2)
	s.plays(srd521.WhipID, other, nil)
	s.afflicts("me", "incapacitated")
	has(t, s.round(2), "can't command the Item any more, and its magic ends.")
	if n := s.number("SELECT count(*) FROM items WHERE id=$1", other); n != 0 {
		t.Fatal("the whip still floats")
	}
}

// breaksOffFight ends the fight with everybody alive.
func (s sceneTable) breaksOffFight() {
	s.t.Helper()
	s.exec(`UPDATE session_logs SET tool_calls=jsonb_set(tool_calls,'{0,Result,encounter,status}','"completed"') WHERE campaign_id=$1 AND tool_calls->0->'Result' ? 'encounter'`, s.campaign)
}

// shines checks how far the one lit item in the character's hands sheds Bright Light, or 0
// for no such light.
func (f *featureTable) shines(feet int) {
	f.t.Helper()
	lights := srd521.HeldLights([]byte(f.text(`SELECT stats::text FROM player_characters WHERE id=$1`, f.actor)), f.clock())
	if feet == 0 && len(lights) > 0 || feet > 0 && (len(lights) != 1 || lights[0].Bright != feet || lights[0].Dim != feet) {
		f.t.Fatalf("lights: %+v, not %d feet", lights, feet)
	}
}
