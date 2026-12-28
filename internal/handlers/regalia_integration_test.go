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
	"github.com/jackc/pgx/v5"
)

// #2357 I44: the Robe of Stars takes its wearer to the Astral Plane, also out of a fight,
// and gives its stars back at dusk.
func TestIntegrationRobeOfStars(t *testing.T) {
	s := storyMagicTable(t, "fighter")
	s.meets("Fang")
	own := s.featureTable.sheet().Saves["wisdom"].Value
	robe := s.ring(srd521.RobeOfStarsID)
	if got := s.featureTable.sheet().Saves["wisdom"].Value; got != own+1 {
		t.Fatalf("Wisdom save %d, before %d", got, own)
	}
	has(t, s.plays(srd521.RobeOfStarsID, robe, nil), "The user is in the Astral Plane")
	s.refused(chargeIntent(srd521.RobeOfStarsID, robe, 0), "")
	has(t, s.plays(srd521.RobeOfStarsID+":power-return", uuid.Nil, nil), "back in the space they left")

	s.against(20, map[string]string{"Fang": "wolf"})
	s.sturdy("Fang")
	hp := s.hp(s.names["Fang"])
	stars := s.previewIntent(chargeIntent(srd521.MagicMissileSpell, robe, 0))
	has(t, strings.Join(stars.Options, " "), "at level 5", "1 star of the 6 left")
	s.strikes(srd521.MagicMissileSpell, robe, 0, 2, "Fang")
	if left := s.hp(s.names["Fang"]); left != hp-7*5 {
		t.Fatalf("seven darts of 1d4 + 1 leave %d of %d", left, hp)
	}
	if n := s.charges(robe); n != 5 {
		t.Fatalf("%d stars", n)
	}
	s.round(10)
	has(t, s.plays(srd521.RobeOfStarsID, robe, nil), "in the Astral Plane", "You are out of the fight")
	if e := s.encounter(); e.Status != "completed" || !e.Departed {
		t.Fatalf("%s, departed %v", e.Status, e.Departed)
	}
	has(t, s.plays(srd521.RobeOfStarsID+":power-return", uuid.Nil, nil), "back in the space they left")

	// Dawn gives no star back, and dusk gives 1d6: a 3.
	for _, rest := range []struct {
		hour  int
		faces []int
		stars int
	}{{5, nil, 1}, {17, []int{3}, 4}} {
		s.exec(`UPDATE items SET properties=(properties-'`+srd521.ItemDawnsKey+`')||'{"srd521_charges":1}' WHERE id=$1`, robe)
		s.exec(`INSERT INTO campaign_time(campaign_id,day,hour,minute,second) VALUES($1,9,$2,30,0) ON CONFLICT(campaign_id) DO UPDATE SET day=9,hour=$2,minute=30,second=0`, s.campaign, rest.hour)
		s.featureTable.act(srd521.ShortRest, "", uuid.Nil, rest.faces...)
		if n := s.charges(robe); n != rest.stars {
			t.Fatalf("%d stars after the hour from %d:30, want %d", n, rest.hour, rest.stars)
		}
	}
}

// #2357 I44: each prayer bead casts its spell as a Bonus Action, once until the next dawn.
func TestIntegrationPrayerBeads(t *testing.T) {
	s := storyMagicTable(t, "cleric")
	s.meets("Fang")
	beads := s.ring(srd521.NecklaceOfPrayerBeadsID)
	s.exec(`UPDATE items SET properties=properties||'{"srd521_parts":{"Bead of Blessing":2,"Bead of Curing":1,"Bead of Favor":0,"Bead of Smiting":1,"Bead of Summons":0,"Bead of Wind Walking":1}}' WHERE id=$1`, beads)
	if casts := s.casts(beads); !slices.Equal(casts, []string{srd521.BlessSpell, srd521.CureWoundsSpell, srd521.ShiningSmiteSpell, srd521.WindWalkSpell}) {
		t.Fatalf("the necklace casts %v", casts)
	}
	s.refused(chargeIntent(srd521.GuardianOfFaithSpell, beads, 0), "no Bead of Summons left")
	spent := func() string {
		return s.word(`SELECT COALESCE(stats#>>'{srd521,casting,slots}','')||COALESCE(stats#>>'{srd521_resources}','') FROM player_characters WHERE id=$1`, s.actor)
	}
	slots := spent()
	s.against(5, map[string]string{"Fang": "wolf"})
	s.sturdy("Fang")
	bonus := func(entry string) *game.ActionPreview {
		t.Helper()
		p := s.previewIntent(chargeIntent(entry, beads, 0))
		if !p.Available || !slices.ContainsFunc(p.Costs, func(c game.ActionCost) bool { return c.ResourceID == "bonus-action" }) || slices.ContainsFunc(p.Costs, func(c game.ActionCost) bool { return c.ResourceID == "magic-action" }) {
			t.Fatalf("%s: %q %+v", entry, p.Reason, p.Costs)
		}
		return p
	}
	for turn := range 2 {
		p := bonus(srd521.BlessSpell)
		request := s.request(p, uuid.Nil)
		request.TargetIDs = []uuid.UUID{s.actor}
		s.confirm(request, 2)
		if b := s.encounter().Budget; !b.Action || b.BonusAction {
			t.Fatalf("turn %d: %+v", turn, b)
		}
		s.refused(chargeIntent(srd521.CureWoundsSpell, beads, 0), "")
		s.round(2)
	}
	s.refused(chargeIntent(srd521.BlessSpell, beads, 0), "again until the next dawn")
	p := bonus(srd521.CureWoundsSpell)
	has(t, strings.Join(p.Options, " "), "at level 2")
	s.confirm(s.request(p, s.actor), 2)
	if got := spent(); got != slots {
		t.Fatalf("slots %v, before %v", got, slots)
	}
	s.refused(chargeIntent(srd521.CureWoundsSpell, beads, 0), "again until the next dawn")
}

// #2357 I27: the Rod of Alertness casts four spells at will. Planted, it lights the place and
// guards the character and its allies until somebody pulls it out.
func TestIntegrationRodOfAlertness(t *testing.T) {
	s := storyMagicTable(t, "fighter")
	s.meets("Fang", "Mara")
	rod := s.magic("Rod", "misc", "very_rare", boughtMagic(srd521.RodOfAlertnessID, "standard", ""))
	s.featureTable.act(srd521.ItemAttune, rod.String(), uuid.Nil)
	s.refused(use(rod), "Hold the Rod of Alertness first.")
	s.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1 AND item_type='weapon'`, s.actor)
	s.featureTable.act(srd521.EquipmentEquip, rod.String(), uuid.Nil)
	if casts := s.casts(rod); !slices.Equal(casts, []string{srd521.DetectEvilGoodSpell, srd521.DetectMagicID, srd521.DetectPoisonSpell, srd521.SeeInvisibilitySpell}) {
		t.Fatalf("the rod casts %v", casts)
	}
	s.befriends(map[string]string{"Mara": "guard"})
	s.against(20, map[string]string{"Fang": "wolf"})
	s.sturdy("Fang", "Mara")
	armor, save := s.featureTable.sheet().Defenses["armor-class"].Value, s.featureTable.sheet().Saves["wisdom"].Value
	p := s.previewIntent(use(rod))
	if !p.Available || p.Costs[0].ResourceID != "magic-action" {
		t.Fatalf("%q %+v", p.Reason, p.Costs)
	}
	s.roll(s.request(p, uuid.Nil))
	sheet := s.featureTable.sheet()
	if sheet.Defenses["armor-class"].Value != armor+1 || sheet.Saves["wisdom"].Value != save+1 {
		t.Fatalf("AC %d of %d, save %d of %d", sheet.Defenses["armor-class"].Value, armor, sheet.Saves["wisdom"].Value, save)
	}
	if s.word(`SELECT equipped::text FROM items WHERE id=$1`, rod) != "false" {
		t.Fatal("the planted rod is still in the hand")
	}
	e := s.encounter()
	if glow := e.GlowOn(s.names["Mara"]); glow == nil || glow.Bonus != 1 {
		t.Fatalf("Mara's light: %+v", glow)
	}
	if e.GlowOn(s.names["Fang"]) != nil {
		t.Fatal("the rod guards a foe")
	}
	s.refused(game.ActionIntent{Kind: srd521.EquipmentEquip, EntryID: rod.String()}, "stands in the ground")
	s.round(2)
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		e.Place(s.names["Mara"], 70)
		return nil
	})
	if s.encounter().GlowOn(s.names["Mara"]) != nil {
		t.Fatal("the light reaches 70 feet")
	}
	p = s.previewIntent(use(rod))
	has(t, strings.Join(p.Options, " "), "you pull it out of the ground")
	s.roll(s.request(p, uuid.Nil))
	if got := s.featureTable.sheet().Defenses["armor-class"].Value; got != armor {
		t.Fatalf("AC %d, before %d", got, armor)
	}
	if s.encounter().Actors[0].Glow != nil && s.playerActor().Glow != nil {
		t.Fatal("the light stays")
	}
	s.round(2)
	s.featureTable.act(srd521.EquipmentEquip, rod.String(), uuid.Nil)
	s.refused(use(rod), "can't do that again until the next dawn")
}
