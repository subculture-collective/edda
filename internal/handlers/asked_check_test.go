package handlers

import (
	"encoding/json"
	"reflect"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/pkg/api"
)

func TestAskedCheckNeverShowsTheDC(t *testing.T) {
	for _, tc := range []struct {
		tool, result, outcome string
		details               map[string]any
	}{
		{"request_check", `{"kind":"ability-check","ability":"dexterity","skill":"stealth","dc":17,"reason":"Slip past"}`, "waiting", map[string]any{"reason": "Slip past"}},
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
	asked := game.AskedCheck{Kind: "saving-throw", Ability: "wisdom", DC: 13, Reason: "Resist"}
	if got := askedCheckToAPI(&asked); got.Status != api.AskedCheckWaiting || got.Total != nil || got.Label != "Wisdom saving throw" {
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
