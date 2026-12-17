// Package quest provides the quest log view for the TUI. It shows the
// campaign's quests and their objectives.
package quest

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/tui/msgs"
	"git.subcult.tv/subculture-collective/edda/tui/scrollbox"
	"git.subcult.tv/subculture-collective/edda/tui/styles"
)

// Model is the Bubble Tea model for the quest log view.
type Model struct {
	width, height int
	box           scrollbox.Model

	kind, status int
	details      bool
	quests       []game.QuestRecord
	loaded       bool
	notice       string
}

// New returns a quest Model that has nothing to show yet.
func New() Model {
	return Model{}
}

// Show replaces the log with quests. Active quests come first; otherwise the
// given order stays.
func (m *Model) Show(quests []game.QuestRecord) {
	quests = slices.Clone(quests)
	slices.SortStableFunc(quests, func(a, b game.QuestRecord) int { return finished(a) - finished(b) })
	m.quests, m.loaded, m.notice = quests, true, ""
}

func finished(q game.QuestRecord) int {
	if q.Status == domain.QuestStatusActive {
		return 0
	}
	return 1
}

// Notify says why the log is missing or may be out of date. Quests that are
// already shown stay.
func (m *Model) Notify(notice string) { m.notice = notice }

// SetSize updates the viewport dimensions.
func (m *Model) SetSize(width, height int) {
	m.width = width
	m.height = height
}

// Init implements tea.Model.
func (m *Model) Init() tea.Cmd { return nil }

// Update implements tea.Model. Pressing Escape emits NavigateBackMsg so the
// parent App can return focus to the narrative view. Filters and detail visibility survive a refresh.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyMsg); ok {
		switch key.String() {
		case "r":
			return m, func() tea.Msg { return msgs.RefreshRecordsMsg{} }
		case "t":
			m.kind = (m.kind + 1) % len(types)
		case "s":
			m.status = (m.status + 1) % len(statuses)
		case "c":
			m.kind, m.status = 0, 0
		case "d":
			m.details = !m.details
		case "esc":
			return m, func() tea.Msg { return msgs.NavigateBackMsg{} }
		default:
			return m, m.box.Update(msg, m.content(), m.width, m.height)
		}
		m.box = scrollbox.Model{}
		return m, nil
	}
	return m, m.box.Update(msg, m.content(), m.width, m.height)
}

// View implements tea.Model and renders the quest log.
func (m Model) View() string {
	return m.box.View(m.content(), m.width, m.height)
}

var types = []string{"all", "short_term", "medium_term", "long_term"}
var statuses = []string{"all", "active", "completed", "failed", "abandoned"}

// content renders everything inside the box.
func (m Model) content() string {
	lines := []string{styles.Header.Render("📜 Quest Log"), fmt.Sprintf("t type: %s · s status: %s · c clear", types[m.kind], statuses[m.status]), "d toggle notes/history · r refresh", ""}
	if m.notice != "" {
		lines = append(lines, styles.SystemMessage.Render(m.notice))
	}
	switch {
	case !m.loaded:
	case len(m.quests) == 0:
		lines = append(lines, styles.Muted.Render("No quests yet."))
	default:
		var sections []string
		for _, q := range m.quests {
			if m.kind != 0 && string(q.QuestType) != types[m.kind] || m.status != 0 && string(q.Status) != statuses[m.status] {
				continue
			}
			section := renderQuest(q)
			if m.details {
				section += entries("Notes", q.Notes) + entries("History", q.History)
			}
			sections = append(sections, section)
		}
		lines = append(lines, fmt.Sprintf("Showing %d of %d", len(sections), len(m.quests)))
		if len(sections) == 0 {
			lines = append(lines, "No matching quests. Press c to clear filters.")
		}
		lines = append(lines, strings.Join(sections, "\n\n"))
	}
	return styles.JoinVertical(lines...)
}

func renderQuest(q game.QuestRecord) string {
	name := styles.SubHeader.Render("◆ " + q.Title)
	if q.Status != domain.QuestStatusActive {
		name += styles.Muted.Render("  (" + string(q.Status) + ")")
	}
	if q.QuestType != "" {
		name += styles.Muted.Render("  " + string(q.QuestType))
	}
	lines := []string{name}
	if q.Description != "" {
		lines = append(lines, styles.Body.Render("  "+q.Description))
	}
	for _, objective := range q.Objectives {
		lines = append(lines, renderObjective(objective, q.Status))
	}
	return styles.JoinVertical(lines...)
}

// renderObjective marks an objective done, still open, or lost with a failed
// quest.
func renderObjective(objective domain.QuestObjective, status domain.QuestStatus) string {
	switch {
	case objective.Completed:
		return styles.StatusSuccess.Render("  ✓ ") + styles.Muted.Render(objective.Description)
	case status == domain.QuestStatusFailed:
		return styles.StatusError.Render("  ✗ ") + styles.Muted.Render(objective.Description)
	default:
		return styles.Muted.Render("  ○ ") + styles.Body.Render(objective.Description)
	}
}

func entries(label string, rows []game.QuestEntry) string {
	var b strings.Builder
	fmt.Fprintf(&b, "\n  %s (%d)", label, len(rows))
	for _, row := range rows {
		text := strings.Map(func(r rune) rune {
			if unicode.IsControl(r) && r != '\n' {
				return '�'
			}
			return r
		}, row.Text)
		fmt.Fprintf(&b, "\n    %s  %s", row.CreatedAt.UTC().Format(time.RFC3339), strings.ReplaceAll(text, "\n", "\n    "))
	}
	return b.String()
}
