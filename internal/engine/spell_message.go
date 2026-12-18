package engine

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func saveMessageState(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, s game.MessageState) error {
	return saveSpellEnvelope(ctx, tx, campaign, actor, game.MessageStateKey, s)
}

func saveSpellEnvelope(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, key string, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2`, campaign, actor, key, raw)
	return err
}

func (e *Engine) messageActor(ctx context.Context, tx pgx.Tx, campaign, owner, actor uuid.UUID) (domain.PlayerCharacter, error) {
	_, pc, err := game.ReadActionSnapshot(ctx, tx, campaign, actor, owner, true)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return pc, ErrRulingNotFound
		}
		return pc, err
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || pc.CurrentLocationID == nil || pc.Status != "active" || srd521.RangerCohortLevel(sheet) < 2 ||
		sheet.Spellcasting == nil || !slices.ContainsFunc(sheet.Spellcasting.Spells, func(s srd521.Spell) bool { return s.ID == srd521.MessageSpell && s.Prepared && s.Playable }) {
		return pc, ErrRulingNotFound
	}
	return pc, nil
}

func (e *Engine) SetMessagePath(ctx context.Context, campaign, owner, actor uuid.UUID, p game.MessagePathInput) error {
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return err
	}
	defer done()
	pc, err := e.messageActor(ctx, tx, campaign, owner, actor)
	if err != nil {
		return err
	}
	if !p.Valid() {
		return RulingRefusal{Reason: "Invalid Message path ruling."}
	}
	now, err := game.ReadSpellClock(ctx, tx, campaign)
	if err != nil {
		return err
	}
	var allowed bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM npcs n WHERE n.id=$1 AND n.campaign_id=$2 AND n.location_id=$3 AND n.alive AND EXISTS(SELECT 1 FROM session_logs l WHERE l.campaign_id=n.campaign_id AND n.id=ANY(l.npcs_involved)))`, p.Recipient, campaign, *pc.CurrentLocationID).Scan(&allowed)
	if err != nil {
		return err
	}
	if !allowed {
		return ErrRulingNotFound
	}
	s := game.ReadMessageState(pc.Stats)
	s.Path = &game.MessagePath{MessagePathInput: p, Scene: *pc.CurrentLocationID, At: now}
	// A new recipient/path needs explicit caster approval of a new draft.
	s.Draft = ""
	if err = saveMessageState(ctx, tx, campaign, actor, s); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (e *Engine) SetMessageDraft(ctx context.Context, campaign, owner, actor uuid.UUID, text string) error {
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return err
	}
	defer done()
	pc, err := e.messageActor(ctx, tx, campaign, owner, actor)
	if err != nil {
		return err
	}
	s := game.ReadMessageState(pc.Stats)
	if !game.ValidWhisper(text) || s.Path == nil {
		return RulingRefusal{Reason: "Message requires a valid draft and a trusted recipient path."}
	}
	s.Draft = text
	if err = saveMessageState(ctx, tx, campaign, actor, s); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// GMMessageDelivery returns a real delivered whisper only to its NPC controller
// (the authorized campaign GM), and accepts an explicit reply, never a default.
func (e *Engine) GMMessageDelivery(ctx context.Context, campaign, owner, actor, recipient, cast uuid.UUID, reply *string) (*game.MessageDelivery, error) {
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return nil, err
	}
	defer done()
	pc, err := e.messageActor(ctx, tx, campaign, owner, actor)
	if err != nil {
		return nil, err
	}
	s := game.ReadMessageState(pc.Stats)
	d := s.Last
	if d == nil || d.Cast != cast || d.Recipient != recipient || d.Scene != *pc.CurrentLocationID {
		return nil, ErrRulingNotFound
	}
	if reply != nil && d.Reply == *reply && d.Reply != "" {
		if err := tx.Commit(ctx); err != nil {
			return nil, err
		}
		return d, nil
	}
	if reply != nil {
		now, err := game.ReadSpellClock(ctx, tx, campaign)
		if err != nil {
			return nil, err
		}
		if !game.ValidWhisper(*reply) || now < d.SentAt || now >= d.ExpiresAt || d.Reply != "" && d.Reply != *reply {
			return nil, RulingRefusal{Reason: "That reply is unavailable."}
		}
		var recipientPresent bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM npcs WHERE id=$1 AND campaign_id=$2 AND location_id=$3 AND alive AND hp>0)`, recipient, campaign, d.Scene).Scan(&recipientPresent); err != nil {
			return nil, err
		}
		if !recipientPresent {
			return nil, ErrRulingNotFound
		}
		if d.Reply == "" {
			d.Reply = *reply
			if err = saveMessageState(ctx, tx, campaign, actor, s); err != nil {
				return nil, err
			}
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	return d, nil
}
