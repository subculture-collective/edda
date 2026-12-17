package combat

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestSlowEndsAtTheCastersNextTurnNotTheTargets(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	e.Slow(n, p, srd521.RayOfFrostSlowFeet)
	if actorSpeed(*npcActor(e)) != 20 {
		t.Fatalf("Speed %d", actorSpeed(*npcActor(e)))
	}
	// The target's own turn starts slowed: 30 - 10 feet of movement.
	e.Advance()
	if e.Active().ID != n || e.Budget.Movement != 20 {
		t.Fatalf("target's turn: %+v", e.Budget)
	}
	// Its turn ends and the caster's next one starts: the Speed is back.
	e.Advance()
	if e.Active().ID != p || actorSpeed(*npcActor(e)) != 30 || npcActor(e).SlowedBy != uuid.Nil {
		t.Fatalf("caster's turn: %+v", npcActor(e))
	}
	// A Speed can't go below 0.
	e.Slow(n, p, 40)
	if actorSpeed(*npcActor(e)) != 0 {
		t.Fatal("negative Speed")
	}
}

func TestOpportunityRiderEndsAtTheTargetsNextTurnStart(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	if !e.CanOpportunityAttack(n) {
		t.Fatal("no rider yet")
	}
	e.DenyOpportunity(n)
	if e.CanOpportunityAttack(n) || !e.CanOpportunityAttack(p) {
		t.Fatal("the rider is the target's alone")
	}
	// Other Reactions stay legal: only Opportunity Attacks are asked about.
	e.Advance()
	if !e.CanOpportunityAttack(n) {
		t.Fatal("the rider outlived the start of the target's turn")
	}
}

func TestDifficultTerrainCostsExtraMovementForRuledCreatures(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	if e.MoveCost() != 5 {
		t.Fatalf("cost %d", e.MoveCost())
	}
	e.Hail = &SpellHail{CasterID: p, Members: []uuid.UUID{p}, Round: e.Round, Turn: e.Turn}
	if e.MoveCost() != 10 {
		t.Fatalf("in hail: %d", e.MoveCost())
	}
	// Prone adds its own extra foot per foot.
	player(e).Prone = true
	if e.MoveCost() != 15 {
		t.Fatalf("prone in hail: %d", e.MoveCost())
	}
	e.Hail = nil
	e.Zone = &SpellZone{Spell: srd521.SleetStormSpell, Members: []uuid.UUID{n}}
	player(e).Prone = false
	if e.MoveCost() != 5 {
		t.Fatalf("outside the zone: %d", e.MoveCost())
	}
	e.Zone.Members = append(e.Zone.Members, p)
	if e.MoveCost() != 10 {
		t.Fatalf("in the zone: %d", e.MoveCost())
	}
}

func TestHailEndsAtTheEndOfTheCastersNextTurn(t *testing.T) {
	e, p, _ := meleeEncounter(t, 30)
	e.Hail = &SpellHail{CasterID: p, Round: e.Round, Turn: e.Turn}
	e.EndHail()
	if e.Hail == nil {
		t.Fatal("hail ended on the turn it was cast")
	}
	e.Advance()
	e.EndHail()
	e.Advance()
	if e.Hail == nil || e.Active().ID != p {
		t.Fatal("hail ended at another creature's turn end, or early")
	}
	e.EndHail()
	if e.Hail != nil {
		t.Fatal("hail outlived the end of the caster's next turn")
	}
}

func TestSleepStagesAndWakingTouchOnlySleep(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	effect := SleepEffect{CastID: "cast", CasterID: p, DC: 15}
	if err := e.StartSleep(p, effect); err == nil {
		t.Fatal("Sleep started on the player")
	}
	if err := e.StartSleep(n, effect); err != nil {
		t.Fatal(err)
	}
	if err := e.StartSleep(n, effect); err == nil {
		t.Fatal("two Sleeps at once")
	}
	if foe := npcActor(e); !foe.IsIncapacitated() || foe.IsUnconscious() || e.Sleep.Stage != SleepIncapacitated {
		t.Fatalf("first stage: %+v", foe)
	}
	// Another Incapacitated source is on the creature as well.
	addInstance(t, npcActor(e), srd521.ConditionInstance{ID: "other", Condition: srd521.ConditionIncapacitated})
	foe := npcActor(e)
	foe.Unconscious, foe.Prone = true, true
	if err := e.FallAsleep(); err != nil {
		t.Fatal(err)
	}
	if e.Sleep.Stage != SleepUnconscious || !foe.IsUnconscious() || !foe.Prone {
		t.Fatalf("second stage: %+v", foe)
	}
	if err := e.FallAsleep(); err == nil {
		t.Fatal("fell asleep twice")
	}
	// Damage to somebody else leaves Sleep; damage to the sleeper ends Sleep
	// and only Sleep.
	if e.WakeOnDamage(p) || e.Sleep == nil {
		t.Fatal("another creature's damage ended Sleep")
	}
	if !e.WakeOnDamage(n) || e.Sleep != nil {
		t.Fatal("damage did not end Sleep")
	}
	foe = npcActor(e)
	if !foe.Unconscious || !foe.Prone || !foe.IsIncapacitated() || foe.Has(srd521.ConditionUnconscious) || len(foe.Instances) != 1 || foe.Instances[0].ID != "other" {
		t.Fatalf("other sources cleared: %+v", foe)
	}
	if e.WakeOnDamage(n) {
		t.Fatal("woke twice")
	}
	var nilEncounter *Encounter
	if nilEncounter.WakeOnDamage(n) {
		t.Fatal("a nil encounter woke someone")
	}
}

func TestTeleportMovesTheCasterWithoutProvokingAnything(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	if err := e.Grapple(n, grapple(n, "g", srd521.GrappleHandMain)); err != nil {
		t.Fatal(err)
	}
	if !player(e).Has(srd521.ConditionGrappled) {
		t.Fatal("not grappled")
	}
	if err := e.Teleport(25); err != nil || *e.Space.DistanceFeet != 25 || player(e).Has(srd521.ConditionGrappled) {
		t.Fatalf("Teleport: %v %+v", err, e.Space)
	}
	if err := e.Teleport(-1); err == nil {
		t.Fatal("negative distance accepted")
	}
	_ = p
}

func TestStaggeringBlowSpendsOnTheNextSaveAndStopsOpportunityAttacksUntilTheBarbariansTurn(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	e.Stagger(n, p)
	foe := npcActor(e)
	if e.CanOpportunityAttack(n) || !e.CanOpportunityAttack(p) {
		t.Fatal("the foe alone loses its Opportunity Attacks")
	}
	// The next saving throw has Disadvantage and spends the rider once.
	if reason := foe.SaveConditions().SaveDisadvantage("strength"); reason != srd521.StaggeringBlowSave || foe.StaggeredSave {
		t.Fatalf("first save: %q %+v", reason, foe)
	}
	if reason := foe.SaveConditions().SaveDisadvantage("strength"); reason != "" {
		t.Fatalf("second save: %q", reason)
	}
	// A second blow renews the rider; spell saves spend it the same way.
	e.Stagger(n, p)
	if !foe.TakeStaggered() || foe.TakeStaggered() {
		t.Fatal("TakeStaggered spends once")
	}
	// The suppression outlives the foe's own turn and ends when the Barbarian's
	// next turn starts.
	e.Advance()
	if e.Active().ID != n || e.CanOpportunityAttack(n) {
		t.Fatal("the foe's own turn start ended the rider")
	}
	e.Advance()
	if e.Active().ID != p || !e.CanOpportunityAttack(n) || foe.StaggeredBy != uuid.Nil {
		t.Fatalf("the Barbarian's turn: %+v", foe)
	}
}

func TestOverlappingDifficultTerrainStep(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	e.Hail = &SpellHail{CasterID: n, Members: []uuid.UUID{p}, Round: e.Round, Turn: e.Turn}
	e.Zone = &SpellZone{Spell: srd521.SleetStormSpell, Members: []uuid.UUID{p}}
	for _, remaining := range []int{9, 10, 11} {
		e.Budget.Movement = remaining
		if cost := e.MoveCost(); cost != 10 {
			t.Fatalf("overlapping terrain costs %d", cost)
		}
		err := e.Spend(p, EncounterMove)
		want := remaining
		if remaining >= 10 {
			want -= 10
		}
		if (err != nil) != (remaining < 10) || e.Budget.Movement != want {
			t.Fatalf("start %d: remaining %d, error %v", remaining, e.Budget.Movement, err)
		}
	}
}
