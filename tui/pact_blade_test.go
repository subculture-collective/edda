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
	"github.com/google/uuid"
)

type pactBladeTUI struct {
	actorMock
	failKind  string
	calls     []game.ActionIntent
	confirms  []engine.PreparedAction
	resultErr error
}

func (m *pactBladeTUI) PreviewPactBlade(ctx context.Context, campaign uuid.UUID, entry string) (*game.ActionPreview, error) {
	actor, named := engine.ActorFromContext(ctx)
	if !named || actor != m.iona {
		return nil, engine.ErrActionRefresh
	}
	intent := game.ActionIntent{ActorID: actor, Kind: srd521.FeaturePactOfTheBlade, EntryID: entry}
	m.calls = append(m.calls, intent)
	p := &game.ActionPreview{Available: true, ExpectedRevision: "pact-blade-v1:test", Intent: intent, Options: []string{"Pact weapon preview."}}
	switch m.failKind {
	case "actor":
		p.Intent.ActorID = uuid.New()
	case "entry":
		p.Intent.EntryID = srd521.PactBladeEnd
	case "targets":
		p.Targets = []game.ActionTarget{{ID: uuid.New()}}
	case "revision":
		p.ExpectedRevision = ""
	case "unavailable":
		p.Available = false
		p.Reason = "private pact refusal"
		p.Options = []string{"private pact option"}
	}
	return p, nil
}

func (m *pactBladeTUI) ConfirmAction(_ context.Context, _ uuid.UUID, req engine.PreparedAction) (*engine.TurnResult, error) {
	m.confirms = append(m.confirms, req)
	if m.resultErr != nil {
		return nil, m.resultErr
	}
	return &engine.TurnResult{Narrative: "Native pact weapon result."}, nil
}

func TestTUIPactBladeExactActorAndSameRequestRecovery(t *testing.T) {
	m := &pactBladeTUI{}
	m.iona = uuid.New()
	// Compose only the underlying GameEngine from the actor mock.
	facade := &pactBladeFacade{GameEngine: &m.actorMock, impl: m}
	app, send := actorApp(t, facade)
	command := "/as " + m.iona.String() + " /pact-blade "
	send("/pact-blade dagger")
	send("/as Iona /pact-blade dagger")
	send("/as " + uuid.NewString() + " /pact-blade dagger")
	send(command + "longbow")
	send(command + "end")
	if len(m.calls) != 0 || app.records.pack != nil || len(m.inputs) != 0 {
		t.Fatal("unscoped or invalid selector prepared action")
	}
	for _, bad := range []string{"actor", "entry", "targets", "revision", "unavailable"} {
		m.failKind = bad
		send(command + "dagger")
		if app.records.pack != nil || strings.Contains(app.narrativeView().View(), "private pact") {
			t.Fatal("mismatched or unowned action rendered or armed")
		}
	}
	m.failKind = ""
	send(command + "dagger")
	if app.records.pack == nil || app.records.pack.Intent.ActorID != m.iona || app.records.pack.Intent.EntryID != "dagger" {
		t.Fatal("did not prepare exact named dagger")
	}
	keep := app.records.pack.PreparedAction
	send(command + "dismiss")
	send("/as " + m.iona.String() + " /confirm-pact-blade")
	if len(m.confirms) != 0 || !reflect.DeepEqual(keep, app.records.pack.PreparedAction) {
		t.Fatal("draft replaced or wrong confirmation accepted")
	}
	m.resultErr = errors.New("delivery unknown")
	send("/confirm-pact-blade")
	m.resultErr = nil
	send("/confirm-pact-blade")
	if app.records.pack != nil || !reflect.DeepEqual(m.confirms, []engine.PreparedAction{keep, keep}) ||
		!strings.Contains(app.narrativeView().View(), "Native pact weapon result.") {
		t.Fatal("uncertain retry changed exact request or result")
	}
	send(command + "dismiss")
	if app.records.pack == nil || app.records.pack.Intent.EntryID != srd521.PactBladeEnd {
		t.Fatal("dismiss did not use native selector")
	}
	m.resultErr = engine.ErrActionRefresh
	send("/confirm-pact-blade")
	if app.records.pack != nil || len(m.confirms) != 3 {
		t.Fatal("stale request wasn't cleared")
	}
	send("/confirm-pact-blade")
	if len(m.confirms) != 3 {
		t.Fatal("stale request was resubmitted without review")
	}
	send(command + "dismiss")
	send("/cancel-pact-blade")
	if app.records.pack != nil || len(m.confirms) != 3 {
		t.Fatal("cancel made a write")
	}
}

type pactBladeFacade struct {
	engine.GameEngine
	impl *pactBladeTUI
}

func (f *pactBladeFacade) FindActor(ctx context.Context, c uuid.UUID, selector string) (engine.Actor, error) {
	return f.impl.actorMock.FindActor(ctx, c, selector)
}
func (f *pactBladeFacade) PreviewPack(ctx context.Context, c, i uuid.UUID) (*game.ActionPreview, error) {
	return nil, engine.ErrActionRefresh
}
func (f *pactBladeFacade) PreviewPactBlade(ctx context.Context, c uuid.UUID, entry string) (*game.ActionPreview, error) {
	return f.impl.PreviewPactBlade(ctx, c, entry)
}
func (f *pactBladeFacade) ConfirmAction(ctx context.Context, c uuid.UUID, req engine.PreparedAction) (*engine.TurnResult, error) {
	return f.impl.ConfirmAction(ctx, c, req)
}
