package combat

import (
	"encoding/json"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestMountedTurn(t *testing.T) {
	_, rev, err := srd521.FormRecord(srd521.RidingHorseForm)
	if err != nil {
		t.Fatal(err)
	}
	form, err := srd521.NewFormSnapshot(srd521.RidingHorseForm, rev, "large")
	if err != nil {
		t.Fatal(err)
	}
	rider, horse := uuid.New(), uuid.New()
	encounter := func() *Encounter {
		d, sight := 5, true
		return &Encounter{Status: "active", Round: 1, Budget: TurnBudget{Movement: 25, Action: true, BonusAction: true}, Actors: []EncounterActor{
			{ID: rider, Player: true, Initiative: 18, Size: "medium", Speed: 25, HP: 10},
			{ID: horse, Initiative: 9, Ally: true, HP: 13, Speed: 60, Size: "large", Foe: &FoeFacts{Space: &Space{DistanceFeet: &d, LineOfSight: &sight, Cover: "none"}, Horse: &HorseFacts{Form: form, Willing: true, Anatomy: true}}},
			{ID: uuid.New(), HP: 5},
		}}
	}
	for _, edit := range []func(*Encounter){
		func(e *Encounter) { e.Turn = 2 }, func(e *Encounter) { e.Budget.Movement = 11 },
		func(e *Encounter) { e.Actors[1].Speed = 100 }, func(e *Encounter) { e.Actors[1].Foe.Horse = nil },
		func(e *Encounter) { e.Actors[1].Foe.Horse.Form.Revision = "old" },
		func(e *Encounter) { e.Actors[1].Foe.Horse.Anatomy = false },
		func(e *Encounter) { e.Actors[1].Foe.Space.DistanceFeet = nil },
		func(e *Encounter) { e.Actors[1].Ally = false }, func(e *Encounter) { e.Actors[0].Size = "large" },
		func(e *Encounter) { e.Actors[0].Resized = srd521.EnlargeChoice }, func(e *Encounter) { e.Actors[1].Resized = srd521.ReduceChoice },
	} {
		e := encounter()
		edit(e)
		if e.Spend(rider, EncounterMount) == nil || e.Mount != nil || e.Actors[1].Initiative != 9 {
			t.Fatal("ineligible mount")
		}
	}
	e := encounter()
	if err := e.Spend(rider, EncounterMount); err != nil {
		t.Fatal(err)
	}
	e.Actors[0].Resized = srd521.EnlargeChoice // The ride goes on.
	if e.Budget.Movement != 13 || e.Actors[1].Initiative != 18 || e.Spend(rider, "horse-attack") == nil {
		t.Fatal("control")
	}
	for range 12 {
		if err := e.Spend(rider, "horse-move"); err != nil {
			t.Fatal(err)
		}
	}
	if e.Spend(rider, "horse-move") == nil || e.Mount.Budget.Movement != 0 || !e.Mount.Budget.Action || !e.Budget.Action || !e.Budget.BonusAction {
		t.Fatal("horse allowance")
	}
	public, err := json.Marshal(e.Public())
	if err != nil || strings.Contains(string(public), rev) || strings.Contains(string(public), "mounted_turn") {
		t.Fatal("private facts")
	}
	if e.Spend(rider, "dismount") != nil || e.Budget.Movement != 1 || e.Actors[1].Initiative != 9 {
		t.Fatal("dismount")
	}
	e = encounter()
	e.Budget.Movement = 50
	if e.Spend(rider, EncounterMount) != nil || e.Spend(rider, "horse-dodge") != nil || e.Spend(rider, "dismount") != nil || e.Spend(rider, EncounterMount) != nil || e.Spend(rider, "horse-dash") == nil {
		t.Fatal("remount refreshed action")
	}
}

// ridingFight is a fight on the player's turn: a phantom steed 5 feet from the player, and
// a foe 5 feet away.
func ridingFight(t *testing.T) (e *Encounter, rider, steed, foe uuid.UUID) {
	t.Helper()
	e, rider, foe = meleeEncounter(t, 30)
	player(e).Size = "medium"
	steed = uuid.New()
	e.Actors = append(e.Actors, phantomSteed(t, steed, rider, 5))
	return e, rider, steed, foe
}

func phantomSteed(t *testing.T, id, rider uuid.UUID, feet int) EncounterActor {
	t.Helper()
	bond, m, err := srd521.NewPhantomSteed(rider.String(), "cast", 3600)
	if err != nil {
		t.Fatal(err)
	}
	sight := true
	return EncounterActor{ID: id, Name: "Mira's phantom steed", Ally: true, HP: m.HP.Average, MaxHP: m.HP.Average, Speed: m.Speeds["walk"], Size: "large", Initiative: 3,
		Foe: &FoeFacts{Space: &Space{DistanceFeet: &feet, LineOfSight: &sight, Cover: "none"}, Summon: &bond}}
}

func TestRiderMovesWithTheMount(t *testing.T) {
	e, rider, steed, foe := ridingFight(t)
	if e.Ridden() != nil || e.Provoker() == nil {
		t.Fatal("rides before mounting")
	}
	if err := e.Spend(rider, EncounterMount); err != nil {
		t.Fatal(err)
	}
	if mount := e.Ridden(); mount == nil || mount.ID != steed || e.Budget.Movement != 15 || e.Mount.Budget.Movement != 100 {
		t.Fatalf("mounted: %+v, %+v", e.Budget, e.Mount)
	}
	// The mount leaves the foe's reach, and its own Disengage is what counts.
	if e.Provoker() == nil {
		t.Fatal("riding away provokes nothing")
	}
	quiet := *e
	quiet.Budget.Disengaged = true
	if quiet.Provoker() == nil {
		t.Fatal("the rider's Disengage covers the mount")
	}
	if err := e.Spend(rider, "horse-disengage"); err != nil || e.Provoker() != nil {
		t.Fatalf("the mount's Disengage: %v", err)
	}
	for range 19 {
		if err := e.Spend(rider, EncounterRetreat); err != nil {
			t.Fatal(err)
		}
	}
	if e.DistanceTo(foe) != 100 || e.Budget.Movement != 15 || e.Mount.Budget.Movement != 5 || player(e).Speed != 30 {
		t.Fatalf("%d feet away with %+v and %+v", e.DistanceTo(foe), e.Budget, e.Mount.Budget)
	}
	if err := e.Spend(rider, EncounterApproach); err != nil || e.DistanceTo(foe) != 95 {
		t.Fatalf("back: %v at %d", err, e.DistanceTo(foe))
	}
	if e.Spend(rider, EncounterApproach) == nil || e.Budget.Movement != 15 {
		t.Fatal("the mount is out of movement")
	}
	// On foot the rider has its own movement again.
	if err := e.Spend(rider, "dismount"); err != nil || e.Budget.Movement != 0 || e.Ridden() != nil {
		t.Fatalf("dismount: %v, %+v", err, e.Budget)
	}
}

func TestMountOnItsOwnTurnCarriesNobodyOnTheRiders(t *testing.T) {
	e, rider, _, foe := ridingFight(t)
	if err := e.Spend(rider, "mount-independent"); err != nil {
		t.Fatal(err)
	}
	if err := e.Spend(rider, EncounterRetreat); err == nil || !strings.Contains(err.Error(), "Dismount to walk") || e.DistanceTo(foe) != 5 || e.Budget.Movement != 15 {
		t.Fatalf("walked: %v", err)
	}
}

func TestFadingSteed(t *testing.T) {
	e, rider, steed, _ := ridingFight(t)
	e.Fade(steed, 60)
	if e.MountFor(EncounterMount) != nil || e.Spend(rider, EncounterMount) == nil {
		t.Fatal("mounted a fading steed")
	}
	// Whoever is on it rides on until it is gone, and then stands beside it.
	e, rider, steed, _ = ridingFight(t)
	if err := e.Spend(rider, EncounterMount); err != nil {
		t.Fatal(err)
	}
	facts := e.actor(steed).Foe
	e.Fade(steed, 60)
	if facts.Summon.Fading || !e.actor(steed).Foe.Summon.Fading || e.actor(steed).Foe.Summon.ControlledUntil != 60 {
		t.Fatal("fading changed the shared facts, or not the steed's")
	}
	if err := e.Spend(rider, EncounterRetreat); err != nil {
		t.Fatal(err)
	}
	e.SetHP(steed, 0)
	if e.RidingHorse(rider) || e.Mount.Rider != uuid.Nil || e.Active().ID != rider {
		t.Fatalf("still rides: %+v", e.Mount)
	}
	if err := e.Spend(rider, EncounterRetreat); err != nil || e.Budget.Movement != 10 {
		t.Fatalf("on foot: %v, %+v", err, e.Budget)
	}
}

// With several mounts at hand the nearest one is mounted, and only its rider's own.
func TestNearestMount(t *testing.T) {
	e, rider, steed, _ := ridingFight(t)
	near, other := uuid.New(), uuid.New()
	e.Actors = append(e.Actors, phantomSteed(t, near, rider, 0), phantomSteed(t, other, uuid.New(), 0))
	if m := e.MountFor(EncounterMount); m == nil || m.ID != near {
		t.Fatalf("nearest: %+v", m)
	}
	e.SetHP(near, 0)
	if err := e.Spend(rider, EncounterMount); err != nil || e.Mount.Horse != steed {
		t.Fatalf("the other one: %v, %+v", err, e.Mount)
	}
}
