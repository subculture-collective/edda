package combat

import (
	"encoding/json"
	"testing"
)

// The Boon of Combat Prowess use returns only when the player's own turn
// starts: a foe's turn, or a round that ends without it, gives it back to no
// one.
func TestPeerlessSpentReturnsAtThePlayersOwnTurnStart(t *testing.T) {
	e, p, _ := meleeEncounter(t, 5)
	if e.Active().ID != p {
		t.Fatal("the player acts first")
	}
	e.PeerlessSpent = true
	data, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	var back Encounter
	if err := json.Unmarshal(data, &back); err != nil || !back.PeerlessSpent {
		t.Fatalf("not saved: %v %+v", err, back.PeerlessSpent)
	}
	// The foe's turn starts: still spent.
	e.Advance()
	if e.Active().Player || !e.PeerlessSpent {
		t.Fatalf("a foe's turn: active player %v spent %v", e.Active().Player, e.PeerlessSpent)
	}
	// The player's next turn starts: refreshed, in the next round.
	e.Advance()
	if !e.Active().Player || e.PeerlessSpent || e.Round != 2 {
		t.Fatalf("own turn: active player %v spent %v round %d", e.Active().Player, e.PeerlessSpent, e.Round)
	}
}
