//go:build integration

package handlers_test

import (
	"strconv"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

const meldSpell = srd521.MeldStoneSpell

// stone states the stone the caster touches or stands merged in.
func (e *circleEnv) stone(id uuid.UUID, state string, fits bool, distance int) {
	e.t.Helper()
	e.setStat("srd521_meld_stone", map[string]any{"profile": "meld-stone-v1", "location_id": e.location, "stone_id": id, "name": "the standing stone", "distance_feet": distance, "fits_body": fits, "state": state, "exit": "the path beside it"})
}

func (e *circleEnv) melded() bool {
	e.t.Helper()
	return e.scalar(`SELECT (stats->'srd521_melded' IS NOT NULL)::text FROM player_characters WHERE id=$1`, e.mira) == "true"
}

// #1067: Meld into Stone needs a ruled stone the caster touches and fits.
func TestIntegrationMeldIntoStoneEntry(t *testing.T) {
	e := newRangerEnv(t, "Meld entry", meldSpell)
	stone := uuid.New()
	e.unavailable(meldSpell, 3, "ruled stone")
	for name, ruling := range map[string]struct {
		state    string
		fits     bool
		distance int
	}{"too small": {"intact", false, 5}, "out of touch": {"intact", true, 10}, "destroyed": {"destroyed", true, 5}} {
		e.stone(stone, ruling.state, ruling.fits, ruling.distance)
		if p := e.prepare(e.spell(meldSpell, 3)); p.Available {
			t.Fatalf("%s: %+v", name, p)
		}
	}
	e.stone(stone, "intact", true, 5)
	if p := e.prepare(e.spell(meldSpell, 2)); p.Available || e.melded() {
		t.Fatalf("level 2: %+v", p)
	}
	req := e.request(e.spell(meldSpell, 3), e.mira)
	first := e.confirm(req)
	if !sameTurnResult(first, e.confirm(req)) || !e.melded() || e.concentrating() != "" {
		t.Fatal("entry")
	}
	e.unavailable(meldSpell, 3, "already merged")
	// A Ritual enters the same way and spends no slot.
	other := newRangerEnv(t, "Meld ritual", meldSpell)
	other.stone(stone, "damaged", true, 0)
	other.cast(meldSpell+":"+srd521.CohortRitual, 0, other.mira)
	if !other.melded() || strings.ReplaceAll(other.slotsLeft(), " ", "") != other.slots {
		t.Fatalf("ritual: %s", other.slotsLeft())
	}
}

// #1068: inside, only the caster can be targeted, nothing moves it, foes can't
// find it, and 5 feet of movement leaves.
func TestIntegrationMeldIntoStoneInside(t *testing.T) {
	e := newRangerEnv(t, "Meld inside", meldSpell, "cure-wounds")
	stone := uuid.New()
	leave := meldSpell + ":" + srd521.MeldLeave
	e.unavailable(leave, 0, "not merged")
	rival := startWaveEncounter(t, e, false)
	e.stone(stone, "intact", true, 5)
	e.cast(meldSpell, 3, e.mira)
	if e.encounter().Merged != e.mira {
		t.Fatalf("merged %v", e.encounter().Merged)
	}
	for _, intent := range []game.ActionIntent{
		{ActorID: e.mira, Kind: combat.EncounterMove},
		{ActorID: e.mira, Kind: srd521.MartialAttack},
	} {
		if p := e.prepare(intent); p.Available || !strings.Contains(p.Reason, "merged with stone") {
			t.Fatalf("%s: %+v", intent.Kind, p)
		}
	}
	hp := e.casterHP()
	turn := e.endTurnWith(19)
	if len(turn.NPC) != 0 || e.casterHP() != hp {
		t.Fatalf("the rival %s found it: %+v", rival, turn.NPC)
	}
	// A spell on itself works; the same spell's other targets are gone.
	e.exec(`UPDATE player_characters SET hp=50 WHERE id=$1`, e.mira)
	p := e.prepare(e.spell("cure-wounds", 1))
	if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != e.mira {
		t.Fatalf("self only: %+v", p)
	}
	before := e.encounter().Budget.Movement
	req := e.request(e.spell(leave, 0), e.mira)
	first := e.confirm(req)
	if !sameTurnResult(first, e.confirm(req)) || e.melded() {
		t.Fatal("leave")
	}
	if enc := e.encounter(); enc.Budget.Movement != before-5 || !enc.Budget.Action || enc.Merged != uuid.Nil {
		t.Fatalf("after leaving: %+v from %d", enc.Budget, before)
	}
	if p := e.prepare(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterMove}); !p.Available {
		t.Fatalf("free to move: %+v", p)
	}
}

// #1069: minor damage harms no one; a stone it no longer fits deals 6d6 Force,
// a destroyed one 50, and both leave the caster Prone outside.
func TestIntegrationMeldIntoStoneExpulsion(t *testing.T) {
	expelled := meldSpell + ":" + srd521.MeldExpelled
	enter := func(t *testing.T, name string) (*circleEnv, uuid.UUID) {
		t.Helper()
		e := newRangerEnv(t, name, meldSpell)
		stone := uuid.New()
		e.stone(stone, "intact", true, 5)
		e.cast(meldSpell, 3, e.mira)
		return e, stone
	}
	prone := func(e *circleEnv) string {
		return e.scalar(`SELECT coalesce(stats->>'srd521_conditions','') FROM player_characters WHERE id=$1`, e.mira)
	}

	t.Run("minor damage and another stone", func(t *testing.T) {
		e, stone := enter(t, "Meld chipped")
		e.stone(stone, "damaged", true, 5)
		e.unavailable(expelled, 0, "Nothing has expelled")
		e.stone(uuid.New(), "destroyed", false, 5)
		e.unavailable(expelled, 0, "Nothing has expelled")
		if e.casterHP() != "108" || !e.melded() {
			t.Fatalf("hp %s", e.casterHP())
		}
	})
	for _, c := range []struct {
		name, state string
		fits        bool
		damage      int
	}{{"partly destroyed", "damaged", false, 6 * 4}, {"destroyed", "destroyed", true, 50}, {"transmuted", "transmuted", true, 50}} {
		t.Run(c.name, func(t *testing.T) {
			e, stone := enter(t, "Meld "+c.name)
			e.stone(stone, c.state, c.fits, 5)
			// Nothing else is open until the expulsion is resolved.
			e.unavailable(meldSpell+":"+srd521.MeldLeave, 0, "no longer holds you")
			e.dice.face = 4
			req := e.request(e.spell(expelled, 0), e.mira)
			first := e.confirm(req)
			r := receiptAs[srd521.CohortCastReceipt](t, first)
			if !sameTurnResult(first, e.confirm(req)) {
				t.Fatal("replay")
			}
			if e.casterHP() != strconv.Itoa(108-c.damage) || e.melded() || !strings.Contains(prone(e), "prone") || !strings.Contains(r.Results[0].Outcome, "the path beside it") {
				t.Fatalf("hp %s prone %q: %+v", e.casterHP(), prone(e), r.Results)
			}
		})
	}
}
