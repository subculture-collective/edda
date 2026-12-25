package combat

import (
	"slices"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestBanishedCreatureComesBackWithItsSpell(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	addInstance(t, player(e), grapple(n, "hold", "main"))
	held := srd521.ConditionInstance{ID: "banishment:cast-1", Condition: srd521.ConditionIncapacitated, Source: srd521.SourceID(srd521.BanishmentSpell)}
	afflict(t, e, p, n, held, Affliction{CastID: "cast-1", Spell: srd521.BanishmentSpell, Concentration: true, Exile: true}, srd521.EncounterRoundsPerMinute)
	e.Banish(n, "cast-1")
	if !e.Away(n) || e.Hurled(n) || e.Living(n) || player(e).Has(srd521.ConditionGrappled) {
		t.Fatalf("away: %+v", e.Actors)
	}
	// Concentration that ran its whole minute leaves the span to the turn it
	// ends at.
	e.Outlast(n, "cast-1")
	if e.Afflictions[0].Concentration || !e.Afflictions[0].Exile {
		t.Fatalf("outlast: %+v", e.Afflictions[0])
	}
	if e.EndAffliction(n, "cast-1") == nil || e.Away(n) || !e.Living(n) || npcActor(e).IsIncapacitated() {
		t.Fatalf("back: %+v", npcActor(e))
	}
}

func TestContagionDisadvantageLastsWhileItPoisons(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	poison := srd521.ConditionInstance{ID: "contagion:cast-1", Condition: srd521.ConditionPoisoned, Source: srd521.SourceID(srd521.ContagionSpell)}
	afflict(t, e, p, n, poison, Affliction{CastID: "cast-1", Spell: srd521.ContagionSpell, Ability: "constitution", Choice: "wisdom"}, srd521.ContagionSeconds/6)
	if !e.CursedSave(n, "wisdom") || e.CursedSave(n, "strength") || e.CursedSave(p, "wisdom") {
		t.Fatal("Disadvantage on the wrong saves")
	}
	e.Settle(n, "cast-1")
	if len(e.AfflictionsOn(n)) != 0 || !e.CursedSave(n, "wisdom") {
		t.Fatalf("settled: %+v", e.Afflictions)
	}
	npcActor(e).Conditions = srd521.Conditions{}
	if e.CursedSave(n, "wisdom") {
		t.Fatal("Disadvantage without the Poisoned condition")
	}
}

func TestHeatMetalOnTheEncounter(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	e.Drop(n, true)
	if e.Dropped(n) || e.Seared(n) {
		t.Fatal("nothing glows yet")
	}
	e.AddTurnEffect(TurnEffect{ID: "cast-1", Kind: TurnEffectHeatMetal, Spell: srd521.HeatMetalSpell, CasterID: p, TargetID: n, At: TurnStart, Choice: srd521.HeatWeapon, Concentration: true}, srd521.EncounterRoundsPerMinute)
	e.Drop(n, true)
	if !e.Dropped(n) || e.Dropped(p) {
		t.Fatal("not dropped")
	}
	e.Drop(n, false)
	e.AddTurnEffect(TurnEffect{ID: "cast-1:seared", Kind: TurnEffectSeared, Spell: srd521.HeatMetalSpell, CasterID: p, TargetID: n}, 1)
	if e.Dropped(n) || !e.Seared(n) || e.Seared(p) {
		t.Fatal("not seared")
	}
	// Through the creature's own turn, until the caster's next one starts.
	e.Advance()
	if e.ExpireTurnEffects(); !e.Seared(n) {
		t.Fatal("gone on the creature's turn")
	}
	e.Advance()
	if e.ExpireTurnEffects(); e.Seared(n) || e.HeatedOn(n) == nil {
		t.Fatalf("on the caster's turn: %+v", e.TurnEffects)
	}
}

// A character that keeps the red-hot metal attacks with Disadvantage.
func TestSearedPlayerAttacksWithDisadvantage(t *testing.T) {
	e, p, _ := meleeEncounter(t, 30)
	before, _, err := e.PlayerAttack()
	if err != nil || slices.Contains(before.Disadvantage, srd521.SearedDisadvantage) {
		t.Fatalf("%+v %v", before, err)
	}
	e.AddTurnEffect(TurnEffect{ID: "cast-1:seared", Kind: TurnEffectSeared, Spell: srd521.HeatMetalSpell, CasterID: p, TargetID: p}, 1)
	if seared, sources, err := e.PlayerAttack(); err != nil || !slices.Contains(seared.Disadvantage, srd521.SearedDisadvantage) || !slices.Contains(sources, srd521.SourceID(srd521.HeatMetalSpell)) {
		t.Fatalf("%+v %v %v", seared, sources, err)
	}
}

func TestCalmSuppressesCharmedAndFrightened(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	addInstance(t, player(e), srd521.ConditionInstance{ID: "scare", Condition: srd521.ConditionFrightened, Creator: n.String()})
	before, _, err := e.PlayerAttack()
	if err != nil || len(before.Disadvantage) == 0 {
		t.Fatalf("Frightened: %+v %v", before, err)
	}
	e.AddTurnEffect(TurnEffect{ID: "cast-1", Kind: TurnEffectCalm, Spell: srd521.CalmEmotionsSpell, CasterID: p, TargetID: p, Concentration: true}, srd521.EncounterRoundsPerMinute)
	calm, _, err := e.PlayerAttack()
	if err != nil || !e.Calmed(p) || len(calm.Disadvantage) != len(before.Disadvantage)-1 {
		t.Fatalf("suppressed: %+v %v", calm, err)
	}
	if !e.EndTurnEffect("cast-1", p) || !player(e).Has(srd521.ConditionFrightened) {
		t.Fatal("the condition is suppressed, not ended")
	}
}

func TestIndifferenceEndsWhenAnAllyIsHurt(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	other := uuid.New()
	e.Actors = append(e.Actors, EncounterActor{ID: other, HP: 20, MaxHP: 20})
	for _, id := range []uuid.UUID{n, other} {
		e.StartAffliction(Affliction{CastID: "cast-1", Spell: srd521.CalmEmotionsSpell, CasterID: p, TargetID: id, DamageEnds: true, Concentration: true, Order: srd521.CalmIndifferent}, srd521.EncounterRoundsPerMinute)
	}
	if ended := e.Witnessed(p); len(ended) != 0 {
		t.Fatalf("the caster is no ally of theirs: %+v", ended)
	}
	ended := e.Witnessed(n)
	if len(ended) != 1 || ended[0].TargetID != other || !slices.ContainsFunc(e.Afflictions, func(a Affliction) bool { return a.TargetID == n }) {
		t.Fatalf("ended: %+v, left %+v", ended, e.Afflictions)
	}
}
