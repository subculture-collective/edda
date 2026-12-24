package combat

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// closingFight has an ally, whose turn it is, 5 feet from the player, and a foe at each of
// feet. Everyone has 30 feet of Speed.
func closingFight(t *testing.T, feet ...int) (*Encounter, uuid.UUID, []uuid.UUID) {
	t.Helper()
	ally := uuid.New()
	var starts []FoeStart
	dice, ids := queueEncounterDice{9}, []uuid.UUID{}
	for i, d := range feet {
		ids = append(ids, uuid.New())
		starts = append(starts, FoeStart{Actor: EncounterActor{ID: ids[i], Name: string(rune('A' + i)), HP: 10, Speed: 30}, Facts: FoeFacts{Space: foeSpace(d)}})
		dice = append(dice, 5-i)
	}
	starts = append(starts, FoeStart{Actor: EncounterActor{ID: ally, Name: "Hound", HP: 8, Speed: 30, Ally: true}, Facts: FoeFacts{Space: foeSpace(5)}})
	dice = append(dice, 14)
	e, err := NewEncounterWith(EncounterActor{ID: uuid.New(), Name: "Mira", HP: 12, Speed: 30}, starts, 0, &dice)
	if err != nil || e.Active().ID != ally {
		t.Fatalf("start: %v", err)
	}
	return e, ally, ids
}

// to ends turns until creature id has one.
func (e *Encounter) to(id uuid.UUID) {
	for e.Active().ID != id {
		e.Advance()
	}
}

func TestAllyGoesToTheNearestFoe(t *testing.T) {
	e, ally, foes := closingFight(t, 45, 30, 30)
	if foe, feet := e.Quarry(ally); foe == nil || foe.ID != foes[1] || feet != 20 || !e.CanReach(ally) {
		t.Fatalf("quarry %+v at %d", foe, feet)
	}
	// Another copy of the encounter, which a preview makes, keeps its own distances.
	copy, err := e.Focused(foes[0])
	if err != nil {
		t.Fatal(err)
	}
	if went := copy.CloseIn(true); !went.Beside || e.DistanceTo(ally) != 5 || e.actor(ally).Beside != uuid.Nil {
		t.Fatalf("a preview moved the ally: %+v", went)
	}
	went := e.CloseIn(true)
	if went.Foe.ID != foes[1] || went.Feet != 20 || !went.Beside || went.Dashed || e.DistanceTo(ally) != 25 || e.Budget.Movement != 10 || !e.Budget.Action {
		t.Fatalf("%+v at %d with %+v", went, e.DistanceTo(ally), e.Budget)
	}
	if e.EngagedFoe(ally).ID != foes[1] || e.EngagedAlly(foes[1]).ID != ally || !e.AllyNear(foes[1]) || e.AllyNear(foes[2]) || e.AllyNear(foes[0]) {
		t.Fatal("only the quarry is beside the ally")
	}
}

func TestAllyDashesToAFoeOutOfReach(t *testing.T) {
	e, ally, foes := closingFight(t, 60)
	if e.CanReach(ally) {
		t.Fatal("50 feet are more than its Speed")
	}
	if went := e.CloseIn(false); went.Feet != 30 || went.Beside || went.Dashed || e.EngagedFoe(ally) != nil {
		t.Fatalf("without a Dash: %+v", went)
	}
	e, ally, foes = closingFight(t, 60)
	if went := e.CloseIn(true); went.Feet != 50 || !went.Beside || !went.Dashed || e.Budget.Action || e.EngagedFoe(ally).ID != foes[0] {
		t.Fatalf("with a Dash: %+v", went)
	}
	e, ally, _ = closingFight(t, 100)
	if went := e.CloseIn(true); went.Feet != 60 || went.Beside || !went.Dashed || e.DistanceTo(ally) != 65 {
		t.Fatalf("too far for a Dash: %+v", went)
	}
}

func TestAnAllyStaysBesideItsFoe(t *testing.T) {
	e, ally, foes := closingFight(t, 30, 60)
	e.CloseIn(true)
	player := e.player().ID
	e.to(player)
	if err := e.FocusOn(foes[0]); err != nil {
		t.Fatal(err)
	}
	// The player goes toward the foe and away from it again: the ally stays beside it.
	for _, kind := range []string{EncounterApproach, EncounterApproach, EncounterRetreat} {
		if err := e.Spend(player, kind); err != nil {
			t.Fatal(err)
		}
	}
	if e.DistanceTo(foes[0]) != 25 || e.DistanceTo(ally) != 20 || e.EngagedAlly(foes[0]) == nil {
		t.Fatalf("foe at %d and ally at %d", e.DistanceTo(foes[0]), e.DistanceTo(ally))
	}
	// So it does when the player teleports.
	if err := e.TeleportTo(map[uuid.UUID]int{foes[0]: 55}); err != nil || e.DistanceTo(ally) != 50 || e.EngagedAlly(foes[0]) == nil {
		t.Fatalf("after a teleport the ally is at %d: %v", e.DistanceTo(ally), err)
	}
	// A foe that goes away leaves it behind.
	e.SetFoeSpace(foes[0], *foeSpace(30))
	if e.EngagedAlly(foes[0]) != nil || e.EngagedFoe(ally) != nil {
		t.Fatal("the foe is 20 feet away from the ally")
	}
}

func TestADraggedFoeLeavesTheAlly(t *testing.T) {
	e, ally, foes := closingFight(t, 5)
	if went := e.CloseIn(true); went.Feet != 0 || !went.Beside {
		t.Fatalf("the ally is beside it already: %+v", went)
	}
	player := e.player().ID
	e.to(player)
	foe := e.actor(foes[0])
	foe.Size, e.player().Size = "medium", "medium"
	after, err := foe.WithInstance(srd521.ConditionInstance{ID: "grapple", Condition: srd521.ConditionGrappled, Source: testSource, Creator: player.String(), Hand: srd521.GrappleHandMain, ReachFeet: 5, EscapeDC: 13})
	if err != nil {
		t.Fatal(err)
	}
	foe.Conditions = after
	if err := e.Spend(player, EncounterMove); err != nil || e.EngagedFoe(ally) != nil {
		t.Fatalf("dragged away: %v", err)
	}
}

func TestWhatKeepsAnAllyFromAFoe(t *testing.T) {
	for name, set := range map[string]func(*Encounter, uuid.UUID, uuid.UUID){
		"a wall": func(e *Encounter, _, foe uuid.UUID) {
			e.SetWalls([]Wall{{CastID: uuid.New(), Spell: srd521.WallOfForceSpell, Shut: []uuid.UUID{foe}}})
		},
		"a shell": func(e *Encounter, ally, _ uuid.UUID) {
			e.Barriers = []Barrier{{Spell: srd521.AntilifeShellSpell, Stops: []uuid.UUID{ally}, Inside: []uuid.UUID{ally}, Middle: new(int)}}
		},
		"fear": func(e *Encounter, ally, foe uuid.UUID) {
			after, err := e.actor(ally).WithInstance(srd521.ConditionInstance{ID: "fear", Condition: srd521.ConditionFrightened, Source: srd521.SourceID("fear"), Creator: foe.String()})
			if err != nil {
				t.Fatal(err)
			}
			e.actor(ally).Conditions = after
		},
		"no ruling":      func(e *Encounter, ally, _ uuid.UUID) { e.actor(ally).Foe.Space.DistanceFeet = nil },
		"its death":      func(e *Encounter, _, foe uuid.UUID) { e.actor(foe).HP = 0 },
		"a riding horse": func(e *Encounter, ally, _ uuid.UUID) { e.actor(ally).Foe.Horse = &HorseFacts{} },
	} {
		e, ally, foes := closingFight(t, 30)
		set(e, ally, foes[0])
		if went := e.CloseIn(true); went.Foe != nil || went.Feet != 0 || e.CanReach(ally) {
			t.Errorf("%s: %+v", name, went)
		}
	}
	// A creature that can't move stays where it is.
	e, ally, foes := closingFight(t, 30)
	e.Budget.Movement = 0
	if went := e.CloseIn(true); went.Foe.ID != foes[0] || went.Feet != 0 || went.Beside || went.Dashed || e.DistanceTo(ally) != 5 {
		t.Fatalf("no movement: %+v", went)
	}
}

func TestAnAllyLeavesWhoWasBesideIt(t *testing.T) {
	e, ally, foes := closingFight(t, 30, 5)
	other := foes[1]
	e.SetFoeSpace(other, *foeSpace(5, ally))
	e.actor(ally).Foe.Space.Within30 = foes
	e.actor(other).HP = 0
	if went := e.CloseIn(true); !went.Beside {
		t.Fatalf("%+v", went)
	}
	if near, err := e.Within5(ally, other); err == nil && near || e.actor(ally).Foe.Space.Within30 != nil {
		t.Fatal("the ally left the place that the ruling is about")
	}
}

func TestASteedGuardsItsCaster(t *testing.T) {
	e, ally, foes := closingFight(t, 50, 5)
	steed := e.actor(ally)
	steed.Foe.Space = foeSpace(40)
	summon, _, err := srd521.NewSteed("celestial", e.player().ID.String(), uuid.NewString(), 2, 5, 13)
	if err != nil {
		t.Fatal(err)
	}
	steed.Foe.Summon = &summon
	if foe, _ := e.Quarry(ally); foe.ID != foes[0] {
		t.Fatal("it goes to the nearest foe")
	}
	e.player().Incapacitated = true
	if foe, feet := e.Quarry(ally); foe.ID != foes[1] || feet != 30 {
		t.Fatalf("it goes to the foe beside its caster, not %s at %d", foe.Name, feet)
	}
}
