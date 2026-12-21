package engine

import (
	"context"
	"errors"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// WithdrawBasicMagicOffer withdraws exactly the selected native offer if the
// owner's active actor is still in the selected scene at commit. This is a
// current-scene guard, not proof that the actor has never left and returned.
func (e *Engine) WithdrawBasicMagicOffer(ctx context.Context, campaign, owner, actor, scene, offer uuid.UUID, direction, identity string) error {
	if campaign == uuid.Nil || owner == uuid.Nil || actor == uuid.Nil || scene == uuid.Nil || offer == uuid.Nil {
		return ErrRulingNotFound
	}
	subject, err := basicMagicOfferSubject(scene, direction, identity)
	if err != nil {
		return err
	}

	// The native ruling guard holds the campaign row and turn lock. Locking the
	// same actor row normal travel updates serializes context verification with
	// movement on other connections too; we hold it through history and commit.
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return err
	}
	defer done()
	if err := lockBasicMagicOfferScene(ctx, tx, campaign, owner, actor, scene); err != nil {
		return err
	}

	// Never substitute a newer record by subject alone. Its UUID must match.
	tag, err := tx.Exec(ctx, `UPDATE srd521_economy_records SET status='withdrawn', updated_at=clock_timestamp()
   WHERE id=$1 AND campaign_id=$2 AND kind=$3 AND character_id IS NULL AND subject=$4 AND status='open'`,
		offer, campaign, game.RecordOffer, subject)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrRulingNotFound
	}
	return recordRuling(ctx, tx, campaign, "gm_economy", map[string]string{"kind": game.RecordOffer, "change": "withdrawn"}, "GM ruling: withdrew a trade offer.")
}

// lockBasicMagicOfferScene revalidates the selected live scene inside a native
// ruling transaction. It must be held until the transaction commits.
func lockBasicMagicOfferScene(ctx context.Context, tx pgx.Tx, campaign, owner, actor, scene uuid.UUID) error {
	var locked uuid.UUID
	err := tx.QueryRow(ctx, `SELECT pc.id FROM player_characters pc
   JOIN campaigns c ON c.id=pc.campaign_id
   JOIN locations l ON l.id=pc.current_location_id AND l.campaign_id=c.id
   WHERE c.id=$1 AND c.created_by=$2 AND c.status='active'
     AND pc.id=$3 AND pc.user_id=$2 AND pc.status='active' AND l.id=$4
   FOR UPDATE OF pc`, campaign, owner, actor, scene).Scan(&locked)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrRulingNotFound
	}
	if err != nil {
		return err
	}

	return nil
}
