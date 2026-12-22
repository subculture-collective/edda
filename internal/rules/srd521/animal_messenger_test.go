package srd521

import (
	"strings"
	"testing"
)

func TestAnimalMessengerJourney(t *testing.T) {
	if MessengerSeconds(0) != 86400 || MessengerSeconds(2) != 86400 || MessengerSeconds(3) != 3*86400 || MessengerSeconds(4) != 5*86400 {
		t.Fatal("24 hours, plus 48 for each slot above 2")
	}
	walk := Messenger{Miles: 25, StartedAt: 100, ExpiresAt: 100 + 86400, Status: MessengerTravelling}
	fly := walk
	fly.Flies = true
	if walk.ArrivesAt() != 100+86400 || fly.ArrivesAt() != 100+43200 {
		t.Fatalf("25 miles on foot, 50 flying: %d %d", walk.ArrivesAt(), fly.ArrivesAt())
	}
	far := walk
	far.Miles = 26
	for _, c := range []struct {
		m         Messenger
		now       int
		recipient bool
		want      string
	}{
		{walk, walk.ArrivesAt() - 1, true, ""},
		{walk, walk.ArrivesAt(), true, MessengerDelivered},
		{fly, fly.ArrivesAt(), false, ""},
		{fly, fly.ExpiresAt, false, MessengerLost},
		{far, far.ExpiresAt, true, MessengerLost},
		{Messenger{Status: MessengerDelivered}, 1 << 30, true, ""},
	} {
		if got := c.m.Settle(c.now, c.recipient); got != c.want {
			t.Errorf("at %d with %d miles: %q, want %q", c.now, c.m.Miles, got, c.want)
		}
	}
	spell, ok := CohortSpellByID(AnimalMessengerSpell)
	if !ok || !IsRangerSpell(spell.ID) || !spell.Ritual || spell.Level != 2 || strings.TrimSpace(spell.MaterialText) == "" || !FollowUp(MessengerJourney) {
		t.Fatalf("spell: %+v", spell)
	}
}
