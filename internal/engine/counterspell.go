package engine

import (
	"context"
	"encoding/json"
	"errors"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// beginPendingCast saves a Cure Wounds self cast as one pending attempt before
// it resolves. The Magic action is spent; HP and the slot are untouched, and
// the encounter's one-slotted-spell limit waits for the outcome.
func beginPendingCast(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, prepared *game.StoredAction, sheet *srd521.CharacterSheet, encounter *combat.Encounter, request PreparedAction) (*srd521.CounterspellReceipt, error) {
	reactor := prepared.Counterspell
	pending := srd521.PendingCast{ID: request.ActionID.String(), Spell: "cure-wounds", SlotLevel: 1, TargetID: pc.ID.String(), ReactorID: reactor.ID.String(), Reactor: reactor.Name, StartedAt: prepared.Clock}
	r, err := srd521.BeginPendingCast(sheet, pending)
	if err != nil {
		return nil, ErrActionRefresh
	}
	encoded, err := json.Marshal(pending)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,pending_cast}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, encoded, pc.ID, campaignID); err != nil {
		return nil, err
	}
	if encounter != nil && encounter.Status == "active" {
		encounter.Budget.SpellSlotSpent = false
	}
	return r, nil
}

// resolvePendingCast closes the saved attempt with the explicit decision. The
// reaction, the save and the resumed or countered spell commit together.
func resolvePendingCast(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, prepared *game.StoredAction, sheet *srd521.CharacterSheet, encounter *combat.Encounter, kind string, dice srd521.Dice) (*srd521.CounterspellReceipt, error) {
	var reaction *srd521.CounterspellReaction
	if kind == srd521.CounterspellReact {
		reactor := prepared.Counterspell
		if reactor == nil {
			return nil, ErrActionRefresh
		}
		bless, err := game.BlessCastID(ctx, tx, campaignID, pc.ID, prepared.Clock)
		if err != nil {
			return nil, err
		}
		reaction = &srd521.CounterspellReaction{SaveDC: reactor.SaveDC, Bless: bless, Saver: pc.ID.String()}
		// Taking the reaction costs it and a level 3 slot, whatever the save.
		tag, err := tx.Exec(ctx, `UPDATE npcs SET properties=jsonb_set(jsonb_set(properties,'{srd521_counterspell,reaction_available}','false'::jsonb),'{srd521_counterspell,level_3_slots}',to_jsonb($1::int)),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, reactor.Slots-1, reactor.ID, campaignID)
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() != 1 {
			return nil, ErrActionRefresh
		}
	}
	r, err := srd521.ResolvePendingCast(sheet, reaction, dice)
	if errors.Is(err, errSaveWaits) {
		return nil, err
	}
	if err != nil {
		return nil, ErrActionRefresh
	}
	hp := pc.HP
	if r.Spell != nil {
		r.Spell.Target = pc.Name
		hp = r.Spell.HPAfter
	}
	tag, err := tx.Exec(ctx, `UPDATE player_characters SET hp=$1,stats=jsonb_set(stats #- '{srd521,casting,pending_cast}','{srd521,casting,slots}',to_jsonb($2::int)),updated_at=clock_timestamp() WHERE id=$3 AND campaign_id=$4 AND stats#>>'{srd521,casting,pending_cast,id}'=$5`, hp, r.SlotsAfter, pc.ID, campaignID, r.AttemptID)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() != 1 {
		return nil, ErrActionRefresh
	}
	if r.Spell != nil && encounter != nil && encounter.Status == "active" {
		encounter.SetHP(pc.ID, hp)
		encounter.Budget.SpellSlotSpent = true
		encounter.Budget.LeveledCast = true
	}
	return r, nil
}

// PreviewCounterspell prepares the acting character's pending decision for the
// TUI. choice is react or decline.
func (e *Engine) PreviewCounterspell(ctx context.Context, campaignID uuid.UUID, choice string) (*game.ActionPreview, error) {
	if e.baseDB == nil {
		return nil, ErrActionRefresh
	}
	none := &game.ActionPreview{Reason: "No casting attempt is pending."}
	kind := map[string]string{"react": srd521.CounterspellReact, "decline": srd521.CounterspellDecline}[choice]
	if kind == "" {
		return none, nil
	}
	_, actor, err := e.actingSnapshot(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	var attempt string
	if err := e.baseDB.QueryRow(ctx, `SELECT COALESCE(stats#>>'{srd521,casting,pending_cast,id}','') FROM player_characters WHERE id=$1 AND campaign_id=$2 AND status='active'`, actor.ID, campaignID).Scan(&attempt); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if attempt == "" {
		hint, err := e.otherActorHint(ctx, campaignID, actor.ID, `p.stats#>'{srd521,casting,pending_cast}' IS NOT NULL`, "/counterspell "+choice)
		if err != nil {
			return nil, err
		}
		if hint != "" {
			none.Reason = "No casting attempt of this character is pending." + hint
		}
		return none, nil
	}
	prepared, err := e.previewActorAction(ctx, campaignID, game.ActionIntent{Kind: kind, EntryID: attempt})
	if err != nil {
		return nil, err
	}
	return prepared.Preview, nil
}
