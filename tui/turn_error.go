package tui

import (
	"errors"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/logging"
)

// logActionError logs why an action preview or confirmation failed, with
// credentials removed: the screen only shows a fixed message. A nil err logs
// nothing.
func (a App) logActionError(what string, err error) {
	if err != nil {
		a.logger().Error(what, "campaign_id", dbutil.FromPgtype(a.campaign.ID), "error", logging.Redact(err.Error()))
	}
}

const turnFailedText = "the turn failed. The Logs tab says why."

// playerTurnErrors were written for the player, so their text may be shown.
var playerTurnErrors = []error{
	engine.ErrTurnInProgress,
	engine.ErrActionRefresh,
	engine.ErrActionIDConflict,
	domain.ErrLegacyRulesMutation,
	// A model reply that could not be used. What wraps these can quote the
	// provider's endpoint and reply.
	engine.ErrUnresolvedDurableClaims,
	engine.ErrEmptyTurnResponse,
}

// turnErrorText says why a turn failed. Any error can name hosts, tables and
// credentials, so only text written for the player comes from err: never what
// wraps it. Everything else gets a fixed message, and the log has the detail.
func turnErrorText(err error) string {
	var cannotAct engine.PlayerCannotActError
	if errors.As(err, &cannotAct) {
		return cannotAct.Reason
	}
	// Before the others: a recovery error also matches what caused it.
	if errors.Is(err, engine.ErrTurnRecoveryRequired) {
		return engine.RecoveryMessage(err)
	}
	for _, known := range playerTurnErrors {
		if errors.Is(err, known) {
			return known.Error()
		}
	}
	return turnFailedText
}
