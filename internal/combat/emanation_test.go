package combat

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// guardianEncounter is the creature's turn, distance feet from the caster.
func guardianEncounter(t *testing.T, speed, distance int, designated bool) (*Encounter, uuid.UUID, uuid.UUID) {
	t.Helper()
	caster, creature := uuid.New(), uuid.New()
	effect := &srd521.SpiritGuardiansEffect{SlotLevel: 3, SaveDC: 14, Alignment: "good", DamageType: "radiant", UnaffectedIDs: []string{}}
	if designated {
		effect.UnaffectedIDs = []string{creature.String()}
	}
	emanation, err := NewEmanation(caster, &srd521.Concentration{ID: "cast", Spell: srd521.SpiritGuardians, StartedAt: 28800, ExpiresAt: 29400, SpiritGuardians: effect})
	if err != nil {
		t.Fatal(err)
	}
	e := &Encounter{ID: uuid.New(), Status: "active", Round: 1, Turn: 1, Emanation: emanation,
		Actors: []EncounterActor{{ID: caster, Player: true, HP: 38}, {ID: creature, HP: 40, Speed: speed}},
		Space:  &Space{DistanceFeet: ptr(distance), LineOfSight: ptr(true), Cover: "none"},
		Budget: TurnBudget{Action: true, Movement: speed}}
	if _, err := e.SyncEmanationMembership(); err != nil {
		t.Fatal(err)
	}
	return e, caster, creature
}

func movementLeft(t *testing.T, e *Encounter) int {
	t.Helper()
	left, err := e.MovementLeft()
	if err != nil {
		t.Fatal(err)
	}
	return left
}

// reload round-trips the saved encounter, as history does.
func reload(t *testing.T, e *Encounter) *Encounter {
	t.Helper()
	raw, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	var saved Encounter
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	return &saved
}

func TestEmanationMembership(t *testing.T) {
	for _, tc := range []struct {
		distance int
		cover    string
		designed bool
		inside   bool
	}{{10, "none", false, true}, {15, "none", false, true}, {20, "none", false, false}, {10, "total", false, false}, {10, "none", true, false}} {
		e, caster, creature := guardianEncounter(t, 30, tc.distance, tc.designed)
		e.Space.Cover = tc.cover
		if _, err := e.SyncEmanationMembership(); err != nil {
			t.Fatal(err)
		}
		if slices.Contains(e.Emanation.Inside, creature) != tc.inside || slices.Contains(e.Emanation.Inside, caster) {
			t.Fatalf("%+v: %v", tc, e.Emanation.Inside)
		}
		if halved, err := e.Halved(caster); err != nil || halved {
			t.Fatalf("caster halved: %v", err)
		}
	}
}

func TestEmanationUnknownFactsFailClosed(t *testing.T) {
	for name, space := range map[string]*Space{
		"no space":         nil,
		"unknown distance": {LineOfSight: ptr(true), Cover: "none"},
		"unknown sight":    {DistanceFeet: ptr(10), Cover: "none"},
		"unknown cover":    {DistanceFeet: ptr(10), LineOfSight: ptr(true)},
	} {
		e, _, creature := guardianEncounter(t, 30, 10, false)
		e.Space = space
		revision := e.Emanation.Revision
		if _, err := e.SyncEmanationMembership(); err == nil || e.Emanation.Revision != revision {
			t.Fatalf("%s membership guessed", name)
		}
		for _, kind := range []string{EncounterMove, EncounterApproach, EncounterRetreat} {
			if err := e.Spend(creature, kind); err == nil || e.Budget.Movement != 30 {
				t.Fatalf("%s %s moved: %v", name, kind, err)
			}
		}
	}
}

func TestEmanationHalvedSpeedMovement(t *testing.T) {
	// A creature that starts inside has half its Speed, rounded down.
	e, _, creature := guardianEncounter(t, 30, 10, false)
	if left := movementLeft(t, e); left != 15 {
		t.Fatalf("speed 30 inside: %d", left)
	}
	e, _, creature = guardianEncounter(t, 25, 5, false)
	if left := movementLeft(t, e); left != 12 {
		t.Fatalf("speed 25 inside: %d", left)
	}
	for range 2 {
		if err := e.Spend(creature, EncounterRetreat); err != nil {
			t.Fatal(err)
		}
	}
	// Reload mid-turn restores the same projected Speed and distance moved.
	e = reload(t, e)
	if left := movementLeft(t, e); left != 2 || e.Budget.Moved != 10 || e.Actors[1].Speed != 25 {
		t.Fatalf("reload: left=%d moved=%d speed=%d", left, e.Budget.Moved, e.Actors[1].Speed)
	}
	if err := e.Spend(creature, EncounterRetreat); err == nil || !strings.Contains(err.Error(), "2 feet of movement are left") || *e.Space.DistanceFeet != 15 {
		t.Fatalf("third step: %v at %d", err, *e.Space.DistanceFeet)
	}
	// Reading the projection again never halves a second time.
	if first, second := movementLeft(t, e), movementLeft(t, e); first != 2 || second != 2 || e.BaseSpeed() != 25 {
		t.Fatalf("halved twice: %d %d", first, second)
	}
}

func TestEmanationSwitchingSpeedAccounting(t *testing.T) {
	// Two steps from 25 feet: the second is paid at Speed 30 and enters.
	e, _, creature := guardianEncounter(t, 30, 25, false)
	for range 2 {
		if err := e.Spend(creature, EncounterApproach); err != nil {
			t.Fatal(err)
		}
	}
	entered, err := e.SyncEmanationMembership()
	if err != nil || !slices.Equal(entered, []uuid.UUID{creature}) || movementLeft(t, e) != 5 || e.Emanation.Revision != 1 {
		t.Fatalf("entry: %v %v left=%d revision=%d", entered, err, movementLeft(t, e), e.Emanation.Revision)
	}
	// Twenty feet moved on the way in leaves 15 - 20: no further step.
	e, _, creature = guardianEncounter(t, 30, 35, false)
	for range 4 {
		if err := e.Spend(creature, EncounterApproach); err != nil {
			t.Fatal(err)
		}
	}
	if left := movementLeft(t, e); left != -5 {
		t.Fatalf("left=%d", left)
	}
	for _, kind := range []string{EncounterApproach, EncounterRetreat, EncounterMove} {
		if err := e.Spend(creature, kind); err == nil || !strings.Contains(err.Error(), "0 feet of movement are left") {
			t.Fatalf("%s: %v", kind, err)
		}
	}
	// Leaving: the step out is paid inside, and outside the full Speed counts.
	e, _, creature = guardianEncounter(t, 30, 15, false)
	if err := e.Spend(creature, EncounterRetreat); err != nil {
		t.Fatal(err)
	}
	if entered, err := e.SyncEmanationMembership(); err != nil || entered != nil || movementLeft(t, e) != 25 {
		t.Fatalf("outside: %v %v left=%d", entered, err, movementLeft(t, e))
	}
}

func TestEmanationEndingMidTurnRestoresSpeed(t *testing.T) {
	e, _, creature := guardianEncounter(t, 30, 5, false)
	for range 2 {
		if err := e.Spend(creature, EncounterRetreat); err != nil {
			t.Fatal(err)
		}
	}
	if left := movementLeft(t, e); left != 5 {
		t.Fatalf("inside: %d", left)
	}
	e.Emanation = nil
	if left := movementLeft(t, e); left != 20 {
		t.Fatalf("ended: %d", left)
	}
	if err := e.Spend(creature, EncounterRetreat); err != nil || movementLeft(t, e) != 15 {
		t.Fatalf("next step: %v %d", err, movementLeft(t, e))
	}
}

func TestEmanationNeverHalvesCasterOrDesignated(t *testing.T) {
	e, caster, creature := guardianEncounter(t, 30, 10, true)
	if left := movementLeft(t, e); left != 30 || e.Affects(creature) {
		t.Fatalf("designated: %d", left)
	}
	e.Turn, e.Budget = 0, TurnBudget{Movement: 30}
	if left := movementLeft(t, e); left != 30 || e.Affects(caster) {
		t.Fatalf("caster: %d", left)
	}
}

func TestEmanationApproachObservesEachStep(t *testing.T) {
	e, _, creature := guardianEncounter(t, 40, 25, false)
	var entries []int
	e.OnApproachStep(func() error {
		entered, err := e.SyncEmanationMembership()
		if slices.Contains(entered, creature) {
			entries = append(entries, *e.Space.DistanceFeet)
		}
		return err
	})
	closed, reached, err := e.Approach(5)
	if err != nil || !reached || closed != 20 || !slices.Equal(entries, []int{15}) {
		t.Fatalf("approach: closed=%d reached=%t entries=%v %v", closed, reached, entries, err)
	}
	// Speed 40: 10 feet paid outside, then 20 inside leaves nothing after
	// the 10 more it needed.
	if left := movementLeft(t, e); left != 0 {
		t.Fatalf("left=%d", left)
	}
	// An observer that ends the encounter stops the approach where it is.
	e, _, _ = guardianEncounter(t, 40, 25, false)
	e.OnApproachStep(func() error { e.Status = "completed"; return nil })
	if closed, _, err := e.Approach(5); err != nil || closed != 5 {
		t.Fatalf("defeated mid-approach: %d %v", closed, err)
	}
}

func TestEmanationTurnIdentity(t *testing.T) {
	e, caster, creature := guardianEncounter(t, 30, 10, false)
	if got := e.TurnIdentity(); got.Round != 1 || got.Sequence != 2 || got.OwnerID != creature.String() || got.EncounterID != e.ID.String() {
		t.Fatalf("identity: %+v", got)
	}
	e.Advance()
	if got := e.TurnIdentity(); got.Round != 2 || got.Sequence != 3 || got.OwnerID != caster.String() || e.Budget.Moved != 0 {
		t.Fatalf("next: %+v", got)
	}
}
