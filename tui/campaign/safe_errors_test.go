package campaign

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestCreationScreensHideServerDetail(t *testing.T) {
	err := errors.New(`llm call: Post "http://u:hunter2@models.internal:11434/api/chat": connection refused`)
	for _, tc := range []struct {
		name string
		view func() string
		want string
		// logs is false for a screen whose parent logs the error.
		logs bool
	}{
		{"campaign interview", func() string {
			m := NewInterviewModel(context.Background(), nil)
			m.SetSize(200, 30)
			next, _ := m.Update(interviewResponseMsg{err: err})
			return next.View()
		}, "The game master could not reply. Type your message again and press Enter to retry.", true},
		{"character interview", func() string {
			m := NewCharInterviewModel(context.Background(), nil, nil)
			m.SetSize(200, 30)
			next, _ := m.Update(charInterviewResponseMsg{err: err})
			return next.View()
		}, "The game master could not reply. Type your message again and press Enter to retry.", true},
		{"world build", func() string {
			var m tea.Model = WorldBuildModel{width: 200, height: 30}
			next, _ := m.Update(worldDoneMsg{err: err})
			return next.View()
		}, "World building failed.", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var logs bytes.Buffer
			previous := slog.Default()
			slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
			t.Cleanup(func() { slog.SetDefault(previous) })

			screen := tc.view()
			for _, part := range []string{"hunter2", "models.internal", "connection refused"} {
				if strings.Contains(screen, part) {
					t.Errorf("the screen shows %q:\n%s", part, screen)
				}
			}
			if !strings.Contains(screen, tc.want) {
				t.Errorf("want %q in:\n%s", tc.want, screen)
			}
			if !tc.logs {
				return
			}
			if got := logs.String(); !strings.Contains(got, "connection refused") || strings.Contains(got, "hunter2") {
				t.Errorf("want the cause in the log without the password:\n%s", got)
			}
		})
	}
}
