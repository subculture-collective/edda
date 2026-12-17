package tui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/logging"
	"git.subcult.tv/subculture-collective/edda/tui/logpanel"
	"git.subcult.tv/subculture-collective/edda/tui/msgs"
)

func launchLive(t *testing.T, mock *recordsMock) liveRecords {
	t.Helper()
	launcher := NewLauncherWithEngine(testCfg, t.Context(), nil, mock, WithLogBuffer(logging.NewRingBuffer(8)))
	next, cmd := resize(t, launcher, 100, 48).Update(campaignLoadedMsg{c: testCampaign})
	live := next.(liveRecords)
	t.Cleanup(live.cancel)
	next, _ = live.Update(recordReads(t, cmd, 1)[0])
	return next.(liveRecords)
}

func TestLiveCoalescesAndKeepsDraft(t *testing.T) {
	mock := &recordsMock{mockGameEngine: &mockGameEngine{}, records: campaignRecords("Initial")}
	l := launchLive(t, mock)
	now := l.records.poll.due
	send := func(msg tea.Msg) tea.Cmd { m, c := l.updateAt(msg, now); l = m.(liveRecords); return c }
	send(typed("draft"))
	pending := &engine.PreparedAction{}
	l.surgeRequest = pending
	send(logpanel.TickMsg{})
	if l.records.poll.busy {
		t.Fatal("poll on narrative")
	}
	l.router.GoToTab(int(ViewInventory))
	mock.set(campaignRecords("Obsolete"), nil)
	old := recordReads(t, send(logpanel.TickMsg{}), 1)[0]
	send(logpanel.TickMsg{})
	for range 4 {
		if send(msgs.RefreshRecordsMsg{}) != nil {
			t.Fatal("overlapping refresh")
		}
	}
	mock.set(campaignRecords("Web"), nil)
	follow := send(old)
	if !strings.Contains(l.View(), "Initial") {
		t.Fatal("superseded response rendered")
	}
	send(recordReads(t, follow, 1)[0])
	send(old)
	if len(mock.asked) != 3 || !strings.Contains(l.View(), "Web") {
		t.Fatal(l.View())
	}
	now = l.records.poll.due
	send(recordReads(t, send(logpanel.TickMsg{}), 1)[0])
	l.router.GoToTab(int(ViewNarrative))
	if !strings.Contains(l.View(), "draft") || l.surgeRequest != pending {
		t.Fatal(l.View())
	}
}

func TestLiveRetryAndSessionIsolation(t *testing.T) {
	mock := &recordsMock{mockGameEngine: &mockGameEngine{}, records: campaignRecords("Saved")}
	l := launchLive(t, mock)
	l.router.GoToTab(int(ViewQuestLog))
	mock.set(nil, errors.New("private error"))
	for _, want := range []time.Duration{time.Minute, 2 * time.Minute, 4 * time.Minute, 4 * time.Minute} {
		due := l.records.poll.due
		l.updateAt(logpanel.TickMsg{}, due.Add(-time.Millisecond))
		if l.records.poll.busy {
			t.Fatal("early read")
		}
		m, c := l.updateAt(logpanel.TickMsg{}, due)
		m, _ = m.(liveRecords).updateAt(recordReads(t, c, 1)[0], due)
		l = m.(liveRecords)
		if l.records.poll.delay != want || !strings.Contains(l.View(), "Saved") || strings.Contains(l.View(), "private error") {
			t.Fatal(l.View())
		}
	}
	mock.set(campaignRecords("Online"), nil)
	m, c := l.Update(msgs.RefreshRecordsMsg{})
	response := recordReads(t, c, 1)[0].(recordsLoadedMsg)
	other := response
	other.session = &recordPoll{}
	other.records = campaignRecords("Foreign")
	m, _ = m.Update(other)
	if strings.Contains(m.View(), "Foreign") {
		t.Fatal("cross-session result")
	}
	m, _ = m.Update(response)
	if !strings.Contains(m.View(), "Online") || m.(liveRecords).records.poll.delay != refreshInterval {
		t.Fatal(m.View())
	}
}

type waitingRecords struct {
	*recordsMock
	started chan struct{}
}

func (w *waitingRecords) PlayerRecords(ctx context.Context, _ uuid.UUID) (*game.PlayerRecords, error) {
	close(w.started)
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestLiveCancelPendingRead(t *testing.T) {
	l := launchLive(t, &recordsMock{mockGameEngine: &mockGameEngine{}, records: campaignRecords("Saved")})
	w := &waitingRecords{recordsMock: l.engine.(*recordsMock), started: make(chan struct{})}
	l.engine = w
	_, cmd := l.Update(msgs.RefreshRecordsMsg{})
	done := make(chan tea.Msg, 1)
	go func() { done <- cmd() }()
	select {
	case <-w.started:
	case <-time.After(time.Second):
		t.Fatal("no read")
	}
	l.cancel()
	select {
	case result := <-done:
		if !errors.Is(result.(recordsLoadedMsg).err, context.Canceled) {
			t.Fatal(result)
		}
		if _, cmd := l.Update(result); cmd != nil {
			t.Fatal("rescheduled after cancellation")
		}
	case <-time.After(time.Second):
		t.Fatal("read outlived session")
	}
}
