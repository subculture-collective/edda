package campaign

import (
	"log/slog"

	"git.subcult.tv/subculture-collective/edda/internal/logging"
	"git.subcult.tv/subculture-collective/edda/tui/styles"
)

// LogHint says where to read the detail of a failure that the screen leaves out.
// Campaign creation has no Logs tab.
func LogHint() string { return "The log (" + logging.FilePath() + ") says why." }

// interviewFailedNotice says how to retry. The failed step cleared the input,
// and Enter does nothing while it is empty.
const interviewFailedNotice = "The game master could not reply. Type your message again and press Enter to retry."

// interviewFailed logs why an interview step failed, with credentials removed,
// and returns the chat line that says it did. The error can quote the model's
// endpoint and reply, so the line does not show it.
func interviewFailed(what string, err error) string {
	slog.Default().WithGroup("tui").Error(what, "error", logging.Redact(err.Error()))
	return styles.StatusError.Render(interviewFailedNotice)
}
