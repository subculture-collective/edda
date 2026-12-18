package tui

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/tui/narrative"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"
)

type ageTUIEngine interface {
	CurrentBodyAgeActor(context.Context, uuid.UUID) (uuid.UUID, error)
	PreviewBodyAge(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (engine.BodyAgePreview, error)
	ConfirmBodyAge(context.Context, uuid.UUID, uuid.UUID, engine.BodyAgeRequest) (srd521.BodyAgeProjection, error)
}
type agePreparedMsg struct {
	p   engine.BodyAgePreview
	r   *engine.BodyAgeRequest
	err error
}
type ageConfirmedMsg struct {
	p   srd521.BodyAgeProjection
	err error
}

func (a *App) ageSummary(p srd521.BodyAgeProjection) {
	a.systemSay(fmt.Sprintf("Archdruid: %d actual years; %d bodily years. %d campaign years since the baseline (%d days per year).", p.ActualYears, p.BodyYears, p.ElapsedYears, p.DaysPerYear))
}

func (a *App) updateBodyAge(msg tea.Msg) (tea.Cmd, bool) {
	g := &a.records.gm
	switch m := msg.(type) {
	case agePreparedMsg:
		a.turnBusy = false
		if m.err != nil {
			a.systemSay("An age baseline needs the living, isolated level 20 Druid and a saved campaign clock.")
			return nil, true
		}
		if m.p.Projection != nil {
			a.ageSummary(*m.p.Projection)
			return nil, true
		}
		if m.r == nil {
			a.systemSay("No body age baseline. Use /body-age ACTUAL-YEARS BODY-YEARS DAYS-PER-CAMPAIGN-YEAR.")
			return nil, true
		}
		g.age = m.r
		a.systemSay(fmt.Sprintf("Record age %d actual years, %d bodily years, %d days per campaign year at campaign second %d. This baseline cannot be replaced. /confirm-body-age or /cancel-body-age.", *m.r.ActualYears, *m.r.BodyYears, *m.r.DaysPerYear, m.p.CampaignSecond))
		return nil, true
	case ageConfirmedMsg:
		a.turnBusy = false
		if m.err != nil {
			if errors.Is(m.err, engine.ErrActionRefresh) || errors.Is(m.err, engine.ErrActionIDConflict) {
				g.age = nil
				a.systemSay("The age baseline or campaign time changed. Prepare again.")
			} else {
				a.systemSay("Delivery uncertain; /confirm-body-age retries the same action.")
			}
			return nil, true
		}
		g.age = nil
		a.ageSummary(m.p)
		return nil, true
	case narrative.SubmitMsg:
		fields := strings.Fields(m.Input)
		if len(fields) == 0 {
			return nil, false
		}
		cmd := fields[0]
		if cmd != "/body-age" && cmd != "/confirm-body-age" && cmd != "/cancel-body-age" {
			return nil, false
		}
		if a.turnBusy {
			return nil, true
		}
		service, ok := a.engine.(ageTUIEngine)
		if !ok || g.owner == uuid.Nil || g.owner != dbutil.FromPgtype(a.campaign.CreatedBy) {
			a.systemSay("Body age is unavailable.")
			return nil, true
		}
		campaign, owner, ctx := dbutil.FromPgtype(a.campaign.ID), g.owner, a.ctx
		if cmd == "/cancel-body-age" {
			g.age = nil
			a.systemSay("Body age confirmation canceled.")
			return nil, true
		}
		if cmd == "/confirm-body-age" {
			if g.age == nil {
				a.systemSay("Prepare the age baseline first.")
				return nil, true
			}
			r := *g.age
			a.turnBusy = true
			return func() tea.Msg {
				p, err := service.ConfirmBodyAge(ctx, campaign, owner, r)
				return ageConfirmedMsg{p, err}
			}, true
		}
		if g.age != nil {
			a.systemSay("Confirm or cancel the prepared body age first.")
			return nil, true
		}
		var r *engine.BodyAgeRequest
		if len(fields) == 4 {
			ages := [3]int{}
			for i, s := range fields[1:] {
				n, err := strconv.Atoi(s)
				if err != nil || n < 0 || (i == 2 && n == 0) {
					a.systemSay("Use valid nonnegative ages and a positive calendar length.")
					return nil, true
				}
				ages[i] = n
			}
			r = &engine.BodyAgeRequest{ID: uuid.New(), ActualYears: &ages[0], BodyYears: &ages[1], DaysPerYear: &ages[2]}
		} else if len(fields) != 1 {
			a.systemSay("Use /body-age ACTUAL-YEARS BODY-YEARS DAYS-PER-CAMPAIGN-YEAR.")
			return nil, true
		}
		a.turnBusy = true
		return func() tea.Msg {
			actor, err := service.CurrentBodyAgeActor(ctx, campaign)
			if err != nil {
				return agePreparedMsg{err: err}
			}
			p, err := service.PreviewBodyAge(ctx, campaign, owner, actor)
			if r != nil {
				r.Actor = actor
				r.Revision = p.Revision
			}
			return agePreparedMsg{p, r, err}
		}, true
	}
	return nil, false
}
