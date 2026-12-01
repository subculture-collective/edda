package engine

import (
	"context"

	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// focusLedger spends the Monk's Focus Points inside the confirmation
// transaction. Each spend is one guarded write: it commits only while the
// saved count leaves enough points, so a stale or raced confirmation changes
// nothing and refreshes.
type focusLedger struct {
	ctx        context.Context
	tx         pgx.Tx
	campaignID uuid.UUID
	actorID    uuid.UUID
	maximum    int
	before     int
	left       int
}

func newFocusLedger(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, sheet *srd521.CharacterSheet) *focusLedger {
	current, maximum := srd521.FocusLeft(sheet), srd521.FocusPoints(sheet.MonkLevel)
	return &focusLedger{ctx: ctx, tx: tx, campaignID: campaignID, actorID: actorID, maximum: maximum, before: current, left: current}
}

// spend takes n Focus Points.
func (l *focusLedger) spend(n int) error {
	if n < 1 || l.left < n {
		return ErrActionRefresh
	}
	tag, err := l.tx.Exec(l.ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,monk,focus_spent}',to_jsonb(COALESCE((stats#>>'{srd521,monk,focus_spent}')::int,0)+$3::int)),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND COALESCE((stats#>>'{srd521,monk,focus_spent}')::int,0)+$3::int<=$4::int`, db.ToPgUUID(l.actorID), db.ToPgUUID(l.campaignID), n, l.maximum)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrActionRefresh
	}
	l.left -= n
	return nil
}

// spent is what the ledger took, or nil.
func (l *focusLedger) spent() *srd521.FocusSpend {
	if l.left == l.before {
		return nil
	}
	return &srd521.FocusSpend{Before: l.before, After: l.left}
}
