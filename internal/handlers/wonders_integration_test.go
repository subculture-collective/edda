//go:build integration

package handlers_test

import (
	"fmt"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// said is what a player says about an item's power, and the storyteller's yes to it.
func said(what string) game.SceneAnswers {
	return game.SceneAnswers{"what": {what}, "possible": {"yes"}}
}

// holdsWonder gives the character an item of so many charges, or of none, in the hand or at
// hand.
func (f *featureTable) holdsWonder(id string, charges int, inHand bool) uuid.UUID {
	f.t.Helper()
	family, variant, many := strings.Cut(id, "/")
	if !many {
		variant = "standard"
	}
	item := f.magic(srd521.ItemLabel(family), "misc", "rare", boughtMagic(family, variant, ""))
	f.exec(`UPDATE items SET equipped=$2,properties=properties||jsonb_build_object('srd521_attuned',$3::boolean) WHERE id=$1`, item, inHand, srd521.Attunable(id))
	if charges > 0 {
		f.exec(`UPDATE items SET properties=properties||jsonb_build_object('srd521_charges',$2::int) WHERE id=$1`, item, charges)
	}
	return item
}

// #2357 I43 and I47: powers that stay until somebody ends them, with the action each takes.
func TestIntegrationWondersThatStay(t *testing.T) {
	s := travelTable(t, "fighter")
	shackles := s.holdsWonder("dimensional-shackles", 0, false)
	has(t, s.plays("dimensional-shackles", shackles, said("The bound mage; Hound can take them off too")), "can't teleport", "DC 30 Strength (Athletics)")
	has(t, s.tells(), "The bound mage")
	s.refused(chargeIntent("dimensional-shackles", shackles, 0), "at work already: “The bound mage")
	s.passes(40 * 24 * 3600)
	has(t, s.tells(), "The bound mage")
	has(t, s.plays("dimensional-shackles:power-unshackle", uuid.Nil, nil), "The shackles come off")
	if strings.Contains(s.tells(), "The bound mage") {
		t.Fatal(s.tells())
	}

	rod := s.holdsWonder("immovable-rod", 0, false)
	has(t, s.plays("immovable-rod", rod, said("Across the door, so that nobody opens it")), "8,000 pounds")
	has(t, s.plays("immovable-rod:power-release", uuid.Nil, nil), "The rod is free")

	// A rope takes one command after the other, and ends with whoever gives it away.
	rope := s.holdsWonder("rope-of-climbing", 0, true)
	s.plays("rope-of-climbing", rope, said("Up to the balcony, and knot yourself"))
	has(t, s.plays("rope-of-climbing:power-command", uuid.Nil, said("Untie yourself from the balcony")), "Untie yourself from the balcony")
	has(t, s.tells(), "Untie yourself from the balcony")
	s.exec(`DELETE FROM items WHERE id=$1`, rope)
	shackled := s.plays("dimensional-shackles", shackles, said("The bound mage"))
	has(t, shackled, "can't teleport")
	if strings.Contains(s.tells(), "Untie yourself") {
		t.Fatal(s.tells())
	}
}

// A Feather Token and a supply are used up: the token at once, the glue with its last ounce.
func TestIntegrationWondersThatRunOut(t *testing.T) {
	s := travelTable(t, "fighter")
	count := func(item uuid.UUID) int {
		return s.number(`SELECT count(*) FROM items WHERE id=$1 AND quantity>0`, item)
	}
	anchor := s.holdsWonder("feather-token/anchor", 0, false)
	has(t, s.plays("feather-token-anchor", anchor, said("The ferry")), "Nothing can move the vessel", "is used up")
	if count(anchor) != 0 {
		t.Fatal("the token is still there")
	}
	has(t, s.tells(), "The ferry")
	s.passes(25 * 3600)
	if strings.Contains(s.tells(), "The ferry") {
		t.Fatal(s.tells())
	}

	glue := s.holdsWonder("sovereign-glue", 2, false)
	has(t, s.plays("sovereign-glue", glue, said("The lid and the chest")), "Gluing (Utilize action; a power of the Sovereign Glue)", "spends 1 ounce and has 1 left")
	has(t, s.plays("sovereign-glue", glue, said("The door and its frame")), "is used up")
	if count(glue) != 0 {
		t.Fatal("the flask is still there")
	}
}

// Edda rolls the tables: what a bean grows into, which card comes up.
func TestIntegrationWonderTables(t *testing.T) {
	s := travelTable(t, "fighter")
	beans := s.holdsWonder("bag-of-beans", 3, false)
	has(t, s.plays("bag-of-beans", beans, said("By the gate"), 1), "The roll is 1: 5d4 toadstools", "spends 1 bean and has 2 left")
	has(t, s.plays("bag-of-beans", beans, said("By the gate"), 100), "The roll is 100: A giant beanstalk")

	deck := s.holdsWonder("mysterious-deck", 0, false)
	s.refused(chargeIntent("mysterious-deck-full", deck, 0), "has no 22 cards left")
	s.exec(`UPDATE items SET properties=properties||'{"srd521_parts":{"13 cards":0,"22 cards":1}}' WHERE id=$1`, deck)
	s.refused(chargeIntent("mysterious-deck", deck, 0), "has no 13 cards left")
	has(t, s.plays("mysterious-deck-full", deck, said("Two, and this is the first"), 5), "The roll is 5: Balance")
	if got := s.itemProperty(deck, "srd521_parts"); !strings.Contains(got, `"22 cards": 1`) {
		t.Fatal(got)
	}

	// Several illusions of the deck stand at once, each until its card is taken away.
	cards := s.holdsWonder("deck-of-illusions", 20, false)
	has(t, s.plays("deck-of-illusions", cards, said("By the well"), 3), "an Adult Red Dragon", "has 19 left")
	has(t, s.plays("deck-of-illusions", cards, said("On the bridge"), 45), "The roll is 45")
	tells := s.tells()
	has(t, tells, "By the well", "an Adult Red Dragon", "On the bridge")
}

// The Iron Flask and the mirror: the creature's own save, with Advantage for one who knows.
func TestIntegrationWondersThatTrap(t *testing.T) {
	s := travelTable(t, "fighter")
	flask := s.holdsWonder("iron-flask", 0, true)
	trap := game.SceneAnswers{"what": {"The fire elemental"}, "possible": {"yes"}, "save": {"0"}, "eased": {"yes"}}
	has(t, s.plays("iron-flask", flask, trap, 3, 17), "succeeds on a Wisdom saving throw (17 against DC 17)", "It isn't trapped")
	trap["eased"] = []string{"no"}
	has(t, s.plays("iron-flask", flask, trap, 16), "fails a Wisdom saving throw (16 against DC 17)", "The creature is in the flask")
	s.refused(chargeIntent("iron-flask", flask, 0), "at work already")
	has(t, s.plays("iron-flask:power-release", uuid.Nil, nil), "obeys the user's commands for 1 hour")

	mirror := s.holdsWonder("mirror-of-life-trapping", 0, false)
	sees := game.SceneAnswers{"what": {"The guard"}, "possible": {"yes"}, "save": {"1"}, "eased": {"no"}}
	s.refused(chargeIntent("mirror-trap", mirror, 0), "isn't active now")
	s.plays("mirror-of-life-trapping", mirror, said("On the wall of the vault"))
	has(t, s.plays("mirror-trap", mirror, sees, 5), "fails a Charisma saving throw (6 against DC 15)", "in a cell of endless fog")
	talk := said("The guard: who sent you?")
	talk["tells"] = []string{"The Baron did"}
	has(t, s.plays("mirror-talk", mirror, talk), "The Baron did")
	s.plays("mirror-free", mirror, said("The guard"))
	has(t, s.plays("mirror-of-life-trapping:power-sleep", uuid.Nil, nil), "traps nobody any more")
}

// The rod's paradise lasts until the user goes back, and rests for 10 days after that use.
func TestIntegrationRodOfSecurity(t *testing.T) {
	s := travelTable(t, "fighter")
	rod := s.holdsWonder("rod-of-security", 0, true)
	away := said("Ash and Hound; a garden by the sea")
	away["tells"] = []string{"66 days"}
	has(t, s.plays("rod-of-security", rod, away), "a paradise that lies outside the planes", "66 days", "can't do that again for 10 days")
	has(t, s.plays("rod-of-security:power-return", uuid.Nil, nil), "back where they were")
	s.refused(chargeIntent("rod-of-security", rod, 0), "can't do that again for 10 days")
	s.passes(10 * 24 * 3600)
	s.plays("rod-of-security", rod, away)
}

// A Sphere of Annihilation takes a DC 25 check, which a Talisman of the Sphere eases.
func TestIntegrationSphereOfAnnihilation(t *testing.T) {
	s := travelTable(t, "wizard")
	sphere := s.holdsWonder("sphere-of-annihilation", 0, false)
	bonus := 0
	fmt.Sscan(strings.TrimPrefix(strings.Fields(strings.SplitN(s.plays("sphere-of-annihilation", sphere, said("Between the pillars"), 1), "check ", 2)[1])[0], "+"), &bonus)
	bonus-- // What the first roll, a 1, came to without it.
	if bonus < 1 {
		t.Fatalf("Arcana %+d", bonus)
	}
	need := 25 - bonus
	failed := s.plays("sphere-of-annihilation", sphere, said("Between the pillars"), need-1)
	has(t, failed, "vs DC 25 fails", "moves 10 feet straight toward you")
	has(t, s.plays("sphere-of-annihilation", sphere, said("Between the pillars"), need), "vs DC 25 succeeds", "controls the sphere until the start of their next turn")

	talisman := s.holdsWonder("talisman-of-the-sphere", 0, true)
	has(t, s.plays("sphere-of-annihilation", sphere, said("Between the pillars"), 1, need), "vs DC 25 succeeds")
	s.attuned(talisman, false)
	has(t, s.plays("sphere-of-annihilation", sphere, said("Between the pillars"), 1), "vs DC 25 fails")
}

// In a fight each power costs what it says: a Utilize action, or a Bonus Action later.
func TestIntegrationWondersInAFight(t *testing.T) {
	s := storyMagicTable(t, "fighter")
	fortress := s.holdsWonder("instant-fortress", 0, false)
	rod := s.holdsWonder("immovable-rod", 0, false)
	s.meets("Bones")
	s.against(30, map[string]string{"Bones": "wolf"})
	s.sturdy("Bones")
	s.plays("immovable-rod", rod, said("Over the pit"))
	if s.encounter().Budget.Action {
		t.Fatal("the rod took no action")
	}
	s.round(1)
	s.plays("instant-fortress", fortress, said("Behind us"))
	if b := s.encounter().Budget; b.Action || !b.BonusAction {
		t.Fatalf("%+v", b)
	}
	has(t, s.plays("instant-fortress:power-door", uuid.Nil, nil), "The door obeys")
	if s.encounter().Budget.BonusAction {
		t.Fatal("the door took no Bonus Action")
	}
	has(t, s.tells(), "Over the pit", "Behind us")
}
