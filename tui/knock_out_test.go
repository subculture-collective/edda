package tui

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/tui/narrative"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"
)

type firstAidMock struct {
	packMock
	named, wolf, far uuid.UUID
	refusal          string
}

func (m *firstAidMock) FindActor(context.Context, uuid.UUID, string) (engine.Actor, error) {
	return engine.Actor{ID: m.named, Name: "Mira"}, nil
}

func (m *firstAidMock) PreviewFirstAid(ctx context.Context, _ uuid.UUID) (*game.ActionPreview, error) {
	actor, _ := engine.ActorFromContext(ctx)
	p := &game.ActionPreview{ExpectedRevision: "first-aid", Intent: game.ActionIntent{ActorID: actor, Kind: srd521.FirstAid}, Reason: m.refusal, Available: m.refusal == ""}
	p.Targets = []game.ActionTarget{{ID: m.wolf, Label: "Wolf"}, {ID: m.far, Label: "Hound", UnavailableReason: "First aid needs you within 5 feet of the creature."}}
	p.Options = []string{"First aid: DC 10 Medicine."}
	return p, nil
}

func TestTUIKnockOutAndFirstAid(t *testing.T) {
	m := &firstAidMock{named: uuid.New(), wolf: uuid.New(), far: uuid.New()}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 400, Height: 80})
	a = model.(App)
	send := func(s string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: s})
		a = model.(App)
		for cmd != nil {
			model, cmd = a.Update(cmd())
			a = model.(App)
		}
	}
	shows := func(text string) {
		t.Helper()
		if !strings.Contains(a.narrativeView().View(), text) {
			t.Fatalf("missing %q", text)
		}
	}

	// A weapon attack names the choice in its own request.
	sword := uuid.NewString()
	send("/weapon-attack " + sword + " " + terminalAttackTarget.String() + " knock-out")
	if p := a.records.pack; p == nil || p.Intent != (game.ActionIntent{Kind: srd521.MartialAttack, EntryID: sword + "+knock-out"}) || p.TargetID != terminalAttackTarget {
		t.Fatalf("weapon knock-out: %+v", p)
	}
	send("/cancel-weapon-attack")

	send("/first-aid not-an-id")
	shows("Use /first-aid [TARGET-ID]")
	send("/first-aid")
	shows("Known first aid targets: Wolf (" + m.wolf.String() + ")")
	if strings.Contains(a.narrativeView().View(), m.far.String()) {
		t.Fatal("an unavailable creature is listed")
	}
	send("/first-aid " + m.far.String())
	shows("First aid needs you within 5 feet of the creature.")
	m.refusal = "No creature here is Unconscious from being knocked out."
	send("/first-aid " + m.wolf.String())
	shows(m.refusal)
	m.refusal = ""
	send("/first-aid " + m.wolf.String())
	send("/cancel-first-aid")
	send("/confirm-first-aid")
	if a.records.pack != nil || len(m.requests) != 0 {
		t.Fatal("cancel committed a request")
	}

	send("/as Mira /first-aid " + m.wolf.String())
	shows("/confirm-first-aid or /cancel-first-aid")
	m.fail = true
	send("/confirm-first-aid")
	shows("Delivery uncertain. Retry with /confirm-first-aid")
	m.fail = false
	send("/confirm-first-aid")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.records.pack != nil {
		t.Fatalf("retry did not preserve the request: %+v", m.requests)
	}
	if r := m.requests[0]; r.ExpectedRevision != "first-aid" || r.Intent != (game.ActionIntent{ActorID: m.named, Kind: srd521.FirstAid}) || r.TargetID != m.wolf {
		t.Fatalf("wrong operands: %+v", r)
	}
}
