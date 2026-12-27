package tui

import (
	"context"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/tui/narrative"
)

// answerMock holds a choice that waits, or none.
type answerMock struct {
	packMock
	waiting *game.WaitingChoice
}

func (m *answerMock) WaitingChoice(context.Context, uuid.UUID) (*game.WaitingChoice, error) {
	return m.waiting, nil
}

func (m *answerMock) PreviewFight(_ context.Context, _ uuid.UUID, intent game.ActionIntent) (*game.ActionPreview, error) {
	return &game.ActionPreview{Available: true, ExpectedRevision: "answer", Intent: intent, Options: []string{"Previewed " + intent.EntryID + "."}}, nil
}

func (m *answerMock) PlayerRecords(context.Context, uuid.UUID) (*game.PlayerRecords, error) {
	return &game.PlayerRecords{Character: &game.CharacterRecord{Waiting: m.waiting}}, nil
}

func TestTUIAnswer(t *testing.T) {
	dice := &game.WaitingChoice{Text: "Your Fire Bolt hit.", Dice: 2, Most: 2, Answers: []srd521.ClassAction{
		{Kind: combat.EncounterRollChoice, EntryID: "empowered-spell:1", Label: "Reroll the 8"},
		{Kind: combat.EncounterRollChoice, EntryID: "empowered-spell:2", Label: "Reroll the 3"},
		{Kind: combat.EncounterRollChoice, EntryID: srd521.EmpoweredAccept, Label: "Keep the damage"},
	}}
	m := &answerMock{waiting: dice}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 170, Height: 60})
	a = model.(App)
	run := func(cmd tea.Cmd) {
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	send := func(input string) {
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		run(cmd)
	}
	view := func() string {
		return strings.Join(strings.Fields(strings.ReplaceAll(a.narrativeView().View(), "│", " ")), " ")
	}

	// Reading the records tells the player once.
	const list = "Your Fire Bolt hit. 1. Reroll the 8 2. Reroll the 3 3. Keep the damage Run /answer NUMBER to choose."
	run(a.readRecords())
	run(a.readRecords())
	if n := strings.Count(view(), list); n != 1 {
		t.Fatalf("told %d times: %s", n, view())
	}
	send("/answer")
	if n := strings.Count(view(), list); n != 2 || a.records.pack != nil {
		t.Fatalf("asked again: %s", view())
	}

	for command, entry := range map[string]string{"/answer 3": srd521.EmpoweredAccept, "/answer 2 1": "empowered-spell:1,2"} {
		send(command)
		if p := a.records.pack; p == nil || p.Intent.Kind != combat.EncounterRollChoice || p.Intent.EntryID != entry || !strings.Contains(view(), "Previewed "+entry+". /confirm-answer or /cancel-answer") {
			t.Fatalf("%s: %+v %s", command, p, view())
		}
		send("/cancel-answer")
	}
	for command, want := range map[string]string{"/answer 4": "That number isn't offered.", "/answer 1 3": "That number isn't offered.", "/answer yes": "Use /answer to see what waits"} {
		if send(command); a.records.pack != nil || !strings.Contains(view(), want) {
			t.Fatalf("%s: %s", command, view())
		}
	}
	send("/answer 1")
	send("/confirm-answer")
	if len(m.requests) != 1 || m.requests[0].Intent.EntryID != "empowered-spell:1" || a.records.pack != nil {
		t.Fatalf("confirmed: %+v", m.requests)
	}

	// Once nothing waits, the same choice later is news again.
	m.waiting = nil
	run(a.readRecords())
	send("/answer")
	if !strings.Contains(view(), "Nothing waits for your choice.") {
		t.Fatal(view())
	}
	m.waiting = dice
	run(a.readRecords())
	if n := strings.Count(view(), list); n != 3 {
		t.Fatalf("told %d times: %s", n, view())
	}
}
