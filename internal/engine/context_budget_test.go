package engine

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/config"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
)

type byokKey struct{}

// A request on an account's own provider assembles context to that account's
// budget, not the server model's.
func TestAssembleUsesTheRequestsContextTokenBudget(t *testing.T) {
	e, err := New(nil, &testProvider{}, config.LLMConfig{Provider: "ollama", Ollama: config.OllamaConfig{ContextTokenBudget: 1_000_000}},
		WithLLMProviders(EngineLLMProviders{ContextTokenBudgetFor: func(ctx context.Context) int {
			if ctx.Value(byokKey{}) != nil {
				return 2000
			}
			return 0
		}}))
	if err != nil {
		t.Fatal(err)
	}
	var logs []domain.SessionLog
	for i := range 10 {
		logs = append(logs, domain.SessionLog{ID: uuid.New(), TurnNumber: i + 1, PlayerInput: strings.Repeat("look around ", 200), LLMResponse: strings.Repeat("you see a hall ", 200)})
	}
	assemble := func(ctx context.Context) int {
		tc := &TurnContext{State: &game.GameState{Campaign: domain.Campaign{ID: uuid.New()}}, RecentLogs: logs, PlayerInput: "go on", Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
		if err := e.assembleStage()(ctx, tc); err != nil {
			t.Fatal(err)
		}
		return len(tc.Messages)
	}
	server := assemble(context.Background())
	byok := assemble(context.WithValue(context.Background(), byokKey{}, true))
	if server != 1+2*len(logs)+1 {
		t.Fatalf("server budget trimmed history: %d messages", server)
	}
	if byok >= server {
		t.Fatalf("the account's budget was not applied: %d messages, server %d", byok, server)
	}
}
