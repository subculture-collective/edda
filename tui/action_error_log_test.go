package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// A failed action preview or confirmation shows a fixed message, so the log has
// to hold the cause.
func TestActionFailuresAreLogged(t *testing.T) {
	err := leakingError()
	for _, tc := range []struct {
		msg  tea.Msg
		want string
	}{
		{lightPreparedMsg{err: err}, "Light preview failed"},
		{lightConfirmedMsg{err: err}, "Light confirmation failed"},
		{fallPreparedMsg{err: err}, "fall preview failed"},
		{fallConfirmedMsg{err: err}, "fall confirmation failed"},
		{deathSavePreparedMsg{err: err}, "Death Saving Throw preview failed"},
		{deathSaveConfirmedMsg{err: err}, "Death Saving Throw confirmation failed"},
		{rollPreparedMsg{err: err}, "Asked check preview failed"},
		{rollConfirmedMsg{err: err}, "Asked check confirmation failed"},
		{surgePreparedMsg{err: err}, "Action Surge preview failed"},
		{surgeConfirmedMsg{err: err}, "Action Surge confirmation failed"},
		{tacticalPreparedMsg{err: err}, "Tactical Mind preview failed"},
		{tacticalConfirmedMsg{err: err}, "Tactical Mind confirmation failed"},
		{faithPreparedMsg{err: err}, "Shield of Faith preview failed"},
		{faithConfirmedMsg{err: err}, "Shield of Faith confirmation failed"},
		{detectMagicPreparedMsg{err: err}, "Detect Magic preview failed"},
		{detectMagicConfirmedMsg{err: err}, "Detect Magic confirmation failed"},
		{explorationPreparedMsg{control: travelControl, err: err}, "travel preview failed"},
		{explorationConfirmedMsg{control: doorControl, err: err}, "door confirmation failed"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			logs := captureLogs(t)
			app := resize(t, testAppWithEngine(&mockGameEngine{}), 400, 30)
			model, _ := app.Update(tc.msg)
			assertNoLeak(t, model.(App).View())
			if !strings.Contains(logs.String(), tc.want) {
				t.Errorf("want %q in the log:\n%s", tc.want, logs.String())
			}
			assertLoggedRedacted(t, logs.String())
		})
	}
}
