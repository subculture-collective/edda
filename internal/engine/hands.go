package engine

import (
	"context"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// confirmHands saves a previewed change of what the character holds. The
// caller has spent what it costs in an encounter. Letting go of a weapon ends
// Shillelagh on it.
func confirmHands(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, prepared *game.StoredAction) (*srd521.EquipmentReceipt, string, error) {
	change := prepared.Equipment
	if change == nil {
		return nil, "", ErrActionRefresh
	}
	tag, err := tx.Exec(ctx, `UPDATE items SET equipped=$1,properties=CASE WHEN $1 THEN properties ELSE properties-'`+srd521.ShillelaghKey+`' END,updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 AND player_character_id=$4 AND equipped=$5 AND quantity>0`, change.EquippedAfter, change.ItemID, campaignID, pc.ID, change.EquippedBefore)
	if err != nil {
		return nil, "", err
	}
	if tag.RowsAffected() != 1 {
		return nil, "", ErrActionRefresh
	}
	text := fmt.Sprintf("You put the %s away.", prepared.Hands.Name)
	if prepared.Hands.Hold {
		text = fmt.Sprintf("You take the %s in hand.", prepared.Hands.Name)
	}
	if prepared.Hands.EndsShillelagh {
		text += " Shillelagh ends."
	}
	return change, text, nil
}
