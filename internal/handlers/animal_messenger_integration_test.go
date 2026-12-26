//go:build integration

package handlers_test

import (
	"context"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

const messengerSpell, messengerJourney = srd521.AnimalMessengerSpell, srd521.AnimalMessengerSpell + ":" + srd521.MessengerJourney

// messengerEnv is a Ranger with a Tiny Beast beside it and a town it visited.
func messengerEnv(t *testing.T, name string, size string, rating float64) (*circleEnv, uuid.UUID, uuid.UUID) {
	t.Helper()
	e := newRangerEnv(t, name, messengerSpell)
	beast := e.creature("Sparrow", 1, 20, "none")
	e.exec(`UPDATE npcs SET properties=properties||jsonb_build_object('srd521_messenger_beast',$2::jsonb) WHERE id=$1`, beast, e.encode(map[string]any{"size": size, "beast": true, "challenge_rating": rating, "charisma_save_modifier": -3, "flies": true}))
	var town uuid.UUID
	e.must(testPool.QueryRow(context.Background(), `INSERT INTO locations(campaign_id,name,location_type) VALUES($1,'Fenwick','town') RETURNING id`, e.campaign).Scan(&town))
	return e, beast, town
}

func (e *circleEnv) errand(town uuid.UUID, visited bool, miles int, message string) {
	e.t.Helper()
	e.setStat("srd521_messenger", map[string]any{"profile": "animal-messenger-v1", "location_id": e.location, "destination_id": town, "destination_visited": visited, "distance_miles": miles, "recipient": "a red-haired dwarf in a pointed hat", "message": message})
}

func (e *circleEnv) where(npc uuid.UUID) string {
	e.t.Helper()
	return e.scalar(`SELECT coalesce(location_id::text,'') FROM npcs WHERE id=$1`, npc)
}

// #1037: admission. A Tiny Beast that fails a Charisma save takes the message.
func TestIntegrationAnimalMessengerAdmission(t *testing.T) {
	words := strings.TrimSpace(strings.Repeat("word ", 25))
	t.Run("negatives", func(t *testing.T) {
		e, _, town := messengerEnv(t, "Messenger refused", "tiny", 0)
		e.unavailable(messengerSpell, 2, "sk the storyteller")
		e.errand(town, false, 25, words)
		e.unavailable(messengerSpell, 2, "sk the storyteller")
		e.errand(town, true, 25, words+" more")
		e.unavailable(messengerSpell, 2, "sk the storyteller")
		small, _, other := messengerEnv(t, "Messenger Small", "small", 0)
		small.errand(other, true, 25, words)
		if p := small.prepare(small.spell(messengerSpell, 2)); p.Available {
			t.Fatalf("a Small Beast: %+v", p)
		}
	})
	t.Run("CR 1 succeeds", func(t *testing.T) {
		e, beast, town := messengerEnv(t, "Messenger CR1", "tiny", 1)
		e.errand(town, true, 25, words)
		e.dice.face = 1
		r := e.cast(messengerSpell, 2, beast)
		if !strings.Contains(r.Results[0].Outcome, "succeeds") || e.where(beast) != e.location.String() || e.slotsLeft() == e.slots {
			t.Fatalf("%+v", r)
		}
	})
	t.Run("CR 0 saves", func(t *testing.T) {
		e, beast, town := messengerEnv(t, "Messenger saves", "tiny", 0)
		e.errand(town, true, 25, words)
		e.dice.face = 20
		if r := e.cast(messengerSpell, 2, beast); e.where(beast) != e.location.String() {
			t.Fatalf("%+v", r)
		}
	})
	t.Run("CR 0 fails and sets off", func(t *testing.T) {
		e, beast, town := messengerEnv(t, "Messenger sent", "tiny", 0)
		e.errand(town, true, 25, words)
		e.dice.face = 2
		req := e.request(e.spell(messengerSpell, 2), beast)
		first := e.confirm(req)
		if !sameTurnResult(first, e.confirm(req)) || e.where(beast) != "" {
			t.Fatalf("beast at %q", e.where(beast))
		}
	})
}

// #1038: the journey. 24 hours and 48 more for each slot above 2, 50 miles a day
// flying; only a ruled matching recipient hears it, and a late Beast loses it.
func TestIntegrationAnimalMessengerJourney(t *testing.T) {
	send := func(t *testing.T, name string, slot, miles int) (*circleEnv, uuid.UUID, uuid.UUID, uuid.UUID) {
		t.Helper()
		e, beast, town := messengerEnv(t, name, "tiny", 0)
		e.errand(town, true, miles, "Meet me at dusk.")
		e.setClock(1000)
		e.dice.face = 2
		e.cast(messengerSpell, slot, beast)
		dwarf := e.npc("Dwarf", true, 5, map[string]any{})
		e.exec(`UPDATE npcs SET location_id=$2 WHERE id=$1`, dwarf, town)
		return e, beast, town, dwarf
	}
	arrival := func(e *circleEnv, dwarf uuid.UUID) {
		cast := e.scalar(`SELECT stats#>>'{srd521_messengers,0,cast_id}' FROM player_characters WHERE id=$1`, e.mira)
		e.setStat("srd521_messenger_arrival", []any{map[string]any{"cast_id": cast, "recipient_id": dwarf}})
	}
	status := func(e *circleEnv) string {
		return e.scalar(`SELECT stats#>>'{srd521_messengers,0,status}' FROM player_characters WHERE id=$1`, e.mira)
	}

	t.Run("delivered", func(t *testing.T) {
		e, beast, town, dwarf := send(t, "Messenger delivered", 2, 50)
		arrival(e, dwarf)
		// 50 miles flying takes 24 hours, not a second less.
		e.setClock(1000 + 6 + 86400 - 100)
		e.unavailable(messengerJourney, 0, "No messenger's journey has ended")
		e.setClock(1000 + 86400 + 6)
		req := e.request(e.spell(messengerJourney, 0), e.mira)
		first := e.confirm(req)
		r := receiptAs[srd521.CohortCastReceipt](t, first)
		heard := e.scalar(`SELECT coalesce(properties#>>'{srd521_messenger_heard,message}','') FROM npcs WHERE id=$1`, dwarf)
		if !sameTurnResult(first, e.confirm(req)) || status(e) != "delivered" || heard != "Meet me at dusk." || e.where(beast) != town.String() || strings.Contains(e.encode(r.Results), "Dwarf") {
			t.Fatalf("%s %q %+v", status(e), heard, r.Results)
		}
		e.unavailable(messengerJourney, 0, "No messenger's journey has ended")
	})
	t.Run("too far is lost", func(t *testing.T) {
		e, beast, _, dwarf := send(t, "Messenger lost", 2, 51)
		arrival(e, dwarf)
		e.setClock(1000 + 86400 + 100)
		r := e.cast(messengerJourney, 0, e.mira)
		if status(e) != "lost" || e.where(beast) != e.location.String() || !strings.Contains(r.Results[0].Outcome, "loses the message") {
			t.Fatalf("%s %+v", status(e), r.Results)
		}
	})
	t.Run("a higher slot travels further, and nobody is inferred", func(t *testing.T) {
		e, beast, _, _ := send(t, "Messenger level 3", 3, 100)
		// No ruled recipient: it waits until the three days end, then returns.
		e.setClock(1000 + 2*86400 + 100)
		e.unavailable(messengerJourney, 0, "No messenger's journey has ended")
		e.setClock(1000 + 3*86400 + 100)
		e.cast(messengerJourney, 0, e.mira)
		if status(e) != "lost" || e.where(beast) != e.location.String() {
			t.Fatal(status(e))
		}
	})
}
