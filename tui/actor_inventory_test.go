package tui

import (
	"context"
	"errors"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"github.com/google/uuid"
)

type ownedInventoryTUI struct {
	mockGameEngine
	campaign, owner, actor uuid.UUID
	got                    [3]uuid.UUID
	view                   *engine.OwnedInventory
	readErr                error
	reads                  int
}

func (m *ownedInventoryTUI) ReadOwnedInventory(_ context.Context, campaign, owner, actor uuid.UUID) (*engine.OwnedInventory, error) {
	m.reads++
	m.got = [3]uuid.UUID{campaign, owner, actor}
	return m.view, m.readErr
}
func TestTUIInventoryRequiresExplicitOwnedActor(t *testing.T) {
	m := &ownedInventoryTUI{campaign: uuid.New(), owner: uuid.New(), actor: uuid.New()}
	app, send := actorApp(t, m)
	app.campaign.ID = dbutil.ToPgtype(m.campaign)
	app.campaign.CreatedBy = dbutil.ToPgtype(m.owner)
	app.campaign.Status = "active"
	app.campaign.RulesVersion = "srd-5.2.1"
	command := "/as " + m.actor.String() + " /inventory"
	send(command)
	app.enableRulings(m.owner)
	for _, invalid := range []string{"/inventory", "/as Mira /inventory", command + " elsewhere"} {
		send(invalid)
	}
	if m.reads != 0 || len(m.inputs) != 0 {
		t.Fatal("unnamed or unverified action queried or fell into narrative")
	}
	item := uuid.New()
	m.view = &engine.OwnedInventory{Campaign: m.campaign, Actor: m.actor, Items: []engine.OwnedInventoryItem{{ID: item, Name: "Traveler\nPack", Quantity: 2}}}
	send(command)
	if m.got != [3]uuid.UUID{m.campaign, m.owner, m.actor} || !strings.Contains(app.narrativeView().View(), "2 × Traveler Pack ("+item.String()+")") {
		t.Fatal("exact private item labels and IDs unavailable")
	}
	if _, named := engine.ActorFromContext(app.ctx); named || app.records.pack != nil || app.loadRequest != nil {
		t.Fatal("read affected action state")
	}
	wrong := uuid.New()
	m.view = &engine.OwnedInventory{Campaign: m.campaign, Actor: uuid.New(), Items: []engine.OwnedInventoryItem{{ID: wrong, Name: "unexpected actor item", Quantity: 1}}}
	send(command)
	m.view.Actor = m.actor
	m.view.Campaign = uuid.New()
	send(command)
	m.readErr = errors.New("private diagnostic")
	send(command)
	v := app.narrativeView().View()
	if strings.Contains(v, "unexpected actor item") || strings.Contains(v, wrong.String()) || strings.Contains(v, "private diagnostic") ||
		!strings.Contains(v, "That character's inventory is unavailable.") {
		t.Fatal("wrong scope item or private detail exposed")
	}
	if m.reads != 4 {
		t.Fatalf("unexpected reads %d", m.reads)
	}
}
