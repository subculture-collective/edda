package game

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// A character's one coin holding lives on the inventory record that already
// holds its Gold Pieces, properties.srd521_gold. That value is the holding's GP
// count; the other four counts are the fields beside it. There is no second GP
// balance, and every other member of the record is preserved.

// coinFields are the record's members, in the order of their denominations.
var coinFields = []struct{ denomination, field string }{
	{"cp", "srd521_cp"}, {"sp", "srd521_sp"}, {"ep", "srd521_ep"}, {"gp", "srd521_gold"}, {"pp", "srd521_pp"},
}

const (
	noCoinRecordReason   = "This character has no recorded coin holding."
	manyCoinRecordReason = "More than one record holds this character's Gold Pieces; it requires adjudication."
	badCoinRecordReason  = "The saved coin record does not hold whole coin counts; it requires adjudication."
)

// CoinHolding is the one coin record and its five counts.
type CoinHolding struct {
	ItemID     uuid.UUID
	Properties []byte
	Coins      srd521.Coins
}

// parseCoinRecord reads the counts. srd521_gold is required; an absent other
// count is zero. A negative, fractional, boolean, quoted or overflowing count
// is refused.
func parseCoinRecord(properties []byte) (srd521.Coins, error) {
	var members map[string]json.RawMessage
	if err := json.Unmarshal(properties, &members); err != nil {
		return srd521.Coins{}, err
	}
	counts := map[string]json.RawMessage{}
	for _, f := range coinFields {
		raw, ok := members[f.field]
		if !ok {
			if f.field == "srd521_gold" {
				return srd521.Coins{}, errors.New("no Gold Piece count")
			}
			continue
		}
		counts[f.denomination] = raw
	}
	encoded, err := json.Marshal(counts)
	if err != nil {
		return srd521.Coins{}, err
	}
	var coins srd521.Coins
	if err := json.Unmarshal(encoded, &coins); err != nil {
		return srd521.Coins{}, err
	}
	return coins, nil
}

// ReadCoinHolding reads the character's one coin record. A nil holding comes
// with the reason it is unavailable.
func ReadCoinHolding(ctx context.Context, database statedb.DBTX, campaignID, characterID uuid.UUID, lock bool) (*CoinHolding, string, error) {
	locking := ""
	if lock {
		locking = " FOR UPDATE"
	}
	rows, err := database.Query(ctx, `SELECT id,properties,quantity FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND quantity>0 AND jsonb_exists(properties,'srd521_gold') ORDER BY id`+locking, campaignID, characterID)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	found := []CoinHolding{}
	quantity := 0
	for rows.Next() {
		var h CoinHolding
		if err := rows.Scan(&h.ItemID, &h.Properties, &quantity); err != nil {
			return nil, "", err
		}
		found = append(found, h)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	switch {
	case len(found) == 0:
		return nil, noCoinRecordReason, nil
	case len(found) > 1 || quantity != 1:
		return nil, manyCoinRecordReason, nil
	}
	holding := found[0]
	if holding.Coins, err = parseCoinRecord(holding.Properties); err != nil {
		return nil, badCoinRecordReason, nil
	}
	return &holding, "", nil
}

// creationPouchName is the name a fixed creation build gives the record. It
// restates the starting GP, so it is shortened once the counts change.
var creationPouchName = regexp.MustCompile(`^Coin Pouch \([0-9]+ GP\)$`)

// WriteCoinHolding saves the new counts on the same record, only while that
// record still holds what was read. It reports whether the record was written.
func WriteCoinHolding(ctx context.Context, database statedb.DBTX, campaignID, characterID uuid.UUID, holding *CoinHolding, after srd521.Coins) (bool, error) {
	if err := after.Validate(); err != nil {
		return false, err
	}
	counts := map[string]int64{}
	for _, f := range coinFields {
		counts[f.field], _ = after.Count(f.denomination)
	}
	encoded, err := json.Marshal(counts)
	if err != nil {
		return false, err
	}
	var name string
	if err := database.QueryRow(ctx, `SELECT name FROM items WHERE id=$1 AND campaign_id=$2`, holding.ItemID, campaignID).Scan(&name); err != nil {
		return false, err
	}
	if creationPouchName.MatchString(name) {
		name = "Coin Pouch"
	}
	tag, err := database.Exec(ctx, `UPDATE items SET properties=properties||$1::jsonb,name=$2,updated_at=clock_timestamp() WHERE id=$3 AND campaign_id=$4 AND player_character_id=$5 AND quantity=1 AND properties=$6::jsonb`, encoded, name, holding.ItemID, campaignID, characterID, holding.Properties)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}
