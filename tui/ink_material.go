package tui

import (
	"context"
	"encoding/json"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"
)

const inkMaterialHelp = "/as NAME /gm ink-material status|review (check or review private Ink materials)"

type inkMaterialOwner interface {
	CraftRulings(context.Context, uuid.UUID, uuid.UUID) ([]game.CraftRuling, error)
	RecordCraftRuling(context.Context, uuid.UUID, uuid.UUID, engine.CraftRulingDeclaration) (*game.CraftRuling, error)
}

type inkMaterialDraft struct{ campaign, owner, actor uuid.UUID }
type inkMaterialStatus uint8

const (
	inkMaterialUnknown inkMaterialStatus = iota
	inkMaterialNone
	inkMaterialAvailable
	inkMaterialUnavailable
)

type gmInkMaterialMsg struct {
	draft  inkMaterialDraft
	name   string
	status inkMaterialStatus
	review bool
}

type gmInkMaterialSavedMsg struct {
	draft  inkMaterialDraft
	status inkMaterialStatus
	sent   bool
	saved  bool
}

func matchesOpenInkMaterial(r *game.CraftRuling, actor uuid.UUID) bool {
	return r != nil && r.CharacterID == actor && r.Product == srd521.InkIdentity &&
		r.Kind == srd521.RulingMaterialAvailability && r.Status == "open"
}

func inkMaterialValue(r *game.CraftRuling) inkMaterialStatus {
	var value *bool
	if r == nil || r.ID == uuid.Nil || r.Procedure != srd521.ProcedureNonmagicalCrafting ||
		json.Unmarshal(r.Value, &value) != nil || value == nil {
		return inkMaterialUnknown
	}
	if *value {
		return inkMaterialAvailable
	}
	return inkMaterialUnavailable
}

func readInkMaterial(ctx context.Context, gm gmEngine, native inkMaterialOwner, draft inkMaterialDraft) (string, inkMaterialStatus) {
	// The ruling itself is actor-scoped, not bound to the actor's current
	// location. Resolve the exact current signed actor anew without using or
	// emitting any scene detail or a cached/default actor.
	scene, err := gm.RulingScene(ctx, draft.campaign, draft.owner, draft.actor)
	if err != nil || scene == nil || scene.Actor != draft.actor || scene.Name == "" {
		return "", inkMaterialUnknown
	}
	rows, err := native.CraftRulings(ctx, draft.campaign, draft.owner)
	if err != nil {
		return "", inkMaterialUnknown
	}
	status := inkMaterialNone
	for i := range rows {
		if matchesOpenInkMaterial(&rows[i], draft.actor) {
			if status != inkMaterialNone {
				return "", inkMaterialUnknown
			}
			status = inkMaterialValue(&rows[i])
		}
	}
	return scene.Name, status
}

func (a *App) inkMaterialScope(d inkMaterialDraft) bool {
	return d.campaign != uuid.Nil && d.owner != uuid.Nil && d.actor != uuid.Nil &&
		d.campaign == dbutil.FromPgtype(a.campaign.ID) && d.owner == a.records.gm.owner &&
		d.owner == dbutil.FromPgtype(a.campaign.CreatedBy) && a.campaign.Status == "active" && a.campaign.RulesVersion == "srd-5.2.1"
}

func (a *App) gmInkMaterial(ctx context.Context, campaign, owner uuid.UUID, gm gmEngine, args []string) tea.Cmd {
	actor, named := engine.ActorFromContext(ctx)
	if !named || actor == uuid.Nil || len(args) != 1 || (args[0] != "status" && args[0] != "review") {
		a.systemSay("Choose one character explicitly. " + inkMaterialHelp)
		return nil
	}
	native, ok := a.engine.(inkMaterialOwner)
	draft := inkMaterialDraft{campaign, owner, actor}
	if !ok || !a.inkMaterialScope(draft) {
		a.systemSay("Private Ink material status unavailable.")
		return nil
	}
	review := args[0] == "review"
	a.turnBusy = true
	return func() tea.Msg {
		name, status := readInkMaterial(ctx, gm, native, draft)
		return gmInkMaterialMsg{draft: draft, name: name, status: status, review: review}
	}
}

func (a *App) showInkMaterial(msg gmInkMaterialMsg) {
	if !a.inkMaterialScope(msg.draft) {
		return
	}
	a.turnBusy = false
	g := &a.records.gm
	if !msg.review || msg.status != inkMaterialNone {
		a.systemSay(inkMaterialText(msg.status))
		return
	}
	if g.pending != nil || g.magicOfferCreation != nil || g.magicOfferWithdrawal != nil || g.inkMaterial != nil {
		a.systemSay("Use /confirm-gm or /cancel-gm for the pending ruling first.")
		return
	}
	g.inkMaterial = &msg.draft
	a.systemSay(fmt.Sprintf("Review for %s: record privately that materials are available for one Ink project. This does not confirm tool ownership, proficiency, or readiness to craft, spend coins, or start a project. /confirm-gm or /cancel-gm.", msg.name))
}

func (a *App) submitPendingInkMaterial(ctx context.Context, gm gmEngine, fields []string) (tea.Cmd, bool) {
	g := &a.records.gm
	draft := g.inkMaterial
	if draft == nil {
		return nil, false
	}
	if !a.inkMaterialScope(*draft) || len(fields) == 1 && fields[0] == "/cancel-gm" {
		g.inkMaterial = nil
		a.systemSay("Ink material ruling dismissed. Nothing was submitted.")
		return nil, true
	}
	if len(fields) != 1 || fields[0] != "/confirm-gm" {
		a.systemSay("Use /confirm-gm or /cancel-gm for the pending Ink material ruling first.")
		return nil, true
	}
	if actor, named := engine.ActorFromContext(ctx); named && actor != draft.actor {
		a.systemSay("That Ink ruling belongs to the previewed character. Confirm without switching characters, or cancel it.")
		return nil, true
	}
	native, ok := a.engine.(inkMaterialOwner)
	g.inkMaterial = nil
	if !ok {
		a.systemSay("Ink material ruling unavailable.")
		return nil, true
	}
	exact := *draft
	a.turnBusy = true
	return func() tea.Msg {
		_, status := readInkMaterial(ctx, gm, native, exact)
		if status != inkMaterialNone {
			return gmInkMaterialSavedMsg{draft: exact, status: status}
		}
		saved, err := native.RecordCraftRuling(ctx, exact.campaign, exact.owner, engine.CraftRulingDeclaration{
			ActorID: exact.actor, Product: srd521.InkIdentity, Kind: srd521.RulingMaterialAvailability,
			Value: json.RawMessage("true"), Disclosed: false,
		})
		if err == nil && matchesOpenInkMaterial(saved, exact.actor) && inkMaterialValue(saved) == inkMaterialAvailable && saved.GMUserID == exact.owner && !saved.Disclosed {
			return gmInkMaterialSavedMsg{draft: exact, sent: true, saved: true}
		}
		// A readback may find another GM request. Never retry the write or
		// claim it saved based on later status.
		_, status = readInkMaterial(ctx, gm, native, exact)
		return gmInkMaterialSavedMsg{draft: exact, status: status, sent: true}
	}, true
}

func (a *App) showInkMaterialSaved(msg gmInkMaterialSavedMsg) {
	if !a.inkMaterialScope(msg.draft) {
		return
	}
	a.turnBusy = false
	if msg.saved {
		a.systemSay("Private Ink material ruling recorded. Nothing was spent or crafted.")
		return
	}
	if msg.sent {
		a.systemSay("Delivery was not confirmed. The status below does not identify which request created a ruling. Nothing was sent again.")
	} else {
		a.systemSay("No new Ink ruling was submitted.")
	}
	a.systemSay(inkMaterialText(msg.status))
}

func inkMaterialText(status inkMaterialStatus) string {
	switch status {
	case inkMaterialNone:
		return "No open Ink material ruling for the selected character."
	case inkMaterialAvailable:
		return "An open ruling says materials are available for this character's next Ink project."
	case inkMaterialUnavailable:
		return "An open ruling says materials are not available. This control cannot replace it."
	default:
		return "Private Ink material status unavailable. Check the selected character again."
	}
}
