//go:build integration

package handlers_test

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// #2357 I42: a Wind Fan casts Gust of Wind, and tears when a further use before dawn fails.
func TestIntegrationWindFan(t *testing.T) {
	s := storyMagicTable(t, "fighter")
	s.meets("Fang")
	fan := s.magic("Fan", "misc", "uncommon", boughtMagic(srd521.WindFanID, "standard", ""))
	s.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1 AND item_type='weapon'`, s.actor)
	s.featureTable.act(srd521.EquipmentEquip, fan.String(), uuid.Nil)
	s.against(20, map[string]string{"Fang": "wolf"})
	s.sturdy("Fang")
	line := game.SceneAnswers{"inside": {"Fang"}, "protected_flames": {"0"}}
	s.must(s.answer(s.shown(chargeIntent(srd521.GustOfWindSpell, fan, 0)).SceneForm, line))
	has(t, strings.Join(s.previewIntent(chargeIntent(srd521.GustOfWindSpell, fan, 0)).Options, " "), "save DC 13", "Each further use before the next dawn adds a 20 percent chance")
	s.strikes(srd521.GustOfWindSpell, fan, 0, 2)
	if held := s.itemProperty(fan, srd521.ItemSpentKey); held != `["gust-of-wind"]` {
		t.Fatalf("used %s", held)
	}
	before := s.concentrationOf()
	if before == nil {
		t.Fatal("the wind takes no Concentration")
	}
	s.round(10)
	if form := s.shown(chargeIntent(srd521.GustOfWindSpell, fan, 0)).SceneForm; form != nil {
		delete(line, "protected_flames")
		s.must(s.answer(form, line))
	}
	again := s.previewIntent(chargeIntent(srd521.GustOfWindSpell, fan, 0))
	has(t, strings.Join(again.Options, " "), "there is a 20 percent chance that it doesn't work and tears")
	request := s.request(again, again.Targets[0].ID)
	result := s.roll(request, 20)
	receipt := receiptAs[srd521.CohortCastReceipt](t, result)
	has(t, receipt.Reason, "no spell is cast", "on 20 or less it fails: the Wind Fan tears into useless, nonmagical tatters")
	if now := s.concentrationOf(); len(receipt.Results) != 0 || now == nil || now.ID != before.ID || s.number(`SELECT count(*) FROM items WHERE id=$1`, fan) != 0 {
		t.Fatalf("%+v, concentration %+v", receipt.Results, now)
	}
	if s.encounter().Budget.Action {
		t.Fatal("the torn fan took no action")
	}
}

// #2357 I47: whoever peers into a Dragon Orb controls it or is Charmed by it.
func TestIntegrationDragonOrb(t *testing.T) {
	s := storyMagicTable(t, "wizard")
	orb := s.magic("Orb", "misc", "artifact", boughtMagic(srd521.DragonOrbID, "standard", ""))
	s.refused(chargeIntent(srd521.CureWoundsSpell, orb, 0), "attuned")
	s.featureTable.act(srd521.ItemAttune, orb.String(), uuid.Nil)
	s.refused(chargeIntent(srd521.CureWoundsSpell, orb, 0), "Peer into the Dragon Orb first")
	has(t, s.plays("dragon-orb-gaze", orb, nil, 20), "you succeed on a Charisma saving throw", "control the orb")
	s.refused(chargeIntent("dragon-orb-gaze", orb, 0), "You already control the Dragon Orb")
	s.exec(`UPDATE player_characters SET hp=5 WHERE id=$1`, s.actor)
	cure := s.previewIntent(chargeIntent(srd521.CureWoundsSpell, orb, 0))
	has(t, strings.Join(cure.Options, " "), "at level 9", "4 charges of the 7 left")
	s.confirm(s.request(cure, s.actor), 2)
	if hp := s.number(`SELECT hp FROM player_characters WHERE id=$1`, s.actor); hp < 5+36 {
		t.Fatalf("%d Hit Points after 18d8 at 2 each", hp)
	}
	s.strikes(srd521.DetectMagicID, orb, 0, 2)
	if n := s.charges(orb); n != 3 {
		t.Fatalf("%d charges", n)
	}
	has(t, s.plays("dragon-orb-call", orb, nil), "Chromatic dragons in range feel compelled")
	s.mustTell("Chromatic dragons in range feel compelled to come to the orb")
	s.refused(chargeIntent("dragon-orb-call", orb, 0), "")

	// The struggle begins anew with a new Attunement, and this time the orb wins it.
	s.featureTable.act(srd521.ItemUnattune, orb.String(), uuid.Nil)
	s.featureTable.act(srd521.ItemAttune, orb.String(), uuid.Nil)
	s.refused(chargeIntent(srd521.DaylightSpell, orb, 0), "Peer into the Dragon Orb first")
	has(t, s.plays("dragon-orb-gaze", orb, nil, 1), "you fail on a Charisma saving throw", "has you Charmed")
	s.refused(game.ActionIntent{Kind: srd521.ItemUnattune, EntryID: orb.String()}, "has you Charmed")
	s.refused(chargeIntent("dragon-orb-gaze", orb, 0), "has you Charmed")
	s.refused(chargeIntent(srd521.DaylightSpell, orb, 0), "has you Charmed")
}

// #2357 I47: a Manual of Golems makes one golem for a great spellcaster, and hurts anybody else.
func TestIntegrationManualOfGolems(t *testing.T) {
	manual := func(s sceneTable) uuid.UUID {
		return s.magic("Manual", "misc", "very_rare", strings.TrimSuffix(boughtMagic(srd521.ManualOfGolemsID, "standard", ""), "}")+`,"srd521_parts":{"Clay Golem":1}}`)
	}
	make := "manual-of-golems-clay"
	s := storyMagicTable(t, "fighter")
	book := manual(s)
	s.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, s.actor)
	hp := s.number(`SELECT hp FROM player_characters WHERE id=$1`, s.actor)
	has(t, strings.Join(s.previewIntent(chargeIntent(make, book, 0)).Options, " "), "the book tears at your mind for 6d6 Psychic damage")
	has(t, s.plays(make, book, nil, 1, 1, 1, 1, 1, 1), "the book tears at your mind for 6 Psychic damage")
	if now := s.number(`SELECT hp FROM player_characters WHERE id=$1`, s.actor); now != hp-6 || s.number(`SELECT count(*) FROM items WHERE id=$1`, book) != 1 {
		t.Fatalf("%d of %d Hit Points", now, hp)
	}

	s = storyMagicTable(t, "wizard")
	book = manual(s)
	s.exec(`DELETE FROM items WHERE player_character_id=$1 AND properties ? 'srd521_gold'`, s.actor)
	s.refused(chargeIntent(make, book, 0), "The supplies cost 65000 GP")
	s.pouch(6_500_100)
	preview := s.previewIntent(chargeIntent(make, book, 0))
	has(t, strings.Join(preview.Options, " "), "The supplies cost 65000 GP", "30 days", "burns in eldritch flames")
	start := s.clock()
	has(t, s.plays(make, book, nil), "The user works through the book and makes a Clay Golem")
	if spent := s.clock() - start; spent != 30*86400 {
		t.Fatalf("%d seconds of work", spent)
	}
	if s.number(`SELECT count(*) FROM items WHERE id=$1`, book) != 0 {
		t.Fatal("the book is still there")
	}
	s.mustTell("under the user's control, and it understands and obeys their commands")
	has(t, s.plays(make+":power-gone", uuid.Nil, nil), "The golem serves you no longer")
	if tells := s.tells(); strings.Contains(tells, "Clay Golem") {
		t.Fatal(tells)
	}
}
