package combat

import (
	"slices"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestTurnEffectsActOnTheirCreaturesTurn(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	e.AddTurnEffect(TurnEffect{ID: "cast-1", Kind: TurnEffectSearing, CasterID: p, TargetID: n, At: TurnStart, Dice: 1}, 10)
	e.AddTurnEffect(TurnEffect{ID: "cast-2", Kind: TurnEffectCommand, CasterID: p, TargetID: p, At: TurnEnd}, 1)
	// A newer record from the same cast on the same creature replaces the older.
	e.AddTurnEffect(TurnEffect{ID: "cast-1", Kind: TurnEffectSearing, CasterID: p, TargetID: n, At: TurnStart, Dice: 2}, 10)
	if len(e.TurnEffects) != 2 || len(e.TurnEffectsOn(n)) != 1 || e.TurnEffectsOn(n)[0].Dice != 2 {
		t.Fatalf("effects: %+v", e.TurnEffects)
	}
	// The player is active: only its own end-of-turn effect is due.
	if due := e.TurnEffectsDue(TurnEnd); len(due) != 1 || due[0].TargetID != p || len(e.TurnEffectsDue(TurnStart)) != 0 {
		t.Fatalf("player's turn: %+v", due)
	}
	e.Advance()
	if due := e.TurnEffectsDue(TurnStart); len(due) != 1 || due[0].TargetID != n || len(e.TurnEffectsDue(TurnEnd)) != 0 {
		t.Fatalf("foe's turn: %+v", due)
	}
	if e.EndTurnEffect("cast-1", p) || !e.EndTurnEffect("cast-1", n) || len(e.TurnEffectsOn(n)) != 0 {
		t.Fatalf("end: %+v", e.TurnEffects)
	}
	e.Status = "completed"
	if len(e.TurnEffectsDue(TurnEnd)) != 0 {
		t.Fatal("due after the encounter")
	}
}

func TestTurnEffectsRunOut(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	e.AddTurnEffect(TurnEffect{ID: "cast-1", TargetID: n, At: TurnStart}, 1)
	e.AddTurnEffect(TurnEffect{ID: "cast-2", TargetID: p, At: TurnStart}, 2)
	// The foe's turn this round comes before the span runs out.
	e.Advance()
	if len(e.ExpireTurnEffects()) != 0 {
		t.Fatal("ended early")
	}
	// The next round's turn that made it ends the one-round effect only.
	e.Advance()
	if due := e.ExpireTurnEffects(); len(due) != 1 || due[0].ID != "cast-1" || len(e.TurnEffects) != 1 {
		t.Fatalf("expired %+v left %+v", due, e.TurnEffects)
	}
	// A fallen foe's effects go with it.
	e.AddTurnEffect(TurnEffect{ID: "cast-3", TargetID: n, At: TurnStart}, 10)
	npcActor(e).HP = 0
	if due := e.ExpireTurnEffects(); len(due) != 1 || due[0].ID != "cast-3" {
		t.Fatalf("fallen: %+v", due)
	}
	if e.EndTurnEffect("cast-3", uuid.Nil) {
		t.Fatal("ended twice")
	}
}

// The Light property's extra attack follows a Light attack of the Attack
// action, once per turn: with the Bonus Action, or with Nick for nothing more.
func TestLightExtraAttackSpend(t *testing.T) {
	e, p, _ := meleeEncounter(t, 30)
	if err := e.Spend(p, EncounterLightAttack); err == nil {
		t.Fatal("extra attack before any Light attack")
	}
	e.Budget.LightWeapon = "dagger-1"
	copy := *e
	if err := copy.Spend(p, EncounterNickAttack); err != nil || !copy.Budget.BonusAction || !copy.Budget.LightUsed {
		t.Fatalf("nick: %v %+v", err, copy.Budget)
	}
	if err := copy.Spend(p, EncounterLightAttack); err == nil {
		t.Fatal("a second extra attack")
	}
	e.Budget.BonusAction = false
	if err := e.Spend(p, EncounterLightAttack); err == nil {
		t.Fatal("the Light attack without a Bonus Action")
	}
	e.Budget.BonusAction = true
	if err := e.Spend(p, EncounterLightAttack); err != nil || e.Budget.BonusAction || !e.Budget.LightUsed {
		t.Fatalf("light: %v %+v", err, e.Budget)
	}
	e.Advance()
	e.Advance()
	if e.Budget.LightWeapon != "" || e.Budget.LightUsed {
		t.Fatalf("the next turn kept %+v", e.Budget)
	}
}

// #928: attack rolls against a creature under Shining Smite have Advantage,
// and it can't benefit from Invisible; the instance stays and applies again
// when the caster's Concentration ends.
func TestShiningSmiteRevealsItsTarget(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	addInstance(t, npcActor(e), srd521.ConditionInstance{ID: "invisibility-1", Condition: srd521.ConditionInvisible})
	hidden, _, err := e.PlayerAttack()
	if err != nil || len(hidden.Disadvantage) == 0 {
		t.Fatalf("an Invisible foe: %+v %v", hidden, err)
	}
	e.AddTurnEffect(TurnEffect{ID: "cast-1", Kind: TurnEffectShining, CasterID: p, TargetID: n, Concentration: true}, 10)
	e.AddTurnEffect(TurnEffect{ID: "cast-0", Kind: TurnEffectSearing, CasterID: p, TargetID: n, At: TurnStart}, 10)
	shown, sources, err := e.PlayerAttack()
	if err != nil || !slices.Contains(shown.Advantage, ShiningAdvantage) || len(shown.Disadvantage) != 0 || !slices.Contains(sources, srd521.SourceID(srd521.ShiningSmiteSpell)) || !npcActor(e).Has(srd521.ConditionInvisible) {
		t.Fatalf("shining: %+v %v %v", shown, sources, err)
	}
	// The live cast keeps it; any other Concentration ends it and nothing else.
	if len(e.EndConcentrationEffects("cast-1")) != 0 || !e.Shining(n) {
		t.Fatal("ended by its own Concentration")
	}
	if ended := e.EndConcentrationEffects(""); len(ended) != 1 || e.Shining(n) || len(e.TurnEffects) != 1 {
		t.Fatalf("ended %+v left %+v", ended, e.TurnEffects)
	}
	if again, _, _ := e.PlayerAttack(); len(again.Disadvantage) == 0 || slices.Contains(again.Advantage, ShiningAdvantage) {
		t.Fatalf("after the spell: %+v", again)
	}
}
