package tui

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/tui/narrative"
)

// featureMock offers one action of each shape: none, a required creature, one
// that is optional, several, a shared pool, and another option.
type featureMock struct {
	packMock
	wolf, bram, far uuid.UUID
	alone           bool
	gearErr         error
}

var featureActions = []srd521.ClassAction{
	{Kind: combat.EncounterRage, Label: "Rage"},
	{Kind: combat.EncounterWildShape, EntryID: "blade", Label: "Sacred Weapon"},
	{Kind: combat.EncounterLayOnHands, EntryID: "5", Label: "Lay On Hands"},
	{Kind: combat.EncounterDash, Label: "Step of the Wind"},
	{Kind: combat.EncounterPresence, Label: "Intimidating Presence"},
	{Kind: combat.EncounterChannelDivinity, EntryID: srd521.ChannelPreserve, Label: "Preserve Life"},
}

func (m *featureMock) ClassActions(context.Context, uuid.UUID) ([]srd521.ClassAction, error) {
	return featureActions, nil
}

func (m *featureMock) GearActions(context.Context, uuid.UUID) ([]srd521.ClassAction, error) {
	return featureActions[2:3], m.gearErr
}

func (m *featureMock) PreviewFight(_ context.Context, _ uuid.UUID, intent game.ActionIntent) (*game.ActionPreview, error) {
	p := &game.ActionPreview{Available: true, ExpectedRevision: "feature", Intent: intent, Options: []string{"It works."}}
	targets := []game.ActionTarget{{ID: m.wolf, Label: "Wolf"}, {ID: m.bram, Label: "Bram"}, {ID: m.far, Label: "Owl", UnavailableReason: "Out of reach."}}
	if m.alone {
		targets = targets[:1]
	}
	switch intent.Kind {
	case combat.EncounterWildShape:
		p.Choices = []srd521.CreationChoice{{EntryID: "blade", Label: "Its usual damage"}, {EntryID: "blade+radiant", Label: "Radiant damage"}}
	case combat.EncounterLayOnHands:
		p.Targets, p.TargetChoice = targets, game.TargetRequired
	case combat.EncounterDash:
		p.Targets, p.TargetChoice = targets, game.TargetOptional
	case combat.EncounterPresence:
		p.Targets, p.TargetChoice, p.MaxTargets = targets, game.TargetRequired, 2
	case combat.EncounterChannelDivinity:
		p.Targets, p.SharePool = targets, 15
	}
	return p, nil
}

func TestTUIFeatures(t *testing.T) {
	m := &featureMock{wolf: uuid.New(), bram: uuid.New(), far: uuid.New()}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 170, Height: 60})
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
	shows := func(wants ...string) {
		t.Helper()
		view := strings.Join(strings.Fields(a.narrativeView().View()), " ")
		for _, want := range wants {
			if !strings.Contains(view, want) {
				t.Fatalf("no %q in %s", want, view)
			}
		}
	}

	send("/feature")
	shows("1. Rage", "6. Preserve Life")
	if a.records.pack != nil || len(m.requests) > 0 {
		t.Fatal("the list prepared something")
	}

	life := srd521.ChannelPreserve
	for _, tc := range []struct {
		command string
		entry   string
		one     uuid.UUID
		several []uuid.UUID
	}{
		{command: "/feature 1"},
		{command: "/feature 2", entry: "blade"},
		{command: "/feature 2 option=2", entry: "blade+radiant"},
		{command: "/feature 3 2", entry: "5", one: m.bram},
		{command: "/feature 4"},
		{command: "/feature 4 2", one: m.bram},
		{command: "/feature 5 1", several: []uuid.UUID{m.wolf}},
		{command: "/feature 5 2 1", several: []uuid.UUID{m.bram, m.wolf}},
		{command: "/feature 6 1=10 2=5", entry: life + ":" + m.wolf.String() + "=10," + m.bram.String() + "=5"},
	} {
		send(tc.command)
		p := a.records.pack
		if p == nil || p.Intent.EntryID != tc.entry || p.TargetID != tc.one || !reflect.DeepEqual(p.TargetIDs, tc.several) {
			t.Fatalf("%s: %+v", tc.command, p)
		}
		send("/cancel-feature")
		if a.records.pack != nil || len(m.requests) > 0 {
			t.Fatalf("%s: not cancelled", tc.command)
		}
	}
	send("/feature 4")
	shows("You can name up to 1 of these: 1. Wolf; 2. Bram; 3. Owl, not possible: Out of reach.")
	send("/cancel-feature")

	// What an action still needs is asked for, and nothing is held meanwhile.
	for command, want := range map[string]string{
		"/feature 3":          "Name up to 1 of these: 1. Wolf",
		"/feature 3 3":        "Owl: Out of reach.",
		"/feature 3 9":        "Name up to 1 of these",
		"/feature 3 1 2":      "Name up to 1 of these",
		"/feature 5 1 2 3":    "Name up to 2 of these",
		"/feature 6":          "Share up to 15 Hit Points among: 1. Wolf",
		"/feature 6 9=5":      "Run /feature 6 1=POINTS 2=POINTS.",
		"/feature 2 option=9": "That number isn't offered.",
		"/feature 1 1=5":      "That number isn't offered.",
		"/feature 6 1=5 2":    "Use /feature to list",
		"/feature rage":       "Use /feature to list",
		"/feature 7":          "Run /feature NUMBER to prepare one.",
	} {
		send(command)
		shows(want)
		if a.records.pack != nil {
			t.Fatalf("%s was held", command)
		}
	}

	// With one creature to choose, it needs no number; a failed delivery is
	// retried with the same request.
	m.alone, m.fail = true, true
	send("/feature 3")
	shows("Lay On Hands (Wolf): It works.")
	send("/confirm-feature")
	m.fail = false
	send("/confirm-feature")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || m.requests[0].TargetID != m.wolf || a.records.pack != nil {
		t.Fatalf("retry: %+v", m.requests)
	}
}

// /gear is the same list of what a character can do with its gear.
func TestTUIGear(t *testing.T) {
	m := &featureMock{wolf: uuid.New(), bram: uuid.New(), far: uuid.New()}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 170, Height: 60})
	a = model.(App)
	send := func(input, want string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
		if view := strings.Join(strings.Fields(a.narrativeView().View()), " "); !strings.Contains(view, want) {
			t.Fatalf("%s: no %q in %s", input, want, view)
		}
	}
	send("/gear", "What you can do with your gear:")
	send("/gear", "1. Lay On Hands")
	send("/gear all", "Use /gear to list what you can do with your gear")
	send("/gear 1", "Run /gear 1 1")
	send("/gear 1 2", "/confirm-gear or /cancel-gear")
	if p := a.records.pack; p == nil || p.TargetID != m.bram || p.Intent.EntryID != "5" {
		t.Fatalf("prepared: %+v", p)
	}
	send("/cancel-gear", "Action prompt dismissed.")
	m.gearErr = errors.New("away")
	send("/gear", "Could not read your gear.")
}
