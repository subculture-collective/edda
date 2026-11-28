package engine

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestRecoveryMessageLeavesOutWhatWrapsTheError(t *testing.T) {
	id := uuid.New()
	cause := errors.New("connect to postgres://u:p@h/db failed")
	for name, tc := range map[string]struct {
		err  error
		want string
	}{
		"retry the turn": {&recoveryError{id: id, cause: cause},
			"recorded turn needs recovery: retry the original action with action_id " + id.String() + "; effects will not repeat"},
		"no attempts left": {&recoveryError{id: id, cause: ErrNarrationAttemptsExhausted},
			"recorded turn needs recovery: action_id " + id.String() + ": narration recovery attempt limit reached; recorded effects remain available"},
		"bare": {ErrTurnRecoveryRequired, "recorded turn needs recovery"},
	} {
		t.Run(name, func(t *testing.T) {
			got := RecoveryMessage(fmt.Errorf("stage: %w: %w", tc.err, cause))
			if got != tc.want || strings.Contains(got, "postgres") {
				t.Errorf("RecoveryMessage = %q, want %q", got, tc.want)
			}
		})
	}
}
