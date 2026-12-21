package tui

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"
)

const medicineRulingHelp = "/gm medicine (list disclosed candidates) or /gm medicine HELPER-ID FEET conscious-willing-clear (then /confirm-gm)"

type medicineRulingEngine interface {
	ListMedicineHelpers(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (*game.MedicineHelperScene, error)
	DeclareMedicineHelper(context.Context, uuid.UUID, uuid.UUID, game.MedicineHelperDeclaration) (uuid.UUID, error)
}

type gmMedicineSavedMsg struct{ err error }

type gmMedicineViewMsg struct {
	campaign, actor uuid.UUID
	view            *game.MedicineHelperScene
	err             error
}

func (a *App) gmMedicine(ctx context.Context, campaign, owner, actor uuid.UUID, args []string) tea.Cmd {
	g := &a.records.gm
	service, ok := a.engine.(medicineRulingEngine)
	if !ok {
		a.systemSay("Medicine authoring unavailable.")
		return nil
	}
	if len(args) == 0 {
		g.medicine = nil
		a.turnBusy = true
		return func() tea.Msg {
			v, err := service.ListMedicineHelpers(ctx, campaign, owner, actor)
			return gmMedicineViewMsg{campaign, actor, v, err}
		}
	}
	if g.medicine == nil || g.medicine.view == nil || g.medicine.actor != actor || g.scene == nil || g.scene.Location == nil || g.medicine.view.LocationID != *g.scene.Location {
		a.systemSay("Refresh /gm and /gm medicine first.")
		return nil
	}
	if len(args) != 3 || args[2] != "conscious-willing-clear" {
		a.systemSay(medicineRulingHelp)
		return nil
	}
	id, err := uuid.Parse(args[0])
	feet, feetErr := strconv.Atoi(args[1])
	view := g.medicine.view
	i := slices.IndexFunc(view.Helpers, func(c game.MedicineHelperChoice) bool { return c.ID == id })
	if err != nil || id == uuid.Nil || feetErr != nil || i < 0 {
		a.systemSay("Choose an actual listed helper and exact distance within 5 feet.")
		return nil
	}
	yes := true
	d := game.MedicineHelperDeclaration{ActorID: actor, NPCID: id, LocationID: view.LocationID, Revision: view.Helpers[i].Revision, Distance: &feet, Sight: &yes, Cover: "none", Conscious: &yes, Willing: &yes}
	if !d.Valid() {
		a.systemSay(medicineRulingHelp)
		return nil
	}
	g.medicinePendingActor = actor
	g.pending = func() tea.Msg {
		_, err := service.DeclareMedicineHelper(ctx, campaign, owner, d)
		return gmMedicineSavedMsg{err}
	}
	a.systemSay("Confirm that the chosen Priest Acolyte is conscious and willing, within 5 feet, with line of sight and no cover. This only authorizes Medicine, not a potion or healing roll. Use /confirm-gm or /cancel-gm.")
	return nil
}

func (a *App) gmMedicineViewed(m gmMedicineViewMsg) {
	if m.campaign != dbutil.FromPgtype(a.campaign.ID) {
		return
	}
	a.turnBusy = false
	g := &a.records.gm
	if m.err != nil || m.view == nil || g.scene == nil || g.scene.Actor != m.actor || g.scene.Location == nil || m.view.LocationID != *g.scene.Location {
		a.systemSay("Medicine authoring unavailable for this character.")
		return
	}
	_, _, err := game.MedicineHelperSource()
	if err != nil {
		a.systemSay("Medicine source unavailable.")
		return
	}
	g.medicine = &m
	if len(m.view.Helpers) == 0 {
		a.systemSay("No disclosed candidate is available for a Medicine ruling.")
		return
	}
	var text strings.Builder
	for _, c := range m.view.Helpers {
		fmt.Fprintf(&text, "%s (%s, disclosed candidate). ", c.Name, c.ID)
	}
	text.WriteString(medicineRulingHelp)
	a.systemSay(text.String())
}
