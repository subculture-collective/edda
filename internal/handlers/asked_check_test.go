package handlers

import (
	"encoding/json"
	"reflect"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/pkg/api"
)

func TestAskedCheckNeverShowsTheDC(t *testing.T) {
	for _, tc := range []struct {
		tool, result, outcome string
		details               map[string]any
	}{
		{"request_check", `{"kind":"ability-check","ability":"dexterity","skill":"stealth","dc":17,"reason":"Slip past"}`, "waiting", map[string]any{"reason": "Slip past"}},
		{"request_check", `{"kind":"ability-check","ability":"dexterity","skill":"stealth","dc":17,"reason":"Slip past","gear":"Costume","disadvantage":"the creaking boards"}`, "waiting", map[string]any{"reason": "Slip past", "circumstances": []string{"Disadvantage: the creaking boards", "You use: Costume"}}},
		{"asked_check", `{"kind":"ability-check","ability":"dexterity","skill":"stealth","rolled":false}`, "not rolled", map[string]any{}},
		{"asked_check", `{"kind":"ability-check","ability":"dexterity","skill":"stealth","rolled":true,"success":true,"total":19}`, "success", map[string]any{"total": 19}},
		{"asked_check", `{"kind":"ability-check","ability":"dexterity","skill":"stealth","rolled":true,"success":false}`, "failure", map[string]any{}},
	} {
		events := engineResolutionEventsToAPI([]engine.AppliedToolCall{{Tool: tc.tool, Result: json.RawMessage(tc.result)}})
		want := []api.ResolutionEvent{{Type: tc.tool, Label: "Dexterity (Stealth) check", Outcome: tc.outcome, Details: tc.details}}
		if !reflect.DeepEqual(events, want) {
			t.Errorf("%s = %+v, want %+v", tc.result, events, want)
		}
	}
	if events := engineResolutionEventsToAPI([]engine.AppliedToolCall{{Tool: "request_check", Result: json.RawMessage(`{}`)}}); len(events) != 0 {
		t.Errorf("an empty request gave %+v", events)
	}
}

func TestAskedCheckToAPI(t *testing.T) {
	if askedCheckToAPI(nil) != nil {
		t.Fatal("nothing was asked")
	}
	asked := game.AskedCheck{Kind: "saving-throw", Ability: "wisdom", DC: 13, Reason: "Resist", Circumstances: srd521.Circumstances{Against: "charmed"}}
	if got := askedCheckToAPI(&asked); !reflect.DeepEqual(got.Circumstances, []string{"It is against the Charmed condition"}) || got.Status != api.AskedCheckWaiting || got.Total != nil || got.Label != "Wisdom saving throw" {
		t.Errorf("waiting: %+v", got)
	}
	asked.Rolled, asked.Total = true, 8
	if got := askedCheckToAPI(&asked); got.Status != api.AskedCheckFailure || got.Total == nil || *got.Total != 8 {
		t.Errorf("failed: %+v", got)
	}
	asked.Note = "you are Unconscious"
	if got := askedCheckToAPI(&asked); got.Status != api.AskedCheckFailure || got.Total != nil {
		t.Errorf("failed without a roll: %+v", got)
	}
}

// The history names the things that the storyteller put in the scene, and not their Hit
// Points or IDs.
func TestPlacedObjectEvent(t *testing.T) {
	call := func(result string) []api.ResolutionEvent {
		return engineResolutionEventsToAPI([]engine.AppliedToolCall{{Tool: domain.PlaceObjectTool, Result: json.RawMessage(result)}})
	}
	want := []api.ResolutionEvent{{Type: "place_object", Label: "In the scene", Outcome: "Glass Bottle, 20 feet away; Lamp, gone", Details: map[string]any{}}}
	if got := call(`{"objects":[{"object_id":"x","name":"Glass Bottle","state":"new","distance_feet":20,"is":"glass, AC 13"},{"name":"Lamp","state":"gone"}]}`); !reflect.DeepEqual(got, want) {
		t.Errorf("placed: %+v", got)
	}
	if got := call(`{"objects":[]}`); len(got) != 0 {
		t.Errorf("nothing placed: %+v", got)
	}
}

// What the storyteller ends is a spell, a curse on the character or a body that would
// have risen, and the history says which.
func TestEndedMagicEvents(t *testing.T) {
	for result, want := range map[string][2]string{
		`{"name":"Unseen Servant","reason":"The story broke it"}`:         {"Spell ended", "Unseen Servant"},
		`{"name":"Rotting Fist","curse":true,"reason":"The abbess"}`:      {"Curse ended", "Rotting Fist"},
		`{"name":"Life Drain","body":"Wat","reason":"The pyre takes it"}`: {"Body destroyed", "Wat"},
	} {
		events := engineResolutionEventsToAPI([]engine.AppliedToolCall{{Tool: domain.EndMagicTool, Result: json.RawMessage(result)}})
		if len(events) != 1 || events[0].Label != want[0] || events[0].Outcome != want[1] || events[0].Details["reason"] == "" {
			t.Errorf("%s: %+v", result, events)
		}
	}
}
