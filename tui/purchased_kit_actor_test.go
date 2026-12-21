package tui

import (
	"context"
	"reflect"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
)

type namedHealersKitMock struct {
	healersKitPackMock
	patient, other uuid.UUID
	previews       []uuid.UUID
	wrongPreview   bool
}

func (m *namedHealersKitMock) FindActor(_ context.Context, _ uuid.UUID, name string) (engine.Actor, error) {
	switch name {
	case "Iona Stone", m.patient.String():
		return engine.Actor{ID: m.patient, Name: "Iona Stone"}, nil
	case "Rowan":
		return engine.Actor{ID: m.other, Name: "Rowan"}, nil
	default:
		return engine.Actor{}, engine.ActorError{Reason: "No active character of yours has that name."}
	}
}

func (m *namedHealersKitMock) PreviewPurchasedHealersKitAid(ctx context.Context, campaign, kit uuid.UUID) (*game.ActionPreview, error) {
	actor, _ := engine.ActorFromContext(ctx)
	m.previews = append(m.previews, actor)
	p, err := m.healersKitPackMock.PreviewHealersKitAid(ctx, campaign, kit)
	if m.wrongPreview {
		actor = m.other
	}
	p.Intent.ActorID = actor
	p.Intent.EntryID = kit.String() + purchasedKitSuffix
	return p, err
}

func TestTUIPurchasedKitPreservesActorAcrossRetry(t *testing.T) {
	m := &namedHealersKitMock{patient: uuid.New(), other: uuid.New()}
	m.ally = uuid.New()
	app, send := actorApp(t, m)
	kit := uuid.NewString()
	command := "/purchased-healers-kit " + kit + " " + m.ally.String()
	send("/as Missing " + command)
	send("/as " + m.patient.String() + " /purchased-healers-kit " + kit)
	send("/as " + m.patient.String() + " /purchased-healers-kit " + kit + " " + uuid.Nil.String())
	if len(m.previews) != 0 || app.records.pack != nil {
		t.Fatal("unknown actor or incomplete named selection reached native preview")
	}
	m.wrongPreview = true
	send("/as " + m.patient.String() + " " + command)
	if len(m.previews) != 1 || m.previews[0] != m.patient || app.records.pack != nil {
		t.Fatal("mismatched native actor became a pending Kit action")
	}
	m.wrongPreview = false
	send("/as " + m.patient.String() + " " + command)
	if app.records.pack == nil || app.records.pack.Intent.ActorID != m.patient ||
		app.records.pack.Intent.EntryID != kit+purchasedKitSuffix || app.records.pack.TargetID != m.ally || len(m.requests) != 0 {
		t.Fatalf("exact actor/kit/ally preview did not remain inert: %+v; confirmed: %+v", app.records.pack, m.requests)
	}
	draft := app.records.pack.PreparedAction
	send("/as " + m.other.String() + " " + command)
	send("/as " + m.other.String() + " /confirm-purchased-healers-kit")
	send("/as " + m.other.String() + " /cancel-purchased-healers-kit")
	if len(m.previews) != 2 || len(m.requests) != 0 || app.records.pack == nil || !reflect.DeepEqual(app.records.pack.PreparedAction, draft) {
		t.Fatal("wrong actor changed the pending Kit review")
	}
	m.fail = true
	send("/confirm-purchased-healers-kit")
	if len(m.requests) != 1 || !reflect.DeepEqual(m.requests[0], draft) || app.records.pack == nil {
		t.Fatal("uncertain delivery lost the original Kit request")
	}
	send("/as " + m.other.String() + " " + command)
	send("/as " + m.other.String() + " /confirm-purchased-healers-kit")
	if len(m.previews) != 2 || len(m.requests) != 1 || app.records.pack == nil || !reflect.DeepEqual(app.records.pack.PreparedAction, draft) {
		t.Fatal("wrong actor changed the pending Kit retry")
	}
	m.fail = false
	send("/confirm-purchased-healers-kit")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[1], draft) || app.records.pack != nil {
		t.Fatal("retry did not retain the original actor, target, action ID and revision")
	}
	send("/as " + m.patient.String() + " " + command)
	send("/cancel-purchased-healers-kit")
	if app.records.pack != nil || len(m.requests) != 2 || len(m.inputs) != 0 {
		t.Fatal("cancel changed state or sent an action as text")
	}
}
