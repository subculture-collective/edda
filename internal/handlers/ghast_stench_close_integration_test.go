//go:build integration

package handlers_test

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

const (
	ghastStenchTestSource       = "srd-5.2.1:content/monsters/ghast"
	independentPoisonTestSource = "srd-5.2.1:content/poisons/assassins-blood"
)

func (e *circleEnv) savedOutOfEncounterConditions() srd521.Conditions {
	e.t.Helper()
	state, err := srd521.DecodeConditions([]byte(e.scalar(`SELECT stats::text FROM player_characters WHERE id=$1`, e.mira)))
	e.must(err)
	return state
}

func (e *circleEnv) defeatWoundedGhast(id uuid.UUID) {
	e.t.Helper()
	e.dice.queue = []int{18, 18, 4, 4, 4}
	e.confirmTwice(e.request(e.spell("fire-bolt", 0), id))
	if e.npcHP(id) != 0 {
		e.t.Fatal("actual Fire Bolt did not defeat the wounded foe")
	}
}

func TestIntegrationGhastStenchDoesNotStrandPoisonAfterInitiative(t *testing.T) {
	e := newCircleEnv(t, "Stench encounter-close")
	first := e.placeStenchGhast("Earlier Ghast", 5, "")
	last := e.placeStenchGhast("Last Ghast", 5, "")
	for _, id := range []uuid.UUID{first, last} {
		e.exec(`UPDATE npcs SET hp=8 WHERE id=$1`, id)
	}
	start := game.ActionIntent{Kind: combat.EncounterStart, ActorID: e.mira}
	e.dice.queue = []int{18, 1, 20}
	e.confirm(e.request(start, first))
	expires := e.stenchImmunity(first, e.mira)
	if expires == "" {
		t.Fatal("actual success did not grant the independent immunity")
	}
	e.defeatWoundedGhast(first)

	// Seed the contrary-control instance, not a substitute for the real
	// Stench save. This unrelated Poisoned must still exist at handoff.
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_conditions}',$2::jsonb) WHERE id=$1`, e.mira,
		e.encode(map[string]any{"instances": []map[string]any{{"id": "independent-poison", "condition": "poisoned", "source": independentPoisonTestSource}}}))
	e.dice.queue = []int{18, 1, 3}
	turn := e.confirmTwice(e.request(start, last))
	if len(stenchOf(t, turn).Saves) != 1 || !e.mira2().HasFromSource(srd521.ConditionPoisoned, ghastStenchTestSource) ||
		!e.mira2().HasFromSource(srd521.ConditionPoisoned, independentPoisonTestSource) {
		t.Fatalf("two independent contributions not present: %s", turn.Narrative)
	}
	e.defeatWoundedGhast(last)
	if e.encounter().Status == "active" {
		t.Fatal("the last actual foe's defeat did not close initiative")
	}
	saved := e.savedOutOfEncounterConditions()
	if saved.HasFromSource(srd521.ConditionPoisoned, ghastStenchTestSource) {
		t.Fatalf("Stranded Stench in out-of-encounter conditions: %+v", saved)
	}
	if !saved.HasFromSource(srd521.ConditionPoisoned, independentPoisonTestSource) || e.stenchImmunity(first, e.mira) != expires || e.stenchImmunity(last, e.mira) != "" {
		t.Fatalf("encounter boundary did not preserve independently owned state: %+v", saved)
	}
}

func TestIntegrationGhastStenchSourceDeathDoesNotEndLiveRecipientTurn(t *testing.T) {
	e := newCircleEnv(t, "Stench source defeated before next own turn")
	survivor := e.placeStenchGhast("Surviving Ghast", 5, "pair")
	source := e.placeStenchGhast("Source Ghast", 5, "pair")
	e.exec(`UPDATE npcs SET hp=8 WHERE id=$1`, source)
	e.dice.queue = []int{18, 2, 1, 20, 3}
	turn := e.confirm(e.request(game.ActionIntent{Kind: combat.EncounterStart, ActorID: e.mira}, survivor))
	if len(stenchOf(t, turn).Saves) != 2 || !e.mira2().HasFromSource(srd521.ConditionPoisoned, ghastStenchTestSource) {
		t.Fatal(turn.Narrative)
	}
	e.defeatWoundedGhast(source)
	if e.encounter().Status != "active" || !e.mira2().HasFromSource(srd521.ConditionPoisoned, ghastStenchTestSource) {
		t.Fatal("the dead source incorrectly ended Stench before the recipient's next turn")
	}
	e.dice.queue = []int{2}
	end := e.action(combat.EncounterEndTurn)
	if e.mira2().HasFromSource(srd521.ConditionPoisoned, ghastStenchTestSource) || strings.Contains(end.Narrative, "Ghast Stench:") {
		t.Fatalf("recipient's actual next turn did not expire its timer without reroll: %s", end.Narrative)
	}
}
