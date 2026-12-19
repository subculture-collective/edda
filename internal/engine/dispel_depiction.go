package engine

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (e *Engine) DeclareDispelDepiction(ctx context.Context, campaign, owner uuid.UUID, r game.DispelDepictionRuling) error {
	const reason = "A current known Major Image within 120 feet and a clear path are required."
	if owner == uuid.Nil {
		return ErrRulingNotFound
	}
	if !r.Valid() {
		return RulingRefusal{Reason: reason}
	}
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return err
	}
	defer done()
	c, pc, err := game.ReadActionSnapshot(ctx, tx, campaign, r.Actor, owner, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrRulingNotFound
	}
	if err != nil {
		return err
	}
	now, err := game.ReadSpellClock(ctx, tx, campaign)
	if err != nil {
		return err
	}
	m, err := game.ReadKnownDispelDepiction(ctx, tx, c, pc, r, now, true)
	if err != nil {
		return err
	}
	if m == nil {
		return RulingRefusal{Reason: reason}
	}
	var revision time.Time
	if err = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&revision); err != nil {
		return err
	}
	raw, err := json.Marshal(game.DispelDepictionAccess{Ruling: r, Revision: revision, Digest: m.Digest()})
	if err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=$5 WHERE campaign_id=$1 AND id=$2`, campaign, pc.ID, game.DispelDepictionKey, raw, revision)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrRulingNotFound
	}
	return tx.Commit(ctx)
}

func confirmDispelDepiction(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, target game.CohortTarget, r *srd521.CohortCastReceipt) error {
	p := target.DispelDepiction
	if p == nil || target.Kind != "depiction-effect" || target.ID != p.Mark.Cast || !p.Access.Ruling.Valid() || p.Mark.InitialSlot() != 3 || r.SlotLevel < 3 {
		return ErrActionRefresh
	}
	// BeginCohortCast saved the acting caster a moment ago. If this is their
	// own concentration, also clear it on the in-memory receipt so no stale
	// source is reported. Other spells and actor rows are not changed.
	if p.Mark.Caster == actor {
		if r.After == nil || r.After.ID != p.Mark.Cast.String() {
			return ErrActionRefresh
		}
		r.After = nil
	}
	mark, err := json.Marshal(p.Mark)
	if err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `UPDATE player_characters
       SET stats=(stats #- '{srd521,casting,concentration}') - $4::text,updated_at=clock_timestamp()
       WHERE campaign_id=$1 AND id=$2 AND stats#>>'{srd521,casting,concentration,id}'=$3
       AND stats->$4::text=$5::jsonb`, campaign, p.Mark.Caster, p.Mark.Cast.String(), srd521.MajorImageMarkKey, mark)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrActionRefresh
	}
	r.SourceIDs = append(r.SourceIDs, srd521.SourceID(srd521.MajorImageSpell))
	r.Dispelled = append(r.Dispelled, srd521.DispelledLink{CastID: p.Mark.Cast.String(), Spell: srd521.MajorImageSpell, RecipientID: target.ID.String()})
	r.Results = append(r.Results, srd521.CohortResult{TargetID: target.ID.String(), Target: target.Name, Outcome: "This Major Image ends."})
	return nil
}
