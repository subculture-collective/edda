package tui

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/tui/narrative"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"
)

type blessMock struct {
	tacticalMock
	targets  []game.ActionTarget
	previews int
}

func (m *blessMock) PreviewBless(context.Context, uuid.UUID) (*game.ActionPreview, error) {
	m.previews++
	return &game.ActionPreview{Available: true, ExpectedRevision: "bless", Intent: game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.BlessSpell, SlotLevel: 1}, Targets: m.targets, Options: []string{"Bless; one level 1 slot."}}, nil
}

func TestTUIBlessSelectCancelConfirmAndRetry(t *testing.T) {
	m := &blessMock{}
	for _, label := range []string{"Mira (self)", "Bram", "Guard", "Iona"} {
		m.targets = append(m.targets, game.ActionTarget{ID: uuid.New(), Label: label})
	}
	m.fail = true
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 200, Height: 60})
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
	send("/confirm-bless")
	send("/bless")
	shows("3. Guard")
	for _, bad := range []string{"/bless 1 2 3 4", "/bless 1 1", "/bless 0", "/bless 9", "/bless mira"} {
		send(bad)
		if a.blessRequest != nil {
			t.Fatalf("%q prepared a cast", bad)
		}
	}
	send("/bless 1 3")
	shows("Recipients: Mira (self), Guard.")
	send("/cancel-bless")
	if a.blessRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel committed")
	}
	send("/bless 1 2 3")
	send("/confirm-bless")
	if a.blessRequest == nil || len(m.requests) != 1 {
		t.Fatal("uncertain request lost")
	}
	want := []uuid.UUID{m.targets[0].ID, m.targets[1].ID, m.targets[2].ID}
	if !reflect.DeepEqual(m.requests[0].TargetIDs, want) || m.requests[0].TargetID != uuid.Nil {
		t.Fatalf("recipients: %+v", m.requests[0])
	}
	m.fail = false
	send("/confirm-bless")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.blessRequest != nil {
		t.Fatal("retry identity changed")
	}
}
