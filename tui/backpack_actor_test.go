package tui

import (
	"context"
	"errors"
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

type namedBackpackMock struct {
	mountMock
	actor, second uuid.UUID
	names         []string
	change        func(*game.ActionPreview)
	previewErr    error
	omitPreview   bool
}

func (m *namedBackpackMock) FindActor(_ context.Context, _ uuid.UUID, selector string) (engine.Actor, error) {
	m.names = append(m.names, selector)
	switch selector {
	case m.actor.String():
		return engine.Actor{ID: m.actor, Name: "Mira"}, nil
	case m.second.String():
		return engine.Actor{ID: m.second, Name: "Iona"}, nil
	default:
		// A UUID-shaped character name must not select a different actor.
		return engine.Actor{ID: m.second, Name: selector}, nil
	}
}

func (m *namedBackpackMock) PreviewTransportAction(ctx context.Context, campaign uuid.UUID, intent game.ActionIntent) (*game.ActionPreview, error) {
	actor, named := engine.ActorFromContext(ctx)
	if !named || actor != intent.ActorID {
		return nil, engine.ErrActionRefresh
	}
	if m.previewErr != nil || m.omitPreview {
		return nil, m.previewErr
	}
	p, err := m.mountMock.PreviewTransportAction(ctx, campaign, intent)
	if m.change != nil {
		m.change(p)
	}
	return p, err
}

func TestTUINamedBackpackPreservesExactOwnerAndPendingRetry(t *testing.T) {
	bag, item, other := uuid.New(), uuid.MustParse("abc088d4-31f2-4652-b187-39e2befc4bc7"), uuid.New()
	m := &namedBackpackMock{actor: uuid.New(), second: uuid.New()}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	out, _ := a.Update(tea.WindowSizeMsg{Width: 400, Height: 80})
	a = out.(App)
	send := func(input string) {
		t.Helper()
		out, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = out.(App)
		for cmd != nil {
			out, cmd = a.Update(cmd())
			a = out.(App)
		}
	}
	cmd := func(actor uuid.UUID) string {
		return "/as " + actor.String() + " /backpack " + bag.String() + " " + item.String() + " " + other.String()
	}
	send("/as Iona /backpack " + bag.String())
	if len(m.names) != 0 {
		t.Fatal("named or noncanonical selector triggered lookup")
	}
	send(cmd(uuid.New()))
	send("/as " + m.actor.String() + " /backpack not-a-bag")
	send("/as " + m.actor.String() + " /backpack " + bag.String() + " " + strings.ToUpper(item.String()))
	if len(m.loads) != 0 || a.loadRequest != nil {
		t.Fatal("wrong actor or malformed item reached preview")
	}
	for _, change := range []func(*game.ActionPreview){
		func(p *game.ActionPreview) { p.Intent.ActorID = m.second },
		func(p *game.ActionPreview) { p.Intent.EntryID = uuid.NewString() },
		func(p *game.ActionPreview) { p.Intent.Load = &game.LoadSelection{Items: []uuid.UUID{item}} },
		func(p *game.ActionPreview) { p.Intent.Kind = srd521.AnimalLoad },
		func(p *game.ActionPreview) { p.ExpectedRevision = "" },
	} {
		m.change = change
		send(cmd(m.actor))
		if a.loadRequest != nil {
			t.Fatal("mismatched preview became pending")
		}
	}
	m.change = nil
	m.refusal = "private native refusal"
	m.change = func(p *game.ActionPreview) {
		p.Options = []string{"private native option"}
	}
	send(cmd(m.actor))
	view := a.narrativeView().View()
	if a.loadRequest != nil || !strings.Contains(view, "The exact selection for that container is unavailable.") ||
		strings.Contains(view, m.refusal) || strings.Contains(view, "private native option") {
		t.Fatal("named route exposed an unavailable preview before proving ownership")
	}
	m.refusal = ""
	m.change = nil
	m.previewErr = errors.New("private native error")
	send(cmd(m.actor))
	if a.loadRequest != nil || strings.Contains(a.narrativeView().View(), m.previewErr.Error()) {
		t.Fatal("native error created a pending request or leaked")
	}
	m.previewErr = nil
	m.omitPreview = true
	send(cmd(m.actor))
	if a.loadRequest != nil {
		t.Fatal("missing native response created a pending request")
	}
	m.omitPreview = false
	send(cmd(m.actor))
	if a.loadRequest == nil || a.loadRequest.Intent.ActorID != m.actor || a.loadRequest.Intent.EntryID != bag.String() ||
		!reflect.DeepEqual(a.loadRequest.Intent.Load.Items, []uuid.UUID{item, other}) {
		t.Fatalf("wrong exact choice %+v", a.loadRequest)
	}
	want := *a.loadRequest
	before := len(m.loads)
	send(cmd(m.second))
	send("/as " + m.second.String() + " /confirm-load")
	if len(m.loads) != before || !reflect.DeepEqual(*a.loadRequest, want) || len(m.requests) != 0 {
		t.Fatal("other actor replaced or confirmed pending request")
	}
	m.fail = true
	send("/confirm-load")
	m.fail = false
	send("/confirm-load")
	if a.loadRequest != nil || !reflect.DeepEqual(m.requests, []engine.PreparedAction{want, want}) {
		t.Fatal("retry didn't preserve exact actor, operands and ID")
	}
	send("/as " + m.actor.String() + " /backpack " + bag.String())
	if a.loadRequest == nil || len(a.loadRequest.Intent.Load.Items) != 0 {
		t.Fatal("exact empty selection could not be prepared")
	}
	send("/cancel-load")
	if a.loadRequest != nil || len(m.requests) != 2 {
		t.Fatal("cancel mutated state")
	}
}
