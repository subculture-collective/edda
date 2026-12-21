package game

import (
	"reflect"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestScriptDismissTakesNoEncounterAction(t *testing.T) {
	actor, other := uuid.New(), uuid.New()
	spell, ok := srd521.CohortSpellByID(srd521.IllusoryScriptSpell)
	if !ok {
		t.Fatal("missing native Illusory Script")
	}
	enc := &combat.Encounter{Status: "active", Actors: []combat.EncounterActor{{ID: actor, Player: true, HP: 8}, {ID: other, HP: 8}}}
	// Even when Action and Bonus Action are both spent, dismissal is free.
	enc.Budget.SpellSlotSpent = true
	old := enc.Budget
	result := &StoredAction{Preview: &ActionPreview{Available: true}, Cohort: &CohortPlan{Spell: spell, Choice: srd521.ScriptDismiss}}
	applyCohortEncounter(result, enc, domain.PlayerCharacter{ID: actor})
	intent := ActionIntent{Kind: srd521.SpellCast, ActorID: actor}
	if err := result.SpendCast(enc, actor, intent); err != nil || !result.Preview.Available || !reflect.DeepEqual(old, enc.Budget) {
		t.Fatalf("dismissal is not free on active caster: %v %+v", err, enc.Budget)
	}
	enc.Active().Incapacitated = true
	if err := result.SpendCast(enc, actor, intent); err == nil {
		t.Fatal("incapacitated caster dismissed")
	}
	enc.Active().Incapacitated = false
	enc.Turn = 1
	if err := result.SpendCast(enc, actor, intent); err == nil {
		t.Fatal("off-turn caster dismissed")
	}
	if !reflect.DeepEqual(old, enc.Budget) {
		t.Fatal("refusal mutated the budget")
	}
	cast := &StoredAction{Preview: &ActionPreview{Available: true}, Cohort: &CohortPlan{Spell: spell}}
	applyCohortEncounter(cast, enc, domain.PlayerCharacter{ID: actor})
	if cast.Preview.Available {
		t.Fatal("combat admission expanded to a new long cast")
	}
}
