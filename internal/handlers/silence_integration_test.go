//go:build integration

package handlers_test

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestIntegrationSilence(t *testing.T) {
	e := newCircleEnv(t, "Silence")
	e.entitle("silence", "cure-wounds", "shatter")
	e.unavailable("silence", 2, "ruled sphere")
	e.area("silence", areaOptions{distance: 121, size: 20})
	e.unavailable("silence", 2, "ruled sphere")
	e.area("silence", areaOptions{distance: 0, size: 20, creatures: []uuid.UUID{e.mira}})
	e.unavailable("silence", 1, "level 2")
	e.unavailable("silence:ritual", 2, "no slot")
	before := campaignSnapshot(t, e.campaign)
	if p := e.prepare(e.spell("silence", 2)); !p.Available || campaignSnapshot(t, e.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	// A Ritual takes 10 minutes longer and no slot.
	ritual := e.cast("silence:ritual", 0, e.mira)
	if ritual.SlotLevel != 0 || ritual.TimeAfter-ritual.TimeBefore < 600 || e.concentrating() != "silence" {
		t.Fatalf("ritual: %+v", ritual)
	}
	// Ruled inside, no spell with a Verbal component can be cast.
	e.unavailable("cure-wounds", 1, "inside a Silence")
	e.unavailable("silence", 2, "inside a Silence")
	// A creature only partly inside is not ruled in, and can cast.
	e.area("silence", areaOptions{distance: 0, size: 20})
	if p := e.prepare(e.spell("cure-wounds", 1)); !p.Available {
		t.Fatalf("outside the sphere: %+v", p)
	}
	// Once concentration ends, the ruled area silences nobody.
	e.area("silence", areaOptions{distance: 0, size: 20, creatures: []uuid.UUID{e.mira}})
	e.action(srd521.EndConcentration)
	if p := e.prepare(e.spell("cure-wounds", 1)); !p.Available {
		t.Fatalf("after the spell ended: %+v", p)
	}

	rival := startWaveEncounter(t, e, false)
	pot := e.object("Pot", 30, false, false)
	e.setMagical(pot, false)
	e.defense(rival, "construct", false)
	bramHP := func() string { return e.scalar(`SELECT hp::text FROM player_characters WHERE id=$1`, e.bram) }
	full := bramHP()
	inside := []uuid.UUID{rival, e.bram}
	e.area("silence", areaOptions{distance: 60, size: 20, creatures: inside, objects: []uuid.UUID{pot}})
	cast := e.cast("silence", 2, e.mira)
	if !strings.Contains(e.encode(cast), "Verbal component") {
		t.Fatalf("receipt: %+v", cast.Results)
	}
	deafened := func() bool { return e.actorOf(rival).Conditions.Has(srd521.ConditionDeafened) }
	if z := e.encounter().Zone; z == nil || z.Spell != "silence" || !deafened() || e.actorOf(e.mira).Conditions.Has(srd521.ConditionDeafened) {
		t.Fatalf("zone: %+v", e.encounter().Zone)
	}
	e.endTurnWith(3)

	// Entirely inside, creatures and objects take no Thunder damage.
	e.area("shatter", areaOptions{distance: 30, size: 10, creatures: inside, objects: []uuid.UUID{pot}})
	receipt := e.encode(e.cast("shatter", 2, e.mira))
	if e.hp(rival) != "200" || bramHP() != full || !strings.Contains(receipt, "Immunity to Thunder damage inside Silence") || !strings.Contains(receipt, "takes no Thunder damage") {
		t.Fatalf("inside: rival %s, Bram %s, %s", e.hp(rival), bramHP(), receipt)
	}
	e.endTurnWith(3)

	// Ruled out of the sphere, the rival hears again and takes the damage.
	e.area("silence", areaOptions{distance: 60, size: 20})
	e.cast("shatter", 2, e.mira)
	if e.hp(rival) == "200" || bramHP() == full || deafened() {
		t.Fatalf("outside: rival %s, Bram %s, deafened %v", e.hp(rival), bramHP(), deafened())
	}
	e.endTurnWith(3)

	e.area("silence", areaOptions{distance: 60, size: 20, creatures: inside})
	e.action(combat.EncounterDodge)
	if !deafened() {
		t.Fatal("not deafened on re-entry")
	}
	e.endTurnWith(3)
	e.action(srd521.EndConcentration)
	if e.encounter().Zone != nil || deafened() {
		t.Fatalf("after the spell ended: %+v", e.encounter().Zone)
	}
}
