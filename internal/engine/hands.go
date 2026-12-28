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
	if prepared.Hands.Hold {
		if err := leaveContainer(ctx, tx, campaignID, pc.ID, uuid.MustParse(change.ItemID)); err != nil {
			return nil, "", err
		}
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

// confirmWorn saves a previewed change of a worn magic item. The database
// keeps the character's list of worn items in step with the record.
func confirmWorn(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, prepared *game.StoredAction) (*srd521.EquipmentReceipt, string, error) {
	change := prepared.Equipment
	if change == nil {
		return nil, "", ErrActionRefresh
	}
	tag, err := tx.Exec(ctx, `UPDATE items SET equipped=$1,updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 AND player_character_id=$4 AND equipped=$5 AND quantity=1`, change.EquippedAfter, change.ItemID, campaignID, pc.ID, change.EquippedBefore)
	if err != nil {
		return nil, "", err
	}
	if tag.RowsAffected() != 1 {
		return nil, "", ErrActionRefresh
	}
	text := fmt.Sprintf("You take off the %s.", change.Name)
	stone := prepared.Worn.Item.Family == srd521.IounStoneID
	switch {
	case stone && prepared.Worn.On:
		text = fmt.Sprintf("You toss the %s into the air, and it orbits your head.", change.Name)
	case stone:
		text = fmt.Sprintf("You seize the %s and stow it.", change.Name)
	case prepared.Worn.On:
		text = fmt.Sprintf("You put on the %s.", change.Name)
	}
	if change.ACBefore != change.ACAfter {
		text += fmt.Sprintf(" AC %d to %d.", change.ACBefore, change.ACAfter)
	}
	if !prepared.Worn.On {
		// Disguise Self from a Hat of Disguise ends when the hat comes off.
		tag, err = tx.Exec(ctx, `UPDATE player_characters p SET stats=stats-$3::text,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND EXISTS(SELECT 1 FROM turn_attempts a WHERE a.campaign_id=$2 AND a.id::text=p.stats#>>ARRAY[$3::text,'cast_id'] AND a.final_result#>>'{AppliedToolCalls,0,Result,receipt,charges,item_id}'=$4::text)`, pc.ID, campaignID, srd521.DisguiseMarkKey, change.ItemID)
		if err != nil {
			return nil, "", err
		}
		if tag.RowsAffected() > 0 {
			text += " Its disguise ends."
		}
	}
	return change, text, nil
}
