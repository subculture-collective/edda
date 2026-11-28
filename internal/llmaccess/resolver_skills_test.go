package llmaccess

import (
	"context"
	"path/filepath"
	"slices"
	"testing"

	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/llm"
)

// skillUser is a user's own provider. It reads a skill when it is offered the
// skill tools and has not read one in this request, then calls a game tool.
// Every account's call has the same ID, as some providers' IDs do.
type skillUser struct {
	requests [][]llm.Message
	offered  [][]string
}

func (p *skillUser) Complete(_ context.Context, messages []llm.Message, tools []llm.Tool) (*llm.Response, error) {
	var names []string
	for _, tool := range tools {
		names = append(names, tool.Name)
	}
	p.requests = append(p.requests, slices.Clone(messages))
	p.offered = append(p.offered, names)
	if slices.Contains(names, "load_skill") && !slices.ContainsFunc(messages, func(m llm.Message) bool { return m.Role == llm.RoleTool }) {
		return &llm.Response{ToolCalls: []llm.ToolCall{{ID: "skill_0", Name: "load_skill", Arguments: map[string]any{"name": "run-rpg-sessions"}}}}, nil
	}
	return &llm.Response{ToolCalls: []llm.ToolCall{{ID: "call_0", Name: "move_player"}}}, nil
}

func (p *skillUser) Stream(context.Context, []llm.Message, []llm.Tool) (<-chan llm.StreamChunk, error) {
	panic("skill rounds do not stream")
}

func (p *skillUser) lastRequestReplaysSkill() bool {
	return slices.ContainsFunc(p.requests[len(p.requests)-1], func(m llm.Message) bool {
		return m.ToolCallID == "skill_0"
	})
}

func TestUserProviderGetsTheServerSkillsPerAccount(t *testing.T) {
	lib, err := llm.LoadSkillLibrary(filepath.Join("..", "..", "skills"))
	if err != nil {
		t.Fatal(err)
	}
	f := newFixture(t)
	f.server.skills = map[llm.Flow]*llm.SkillLibrary{llm.FlowGMTurn: lib}
	users := map[string]*skillUser{"sk-fake-first": {}, "sk-fake-second": {}}
	f.resolver = NewResolver(NewOwners(f.owner), f.server, f.store, func(_, _ string, secret []byte) (llm.Provider, error) {
		return users[string(secret)], nil
	})
	first, second := f.other, uuid.New()
	for id, key := range map[uuid.UUID]string{first: "sk-fake-first", second: "sk-fake-second"} {
		if _, err := f.store.Save(context.Background(), id, ProviderOpenAI, "m", []byte(key), ""); err != nil {
			t.Fatal(err)
		}
	}
	complete := func(account uuid.UUID, flow llm.Flow, messages []llm.Message) {
		t.Helper()
		ctx := auth.WithUser(context.Background(), account)
		if _, err := f.resolver.Provider(flow).Complete(ctx, messages, []llm.Tool{{Name: "move_player"}}); err != nil {
			t.Fatal(err)
		}
	}
	turn := []llm.Message{{Role: llm.RoleUser, Content: "To the dock."}}
	followUp := append(slices.Clone(turn),
		llm.Message{Role: llm.RoleAssistant, ToolCalls: []llm.ToolCall{{ID: "call_0", Name: "move_player"}}},
		llm.Message{Role: llm.RoleTool, ToolCallID: "call_0", Content: `{"ok":true}`})
	one, two := users["sk-fake-first"], users["sk-fake-second"]

	// A flow whose server provider has no skills gets none.
	complete(first, llm.FlowSummary, turn)
	if got := one.offered[0]; !slices.Equal(got, []string{"move_player"}) {
		t.Fatalf("summary flow offered %v", got)
	}

	complete(first, llm.FlowGMTurn, turn)
	if got := one.offered[1]; !slices.Contains(got, "load_skill") || !slices.Contains(got, "read_skill_file") {
		t.Fatalf("GM turn offered %v, want the skill tools", got)
	}

	// Another account's call with the same ID does not get the first
	// account's skill exchange; the first account's follow-up does.
	complete(second, llm.FlowGMTurn, followUp)
	if two.lastRequestReplaysSkill() {
		t.Fatalf("an account received another account's skill exchange: %+v", two.requests)
	}
	complete(first, llm.FlowGMTurn, followUp)
	if !one.lastRequestReplaysSkill() {
		t.Fatal("the follow-up lost the account's skill exchange")
	}

	// Owners keep the server provider as the roster built it.
	complete(f.owner, llm.FlowGMTurn, turn)
	if f.server.provider.Calls() != 1 {
		t.Fatalf("owner calls = %d, want 1", f.server.provider.Calls())
	}
}
