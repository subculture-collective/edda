package tui

import (
	"context"
	"reflect"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

type greaterPotionActorMock struct {
	packMock
	actor, other uuid.UUID
	previews     []uuid.UUID
	mismatch     bool
}

func (m *greaterPotionActorMock) FindActor(_ context.Context, _ uuid.UUID, name string) (engine.Actor, error) {
	id := m.actor
	if name == m.other.String() {
		id = m.other
	}
	return engine.Actor{ID: id, Name: "Known actor"}, nil
}

func (m *greaterPotionActorMock) PreviewDrinkGreaterPotion(ctx context.Context, _ uuid.UUID, item uuid.UUID) (*game.ActionPreview, error) {
	actor, _ := engine.ActorFromContext(ctx)
	m.previews = append(m.previews, actor)
	if m.mismatch {
		actor = m.other
	}
	return &game.ActionPreview{Available: true, ExpectedRevision: "greater-revision", Intent: game.ActionIntent{ActorID: actor, Kind: srd521.ItemUse, EntryID: item.String() + game.DrinkGreaterPotionSuffix}}, nil
}

func TestTUIGreaterPotionBindsExactActorAndReceipt(t *testing.T) {
	m := &greaterPotionActorMock{actor: uuid.New(), other: uuid.New()}
	app, send := actorApp(t, m)
	item := uuid.NewString()
	cmd := "/drink-greater-potion " + item
	exact := "/as " + m.actor.String() + " " + cmd
	send(cmd)
	send("/as Actor " + cmd)
	send("/as " + uuid.NewString() + " " + cmd)
	if len(m.previews) != 0 || app.records.pack != nil {
		t.Fatal("an unnamed actor or UUID-shaped name fell back")
	}
	m.mismatch = true
	send(exact)
	if len(m.previews) != 1 || app.records.pack != nil {
		t.Fatal("mismatched actor staged")
	}
	m.mismatch = false
	send(exact)
	if app.records.pack == nil {
		t.Fatal("bound preview missing")
	}
	req := app.records.pack.PreparedAction
	if req.Intent.ActorID != m.actor || req.Intent.EntryID != item+game.DrinkGreaterPotionSuffix || req.TargetID != uuid.Nil || len(m.requests) != 0 {
		t.Fatalf("wrong request %+v", req)
	}
	send("/as " + m.other.String() + " " + cmd)
	send("/as " + m.other.String() + " /confirm-drink-greater-potion")
	if len(m.previews) != 2 || len(m.requests) != 0 || app.records.pack == nil || !reflect.DeepEqual(req, app.records.pack.PreparedAction) {
		t.Fatal("wrong actor changed the pending prompt")
	}
	m.fail = true
	send("/confirm-drink-greater-potion")
	if len(m.requests) != 1 || app.records.pack == nil {
		t.Fatal("uncertain delivery lost request")
	}
	send("/as " + m.other.String() + " /cancel-drink-greater-potion")
	m.fail = false
	send("/confirm-drink-greater-potion")
	if len(m.requests) != 2 || !reflect.DeepEqual(req, m.requests[0]) || !reflect.DeepEqual(req, m.requests[1]) || app.records.pack != nil {
		t.Fatal("retry did not preserve exact action")
	}
	send(exact)
	send("/cancel-drink-greater-potion")
	if app.records.pack != nil || len(m.requests) != 2 || len(m.inputs) != 0 {
		t.Fatal("cancel committed or command escaped to model")
	}
}
