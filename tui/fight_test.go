package tui

import (
	"context"
	"reflect"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/tui/narrative"
)

type fightMock struct {
	packMock
	target uuid.UUID
}

func (m *fightMock) PreviewFight(_ context.Context, _ uuid.UUID, kind, weapon string) (*game.ActionPreview, error) {
	if kind == combat.EncounterCloudsJaunt || kind == combat.EncounterLargeForm {
		return &game.ActionPreview{Available: true, ExpectedRevision: "fight", Intent: game.ActionIntent{Kind: kind, EntryID: weapon}}, nil
	}
	targets := []game.ActionTarget{{ID: m.target, Label: "Known rival"}, {ID: uuid.New(), Label: "Ineligible rival", UnavailableReason: "No line of sight"}}
	if kind == combat.EncounterReact {
		targets = targets[:1]
	}
	return &game.ActionPreview{Available: true, ExpectedRevision: "fight", Intent: game.ActionIntent{Kind: kind, EntryID: weapon}, Options: []string{"Next step: " + kind}, Targets: targets}, nil
}

func TestTUIFight(t *testing.T) {
	m := &fightMock{target: uuid.New()}
	m.fail = true
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 170, Height: 40})
	a = model.(App)
	send := func(input string) {
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	send("/fight")
	view := a.narrativeView().View()
	if !strings.Contains(view, "Known rival") || strings.Contains(view, "Ineligible rival") || a.records.pack != nil {
		t.Fatal(view)
	}
	send("/fight " + uuid.NewString())
	if a.records.pack != nil || !strings.Contains(a.narrativeView().View(), "That target is unavailable.") {
		t.Fatal("an unlisted target was held")
	}
	weapon := uuid.NewString()
	send("/fight " + m.target.String() + " " + weapon)
	send("/confirm-fight")
	m.fail = false
	send("/confirm-fight")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || m.requests[0].TargetID != m.target || m.requests[0].Intent.EntryID != weapon || a.records.pack != nil {
		t.Fatalf("sealed retry lost: %+v", m.requests)
	}
	for _, command := range []string{"/fight react", "/fight react " + weapon} {
		send(command)
		if p := a.records.pack; p == nil || p.Intent.Kind != combat.EncounterReact || p.TargetID != m.target || p.Intent.EntryID != strings.TrimSpace(strings.TrimPrefix(command, "/fight react")) {
			t.Fatalf("%s: %+v", command, p)
		}
		send("/cancel-fight")
	}
	send("/fight react now")
	if a.records.pack != nil {
		t.Fatal("a reaction took a malformed weapon")
	}
	send("/fight end-turn")
	send("/confirm-fight")
	if len(m.requests) != 3 || m.requests[2].Intent.Kind != combat.EncounterEndTurn || m.requests[2].TargetID != uuid.Nil {
		t.Fatalf("end turn: %+v", m.requests)
	}
	// The Goliath's traits. A boon with one creature hit names it; with more,
	// it lists them.
	for command, want := range map[string]game.ActionIntent{
		"/fight boon " + m.target.String(): {Kind: combat.EncounterGiantBoon},
		"/fight jaunt":                     {Kind: combat.EncounterCloudsJaunt},
		"/fight large-form":                {Kind: combat.EncounterLargeForm},
		"/fight large-form end":            {Kind: combat.EncounterLargeForm, EntryID: "end"},
		"/fight stones-endurance":          {Kind: combat.EncounterStonesEndurance},
		"/fight storms-thunder":            {Kind: combat.EncounterStormsThunder},
	} {
		send(command)
		p := a.records.pack
		if p == nil || p.Intent != want || (p.TargetID == m.target) != (want.Kind == combat.EncounterGiantBoon) {
			t.Fatalf("%s: %+v", command, p)
		}
		send("/cancel-fight")
	}
	for _, command := range []string{"/fight boon", "/fight boon " + uuid.NewString(), "/fight boon now", "/fight jaunt now", "/fight large-form now"} {
		if send(command); a.records.pack != nil {
			t.Fatalf("%s was held", command)
		}
	}
	if view := a.narrativeView().View(); !strings.Contains(view, "Creatures you just hit: Known rival") {
		t.Fatal(view)
	}
}
