package engine

import (
	"context"
	"errors"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func sendingActor(ctx context.Context, tx pgx.Tx, campaign, owner, actor uuid.UUID) (domain.PlayerCharacter, error) {
	_, pc, err := game.ReadActionSnapshot(ctx, tx, campaign, actor, owner, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return pc, ErrRulingNotFound
	}
	if err != nil {
		return pc, err
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || pc.CurrentLocationID == nil || pc.Status != "active" || sheet.Spellcasting == nil ||
		!slices.ContainsFunc(sheet.Spellcasting.Spells, func(s srd521.Spell) bool { return s.ID == srd521.SendingSpell && s.Prepared && s.Playable }) {
		return pc, ErrRulingNotFound
	}
	return pc, nil
}

func (e *Engine) SetSendingContact(ctx context.Context, campaign, owner, actor uuid.UUID, c game.SendingContact) error {
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return err
	}
	defer done()
	pc, err := sendingActor(ctx, tx, campaign, owner, actor)
	if err != nil {
		return err
	}
	if !c.Valid() {
		return RulingRefusal{Reason: "Invalid Sending contact ruling."}
	}
	target, to, err := game.SendingKnownCreature(ctx, tx, campaign, actor, c.Recipient, true)
	if err != nil {
		return err
	}
	if target == nil {
		return ErrRulingNotFound
	}
	if c.Witness != uuid.Nil {
		witness, _, err := game.SendingKnownCreature(ctx, tx, campaign, actor, c.Witness, true)
		if err != nil {
			return err
		}
		if witness == nil {
			return ErrRulingNotFound
		}
	}
	now, err := game.ReadSpellClock(ctx, tx, campaign)
	if err != nil {
		return err
	}
	s := game.ReadSending(pc.Stats)
	s.Contact = &game.SendingRuling{SendingContact: c, Scene: *pc.CurrentLocationID, To: to, At: now}
	s.Draft = ""
	if err := saveSpellEnvelope(ctx, tx, campaign, actor, game.SendingStateKey, s); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (e *Engine) SetSendingDraft(ctx context.Context, campaign, owner, actor uuid.UUID, text string) error {
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return err
	}
	defer done()
	pc, err := sendingActor(ctx, tx, campaign, owner, actor)
	if err != nil {
		return err
	}
	s := game.ReadSending(pc.Stats)
	if !game.ValidSending(text) || s.Contact == nil {
		return RulingRefusal{Reason: "Sending requires an authorized contact and a nonempty message of at most 25 words."}
	}
	s.Draft = text
	if err := saveSpellEnvelope(ctx, tx, campaign, actor, game.SendingStateKey, s); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (e *Engine) GMSendingDelivery(ctx context.Context, campaign, owner, actor, recipient, cast uuid.UUID, reply *string) (*game.SendingReceipt, error) {
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return nil, err
	}
	defer done()
	pc, err := sendingActor(ctx, tx, campaign, owner, actor)
	if err != nil {
		return nil, err
	}
	s := game.ReadSending(pc.Stats)
	d := s.Last
	if d == nil || d.Cast != cast || d.Recipient != recipient {
		return nil, ErrRulingNotFound
	}
	if reply != nil && !(d.Reply != "" && d.Reply == *reply) {
		now, err := game.ReadSpellClock(ctx, tx, campaign)
		if err != nil {
			return nil, err
		}
		if d.Reply != "" || !game.ValidSending(*reply) {
			return nil, RulingRefusal{Reason: "An immediate reply is no longer available."}
		}
		if err := sendingRecipientInstant(ctx, tx, campaign, actor, d, now); err != nil {
			return nil, err
		}
		d.Reply = *reply
		if err := saveSpellEnvelope(ctx, tx, campaign, actor, game.SendingStateKey, s); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &game.SendingReceipt{Whisper: d.Whisper, Reply: d.Reply, PerceivedSender: d.PerceivedSender}, nil
}

func sendingRecipientInstant(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, d *game.SendingDelivery, now int) error {
	var turn int
	if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(turn_number),0) FROM session_logs WHERE campaign_id=$1`, campaign).Scan(&turn); err != nil {
		return err
	}
	if now != d.SentAt || turn != d.Turn {
		return RulingRefusal{Reason: "The immediate Sending response window has closed."}
	}
	target, to, err := game.SendingKnownCreature(ctx, tx, campaign, actor, d.Recipient, true)
	if err != nil {
		return err
	}
	if target == nil || to != d.To {
		return ErrRulingNotFound
	}
	return nil
}

// BlockSending is the actual controller's choice for the exact envelope, not
// a caster-set preference or a free-form GM declaration about a future cast.
func (e *Engine) BlockSending(ctx context.Context, campaign, owner, actor, recipient, cast uuid.UUID) error {
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return err
	}
	defer done()
	pc, err := sendingActor(ctx, tx, campaign, owner, actor)
	if err != nil {
		return err
	}
	s := game.ReadSending(pc.Stats)
	d := s.Last
	if d == nil || d.Cast != cast || d.Recipient != recipient {
		return ErrRulingNotFound
	}
	if current := s.Blocks[recipient]; current.Cast == cast {
		return tx.Commit(ctx)
	}
	now, err := game.ReadSpellClock(ctx, tx, campaign)
	if err != nil {
		return err
	}
	if err := sendingRecipientInstant(ctx, tx, campaign, actor, d, now); err != nil {
		return err
	}
	if s.Blocks == nil {
		s.Blocks = make(map[uuid.UUID]game.SendingBlock)
	}
	s.Blocks[recipient] = game.SendingBlock{Cast: cast, StartsAt: now, ExpiresAt: now + srd521.SendingBlockSeconds}
	if err := saveSpellEnvelope(ctx, tx, campaign, actor, game.SendingStateKey, s); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
