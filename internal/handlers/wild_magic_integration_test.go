//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// aims is the point that a Wand of Wonder is aimed at.
var aims = game.SceneAnswers{"what": {"The wolf's paws"}}

// #2357 I24: what a Wand of Wonder does in a fight is up to the dice. A spell that comes out
// of it is aimed at once and takes nothing more.
func TestIntegrationWandOfWonderInAFight(t *testing.T) {
	s := strikeTable(t, 20, "Fang", "Grip")
	wand := s.holdsWonder(srd521.WandOfWonderID, 7, true)
	s.refused(chargeIntent(srd521.FireballSpell, wand, 0), "")
	has(t, s.plays(srd521.WandOfWonderID, wand, aims, 10, 5), "The wolf's paws", "1d100 shows 10, 1d10 shows 5", "Out of the Wand of Wonder comes Fireball")
	if s.charges(wand) != 6 || s.encounter().Budget.Action {
		t.Fatalf("%d charges, action %v", s.charges(wand), s.encounter().Budget.Action)
	}
	fireball := chargeIntent(srd521.FireballSpell, wand, 0)
	if form := s.shown(fireball).SceneForm; form != nil {
		s.must(s.answer(form, game.SceneAnswers{"inside": {"Fang", "Grip"}}))
	}
	p := s.previewIntent(fireball)
	has(t, strings.Join(p.Options, " "), "Aim Fireball, which has come out of the Wand of Wonder", "no action", "save DC 15")
	if !p.Available || len(p.Costs) != 0 {
		t.Fatalf("%q costs %v", p.Reason, p.Costs)
	}
	has(t, s.strikes(srd521.FireballSpell, wand, 0, 2), "Fang", "Grip", "takes 48 fire damage")
	if s.charges(wand) != 6 {
		t.Fatal(s.charges(wand), "charges after the Fireball")
	}
	s.refused(fireball, "")

	// A spell that nobody aims is lost with the turn.
	s.round(2)
	has(t, s.plays(srd521.WandOfWonderID, wand, aims, 50), "comes Lightning Bolt")
	has(t, s.round(2), "The magic that came out of the Wand of Wonder is lost.")
	s.refused(chargeIntent(srd521.LightningBoltSpell, wand, 0), "")

	hp := s.number(`SELECT hp FROM player_characters WHERE id=$1`, s.actor)
	has(t, s.plays(srd521.WandOfWonderID, wand, aims, 35, 6), "takes 6 psychic damage")
	if now := s.number(`SELECT hp FROM player_characters WHERE id=$1`, s.actor); now != hp-6 {
		t.Fatalf("%d Hit Points of %d", now, hp)
	}
	s.round(2)

	has(t, s.plays(srd521.WandOfWonderID, wand, aims, 82), "comes")
	has(t, s.strikes(srd521.WonderBurst, wand, 0, 1), "Fang", "blinded condition for up to 1 minute")
	if !s.suffers("Fang", "blinded") || !s.suffers("Grip", "blinded") {
		t.Fatal("the wolves see")
	}
	s.round(2)

	has(t, s.plays(srd521.WandOfWonderID, wand, aims, 92, 4), "comes")
	before := s.hp(s.names["Fang"])
	gems := chargeIntent(srd521.WonderGems, wand, 0)
	if form := s.shown(gems).SceneForm; form != nil {
		s.must(s.answer(form, game.SceneAnswers{"inside": {"Fang", "Grip"}}))
	}
	has(t, strings.Join(s.previewIntent(gems).Options, " "), "40 gems worth 1 GP each", "40 Bludgeoning damage")
	has(t, s.strikes(srd521.WonderGems, wand, 0, 2), "Fang", "takes 20 Bludgeoning damage", "Grip")
	if now := s.hp(s.names["Fang"]); now != before-20 {
		t.Fatalf("Fang has %d Hit Points of %d", now, before)
	}
	s.round(20)

	has(t, s.plays(srd521.WandOfWonderID, wand, aims, 100), "comes")
	has(t, s.strikes(srd521.WonderStone, wand, 0, 1, "Fang"), "Fang", "Restrained")
	if !s.suffers("Fang", "restrained") {
		t.Fatal("Fang isn't Restrained")
	}
	has(t, s.round(1), "turns to stone and is Petrified")
	if !s.suffers("Fang", "petrified") || s.suffers("Fang", "restrained") {
		t.Fatalf("Fang: %+v", s.actor2(s.names["Fang"]).Conditions)
	}
}

// The user of the wand is Stunned until their next turn starts, and a wand that crumbles with
// its last charge still gives its spell.
func TestIntegrationWandOfWonderStuns(t *testing.T) {
	s := strikeTable(t, 60, "Fang")
	wand := s.holdsWonder(srd521.WandOfWonderID, 2, true)
	has(t, s.plays(srd521.WandOfWonderID, wand, aims, 21), "Something awesome just happened", "is Stunned until the start of their next turn")
	if !s.actor2(s.actor).Conditions.Has("stunned") {
		t.Fatal("nobody is Stunned")
	}
	s.round(20)
	if s.actor2(s.actor).Conditions.Has("stunned") {
		t.Fatal("still Stunned on the next turn")
	}
	// The last charge: 1d20 shows 1 and the wand is about to crumble.
	has(t, s.plays(srd521.WandOfWonderID, wand, aims, 1, 87), "comes Invisibility")
	if s.number(`SELECT count(*) FROM items WHERE id=$1`, wand) != 1 {
		t.Fatal("the wand crumbled before its spell was aimed")
	}
	s.strikes(srd521.InvisibilitySpell, wand, 0, 1)
	if s.number(`SELECT count(*) FROM items WHERE id=$1`, wand) != 0 {
		t.Fatal("the wand is still there")
	}
}

// Outside a fight the storyteller learns what happened, for as long as it lasts.
func TestIntegrationWandOfWonderOutside(t *testing.T) {
	s := travelTable(t, "fighter")
	wand := s.holdsWonder(srd521.WandOfWonderID, 7, true)
	has(t, s.plays(srd521.WandOfWonderID, wand, aims, 40), "Heavy rain falls")
	has(t, s.tells(), "Heavy rain falls in a Cylinder of 60-foot radius", "The wolf's paws")
	s.passes(120)
	if strings.Contains(s.tells(), "Heavy rain") {
		t.Fatal(s.tells())
	}
	has(t, s.plays(srd521.WandOfWonderID, wand, aims, 60, 2), "A magically formed Elephant appears")
	has(t, s.tells(), "Elephant")
	s.plays(srd521.WandOfWonderID, wand, aims, 70)
	if !strings.Contains(s.text(`SELECT COALESCE(stats->>'srd521_potions','') FROM player_characters WHERE id=$1`, s.actor), "wand-of-wonder") {
		t.Fatal("nobody shrank")
	}
	has(t, s.plays(srd521.WandOfWonderID, wand, aims, 24), "is Stunned for a few seconds")
	s.passes(60)
	// The wand of last charges goes at once when no spell comes out of it.
	s.exec(`UPDATE items SET properties=properties||'{"srd521_charges":1}' WHERE id=$1`, wand)
	has(t, s.plays(srd521.WandOfWonderID, wand, aims, 1, 64), "Grass covers the ground")
	if s.number(`SELECT count(*) FROM items WHERE id=$1`, wand) != 0 {
		t.Fatal("the wand is still there")
	}
	has(t, s.tells(), "Grass covers the ground")
}

// A creature that begins to turn to stone outside a fight finishes within moments.
func TestIntegrationWandOfWonderPetrifies(t *testing.T) {
	s := storyMagicTable(t, "fighter")
	s.meets("Bram", "Mara")
	s.near(20, "Bram", "Mara")
	wand := s.holdsWonder(srd521.WandOfWonderID, 7, true)
	has(t, s.plays(srd521.WandOfWonderID, wand, aims, 99), "comes")
	stone := chargeIntent(srd521.WonderStone, wand, 0)
	has(t, strings.Join(s.previewIntent(stone).Options, " "), "save DC 15")
	has(t, s.strikes(srd521.WonderStone, wand, 0, 1, "Bram"), "Bram", "Petrified until an effect such as Greater Restoration ends it")
	has(t, s.plays(srd521.WandOfWonderID, wand, aims, 98), "comes")
	has(t, s.strikes(srd521.WonderStone, wand, 0, 20, "Mara"), "Mara", "succeeds")
	if s.number(`SELECT count(*) FROM npcs WHERE id=$1 AND properties::text LIKE '%petrified%'`, s.names["Bram"]) != 1 || s.number(`SELECT count(*) FROM npcs WHERE id=$1 AND properties::text LIKE '%petrified%'`, s.names["Mara"]) != 0 {
		t.Fatal("the wrong one is Petrified")
	}
}

// #2357 I44: a Wizard pulls a spell that they don't know out of the hat. When the check fails,
// something else comes out, and the slot is spent all the same.
func TestIntegrationHatOfManySpells(t *testing.T) {
	s := storyMagicTable(t, "wizard")
	hat := s.holdsWonder(srd521.HatOfManySpellsID, 0, false)
	if got := s.casts(hat); len(got) != 0 {
		t.Fatalf("a hat that nobody holds casts %v", got)
	}
	s.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1 AND item_type='weapon'`, s.actor)
	s.featureTable.act(srd521.EquipmentEquip, hat.String(), uuid.Nil)
	casts := s.casts(hat)
	if !slices.Contains(casts, "mage-armor") || !slices.Contains(casts, "fly") || slices.Contains(casts, "magic-missile") || slices.Contains(casts, "wish") || slices.Contains(casts, "fire-bolt") {
		t.Fatalf("the hat holds %v", casts)
	}
	s.refused(chargeIntent("magic-missile", hat, 0), "You know Magic Missile already")
	s.refused(chargeIntent("cure-wounds", hat, 0), "")

	// The check fails, and a Fireball comes out, which its Wizard aims with their own save DC.
	hard := chargeIntent("foresight", hat, 0)
	p := s.previewIntent(hard)
	has(t, strings.Join(p.Options, " "), "Try to pull Foresight out of the Hat of Many Spells", "a level 9 spell slot", "DC 19 Intelligence (Arcana) check")
	receipt := receiptAs[srd521.CohortCastReceipt](t, s.roll(s.request(p, p.Targets[0].ID), 1, 12, 4))
	has(t, receipt.Reason, "it doesn't come out of the hat, and the level 9 spell slot is spent")
	has(t, outcomes(receipt), "1d100 shows 12, 1d10 shows 4", "Out of the Hat of Many Spells comes Fireball")
	if receipt.SlotLevel != 9 || receipt.SlotsAfter != receipt.SlotsBefore-1 {
		t.Fatalf("level %d slots %d to %d", receipt.SlotLevel, receipt.SlotsBefore, receipt.SlotsAfter)
	}
	s.refused(hard, "level 9 spell slot")
	if casts := s.casts(hat); casts[0] != srd521.FireballSpell {
		t.Fatalf("the hat holds %v", casts)
	}

	// Until a rest, one spell comes out as it should. The slot pays for it, and nothing else.
	s.passes(60)
	armor := s.previewIntent(chargeIntent("mage-armor", hat, 0))
	has(t, strings.Join(armor.Options, " "), "a level 1 spell slot", "DC 11")
	receipt = receiptAs[srd521.CohortCastReceipt](t, s.roll(s.request(armor, s.actor), 2))
	if receipt.SlotLevel != 1 || receipt.SlotsAfter != receipt.SlotsBefore-1 {
		t.Fatalf("level %d slots %d to %d", receipt.SlotLevel, receipt.SlotsBefore, receipt.SlotsAfter)
	}
	s.refused(chargeIntent("fly", hat, 0), "since your last rest")
	if got := s.casts(hat); len(got) != 0 {
		t.Fatalf("after its spell the hat holds %v", got)
	}
	s.featureTable.act(srd521.ShortRest, "", uuid.Nil)
	if got := s.casts(hat); !slices.Contains(got, "fly") {
		t.Fatalf("after a rest the hat holds %v", got)
	}

	// The other rows: a thing, a sickness, and a magic item that is gone after an hour.
	pull := func(faces ...int) string {
		t.Helper()
		s.refill()
		p := s.previewIntent(hard)
		result := s.roll(s.request(p, p.Targets[0].ID), append([]int{1}, faces...)...)
		return outcomes(receiptAs[srd521.CohortCastReceipt](t, result))
	}
	has(t, pull(63, 4), "lit")
	has(t, pull(78, 2), "Rope", "Grappling Hook")
	has(t, pull(79, 4), "Gem (50 GP)")
	has(t, pull(57), "A harmless swarm of butterflies")
	has(t, s.tells(), "A harmless swarm of butterflies")
	has(t, pull(92), "An upright two-way portal, 10 feet across")
	prize := pull(98, 4, 1, 1)
	has(t, prize, "A magic item (uncommon) comes out", "for 1 hour, and then it disappears")
	if n := s.number(`SELECT count(*) FROM items WHERE player_character_id=$1 AND properties ? 'srd521_fades_at'`, s.actor); n != 1 {
		t.Fatalf("%d borrowed items", n)
	}
	s.passes(3700)
	s.featureTable.act(srd521.EquipmentRemove, hat.String(), uuid.Nil)
	if n := s.number(`SELECT count(*) FROM items WHERE player_character_id=$1 AND properties ? 'srd521_fades_at'`, s.actor); n != 0 {
		t.Fatalf("%d borrowed items after an hour", n)
	}
}

// In a fight a Wizard who fails to pull a spell out of the hat can be Petrified for a turn.
func TestIntegrationHatOfManySpellsInAFight(t *testing.T) {
	s := strikesAs(t, "wizard", 60, "Fang")
	hat := s.holdsWonder(srd521.HatOfManySpellsID, 0, true)
	p := s.previewIntent(chargeIntent("time-stop", hat, 0))
	result := s.roll(s.request(p, p.Targets[0].ID), 1, 73)
	has(t, outcomes(receiptAs[srd521.CohortCastReceipt](t, result)), "Its user turns to stone for a moment", "is Petrified until the end of their next turn")
	if !s.actor2(s.actor).Conditions.Has("petrified") || s.encounter().Budget.Action {
		t.Fatalf("%+v, action %v", s.actor2(s.actor).Conditions, s.encounter().Budget.Action)
	}
	s.round(20)
	if !s.actor2(s.actor).Conditions.Has("petrified") {
		t.Fatal("not Petrified on the next turn")
	}
	s.round(20)
	if s.actor2(s.actor).Conditions.Has("petrified") {
		t.Fatal("still Petrified after the next turn")
	}
}
