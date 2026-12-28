//go:build integration

package handlers_test

import (
	"context"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func laden(item uuid.UUID) game.ActionIntent {
	return game.ActionIntent{Kind: srd521.ItemUse, EntryID: item.String() + srd521.LadenEntry}
}

// #2357 I35: a broom and a carpet carry their rider, slower under a heavy load.
func TestIntegrationBroomAndCarpetOfFlying(t *testing.T) {
	f := newPotionTable(t)
	broom := f.ring(srd521.BroomOfFlyingID)
	has(t, strings.Join(f.previewIntent(use(broom)).Options, " "), "With up to 200 pounds on it: a Fly Speed of 50 feet.")
	f.act(srd521.ItemUse, broom.String(), uuid.Nil)
	if f.sheet().FlySpeed != 50 {
		t.Fatalf("Fly Speed %d", f.sheet().FlySpeed)
	}
	f.refused(laden(broom), "You use it already")
	f.act(srd521.ItemUse, broom.String(), uuid.Nil)
	if f.sheet().FlySpeed != 0 {
		t.Fatal("still flying")
	}
	has(t, strings.Join(f.previewIntent(laden(broom)).Options, " "), "With more than 200 pounds on it: a Fly Speed of 30 feet.")
	f.act(srd521.ItemUse, broom.String()+srd521.LadenEntry, uuid.Nil)
	if f.sheet().FlySpeed != 30 {
		t.Fatalf("laden: Fly Speed %d", f.sheet().FlySpeed)
	}
	f.act(srd521.ItemUse, broom.String(), uuid.Nil)

	carpet := f.magic("Carpet", "misc", "very_rare", boughtMagic(srd521.CarpetOfFlyingID, "standard", ""))
	f.refused(use(carpet), "Take out the Carpet of Flying first.")
	f.exec(`UPDATE items SET properties=properties||'{"srd521_size":1}' WHERE id=$1`, carpet)
	f.act(srd521.EquipmentEquip, carpet.String(), uuid.Nil)
	has(t, strings.Join(f.previewIntent(use(carpet)).Options, " "), "a Fly Speed of 80 feet", "This one is 3 by 5 feet")
	f.act(srd521.ItemUse, carpet.String(), uuid.Nil)
	if f.sheet().FlySpeed != 80 {
		t.Fatalf("Fly Speed %d", f.sheet().FlySpeed)
	}
	f.act(srd521.ItemUse, carpet.String(), uuid.Nil)
	f.act(srd521.ItemUse, carpet.String()+srd521.LadenEntry, uuid.Nil)
	if f.sheet().FlySpeed != 40 {
		t.Fatalf("laden: Fly Speed %d", f.sheet().FlySpeed)
	}
	f.refused(laden(f.ring(srd521.WingedBootsID)), "Choose one of your items.")
}

// #2357 I35: the Cloak of the Bat flies and turns its wearer into a Bat, away from Bright
// Light.
func TestIntegrationCloakOfTheBat(t *testing.T) {
	s := storyMagicTable(t, "wizard")
	cloak := s.ring(srd521.CloakOfTheBatID)
	p := s.previewIntent(use(cloak))
	if !p.Available || len(p.Costs) != 0 {
		t.Fatalf("%q %+v", p.Reason, p.Costs)
	}
	s.featureTable.act(srd521.ItemUse, cloak.String(), uuid.Nil)
	if s.featureTable.sheet().FlySpeed != 40 {
		t.Fatalf("Fly Speed %d", s.featureTable.sheet().FlySpeed)
	}
	mind := s.featureTable.sheet().Abilities["intelligence"].Score
	bat := chargeIntent(srd521.PolymorphSpell+":bat", cloak, 0)
	p = s.previewIntent(bat)
	if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != s.actor {
		t.Fatalf("%q %+v", p.Reason, p.Targets)
	}
	s.roll(s.request(p, s.actor))
	sheet := s.featureTable.sheet()
	if sheet.Abilities["intelligence"].Score != mind || sheet.Abilities["strength"].Score != 2 || sheet.FlySpeed != 30 {
		t.Fatalf("Intelligence %d, Strength %d, Fly Speed %d", sheet.Abilities["intelligence"].Score, sheet.Abilities["strength"].Score, sheet.FlySpeed)
	}
	s.featureTable.act(srd521.EndConcentration, "", uuid.Nil)
	s.refused(bat, "again until the next dawn")
	s.refused(chargeIntent(srd521.PolymorphSpell+":wolf", cloak, 0), "")
}

// #2357 I29: the ring sees through walls for a minute, and strains whoever uses it again
// before a Long Rest.
func TestIntegrationRingOfXRayVision(t *testing.T) {
	f := newPotionTable(t)
	ring := f.ring(srd521.XRayRingID)
	f.act(srd521.ItemUse, ring.String(), uuid.Nil)
	if f.livePotions() != 1 {
		t.Fatal("no vision")
	}
	f.advance(0, 1)
	if f.livePotions() != 0 {
		t.Fatal("it lasts more than a minute")
	}
	has(t, strings.Join(f.previewIntent(use(ring)).Options, " "), "make a DC 15 Constitution saving throw")
	has(t, f.act(srd521.ItemUse, ring.String(), uuid.Nil, 20).Narrative, "succeeds")
	f.advance(0, 1)
	has(t, f.act(srd521.ItemUse, ring.String(), uuid.Nil, 1).Narrative, "Exhaustion 0 → 1")
	f.exec(`UPDATE items SET properties=properties-'srd521_used_since_rest' WHERE id=$1`, ring)
	f.advance(0, 1)
	f.act(srd521.ItemUse, ring.String(), uuid.Nil)
}

// #2357 I35: what keeps its wearer breathing, and a horse shod.
func TestIntegrationBreathingItemsAndHorseshoes(t *testing.T) {
	s := storyMagicTable(t, "wizard")
	s.ring(srd521.CloakOfMantaRayID)
	if s.featureTable.sheet().SwimSpeed != 60 {
		t.Fatalf("Swim Speed %d", s.featureTable.sheet().SwimSpeed)
	}
	shoes := s.holdsWonder("horseshoes-of-speed", 0, false)
	has(t, s.plays("horseshoes-of-speed", shoes, said("My riding horse Bess")), "My riding horse Bess", "Speed is 30 feet higher")
	has(t, s.plays("horseshoes-of-speed:power-unshoe", uuid.Nil, nil), "The shoes come off its hooves.")
}

// Whoever wears the necklace breathes where the owner rules that there is no air.
func TestIntegrationNecklaceOfAdaptationHasItsOwnAir(t *testing.T) {
	f := newResourceTable(t, "paladin", 5, 16)
	f.openFoe()
	f.ring(srd521.NecklaceOfAdaptationID)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	ctx, e := context.Background(), f.featureEngine()
	scene, err := e.RulingScene(ctx, f.campaign, testUserID, f.actor)
	f.must(err)
	d := game.AirDeclaration{Actor: f.actor, Location: *scene.Location, Revision: scene.AirRevision, Mode: srd521.AirlessMode}
	_, err = e.DeclareAir(ctx, f.campaign, testUserID, d)
	if err == nil || !strings.Contains(err.Error(), "With the Necklace of Adaptation, ") {
		t.Fatalf("no air: %v", err)
	}
	if state, _ := airState(t, f); state != nil {
		t.Fatalf("suffocates: %+v", state)
	}
}
