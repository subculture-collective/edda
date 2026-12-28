//go:build integration

package handlers_test

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// #2357 I39: each patch of a Robe of Useful Items becomes the thing it shows.
func TestIntegrationRobeOfUsefulItems(t *testing.T) {
	s := travelTable(t, "fighter")
	s.exec(`DELETE FROM items WHERE player_character_id=$1 AND properties ? 'srd521_gold'`, s.actor)
	s.pouch(700)
	robe := s.magic("Robe of Useful Items", "misc", "uncommon", boughtMagic(srd521.RobeOfUsefulItemsID, "standard", ""))
	s.exec(`UPDATE items SET properties=properties||'{"srd521_parts":{"Dagger patch":1,"Bullseye Lantern patch":1,"bag of coins patch":1,"Riding Horse patch":1,"Mastiffs patch":1,"Rowboat patch":1,"Spell Scroll patch":1,"iron door patch":1,"gems patch":1,"potions patch":1}}' WHERE id=$1`, robe)
	dagger := chargeIntent("robe-patch-dagger", robe, 0)
	s.refused(dagger, "You must wear the Robe of Useful Items.")
	s.featureTable.act(srd521.EquipmentEquip, robe.String(), uuid.Nil)
	owns := func(name string) int {
		return s.number(`SELECT coalesce(sum(quantity),0) FROM items WHERE player_character_id=$1 AND name=$2`, s.actor, name)
	}

	has(t, s.plays("robe-patch-dagger", robe, nil), "The patch comes off the robe and is the thing it showed. You have 1 x Dagger now")
	if owns("Dagger") != 1 {
		t.Fatal("no dagger")
	}
	s.refused(dagger, "")
	for _, cast := range s.casts(robe) {
		if cast == "robe-patch-dagger" || cast == "robe-patch-ladder" {
			t.Fatal("the robe still offers", cast)
		}
	}
	has(t, s.plays("robe-patch-lantern", robe, nil), "Lantern, Bullseye, full of oil and lit")
	if s.number(`SELECT count(*) FROM items WHERE player_character_id=$1 AND properties#>>'{srd521_lamp_fuel,lit_at}' IS NOT NULL`, s.actor) != 1 {
		t.Fatal("the lantern is dark")
	}
	has(t, s.plays("robe-patch-gold", robe, nil), "You have 100 GP now")
	if gp := s.number(`SELECT coalesce((properties->>'srd521_gold')::int,0) FROM items WHERE player_character_id=$1 AND properties ? 'srd521_gold'`, s.actor); gp < 100 {
		t.Fatal(gp, "GP")
	}
	has(t, s.plays("robe-patch-horse", robe, nil), "You have Riding Horse and 1 x Riding Saddle now")
	has(t, s.plays("robe-patch-mastiffs", robe, nil), "You have Mastiff and Mastiff 2 now")
	has(t, s.plays("robe-patch-rowboat", robe, nil), "You have Rowboat now")
	if n := s.number(`SELECT count(*) FROM srd521_transports WHERE character_id=$1 AND status='open'`, s.actor); n != 4 {
		t.Fatal(n, "animals and boats")
	}
	has(t, s.plays("robe-patch-gems", robe, nil), "10 x Gem (100 GP)")
	has(t, s.plays("robe-patch-potions", robe, nil), "4 x Potion of Healing")
	has(t, s.plays("robe-patch-door", robe, said("The arch to the cellar, barred on our side")), "The arch to the cellar", "An iron door fills the opening")

	scroll := chargeIntent("robe-patch-scroll", robe, 0)
	s.mustRefuse(s.shown(scroll).SceneForm, game.SceneAnswers{"what": {"Wish"}}, "level 9")
	has(t, s.plays("robe-patch-scroll", robe, game.SceneAnswers{"what": {"Fireball"}}), "a Spell Scroll of Fireball")
	if owns("Spell Scroll of Fireball") != 1 {
		t.Fatal("no scroll")
	}
	if left := s.casts(robe); len(left) != 0 {
		t.Fatal("the robe still has", strings.Join(left, ", "))
	}
}
