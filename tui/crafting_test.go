package tui

import (
	"context"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/tui/narrative"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"
)

type craftMock struct {
	tacticalMock
	state   *srd521.SheetCrafting
	refusal string
	intents []game.ActionIntent
}

func (m *craftMock) CraftState(context.Context, uuid.UUID) (*srd521.SheetCrafting, error) {
	return m.state, nil
}

func (m *craftMock) PreviewCraftAction(_ context.Context, _ uuid.UUID, intent game.ActionIntent) (*game.ActionPreview, error) {
	m.intents = append(m.intents, intent)
	return &game.ActionPreview{Available: m.refusal == "", Reason: m.refusal, ExpectedRevision: "craft", Intent: intent, Options: []string{"Plan for " + intent.Kind + "."}}, nil
}

func TestTUICraftingPreviewConfirmRetryAndCancel(t *testing.T) {
	helper := uuid.New()
	m := &craftMock{state: &srd521.SheetCrafting{Day: 7,
		Options: []srd521.SheetCraftOption{
			{Product: srd521.LongbowIdentity, Name: "Longbow", CostCP: 2500, Days: 5, Assistants: true},
			{Product: srd521.HealingPotionIdentity, Name: "Potion of Healing", Unavailable: "Unavailable: the crafter does not carry Herbalism Kit."},
		},
		Assistants: []srd521.SheetCraftAssistant{{ID: helper.String(), Name: "Bren"}},
		Projects: []srd521.SheetCraftProject{
			{ID: "done", Name: "Longbow", Completed: true},
			{ID: "open", Name: "Plate Armor", Participants: []string{"Mira"}, StartedDay: 3, Workdays: []int{3, 4}},
		},
		Rulings: []srd521.SheetCraftRuling{{Product: "Longbow", Text: "appropriate raw materials are available"}},
	}}
	m.fail = true
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 400, Height: 80})
	a = model.(App)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	shows := func(want string) {
		t.Helper()
		if !strings.Contains(a.narrativeView().View(), want) {
			t.Fatalf("missing %q:\n%s", want, a.narrativeView().View())
		}
	}
	send("/confirm-craft")
	send("/craft")
	for _, want := range []string{"campaign day 7", "Product 1. Longbow: 25 GP, 5 workdays. /make 1 COINS", "unavailable alone: Unavailable: the crafter does not carry Herbalism Kit.", "Helper 1. Bren", "Project 1. Plate Armor by Mira, started day 3: workdays 2 recorded, day count not disclosed. /workday 1 DAY", "GM ruling for Longbow: appropriate raw materials are available."} {
		shows(want)
	}
	for _, bad := range []string{"/craft now", "/make", "/make 0 25gp", "/make longbow 25gp", "/make 1 25", "/make 1 25gp with", "/make 1 25gp with 0", "/workday", "/workday 0", "/workday 1 0", "/workday 1 7 8"} {
		send(bad)
		if a.craftRequest != nil || len(m.intents) != 0 {
			t.Fatalf("%q prepared an action", bad)
		}
	}
	for input, want := range map[string]string{"/make 3 25gp": "No such product", "/make 1 25gp with 2": "No such assistant", "/workday 2": "No such open project"} {
		send(input)
		shows(want)
	}

	// An unavailable preview shows the server's reason and holds no request.
	m.refusal = "The GM has not recorded that appropriate raw materials are available."
	send("/make 1 25gp")
	shows("Unavailable: The GM has not recorded")
	if a.craftRequest != nil {
		t.Fatal("unavailable preview held a request")
	}
	m.refusal = ""
	send("/make 1 25gp with 1")
	shows("/confirm-craft to commit")
	start := m.intents[len(m.intents)-1]
	if start.Kind != srd521.CraftStart || start.EntryID != srd521.LongbowIdentity || start.Coins.Paid != (srd521.Coins{GP: 25}) || len(start.Craft.Assistants) != 1 || start.Craft.Assistants[0] != helper {
		t.Fatalf("start intent: %+v", start)
	}
	send("/workday 1")
	shows("cancel the pending crafting action first")
	// A lost confirmation keeps the same action ID for the retry.
	id := a.craftRequest.ActionID
	send("/confirm-craft")
	shows("Delivery uncertain")
	if a.craftRequest == nil || a.craftRequest.ActionID != id {
		t.Fatal("retry lost its action ID")
	}
	m.fail = false
	send("/confirm-craft")
	if a.craftRequest != nil {
		t.Fatal("confirmed request kept")
	}
	// The day defaults to the clock's current day; a workday is 8 hours.
	for input, day := range map[string]int{"/workday 1": 7, "/workday 1 5": 5} {
		send(input)
		work := m.intents[len(m.intents)-1]
		if work.Kind != srd521.CraftWorkday || work.EntryID != "open" || work.Craft.Day != day || work.Craft.Hours != 8 {
			t.Fatalf("%s: %+v", input, work.Craft)
		}
		send("/cancel-craft")
		if a.craftRequest != nil {
			t.Fatal("cancel kept the request")
		}
	}
	m.state = nil
	send("/craft")
	shows("Nothing about crafting applies")
}

func TestTUIMagicCraftingTender(t *testing.T) {
	state := &srd521.SheetCrafting{Options: []srd521.SheetCraftOption{{Product: srd521.PlusOnePlateIdentity, Name: "Armor, +1 (Plate Armor)", CostCP: 350000, Days: 50, Assistants: true}}}
	for _, tc := range []struct {
		command string
		pp      int64
	}{{"/make 1 350pp", 350}, {"/make 1 200pp", 200}} {
		c, err := parseCraftCommand(strings.Fields(tc.command))
		if err != nil {
			t.Fatal(err)
		}
		intent, err := c.resolve(state)
		if err != nil || intent.EntryID != srd521.PlusOnePlateIdentity || intent.Coins.Paid.PP != tc.pp {
			t.Fatalf("%s: %+v %v", tc.command, intent, err)
		}
	}
}
