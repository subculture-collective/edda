package engine

import (
	"context"
	"encoding/json"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// confirmLight saves one Light cast, cover ruling or dismissal under the caller's locks and
// transaction. It writes only the active effect, so concentration,
// slots and unknown stored fields are unchanged; the receipt and history are
// written by the caller in the same transaction.
func confirmLight(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, prepared *game.StoredAction, encounter *combat.Encounter, request PreparedAction, dice srd521.Dice) (*srd521.LightReceipt, error) {
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
		return nil, err
	}
	// Reuse the spell's dismissal and cover rules on a transient copy.
	// A scroll never creates a casting record on the Rogue.
	scroll := envelope.Build.Casting == nil && srd521.IsRogueFixture(sheet)
	if scroll {
		envelope.Build.Casting = &srd521.CastingBuild{Light: prepared.Light}
	}
	if request.Intent.Kind == srd521.DismissLight {
		receipt, err := srd521.EndLight(&envelope.Build, prepared.LightItem, prepared.Clock)
		if err != nil {
			return nil, ErrActionRefresh
		}
		return receipt, saveLight(ctx, tx, campaign, pc.ID, nil, scroll)
	}
	if kind := request.Intent.Kind; kind == srd521.CoverLight || kind == srd521.UncoverLight {
		receipt, err := srd521.SetLightCovered(&envelope.Build, prepared.LightItem, kind, prepared.Clock)
		if err != nil {
			return nil, ErrActionRefresh
		}
		return receipt, saveLight(ctx, tx, campaign, pc.ID, receipt.After, scroll)
	}
	object := prepared.LightObject(request.TargetID)
	color, ok := game.LightColor(request.Intent.EntryID)
	if object == nil || !ok {
		return nil, ErrActionRefresh
	}
	var receipt *srd521.LightReceipt
	var err error
	if prepared.Scroll != nil {
		// A cantrip's scroll needs no check, so the reading always casts it.
		read, readErr := readCastScroll(ctx, tx, campaign, pc, sheet, encounter, prepared.Scroll, dice)
		if readErr != nil {
			return nil, readErr
		}
		if receipt, err = srd521.CastScrollLight(envelope.Build.Casting.Light, object.ID.String(), object.Name, color, request.ActionID.String(), prepared.Clock); err == nil {
			receipt.Scroll = read
		}
	} else {
		// Only the effect is saved, so the held focus stays an item's state.
		envelope.Build.Casting.Focus = envelope.Build.Casting.Focus || prepared.LightFocus
		receipt, err = srd521.CastLight(&envelope.Build, sheet, object.ID.String(), object.Name, color, request.ActionID.String(), prepared.Clock)
	}
	if err != nil {
		return nil, ErrActionRefresh
	}
	if receipt.Before != nil {
		receipt.Reason = "Light on " + object.Name + " (" + color + "); your previous Light on " + prepared.LightItem + " ended. Bright light 20 feet and dim light 20 feet further for one hour; Magic action, no slot."
	}
	return receipt, saveLight(ctx, tx, campaign, pc.ID, receipt.After, scroll)
}

func saveLight(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, light *srd521.LightEffect, scroll bool) error {
	path := []string{"srd521", "casting", "light"}
	if scroll {
		path = []string{"srd521_scroll_light"}
	}
	if light == nil {
		_, err := tx.Exec(ctx, `UPDATE player_characters SET stats=stats #- $1::text[],updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, path, actor, campaign)
		return err
	}
	effect, err := json.Marshal(light)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,$4::text[],$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, effect, actor, campaign, path)
	return err
}

// PreviewLight prepares one Light intent for the acting character for the TUI. The stored action also carries the active Light and its object name.
func (e *Engine) PreviewLight(ctx context.Context, campaignID uuid.UUID, intent game.ActionIntent) (*game.StoredAction, error) {
	if intent.Kind == srd521.ItemUse {
		id, color, ok := strings.Cut(intent.EntryID, ":light-")
		_, validColor := game.LightColor(game.LightEntryPrefix + color)
		if !ok || uuid.Validate(id) != nil || !validColor {
			return nil, ErrActionRefresh
		}
	} else if !game.IsLightIntent(intent) {
		return nil, ErrActionRefresh
	}
	return e.previewActorAction(ctx, campaignID, intent)
}

// PreviewDetectMagic prepares the Detect Magic free-use cast or its study for
// the acting character for the TUI. A study preview also carries any
// live concentration.
func (e *Engine) PreviewDetectMagic(ctx context.Context, campaignID uuid.UUID, intent game.ActionIntent) (*game.StoredAction, error) {
	if intent.Kind != srd521.DetectMagicStudy && (intent.Kind != srd521.SpellCast || intent.EntryID != srd521.DetectMagicID) {
		return nil, ErrActionRefresh
	}
	return e.previewActorAction(ctx, campaignID, intent)
}

// previewActorAction prepares an intent, without writing, for the acting
// character.
func (e *Engine) previewActorAction(ctx context.Context, campaignID uuid.UUID, intent game.ActionIntent) (*game.StoredAction, error) {
	if e.baseDB == nil {
		return nil, ErrActionRefresh
	}
	c, pc, err := e.actingSnapshot(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	intent.ActorID = pc.ID
	return game.PreviewStoredAction(ctx, e.baseDB, c, pc, intent)
}
