package combat

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// #997: Feral Senses' Blindsight sees a creature within its range without
// sight: an Invisible creature, a Blinded observer, Darkness; not beyond the
// range, and not through Total Cover.
func TestBlindsightSeesWithinRangeWithoutSightUnlessTotalCover(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	distance := 30
	e.Space.DistanceFeet = &distance
	addInstance(t, npcActor(e), srd521.ConditionInstance{ID: "invisibility-1", Condition: srd521.ConditionInvisible})
	if e.PlayerSees(n) {
		t.Fatal("an Invisible foe is seen with no sense")
	}
	// Blindsight 30 feet sees it at 30 feet, and no farther.
	e.Light = &SceneLight{Blindsight: map[uuid.UUID]int{p: 30}}
	if !e.PlayerSees(n) {
		t.Fatal("Blindsight did not see an Invisible foe within range")
	}
	if attack, _, err := e.PlayerAttack(); err != nil || len(attack.Disadvantage) != 0 {
		t.Fatalf("attack on a foe in Blindsight range: %+v %v", attack, err)
	}
	far := 35
	e.Space.DistanceFeet = &far
	if e.PlayerSees(n) {
		t.Fatal("Blindsight reached beyond 30 feet")
	}
	if attack, _, _ := e.PlayerAttack(); len(attack.Disadvantage) == 0 {
		t.Fatalf("an Invisible foe beyond Blindsight: %+v", attack)
	}
	// A Blinded observer still perceives within range, and sees nothing outside it.
	e.Space.DistanceFeet = &distance
	addInstance(t, player(e), srd521.ConditionInstance{ID: "blind", Condition: srd521.ConditionBlinded})
	if !e.PlayerSees(n) {
		t.Fatal("Blindsight failed for a Blinded observer")
	}
	e.Space.DistanceFeet = &far
	if e.PlayerSees(n) {
		t.Fatal("a Blinded observer saw beyond Blindsight")
	}
	// Total Cover blocks it: the declared line of sight decides first.
	e.Space.DistanceFeet = &distance
	e.Space.Cover = "total"
	if e.PlayerSees(n) {
		t.Fatal("Blindsight saw through Total Cover")
	}
	e.Space.Cover = "none"
	// Another creature's Blindsight is its own: the foe has none.
	e.Light = &SceneLight{Blindsight: map[uuid.UUID]int{p: 30}}
	if _, ok := e.Light.Blindsight[n]; ok || e.blindsees(n, p) {
		t.Fatal("the foe has Blindsight")
	}
	// With no light ruling at all nothing is perceived by Blindsight.
	e.Light = nil
	if e.PlayerSees(n) {
		t.Fatal("no ruling still saw")
	}
}

// #995: Nature's Veil makes the player Invisible until the end of its next
// turn, in the encounter, and ends with it.
func TestNaturesVeilLastsUntilTheEndOfTheNextTurn(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	if e.VeilOf(p) != nil || player(e).Has(srd521.ConditionInvisible) {
		t.Fatal("a Veil before one is used")
	}
	e.StartVeil(&srd521.NaturesVeilState{StartRound: e.Round, EndsRound: e.Round + 1})
	if e.VeilOf(p) == nil || !e.conditionsOf(*player(e)).Has(srd521.ConditionInvisible) {
		t.Fatal("the Veil gave no Invisible condition")
	}
	// A foe without a sense of its own can't see the Invisible player, so its
	// attack has Disadvantage; the player's own attack on it has none.
	if incoming, err := e.IncomingAttack(); err != nil || len(incoming.Disadvantage) == 0 {
		t.Fatalf("a foe's attack on the Invisible player: %+v %v", incoming, err)
	}
	// The condition is not saved: it is read from the encounter state.
	if player(e).Has(srd521.ConditionInvisible) {
		t.Fatal("the Veil was saved as a condition")
	}
	// Only the player has one.
	if e.VeilOf(n) != nil {
		t.Fatal("a foe has the player's Veil")
	}
	// It holds through the foe's turn, the next round's start and the player's
	// next turn, and ends when that turn does.
	e.Advance() // the foe's turn, round 1
	if e.VeilOf(p) == nil {
		t.Fatal("the Veil ended in the foe's turn")
	}
	e.Advance() // the player's turn, round 2
	if e.Round != 2 || e.VeilOf(p) == nil {
		t.Fatalf("round %d turn %d: the Veil ended before the next turn did", e.Round, e.Turn)
	}
	e.Advance() // the foe's turn, round 2
	if e.VeilOf(p) != nil || e.conditionsOf(*player(e)).Has(srd521.ConditionInvisible) {
		t.Fatal("the Veil outlasted the end of the player's next turn")
	}
	// A completed encounter has none.
	e.StartVeil(&srd521.NaturesVeilState{StartRound: 2, EndsRound: 9})
	e.Status = "completed"
	if e.VeilOf(p) != nil {
		t.Fatal("a Veil in a completed encounter")
	}
}

// #1010: the creatures that hit the player are remembered for one turn.
func TestHitYouLastsOneTurn(t *testing.T) {
	e, _, n := meleeEncounter(t, 30)
	if e.HitYouThisTurn(n) {
		t.Fatal("a hit before any")
	}
	e.NoteHitYou(n)
	e.NoteHitYou(n)
	if !e.HitYouThisTurn(n) || len(e.HitYou) != 1 {
		t.Fatalf("hit list %v", e.HitYou)
	}
	if e.HitYouThisTurn(uuid.New()) {
		t.Fatal("another creature already hit")
	}
	e.Advance()
	if e.HitYouThisTurn(n) {
		t.Fatal("the hit outlasted the turn")
	}
}
