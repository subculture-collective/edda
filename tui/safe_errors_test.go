package tui

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/llm"
	"git.subcult.tv/subculture-collective/edda/internal/world"
	"git.subcult.tv/subculture-collective/edda/tui/campaign"
)

// leakingError is a server failure that names the database, its credentials and
// a table.
func leakingError() error {
	return fmt.Errorf("gather state: %w", errors.New(
		`failed to connect to postgres://u:hunter2@h/db: ERROR: relation "player_characters" does not exist (SQLSTATE 42P01)`))
}

// leakedParts are the parts of leakingError that must stay off the screen.
var leakedParts = []string{"postgres://", "hunter2", "@h/db", "player_characters", "SQLSTATE", "gather state"}

func assertNoLeak(t *testing.T, screen string) {
	t.Helper()
	for _, part := range leakedParts {
		if strings.Contains(screen, part) {
			t.Errorf("the screen shows %q:\n%s", part, screen)
		}
	}
}

// captureLogs collects what is logged, without the redaction the application's
// log handler adds, so a test sees what each caller passes.
func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return &logs
}

// assertLoggedRedacted checks that the log keeps the cause of leakingError
// without its password.
func assertLoggedRedacted(t *testing.T, logs string) {
	t.Helper()
	if !strings.Contains(logs, "level=ERROR") || !strings.Contains(logs, "SQLSTATE 42P01") {
		t.Errorf("the log does not hold the cause:\n%s", logs)
	}
	if strings.Contains(logs, "hunter2") {
		t.Errorf("the log holds the password:\n%s", logs)
	}
}

// narrativeAfterTurnError is the narrative view after a turn fails with err.
func narrativeAfterTurnError(t *testing.T, err error) string {
	t.Helper()
	mock := &mockGameEngine{processTurnFn: func(context.Context, uuid.UUID, string) (*engine.TurnResult, error) {
		return nil, err
	}}
	// Wide enough that no checked text is split over two lines.
	app := resize(t, testAppWithEngine(mock), 400, 30)
	app.turnBusy = true
	model, _ := app.Update(app.processTurn("look around")())
	return model.(App).View()
}

func TestTurnErrorHidesServerDetail(t *testing.T) {
	logs := captureLogs(t)
	view := narrativeAfterTurnError(t, leakingError())
	assertNoLeak(t, view)
	if want := "Error: the turn failed. The Logs tab says why."; !strings.Contains(view, want) {
		t.Errorf("want %q in:\n%s", want, view)
	}
	assertLoggedRedacted(t, logs.String())
}

// Errors written for the player keep their text, without what wraps them.
func TestTurnErrorShowsPlayerFacingReasons(t *testing.T) {
	wrap := func(err error) error {
		return fmt.Errorf("pipeline: %w: %w", err, leakingError())
	}
	provider := &llm.ErrConnection{URL: "http://models.internal:11434/api/chat", Err: errors.New("refused")}
	for _, tc := range []struct {
		name string
		err  error
		want string
	}{
		{"turn in progress", wrap(engine.ErrTurnInProgress), engine.ErrTurnInProgress.Error()},
		{"stale action", wrap(engine.ErrActionRefresh), engine.ErrActionRefresh.Error()},
		{"action id conflict", wrap(engine.ErrActionIDConflict), engine.ErrActionIDConflict.Error()},
		{"legacy rules only", wrap(domain.ErrLegacyRulesMutation), domain.ErrLegacyRulesMutation.Error()},
		{"character cannot act", wrap(engine.PlayerCannotActError{Reason: "Your character is Unconscious and cannot act."}),
			"Your character is Unconscious and cannot act."},
		{"recovery without an action id", wrap(engine.ErrTurnRecoveryRequired), engine.ErrTurnRecoveryRequired.Error()},
		{"empty model reply", fmt.Errorf("%w: %v", engine.ErrEmptyTurnResponse, provider), engine.ErrEmptyTurnResponse.Error()},
		{"unbacked claims", fmt.Errorf("%w: repair call failed: %v", engine.ErrUnresolvedDurableClaims, provider), engine.ErrUnresolvedDurableClaims.Error()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			view := narrativeAfterTurnError(t, tc.err)
			assertNoLeak(t, view)
			if strings.Contains(view, "models.internal") {
				t.Errorf("the screen shows the model endpoint:\n%s", view)
			}
			if !strings.Contains(view, "Error: "+tc.want) {
				t.Errorf("want %q in:\n%s", tc.want, view)
			}
		})
	}
}

func TestLauncherErrorsHideServerDetail(t *testing.T) {
	err := leakingError()
	saved := makeTestCampaign(1, "Saved")
	for _, tc := range []struct {
		name string
		msg  tea.Msg
		want string
	}{
		{"bootstrap", bootstrapDoneMsg{err: err}, "Bootstrap failed."},
		{"campaign name", campaignNamedMsg{err: err}, "Generate campaign name failed."},
		{"proposals", proposalsGeneratedMsg{err: err}, "Generate proposals failed."},
		{"world build", campaign.WorldErrorMsg{Err: err}, "World building failed."},
		{"load campaign", campaignLoadedMsg{c: saved, err: err}, "Load campaign failed."},
		{"rename character", characterRenameDoneMsg{c: saved, err: err}, "Rename character failed."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			logs := captureLogs(t)
			var model tea.Model = bootstrapToSelecting(t, newTestLauncher())
			model, _ = model.Update(tea.WindowSizeMsg{Width: 400, Height: 40})
			model, _ = model.Update(tc.msg)
			l := model.(Launcher)
			// Some errors show on a banner, and proposals in their own view.
			// A reload shows its banner once the campaign list is back.
			screen := l.errMsg + "\n" + l.View()
			assertNoLeak(t, screen)
			if want := tc.want + " The log (.logs/edda.jsonl) says why."; !strings.Contains(screen, want) {
				t.Errorf("want %q in:\n%s", want, screen)
			}
			assertLoggedRedacted(t, logs.String())
		})
	}
}

func TestLauncherRenameShowsPlayerFacingReasons(t *testing.T) {
	for name, known := range map[string]error{
		"blank name":        domain.ErrCharacterNameRequired,
		"missing character": world.ErrCharacterNotFound,
	} {
		t.Run(name, func(t *testing.T) {
			model, _ := newTestLauncher().Update(characterRenameDoneMsg{
				c: makeTestCampaign(1, "Saved"), err: fmt.Errorf("rename character: %w: %w", known, leakingError()),
			})
			got := model.(Launcher).errMsg
			assertNoLeak(t, got)
			if want := "Rename character failed: " + known.Error(); got != want {
				t.Errorf("banner = %q, want %q", got, want)
			}
		})
	}
}
