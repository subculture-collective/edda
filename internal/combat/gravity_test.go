package combat

import (
	"encoding/json"
	"slices"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// turnedAround puts a pack of three foes in the area of the player's Reverse Gravity, where
// the first one holds on to something fixed.
func turnedAround(t *testing.T, top int) (*Encounter, uuid.UUID, [3]uuid.UUID) {
	t.Helper()
	e, p, ids := newPack(t)
	e.Zone = &SpellZone{Spell: srd521.ReverseGravitySpell, CasterID: p, CastID: uuid.NewString(), Members: ids[:], Spared: ids[:1], Top: top}
	return e, p, ids
}

func TestReverseGravityTakesCreaturesUp(t *testing.T) {
	e, p, ids := turnedAround(t, 60)
	if got := e.Rising(); len(got) != 2 || !slices.Contains(got, ids[1]) || !slices.Contains(got, ids[2]) {
		t.Fatalf("%v rise", got)
	}
	for _, id := range e.Rising() {
		e.Raise(id, 60)
	}
	if len(e.Rising()) != 0 || len(e.Falling()) != 0 || e.HeightOf(ids[0]) != 0 || e.DistanceTo(ids[1]) != 60 || e.GroundTo(ids[1]) != 20 {
		t.Fatalf("rising %v, falling %v, %d away", e.Rising(), e.Falling(), e.DistanceTo(ids[1]))
	}
	// The ceiling is ground to walk on. Nobody walks away from what they hold on to.
	if e.adrift(e.actor(ids[1])) != "" || e.adrift(e.actor(ids[0])) == "" || e.adrift(e.actor(p)) != "" {
		t.Fatalf("%q and %q", e.adrift(e.actor(ids[1])), e.adrift(e.actor(ids[0])))
	}
	// Who leaves the area falls, and so does everyone when the spell ends. Who held on
	// stands where they were.
	e.Zone.Members = ids[:2]
	if got := e.Falling(); !slices.Equal(got, ids[2:]) {
		t.Fatalf("%v falls", got)
	}
	e.Zone = nil
	if got := e.Falling(); len(got) != 2 || slices.Contains(got, ids[0]) {
		t.Fatalf("%v fall", got)
	}
}

func TestNobodyWalksAtTheTopOfReverseGravity(t *testing.T) {
	e, p, ids := turnedAround(t, srd521.ReverseGravityHeight)
	e.Zone.Members, e.Zone.Spared = append(e.Zone.Members, p), nil
	e.StartAloft(srd521.ReverseGravityHeight)
	for _, id := range append(ids[:], p) {
		if e.HeightOf(id) != 100 || e.adrift(e.actor(id)) == "" {
			t.Fatalf("%s is %d up: %q", e.actor(id).Name, e.HeightOf(id), e.adrift(e.actor(id)))
		}
	}
	// They are all as high, so nobody is farther away than before.
	if e.DistanceTo(ids[0]) != 5 || e.DistanceTo(ids[1]) != 20 {
		t.Fatalf("%d and %d feet away", e.DistanceTo(ids[0]), e.DistanceTo(ids[1]))
	}
}

func TestACreatureThatDoesNotFallUp(t *testing.T) {
	for name, change := range map[string]func(*Encounter, *EncounterActor){
		"it flies":            func(_ *Encounter, a *EncounterActor) { a.WalkBeforeFlight, a.Speed = 30, 60 },
		"it is dead":          func(_ *Encounter, a *EncounterActor) { a.HP = 0 },
		"it is away":          func(_ *Encounter, a *EncounterActor) { a.Banished = "maze" },
		"it is there":         func(_ *Encounter, a *EncounterActor) { a.Height = 60 },
		"it is outside":       func(e *Encounter, a *EncounterActor) { e.Zone.Members = nil },
		"it is another spell": func(e *Encounter, _ *EncounterActor) { e.Zone.Spell = srd521.WebSpell },
	} {
		e, _, ids := turnedAround(t, 60)
		if !slices.Contains(e.Rising(), ids[1]) {
			t.Fatal("it doesn't rise at all")
		}
		if change(e, e.actor(ids[1])); slices.Contains(e.Rising(), ids[1]) {
			t.Errorf("%s, and it rises", name)
		}
	}
}

func TestTheCeilingAsItIsRuledNow(t *testing.T) {
	e, _, ids := turnedAround(t, 60)
	e.StartAloft(60)
	e.KeepTop(0)
	if e.Zone.Top != 60 {
		t.Fatal("no ruling changed the top")
	}
	e.KeepTop(40)
	if e.Zone.Top != 40 || e.HeightOf(ids[1]) != 40 || len(e.Rising()) != 0 {
		t.Fatalf("top %d, %d up", e.Zone.Top, e.HeightOf(ids[1]))
	}
	if e.KeepTop(80); len(e.Rising()) != 2 {
		t.Fatal("a higher ceiling leaves them hanging halfway")
	}
	raw, err := json.Marshal(e)
	var back Encounter
	if err != nil || json.Unmarshal(raw, &back) != nil || back.Zone.Top != 80 || back.HeightOf(ids[1]) != 40 {
		t.Fatalf("stored: %s", raw)
	}
	e.Zone = nil
	if e.KeepTop(20); e.HeightOf(ids[1]) != 40 {
		t.Fatal("another spell moved it")
	}
}

func TestLeavingTheGroundEndsARide(t *testing.T) {
	for _, who := range []string{"the rider", "the horse", "a bystander"} {
		e, p, ids := newPack(t)
		e.actor(ids[0]).Ally = true
		e.actor(ids[0]).Initiative = 12
		e.Mount = &MountedTurn{Rider: p, Horse: ids[0], Controlled: true, OriginalInitiative: 9}
		before := e.Mount
		id := map[string]uuid.UUID{"the rider": p, "the horse": ids[0], "a bystander": ids[1]}[who]
		e.Raise(id, 20)
		if rides := e.Mount.Rider == p; rides != (who == "a bystander") {
			t.Errorf("%s rises, and the ride goes on: %t", who, rides)
		}
		if who != "a bystander" && (e.actor(ids[0]).Initiative != 9 || before.Rider != p) {
			t.Errorf("%s: initiative %d, and the shared record has rider %s", who, e.actor(ids[0]).Initiative, before.Rider)
		}
	}
}

// A foe whose turn waits for the player's Reaction goes on with its own attacks, whoever
// the player was after.
func TestAPausedTurnKeepsItsFoe(t *testing.T) {
	e, _, ids := newPack(t)
	if err := e.Aim(ids[1]); err != nil {
		t.Fatal(err)
	}
	for e.Active().ID != ids[2] {
		e.Advance()
	}
	if err := e.FocusOn(ids[2]); err != nil {
		t.Fatal(err)
	}
	if e.Refocus(); e.FocusFoe().ID != ids[2] || e.DistanceTo(ids[2]) != 30 {
		t.Fatalf("the turn goes on as %s", e.FocusFoe().Name)
	}
	for !e.Active().Player {
		e.Advance()
	}
	if e.Refocus(); e.FocusFoe().ID != ids[1] {
		t.Fatalf("the player is after %s", e.FocusFoe().Name)
	}
}
