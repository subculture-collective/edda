package combat

import (
	"encoding/json"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

func TestRetreatOutOfReachProvokesTheFoe(t *testing.T) {
	e, _, n := meleeEncounter(t, 30)
	if foe := e.Provoker(); foe == nil || foe.ID != n {
		t.Fatalf("provoker=%+v", foe)
	}
	for name, change := range map[string]func(*Encounter){
		"disengaged":           func(e *Encounter) { e.Budget.Disengaged = true },
		"reaction spent":       func(e *Encounter) { npcActor(e).ReactionSpent = true },
		"incapacitated foe":    func(e *Encounter) { npcActor(e).Incapacitated = true },
		"shocking grasp/addle": func(e *Encounter) { e.DenyOpportunity(n) },
		"defeated foe":         func(e *Encounter) { npcActor(e).HP = 0 },
		"already 10 feet":      func(e *Encounter) { d := 10; e.Space.DistanceFeet = &d },
		"no line of sight":     func(e *Encounter) { sight := false; e.Space.LineOfSight = &sight },
		"unresolved distance":  func(e *Encounter) { e.Space.DistanceFeet = nil },
		"invisible player": func(e *Encounter) {
			addInstance(t, player(e), srd521.ConditionInstance{ID: "hide", Condition: srd521.ConditionInvisible, Source: srd521.HideSource})
		},
		"blinded foe": func(e *Encounter) {
			addInstance(t, npcActor(e), srd521.ConditionInstance{ID: "blind", Condition: srd521.ConditionBlinded})
		},
		"charmed by player": func(e *Encounter) {
			addInstance(t, npcActor(e), srd521.ConditionInstance{ID: "charm", Condition: srd521.ConditionCharmed, Source: srd521.CharmPersonSource, Creator: player(e).ID.String()})
		},
		"foe's turn": func(e *Encounter) { e.Advance() },
	} {
		copy := *e
		copy.Actors = append([]EncounterActor(nil), e.Actors...)
		space := *e.Space
		copy.Space = &space
		change(&copy)
		if foe := copy.Provoker(); foe != nil {
			t.Errorf("%s: provoked %s", name, foe.Name)
		}
	}
}

func TestFoeReactionReturnsAtTheStartOfItsTurn(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	e.SpendFoeReaction(n)
	e.SpendFoeReaction(p)
	if !npcActor(e).ReactionSpent || player(e).ReactionSpent || e.Provoker() != nil {
		t.Fatal("foe Reaction not spent, or the player's marked")
	}
	e.Advance()
	if e.Active().ID != n || npcActor(e).ReactionSpent {
		t.Fatal("foe Reaction not back at the start of its turn")
	}
	e.Advance()
	if e.Provoker() == nil {
		t.Fatal("recovered Reaction does not provoke")
	}
}

func TestDisengageLastsThroughTheCurrentTurnOnly(t *testing.T) {
	e, p, _ := meleeEncounter(t, 30)
	if err := e.Spend(p, EncounterDisengage); err != nil || e.Budget.Action || !e.Budget.Disengaged || e.Provoker() != nil {
		t.Fatalf("disengage: %+v err=%v", e.Budget, err)
	}
	if err := e.Spend(p, EncounterDisengage); err == nil {
		t.Fatal("second Disengage without an action accepted")
	}
	e.Advance()
	e.Advance()
	if e.Active().ID != p || e.Budget.Disengaged || e.Provoker() == nil {
		t.Fatalf("Disengage carried into the next turn: %+v", e.Budget)
	}
}

func TestBonusActionDashDisengageAndHide(t *testing.T) {
	for kind, want := range map[string]TurnBudget{
		EncounterBonusDash:          {Action: true, Movement: 60},
		EncounterBonusDisengage:     {Action: true, Movement: 30, Disengaged: true},
		EncounterBonusHide:          {Action: true, Movement: 30},
		EncounterBonusDashDisengage: {Action: true, Movement: 60, Disengaged: true},
	} {
		e, p, _ := meleeEncounter(t, 30)
		if err := e.Spend(p, kind); err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		got := e.Budget
		got.Acted = false
		if got != want {
			t.Errorf("%s: budget=%+v want %+v", kind, got, want)
		}
		if err := e.Spend(p, kind); err == nil {
			t.Errorf("%s: second Bonus Action accepted", kind)
		}
	}
}

func TestStoredEncounterWithoutOpportunityFieldsLoads(t *testing.T) {
	e, _, _ := meleeEncounter(t, 30)
	data, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	var stored map[string]any
	if err := json.Unmarshal(data, &stored); err != nil {
		t.Fatal(err)
	}
	if _, ok := stored["budget"].(map[string]any)["disengaged"]; ok {
		t.Fatal("unused Disengage saved")
	}
	for _, a := range stored["actors"].([]any) {
		if _, ok := a.(map[string]any)["reaction_spent"]; ok {
			t.Fatal("unused foe Reaction saved")
		}
	}
	var loaded Encounter
	if err := json.Unmarshal(data, &loaded); err != nil || loaded.Provoker() == nil {
		t.Fatalf("loaded encounter: provoker=%v err=%v", loaded.Provoker(), err)
	}
}
