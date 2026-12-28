package engine

import (
	"context"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// leaveContainer takes an item that somebody draws out of the Efficient Quiver it is in.
func leaveContainer(ctx context.Context, tx pgx.Tx, campaign, actor, item uuid.UUID) error {
	_, err := tx.Exec(ctx, `UPDATE items SET properties=jsonb_set(properties,ARRAY[$4::text],(properties->$4::text)-$3::uuid::text),updated_at=clock_timestamp()
 WHERE campaign_id=$1 AND player_character_id=$2 AND jsonb_typeof(properties->$4::text)='array' AND properties->$4::text ? $3::uuid::text`, campaign, actor, item, srd521.BackpackContentsKey)
	return err
}

// confirmRift opens the gate between two extradimensional spaces: they are gone with all
// that was in them, and the character and whoever is close by are somewhere on the Astral
// Plane. It returns where they are.
func confirmRift(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, rift *game.RiftPlan) (string, error) {
	tag, err := tx.Exec(ctx, `DELETE FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND id=ANY($3)`, campaign, actor, rift.Lost)
	if err != nil {
		return "", err
	}
	if tag.RowsAffected() != int64(len(rift.Lost)) {
		return "", ErrActionRefresh
	}
	to, err := game.UnknownPlace(ctx, tx, campaign, srd521.AstralPlane)
	if err != nil {
		return "", err
	}
	if err := game.MakeTrip(ctx, tx, campaign, actor, to.ID, rift.Who); err != nil {
		return "", err
	}
	with := ""
	if len(rift.Who) > 0 {
		with = ", and with you everybody who was close by"
	}
	return fmt.Sprintf(" Both tear open and are gone with everything in them. A gate to the Astral Plane pulls you in%s, and closes. You are at %s.", with, to.Name), nil
}
