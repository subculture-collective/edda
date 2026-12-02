package combat

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// monkEncounter starts an encounter in which the player acts first when
// playerFirst, and returns it with the two IDs.
func monkEncounter(t *testing.T, playerFirst bool) (*Encounter, uuid.UUID, uuid.UUID) {
	t.Helper()
	p, n := uuid.New(), uuid.New()
	foe := EncounterActor{ID: n, HP: 20, MaxHP: 20, Speed: 40}
	if playerFirst {
		foe.Initiative = -30
	} else {
		foe.Initiative = 30
	}
	e, err := NewEncounter(EncounterActor{ID: p, HP: 12, MaxHP: 12, Speed: 30}, foe, 0, fixedEncounterDice(9))
	if err != nil {
		t.Fatal(err)
	}
	if e.Active().Player != playerFirst {
		t.Fatalf("first actor: %+v", e.Active())
	}
	return e, p, n
}

func TestStunnedLastsUntilTheMonksNextTurnStarts(t *testing.T) {
	e, monk, foe := monkEncounter(t, true)
	instance := srd521.ConditionInstance{ID: "stunning-strike:1", Condition: srd521.ConditionStunned, Source: srd521.StunningStrikeSource}
	var err error
	if e.actor(foe).Conditions, err = e.actor(foe).WithInstance(instance); err != nil {
		t.Fatal(err)
	}
	e.StunnedUntilNextTurn(foe, monk, instance)
	// The end of the Monk's own turn and the foe's whole turn leave it on.
	e.Advance()
	if !e.actor(foe).Has(srd521.ConditionStunned) || !e.actor(foe).IsIncapacitated() {
		t.Fatal("Stunned ended before the Monk's next turn")
	}
	e.Advance()
	if !e.Active().Player || e.actor(foe).Has(srd521.ConditionStunned) || len(e.Timed) != 0 {
		t.Fatalf("Stunned outlived the start of the Monk's turn: %+v %+v", e.actor(foe).Conditions, e.Timed)
	}
}

func TestStunningStrikeSuccessHalvesSpeedAndGivesOneAdvantage(t *testing.T) {
	e, monk, foe := monkEncounter(t, true)
	before, after := e.StunSlow(foe, monk)
	if before != 40 || after != 20 || actorSpeed(*e.actor(foe)) != 20 {
		t.Fatalf("speed %d to %d", before, after)
	}
	e.Space = &Space{DistanceFeet: new(int), LineOfSight: new(bool)}
	*e.Space.LineOfSight = true
	e.StunAdvantageFor(foe, monk)
	facts, sources, err := e.PlayerAttack()
	if err != nil || len(facts.Advantage) != 1 || facts.Advantage[0] != StunAdvantage || len(sources) == 0 {
		t.Fatalf("facts: %+v %v", facts, err)
	}
	e.SpendAdvantageAgainst(foe, monk)
	if facts, _, _ = e.PlayerAttack(); len(facts.Advantage) != 0 {
		t.Fatalf("Advantage was not consumed: %+v", facts)
	}
	// Both effects end as the Monk's next turn starts, not before.
	e.StunAdvantageFor(foe, monk)
	e.Advance()
	e.ExpireTurnEffects()
	if actorSpeed(*e.actor(foe)) != 20 || len(e.AdvantageAgainst(foe, monk).Labels) != 1 {
		t.Fatal("the effects ended on the foe's turn")
	}
	e.Advance()
	e.ExpireTurnEffects()
	if actorSpeed(*e.actor(foe)) != 40 || len(e.AdvantageAgainst(foe, monk).Labels) != 0 {
		t.Fatal("the effects outlived the Monk's next turn start")
	}
}

func TestSuperiorDefenseEndsAfterOneMinuteOrIncapacitated(t *testing.T) {
	e, monk, _ := monkEncounter(t, true)
	if e.SuperiorOf(monk) != nil {
		t.Fatal("active before it started")
	}
	e.StartSuperior()
	if got := e.SuperiorOf(monk); got == nil || got.StartRound != 1 || got.EndsRound != 11 {
		t.Fatalf("started: %+v", got)
	}
	// Ten rounds later the Monk's own turn start ends it; the foe's turn in
	// that round, after the Monk, is outside it too.
	e.Round, e.Turn = 10, 1
	if e.SuperiorOf(monk) == nil {
		t.Fatal("ended in round 10")
	}
	e.Round, e.Turn = 11, 0
	if e.SuperiorOf(monk) != nil {
		t.Fatal("still active at the Monk's turn in round 11")
	}
	// A foe that acts before the Monk still faces it in round 11.
	f, fMonk, _ := monkEncounter(t, false)
	f.StartSuperior()
	f.Round, f.Turn = 11, 0
	if f.SuperiorOf(fMonk) == nil {
		t.Fatal("ended before the Monk's turn in round 11")
	}
	f.Turn = 1
	if f.SuperiorOf(fMonk) != nil {
		t.Fatal("still active at the Monk's turn in round 11")
	}
	// Incapacitated ends it for good.
	g, gMonk, _ := monkEncounter(t, true)
	g.StartSuperior()
	g.player().Conditions.Incapacitated = true
	if g.SuperiorOf(gMonk) != nil {
		t.Fatal("outlived Incapacitated")
	}
	var none *Encounter
	if none.SuperiorOf(gMonk) != nil {
		t.Fatal("nil encounter has Superior Defense")
	}
}

func TestSpendTracksActingAndTheFreeFocusActions(t *testing.T) {
	e, monk, _ := monkEncounter(t, true)
	if e.Budget.Acted {
		t.Fatal("acted before the turn")
	}
	if err := e.Spend(monk, EncounterSuperior); err != nil || e.Budget.Acted || !e.Budget.Action {
		t.Fatalf("Superior Defense spent something: %+v %v", e.Budget, err)
	}
	if err := e.Spend(monk, EncounterEndPalm); err != nil || e.Budget.Acted {
		t.Fatalf("ending Quivering Palm spent something: %+v %v", e.Budget, err)
	}
	if err := e.Spend(monk, EncounterBonusUnarmed); err != nil || !e.Budget.Acted || e.Budget.BonusAction || !e.Budget.Action {
		t.Fatalf("Bonus Action strike: %+v %v", e.Budget, err)
	}
	e.Advance()
	e.Advance()
	if e.Budget.Acted {
		t.Fatal("Acted survived the turn")
	}
}
