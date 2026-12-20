package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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

func confirmDispelDepiction(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, target game.CohortTarget, higher bool, sheet *srd521.CharacterSheet, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	p := target.DispelDepiction
	if p == nil || target.Kind != "depiction-effect" || target.ID != p.Mark.Cast || !p.Access.Ruling.Valid() || p.Mark.InitialSlot() < 3 || !higher && p.Mark.InitialSlot() > 3 || r.SlotLevel < 3 {
		return ErrActionRefresh
	}
	if p.Mark.InitialSlot() > r.SlotLevel {
		check, err := srd521.ResolveCheck(sheet, srd521.Check{Kind: srd521.AbilityCheck, Ability: sheet.Spellcasting.Ability}, srd521.Difficulty{Value: 10 + p.Mark.InitialSlot(), OutcomeKnown: true}, dice)
		if err != nil {
			return err
		}
		saved := check.PlayerReceipt()
		r.DispelChecks = append(r.DispelChecks, srd521.DispelCheck{CastID: p.Mark.Cast.String(), Spell: srd521.MajorImageSpell, Check: saved})
		if !check.Success() {
			r.Results = append(r.Results, srd521.CohortResult{TargetID: target.ID.String(), Target: target.Name, Outcome: fmt.Sprintf("Dispel Magic check total %d failed; the image remains.", saved.Total)})
			return nil
		}
	}
	mark, err := json.Marshal(p.Mark)
	if err != nil {
		return err
	}
	var tagRows int64
	if p.Mark.Permanent() {
		tag, err := tx.Exec(ctx, `UPDATE player_characters SET stats=stats #- ARRAY[$3::text,$4::text],updated_at=clock_timestamp()
            WHERE campaign_id=$1 AND id=$2 AND stats#>ARRAY[$3::text,$4::text]=$5::jsonb`, campaign, p.Mark.Caster, srd521.MajorImagePermanentKey, p.Mark.Cast.String(), mark)
		if err != nil {
			return err
		}
		tagRows = tag.RowsAffected()
	} else {
		// A caster's own transient image updates the in-memory receipt too.
		if p.Mark.Caster == actor {
			if r.After == nil || r.After.ID != p.Mark.Cast.String() {
				return ErrActionRefresh
			}
			r.After = nil
		}
		tag, err := tx.Exec(ctx, `UPDATE player_characters
            SET stats=(stats #- '{srd521,casting,concentration}') - $4::text,updated_at=clock_timestamp()
            WHERE campaign_id=$1 AND id=$2 AND stats#>>'{srd521,casting,concentration,id}'=$3
              AND stats->$4::text=$5::jsonb`, campaign, p.Mark.Caster, p.Mark.Cast.String(), srd521.MajorImageMarkKey, mark)
		if err != nil {
			return err
		}
		tagRows = tag.RowsAffected()
	}
	if tagRows != 1 {
		return ErrActionRefresh
	}
	r.SourceIDs = append(r.SourceIDs, srd521.SourceID(srd521.MajorImageSpell))
	r.Dispelled = append(r.Dispelled, srd521.DispelledLink{CastID: p.Mark.Cast.String(), Spell: srd521.MajorImageSpell, RecipientID: target.ID.String()})
	r.Results = append(r.Results, srd521.CohortResult{TargetID: target.ID.String(), Target: target.Name, Outcome: "This Major Image ends."})
	return nil
}
