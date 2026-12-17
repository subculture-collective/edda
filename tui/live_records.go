package tui

import (
	"context"
	"time"

	"git.subcult.tv/subculture-collective/edda/tui/logpanel"
	tea "github.com/charmbracelet/bubbletea"
)

const refreshInterval = 30 * time.Second

// recordPoll belongs to one campaign session. Only the Bubble Tea update
// loop accesses its fields. Read commands carry the pointer as an identity.
type recordPoll struct {
	busy    bool
	running int
	due     time.Time
	delay   time.Duration
}

type liveRecords struct {
	App
	cancel context.CancelFunc
}

func startLiveRecords(app App) liveRecords {
	ctx, cancel := context.WithCancel(app.ctx)
	app.ctx = ctx
	app.records.poll = &recordPoll{busy: true, running: app.recordsRead}
	return liveRecords{app, cancel}
}

func (l liveRecords) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	return l.updateAt(msg, time.Now())
}

func (l liveRecords) updateAt(msg tea.Msg, now time.Time) (tea.Model, tea.Cmd) {
	p := l.records.poll
	if l.ctx.Err() != nil {
		return l, nil
	}
	if loaded, ok := msg.(recordsLoadedMsg); ok {
		if loaded.session != p || !p.busy || loaded.read != p.running {
			return l, nil
		}
		if loaded.read != l.recordsRead {
			p.running = l.recordsRead
			return l, l.readRecords()
		}
		p.busy = false
		l.showRecords(loaded)
		if l.recordsFailed {
			p.delay = min(max(refreshInterval, p.delay)*2, 4*time.Minute)
		} else {
			p.delay = refreshInterval
		}
		p.due = now.Add(p.delay)
		return l, nil
	}
	model, cmd := l.App.Update(msg)
	next, ok := model.(App)
	if !ok || next.records.poll != p || next.campaign.ID != l.campaign.ID {
		l.cancel()
		return model, cmd
	}
	l.App = next
	if _, tick := msg.(logpanel.TickMsg); tick && !p.busy && !now.Before(p.due) {
		switch l.ActiveViewState() {
		case ViewCharacterSheet, ViewInventory, ViewQuestLog:
			read := l.rereadRecords()
			return l, tea.Batch(cmd, read)
		}
	}
	return l, cmd
}
