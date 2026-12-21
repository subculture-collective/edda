package tui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/tui/narrative"
)

// actorMock records the character each preview was asked to act as; uuid.Nil
// means the current one.
type actorMock struct {
	mockGameEngine
	iona   uuid.UUID
	err    error
	names  []string
	actors []uuid.UUID
}

func (m *actorMock) FindActor(_ context.Context, _ uuid.UUID, name string) (engine.Actor, error) {
	m.names = append(m.names, name)
	return engine.Actor{ID: m.iona, Name: "Iona Stone"}, m.err
}

func (m *actorMock) preview(ctx context.Context) (*game.ActionPreview, error) {
	id, _ := engine.ActorFromContext(ctx)
	m.actors = append(m.actors, id)
	return &game.ActionPreview{Reason: "Not now."}, nil
}

// PreviewFall stands for the commands handled in their own files and
// PreviewActionSurge for the ones handled in app.go.
func (m *actorMock) PreviewFall(ctx context.Context, _ uuid.UUID, _ string) (*game.ActionPreview, error) {
	return m.preview(ctx)
}

func (m *actorMock) PreviewActionSurge(ctx context.Context, _ uuid.UUID) (*game.ActionPreview, error) {
	return m.preview(ctx)
}

func (m *actorMock) ConfirmAction(context.Context, uuid.UUID, engine.PreparedAction) (*engine.TurnResult, error) {
	return &engine.TurnResult{}, nil
}

// actorApp returns a sender that runs one input and every command it leads to.
func actorApp(t *testing.T, m engine.GameEngine) (app *App, send func(string)) {
	t.Helper()
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 200, Height: 80})
	a = model.(App)
	return &a, func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		for range 2 { // finding the character, then the command itself
			if cmd == nil {
				return
			}
			model, cmd = a.Update(cmd())
			a = model.(App)
		}
	}
}

func TestParseActorCommand(t *testing.T) {
	for input, want := range map[string][2]string{
		"Mira /fall":                  {"Mira", "/fall"},
		"  Iona   Stone /light red 2": {"Iona Stone", "/light red 2"},
		"AC/DC /pay 2gp change 1sp":   {"AC/DC", "/pay 2gp change 1sp"},
		"Iona Stone":                  {"Iona Stone", ""},
		"/fall":                       {"", "/fall"},
		"":                            {"", ""},
	} {
		name, command := parseActorCommand(strings.Fields(input))
		if name != want[0] || command != want[1] {
			t.Errorf("parseActorCommand(%q) = %q, %q; want %q, %q", input, name, command, want[0], want[1])
		}
	}
}

func TestTUIActsAsTheNamedCharacterForOneCommand(t *testing.T) {
	m := &actorMock{iona: uuid.New()}
	app, send := actorApp(t, m)

	send("/fall")
	send("/as Iona Stone /fall")
	send("/as Iona Stone /action-surge")
	send("/fall")
	send("/action-surge")

	want := []uuid.UUID{uuid.Nil, m.iona, m.iona, uuid.Nil, uuid.Nil}
	if !slices.Equal(m.actors, want) {
		t.Fatalf("actors = %v, want %v", m.actors, want)
	}
	if !slices.Equal(m.names, []string{"Iona Stone", "Iona Stone"}) {
		t.Errorf("looked up %q", m.names)
	}
	if view := strings.Join(strings.Fields(app.narrativeView().View()), " "); !strings.Contains(view, "Acting as Iona Stone for this command only. Start a follow-up preview with /as Iona Stone too.") {
		t.Errorf("no acting notice:\n%s", view)
	}
	if app.turnBusy || len(m.inputs) != 0 {
		t.Errorf("busy = %v, turns = %q", app.turnBusy, m.inputs)
	}
}

func TestTUIAsRefusals(t *testing.T) {
	m := &actorMock{iona: uuid.New()}
	app, send := actorApp(t, m)
	shows := func(want string) {
		t.Helper()
		if view := strings.Join(strings.Fields(app.narrativeView().View()), " "); !strings.Contains(view, want) {
			t.Fatalf("missing %q:\n%s", want, view)
		}
	}
	// None of these may look up a character, act or reach the model.
	for _, input := range []string{
		"/as Iona I open the door /now",
		"/as Iona /confirm-fall",
		"/as Iona /cancel-fall",
		"/as Iona /action-surge now",
		"/as Iona /faith a b",
		"/as /fall",
	} {
		send(input)
	}
	if len(m.names) != 0 || len(m.actors) != 0 || len(m.inputs) != 0 || app.turnBusy {
		t.Fatalf("names = %q, actors = %v, turns = %q, busy = %v", m.names, m.actors, m.inputs, app.turnBusy)
	}
	shows("take no /as.")

	// Without a command the engine is asked for the list of characters.
	m.err = engine.ActorError{Reason: "Name one of your characters. Characters: Mira (current)."}
	send("/as Iona")
	shows("Characters: Mira (current).")

	m.err = engine.ActorError{Reason: "No active character of yours has that name."}
	send("/as Nobody /fall")
	shows("No active character of yours has that name.")

	m.err = errors.New("dial tcp db.internal:5432: refused")
	send("/as Iona /fall")
	shows("Choosing a character is unavailable.")
	if strings.Contains(app.narrativeView().View(), "db.internal") {
		t.Error("showed a database error")
	}
	if !slices.Equal(m.names, []string{"", "Nobody", "Iona"}) || len(m.actors) != 0 || app.turnBusy {
		t.Fatalf("names = %q, actors = %v, busy = %v", m.names, m.actors, app.turnBusy)
	}
}

// Every command /as accepts must be handled by the TUI: one that is not would
// reach the model as a free-text turn.
func TestTUIAsCommandsNeverBecomeTurns(t *testing.T) {
	for command := range actorCommands {
		m := &actorMock{iona: uuid.New()}
		app, send := actorApp(t, struct {
			engine.GameEngine
			actorEngine
		}{m, m})
		selector := "Iona"
		if command == "/purchased-healers-kit" || command == "/drink-greater-potion" || command == "/backpack" || command == "/pact-blade" {
			send("/as Iona " + command)
			if len(m.names) != 0 || len(m.inputs) != 0 || app.turnBusy {
				t.Fatalf("%s accepted a name or started a turn", command)
			}
			selector = m.iona.String()
		}
		if command == "/berry-eat" {
			send("/as Iona " + command)
			if len(m.names) != 0 || len(m.inputs) != 0 || app.turnBusy {
				t.Fatal("Goodberry accepted a name or started a turn")
			}
			selector = m.iona.String()
		}
		send("/as " + selector + " " + command)
		// A turn would leave the app waiting for the model.
		if len(m.names) != 1 || app.turnBusy {
			t.Errorf("%s: names = %q, waiting for a turn = %v", command, m.names, app.turnBusy)
		}
	}
}
