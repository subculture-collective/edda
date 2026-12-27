package engine

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
)

// gatherStage loads the game state and recent session logs for the campaign.
// It also enriches tc.Ctx with campaign, player, and location IDs so that
// downstream stages (especially tool execution) can access them.
func (e *Engine) gatherStage() Stage {
	return func(ctx context.Context, tc *TurnContext) error {
		state, err := e.state.GatherState(ctx, tc.CampaignID)
		if err != nil {
			tc.Logger.Error("process turn failed during state gather",
				"campaign_id", tc.CampaignID,
				"duration_ms", time.Since(tc.Started).Milliseconds(),
				"error", err,
			)
			return fmt.Errorf("gather state: %w", err)
		}
		switch {
		case state.Campaign.RulesVersion != domain.RulesVersionSRD521:
			if err := domain.RequireLegacyRules(state.Campaign.RulesVersion); err != nil {
				return err
			}
		case e.baseDB == nil:
			return errors.New("an SRD 5.2.1 story turn needs the campaign database")
		default:
			if err := e.gatherSRDStory(ctx, tc, state); err != nil {
				return err
			}
		}
		tc.State = state
		tc.Logger.Debug("state gathered",
			"campaign_id", tc.CampaignID,
			"player_id", state.Player.ID,
			"has_location", state.Player.CurrentLocationID != nil,
		)

		// Enrich context with campaign/player/location IDs for tool execution.
		enriched := tools.WithCurrentCampaignID(ctx, tc.CampaignID)
		if state.Player.ID != (uuid.UUID{}) {
			enriched = tools.WithCurrentPlayerCharacterID(enriched, state.Player.ID)
		}
		if state.Player.CurrentLocationID != nil {
			enriched = tools.WithCurrentLocationID(enriched, *state.Player.CurrentLocationID)
		}
		tc.Ctx = enriched

		recentTurns, err := e.state.ListRecentSessionLogs(enriched, tc.CampaignID, recentTurnLimit)
		if err != nil {
			tc.Logger.Error("process turn failed during session-log fetch",
				"campaign_id", tc.CampaignID,
				"duration_ms", time.Since(tc.Started).Milliseconds(),
				"error", err,
			)
			return fmt.Errorf("list recent session logs: %w", err)
		}
		tc.RecentLogs = recentTurns

		return e.startJournal(enriched, tc)
	}
}

// gatherSRDStory refuses a free-text turn while an SRD 5.2.1 character can't
// take one, and reads the check and the fight the storyteller is waiting for.
func (e *Engine) gatherSRDStory(ctx context.Context, tc *TurnContext, state *game.GameState) error {
	// Receipts of confirmed actions are found by this prefix.
	if strings.HasPrefix(strings.TrimSpace(tc.PlayerInput), game.PreparedInputPrefix) {
		return PlayerCannotActError{Reason: "Say what your character does in your own words."}
	}
	if state.Player.ID == uuid.Nil {
		return PlayerCannotActError{Reason: "Create your character before the story continues."}
	}
	// A pending casting attempt holds free-text turns as it holds every other
	// action. It is checked first: while it waits, the death save a character
	// at 0 HP would be told to make is held too.
	held, err := game.PendingCastReason(ctx, e.baseDB, tc.CampaignID)
	if err != nil {
		return fmt.Errorf("read pending cast: %w", err)
	}
	if held != "" {
		return PlayerCannotActError{Reason: held}
	}
	// So does a failed saving throw that waits for the player's choice.
	if held = game.FailedSaveWaits(state.Player.Stats); held != "" {
		return PlayerCannotActError{Reason: held}
	}
	// A character that is dead, at 0 HP or Unconscious cannot act, so no
	// free-text turn reaches the model.
	encounter, err := game.ReadEncounter(ctx, e.baseDB, tc.CampaignID)
	if err != nil {
		return fmt.Errorf("read encounter: %w", err)
	}
	if reason := game.ZeroHPTurnReason(state.Player.Stats, state.Player.HP, encounter); reason != "" {
		return PlayerCannotActError{Reason: reason}
	}
	// The rules engine runs a fight turn by turn.
	if encounter != nil && encounter.Status == "active" {
		return PlayerCannotActError{Reason: "Finish the fight on the character sheet before the story continues."}
	}
	if state.AskedCheck, err = game.ReadAskedCheck(ctx, e.baseDB, tc.CampaignID); err != nil {
		return err
	}
	if state.StagedFight, err = game.ReadStagedFight(ctx, e.baseDB, tc.CampaignID, state.Player.ID); err != nil {
		return err
	}
	if state.AskedPayment, err = game.ReadAskedPayment(ctx, e.baseDB, tc.CampaignID, state.Player.ID); err != nil {
		return err
	}
	if state.GoodsOnOffer, err = game.ReadGoodsOnOffer(ctx, e.baseDB, tc.CampaignID, state.Player); err != nil {
		return err
	}
	if state.HeldItems, err = game.ReadHeldItems(ctx, e.baseDB, tc.CampaignID); err != nil {
		return err
	}
	now, err := game.ReadSpellClock(ctx, e.baseDB, tc.CampaignID)
	if err != nil {
		return err
	}
	if state.SceneEffects, err = game.SceneEffects(ctx, e.baseDB, tc.CampaignID, state.Player.ID, now); err != nil {
		return err
	}
	state.SceneObjects, err = game.SceneObjectLines(ctx, e.baseDB, tc.CampaignID, state.Player.ID)
	return err
}
