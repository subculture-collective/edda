package game

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// LivePaidDeckhand resolves the exact settled commitment, not its former
// quote. It contains no authority to board or navigate.
func LivePaidDeckhand(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, scene, payment uuid.UUID) (PaidDeckhandAgreement, string, error) {
	var a PaidDeckhandAgreement
	if !deckhandPayer(c.ID, c.CreatedBy, c.Status, pc, scene) {
		return a, "", ErrDeckhandUnavailable
	}
	var raw []byte
	err := db.QueryRow(ctx, `SELECT operands->'deckhand_agreement' FROM srd521_coin_receipts
WHERE campaign_id=$1 AND character_id=$2 AND action_id=$3 AND kind=$4 AND operands ? 'deckhand_agreement' FOR UPDATE`, c.ID, pc.ID, payment, srd521.CoinPayment).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, "", ErrDeckhandUnavailable
	}
	if err != nil {
		return a, "", err
	}
	if json.Unmarshal(raw, &a) != nil || a.ChargeID == uuid.Nil || a.Scene != scene || a.StartsAt < 0 || a.EndsAt-a.StartsAt != deckhandDaySeconds {
		return a, "", ErrDeckhandUnavailable
	}
	if _, err := a.DeckhandOffer.price(); err != nil {
		return a, "", ErrDeckhandUnavailable
	}
	now, err := ReadSpellClock(ctx, db, c.ID)
	if err != nil {
		return a, "", err
	}
	if now < a.StartsAt || now >= a.EndsAt {
		return a, "", ErrDeckhandUnavailable
	}
	rev, err := deckhandNPC(ctx, db, c.ID, scene, a.NPC, true)
	if err != nil {
		return a, "", err
	}
	if !rev.Equal(a.NPCRevision) {
		return a, "", ErrDeckhandUnavailable
	}
	var name string
	err = db.QueryRow(ctx, `SELECT name FROM npcs WHERE id=$1 AND campaign_id=$2`, a.NPC, c.ID).Scan(&name)
	return a, strings.TrimSpace(name), err
}
