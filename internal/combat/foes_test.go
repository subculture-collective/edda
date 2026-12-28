package combat

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func foeSpace(feet int, near ...uuid.UUID) *Space {
	sight := true
	return &Space{DistanceFeet: &feet, LineOfSight: &sight, Cover: "none", Revision: "r", Near: near}
}

// The dice give the player 10 and the foes 6, 15 and 10 (initiative die minus
// one, no modifiers): the second foe goes first, then the player, who wins
// the tie, then the third foe and the first.
func newPack(t *testing.T) (*Encounter, uuid.UUID, [3]uuid.UUID) {
	t.Helper()
	p := uuid.New()
	ids := [3]uuid.UUID{uuid.New(), uuid.New(), uuid.New()}
	dice := queueEncounterDice{9, 5, 14, 9}
	e, err := NewEncounterWith(EncounterActor{ID: p, Name: "Mira", HP: 12}, []FoeStart{
		{Actor: EncounterActor{ID: ids[0], Name: "A", HP: 10}, Facts: FoeFacts{Space: foeSpace(5, ids[1]), Tactic: "withdraw"}},
		{Actor: EncounterActor{ID: ids[1], Name: "B", HP: 10}, Facts: FoeFacts{Space: foeSpace(20)}},
		{Actor: EncounterActor{ID: ids[2], Name: "C", HP: 10}, Facts: FoeFacts{Space: foeSpace(30)}},
	}, 0, &dice)
	if err != nil {
		t.Fatal(err)
	}
	return e, p, ids
}

func TestMultiFoeInitiativeAndFocus(t *testing.T) {
	e, p, ids := newPack(t)
	var order []string
	for _, a := range e.Actors {
		order = append(order, a.Name)
	}
	if strings.Join(order, ",") != "B,Mira,C,A" || e.Active().ID != ids[1] || e.Focus != ids[0] || e.NPCTactic != "withdraw" || e.DistanceTo(ids[0]) != 5 || e.DistanceTo(ids[1]) != 20 {
		t.Fatalf("order %v focus %v", order, e.Focus)
	}
	// Moving the focus swaps the facts and keeps each foe's own.
	if err := e.FocusOn(ids[2]); err != nil || *e.Space.DistanceFeet != 30 || e.NPCTactic != "" || e.DistanceTo(ids[0]) != 5 || e.FocusFoe().ID != ids[2] {
		t.Fatalf("focus C: %v", err)
	}
	if err := e.FocusOn(p); err == nil {
		t.Fatal("focused the player")
	}
	if near, err := e.Within5(ids[1], ids[0]); err != nil || !near {
		t.Fatalf("A and B: %t %v", near, err)
	}
	if near, err := e.Within5(ids[0], ids[2]); err != nil || near {
		t.Fatalf("A and C: %t %v", near, err)
	}
	if _, err := e.Within5(ids[1], ids[2]); err == nil {
		t.Fatal("B and C have no ruling")
	}
	// The public view hides each foe's tactic and HP.
	if err := e.Aim(ids[1]); err != nil || e.Target != ids[1] {
		t.Fatal(err)
	}
	public, _ := json.Marshal(e.Public())
	if strings.Contains(string(public), "withdraw") {
		t.Fatalf("tactic leaked: %s", public)
	}
	// A preview copy moves its own focus only.
	view, err := e.Focused(ids[0])
	if err != nil || view.FocusFoe().ID != ids[0] || e.FocusFoe().ID != ids[1] || e.DistanceTo(ids[1]) != 20 {
		t.Fatalf("detached focus: %v", err)
	}
}

func TestMultiFoeTurnsSkipTheDefeatedAndEndWithTheLast(t *testing.T) {
	e, p, ids := newPack(t)
	e.SetHP(ids[2], 0)
	if e.Status != "active" {
		t.Fatal("one foe down ended the encounter")
	}
	// B, then the player, then A: C is down.
	e.Advance()
	if e.Active().ID != p {
		t.Fatalf("active %s", e.Active().Name)
	}
	if err := e.Aim(ids[2]); err != nil {
		t.Fatal(err)
	}
	e.Advance()
	if e.Active().ID != ids[0] || e.Round != 1 {
		t.Fatalf("active %s round %d", e.Active().Name, e.Round)
	}
	e.Advance()
	if e.Active().ID != ids[1] || e.Round != 2 {
		t.Fatalf("active %s round %d", e.Active().Name, e.Round)
	}
	// The player's turn moves the focus off the defeated target.
	e.Advance()
	if e.Active().ID != p || !e.Living(e.FocusFoe().ID) {
		t.Fatalf("focus %s", e.FocusFoe().Name)
	}
	e.SetHP(ids[0], 0)
	e.SetHP(ids[1], 0)
	if e.Status != "completed" {
		t.Fatal("the last foe down left the encounter running")
	}
}

// A two-actor encounter saves exactly what it did before multi-foe support.
func TestTwoActorEncounterKeepsItsStoredForm(t *testing.T) {
	p, n := uuid.New(), uuid.New()
	e, err := NewEncounterWith(EncounterActor{ID: p, HP: 12}, []FoeStart{{Actor: EncounterActor{ID: n, HP: 0}, Facts: FoeFacts{Space: foeSpace(5)}}}, 0, fixedEncounterDice(9))
	if err != nil {
		t.Fatal(err)
	}
	if e.Aim(n) != nil || e.Multi() {
		t.Fatal("aim")
	}
	e.Advance()
	e.Advance()
	data, _ := json.Marshal(e)
	for _, key := range []string{`"focus"`, `"target"`, `"foe"`, `"within_5_feet"`} {
		if strings.Contains(string(data), key) {
			t.Fatalf("%s saved: %s", key, data)
		}
	}
	// A foe with no Hit Points recorded still takes its turn here.
	if e.Round != 2 {
		t.Fatalf("round %d", e.Round)
	}
}

// A foe that joins Incapacitated rolls Initiative with Disadvantage, whether it
// is the first foe or a later one. Sunlight adds no third die.
func TestIncapacitatedFoeRollsInitiativeWithDisadvantage(t *testing.T) {
	p, a, b := uuid.New(), uuid.New(), uuid.New()
	dice := queueEncounterDice{9, 17, 2, 16, 4}
	e, err := NewEncounterWith(EncounterActor{ID: p, HP: 12}, []FoeStart{
		{Actor: EncounterActor{ID: a, HP: 1, Initiative: 2}, Facts: FoeFacts{Space: foeSpace(5)}, Incapacitated: true},
		{Actor: EncounterActor{ID: b, HP: 1}, Facts: FoeFacts{Space: foeSpace(5)}, Incapacitated: true},
	}, 0, &dice)
	if err != nil {
		t.Fatal(err)
	}
	if first, second := e.actor(a), e.actor(b); first.InitiativeDie != 3 || first.Initiative != 5 || second.InitiativeDie != 5 || second.Initiative != 5 || len(dice) != 0 || e.Actors[0].ID != p {
		t.Fatalf("%+v %+v left %v", first, second, dice)
	}
}

// A Weapon of Warning gives an ally close by a second Initiative die, the higher of
// which counts. An Incapacitated ally's Disadvantage cancels it.
func TestWarnedAlliesRollInitiativeWithAdvantage(t *testing.T) {
	warned, slowed, foe := uuid.New(), uuid.New(), uuid.New()
	ally := func(id uuid.UUID) EncounterActor { return EncounterActor{ID: id, HP: 9, Ally: true, Initiative: 1} }
	dice := queueEncounterDice{9, 4, 2, 15, 6}
	e, err := NewEncounterWith(EncounterActor{ID: uuid.New(), HP: 12}, []FoeStart{
		{Actor: EncounterActor{ID: foe, HP: 9}, Facts: FoeFacts{Space: foeSpace(20)}},
		{Actor: ally(warned), Warned: true},
		{Actor: ally(slowed), Warned: true, Incapacitated: true},
	}, 0, &dice)
	if err != nil {
		t.Fatal(err)
	}
	if a := e.actor(warned); a.InitiativeDie != 16 || a.Initiative != 17 {
		t.Errorf("warned: %d (%d)", a.Initiative, a.InitiativeDie)
	}
	if a := e.actor(slowed); a.InitiativeDie != 7 || len(dice) != 0 {
		t.Errorf("Incapacitated: %d, dice left %v", a.InitiativeDie, dice)
	}
}
