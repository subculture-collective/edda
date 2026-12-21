package engine

import (
	"context"
	"errors"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// OwnedInventory contains only the fields needed to select already owned
// items in the trusted terminal. It is not a player record or item ledger.
type OwnedInventory struct {
	Campaign, Actor uuid.UUID
	Items           []OwnedInventoryItem
}

type OwnedInventoryItem struct {
	ID       uuid.UUID
	Name     string
	Quantity int
}

// ReadOwnedInventory reads one explicit active owned actor and its items in the
// same private read-only snapshot. It never picks a default actor.
func (e *Engine) ReadOwnedInventory(ctx context.Context, campaign, owner, actor uuid.UUID) (*OwnedInventory, error) {
	if campaign == uuid.Nil || owner == uuid.Nil || actor == uuid.Nil {
		return nil, ErrRulingNotFound
	}
	pool, ok := e.baseDB.(*pgxpool.Pool)
	if !ok {
		return nil, ErrActionRefresh
	}
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer rollbackTurnTx(tx)
	c, pc, err := game.ReadActionSnapshot(ctx, tx, campaign, actor, owner, false)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrRulingNotFound
	}
	if err != nil {
		return nil, err
	}
	if c.Status != domain.CampaignStatusActive || c.RulesVersion != domain.RulesVersionSRD521 || pc.Status != "active" {
		return nil, ErrRulingNotFound
	}
	cid, pid := dbutil.ToPgtype(campaign), dbutil.ToPgtype(actor)
	rows, err := statedb.New(tx).ListItemsByPlayer(ctx, statedb.ListItemsByPlayerParams{CampaignID: cid, PlayerCharacterID: pid})
	if err != nil {
		return nil, err
	}
	out := &OwnedInventory{Campaign: campaign, Actor: actor}
	for _, item := range rows {
		if item.CampaignID != cid || item.PlayerCharacterID != pid {
			return nil, ErrRulingNotFound
		}
		if id := dbutil.FromPgtype(item.ID); id != uuid.Nil && item.Quantity > 0 {
			out.Items = append(out.Items, OwnedInventoryItem{ID: id, Name: item.Name, Quantity: int(item.Quantity)})
		}
	}
	return out, nil
}
