package tui

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"
)

const circleHelp = "/gm circle · /gm circle floor PLANE X Y Z [existing-sigil=SEQUENCE] · /gm circle place FLOOR-ID DESTINATION-ID FEET · /gm circle study WORLD-ID"

type circleAuthoring interface {
	CircleAuthoring(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (*game.CircleAuthoringView, error)
	RegisterCircleFloor(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, time.Time, srd521.CircleFloorDeclaration) (*srd521.CircleFloor, error)
	SetCircleTeleport(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, srd521.CircleRuling) error
}

type gmCircleViewMsg struct {
	view *game.CircleAuthoringView
	err  error
}

func (a *App) gmCircle(ctx context.Context, campaign, owner, actor uuid.UUID, args []string) tea.Cmd {
	g := &a.records.gm
	service, ok := a.engine.(circleAuthoring)
	if !ok {
		a.systemSay("Circle authoring unavailable.")
		return nil
	}
	if len(args) == 0 {
		g.circle = nil
		a.turnBusy = true
		return func() tea.Msg {
			v, err := service.CircleAuthoring(ctx, campaign, owner, actor)
			return gmCircleViewMsg{v, err}
		}
	}
	v := g.circle
	if v == nil || v.Actor != actor || g.scene == nil || g.scene.Location == nil || v.Scene != *g.scene.Location {
		a.systemSay("Refresh /gm and /gm circle first.")
		return nil
	}
	var summary string
	switch args[0] {
	case "floor":
		if len(args) != 5 && len(args) != 6 {
			break
		}
		d := srd521.CircleFloorDeclaration{Scene: v.Scene, Plane: args[1], Solid: true, Radius: 5}
		for _, raw := range args[2:5] {
			n, err := strconv.Atoi(raw)
			if err != nil {
				break
			}
			d.Center = append(d.Center, &n)
		}
		if len(d.Center) != 3 {
			break
		}
		if len(args) == 6 {
			value, exists := strings.CutPrefix(args[5], "existing-sigil=")
			if !exists || value == "" {
				break
			}
			d.ExistingSigil = value
		}
		if !d.Valid() {
			break
		}
		summary = "Record a surveyed solid, 5-foot-radius floor"
		if d.ExistingSigil != "" {
			summary += " with a separately verified existing permanent sigil"
		}
		g.pending = func() tea.Msg {
			_, err := service.RegisterCircleFloor(ctx, campaign, owner, actor, v.Revision, d)
			return gmSavedMsg{err}
		}
	case "place":
		if len(args) != 4 {
			break
		}
		floor, floorErr := uuid.Parse(args[1])
		destination, destErr := uuid.Parse(args[2])
		feet, feetErr := strconv.Atoi(args[3])
		i := slices.IndexFunc(v.Floors, func(f game.CircleFloorView) bool { return f.ID == floor })
		if floorErr != nil || destErr != nil || destination == uuid.Nil || feetErr != nil || feet < 0 || feet > 10 || i < 0 {
			break
		}
		if !slices.ContainsFunc(v.Destinations, func(d game.CircleDestinationView) bool { return d.ID == destination }) {
			a.systemSay("That destination is not listed among this caster's known circles. Refresh /gm circle.")
			return nil
		}
		revision := v.Revision
		r := srd521.CircleRuling{Placement: &srd521.CirclePlacement{
			FloorID: floor, ActorRevision: &revision, Scene: v.Scene, Plane: v.Floors[i].Plane,
			Distance: feet, Radius: 5, Ground: true, Destination: destination,
		}}
		summary = "Bind this floor and learned destination to the next Circle cast (no spell or payment yet)"
		g.pending = func() tea.Msg { return gmSavedMsg{service.SetCircleTeleport(ctx, campaign, owner, actor, r)} }
	case "study":
		if len(args) != 2 {
			break
		}
		id, err := uuid.Parse(args[1])
		if err != nil || !slices.ContainsFunc(v.Floors, func(f game.CircleFloorView) bool { return f.ID == id && f.Permanent }) {
			break
		}
		r := srd521.CircleRuling{Observed: &srd521.CircleSigil{WorldID: id}}
		summary = "Bind this permanent circle to the next Study (no sigil learned yet)"
		g.pending = func() tea.Msg { return gmSavedMsg{service.SetCircleTeleport(ctx, campaign, owner, actor, r)} }
	}
	if g.pending == nil {
		a.systemSay(circleHelp)
	} else {
		a.systemSay(summary + ". /confirm-gm or /cancel-gm.")
	}
	return nil
}

func (a *App) gmCircleViewed(m gmCircleViewMsg) {
	a.turnBusy = false
	g := &a.records.gm
	if m.err != nil || m.view == nil || g.scene == nil || g.scene.Location == nil || m.view.Actor != g.scene.Actor || m.view.Scene != *g.scene.Location {
		a.systemSay("Circle authoring unavailable. Refresh /gm.")
		return
	}
	g.circle = m.view
	lines := []string{fmt.Sprintf("Circle floors in current scene (calendar known: %t).", m.view.CalendarKnown)}
	for _, f := range m.view.Floors {
		lines = append(lines, fmt.Sprintf("%s · %s · center %v · permanent: %t", f.ID, f.Plane, f.Center, f.Permanent))
	}
	if len(m.view.Destinations) == 0 {
		lines = append(lines, "No known destinations for this caster.")
	} else {
		lines = append(lines, "Known destinations for this caster (use the address for placement):")
		for _, d := range m.view.Destinations {
			lines = append(lines, fmt.Sprintf("%s · %s", d.ID, strings.Join(strings.Fields(d.Label), " ")))
		}
	}
	lines = append(lines, circleHelp, "After confirming placement: /spell teleportation-circle slot=5 1. After confirming observation: /spell teleportation-circle:study-sigils 1. Confirm with /confirm-spell.")
	a.systemSay(strings.Join(lines, "\n"))
}
