package game

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// The kinds of srd521_economy_records. Every one but a lifestyle choice is a
// fact only the GM declares.
const (
	RecordCharge          = "charge"
	RecordOffer           = "offer"
	RecordValuable        = "valuable"
	RecordLifestylePeriod = "lifestyle-period"
	RecordLifestyleChoice = "lifestyle-choice"
	RecordInclusionMark   = "inclusion-mark"
	// RecordMagicPolicy, while open, lets magic items be bought and sold.
	RecordMagicPolicy = "magic-item-policy"
)

// EconomyRecord is one saved GM fact or lifestyle choice.
type EconomyRecord struct {
	ID          uuid.UUID       `json:"id"`
	Kind        string          `json:"kind"`
	CharacterID *uuid.UUID      `json:"actor_id,omitempty"`
	Subject     string          `json:"-"`
	Status      string          `json:"status"`
	Facts       json.RawMessage `json:"facts"`
	// Guide is the rarity value of a magic offer. Only the ruling that opens the
	// offer returns it, to the GM; it is never saved or shown to a player.
	Guide *srd521.MagicValueGuide `json:"guide,omitempty"`
}

// ChargeFacts is one exact amount the GM asks one character to pay.
type ChargeFacts struct {
	Deckhand *DeckhandOffer `json:"deckhand,omitempty"`
	Service  *ServiceOffer  `json:"service,omitempty"`
	// Story is set when the storyteller asked for the payment. The next story
	// turn withdraws it unless it asks again.
	Story   bool   `json:"story,omitempty"`
	PriceCP int64  `json:"price_cp"`
	Label   string `json:"label"`
}

const maxChargeLabel = 80

// Validate requires a positive price and a short printable label.
func (f *ChargeFacts) Validate() error {
	f.Label = strings.TrimSpace(f.Label)
	if f.PriceCP <= 0 || f.PriceCP > srd521.MaxCoinPriceCP {
		return errors.New("price_cp must be a positive whole number of Copper Pieces")
	}
	if f.Label == "" || utf8.RuneCountInString(f.Label) > maxChargeLabel || strings.IndexFunc(f.Label, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 {
		return fmt.Errorf("label must be 1 to %d printable characters", maxChargeLabel)
	}
	return nil
}

// OfferFacts is one deal the GM offers at one location (the scene): the other
// party sells or buys one item identity. Identity is a catalogue variant ID or,
// for a recorded valuable, "valuable:" and that record's ID.
type OfferFacts struct {
	LocationID uuid.UUID `json:"location_id"`
	Direction  string    `json:"direction"`
	Identity   string    `json:"identity"`
	// PriceCP is the GM's price of a magic item, and Base the Equipment it
	// incorporates. Every other identity is priced by its own record or listing
	// and names neither.
	PriceCP int64  `json:"price_cp,omitempty"`
	Base    string `json:"base,omitempty"`
	// Story is set when the storyteller made the offer. A trade doesn't use it
	// up: it stands until the storyteller changes it.
	Story bool `json:"story,omitempty"`
}

// subject identifies an offer without a price of its own.
func (f OfferFacts) subject() string {
	return f.LocationID.String() + "|" + f.Direction + "|" + f.Identity
}

const valuableIdentityPrefix = "valuable:"

// ValuableIdentity is the offer identity of a recorded valuable.
func ValuableIdentity(recordID uuid.UUID) string { return valuableIdentityPrefix + recordID.String() }

// ValuableRecordID reads a valuable offer identity.
func ValuableRecordID(identity string) (uuid.UUID, bool) {
	text, ok := strings.CutPrefix(identity, valuableIdentityPrefix)
	if !ok {
		return uuid.Nil, false
	}
	id, err := uuid.Parse(text)
	return id, err == nil
}

// ValuableFacts records one owned object as a trade good, gem or art object
// worth ValueCP.
type ValuableFacts struct {
	ItemID  uuid.UUID `json:"item_id"`
	Class   string    `json:"class"`
	ValueCP int64     `json:"value_cp"`
}

// LifestylePeriodFacts is the GM's current week or month and its length.
type LifestylePeriodFacts struct {
	Unit string `json:"unit"`
	Days int    `json:"days"`
}

// Validate requires the unit and an explicit day count.
func (f LifestylePeriodFacts) Validate() error {
	if f.Unit != srd521.PeriodWeek && f.Unit != srd521.PeriodMonth {
		return errors.New("unit must be week or month")
	}
	if f.Days < 1 || f.Days > srd521.MaxPeriodDays {
		return fmt.Errorf("days must be a whole number from 1 to %d", srd521.MaxPeriodDays)
	}
	return nil
}

// LifestyleChoiceFacts is a character's recorded choice for one period.
type LifestyleChoiceFacts struct {
	PeriodID  uuid.UUID `json:"period_id"`
	Lifestyle string    `json:"lifestyle"`
}

// InclusionMarkFacts marks one purchase of an Inn Stay per Day or Meal row as
// part of the character's lifestyle in one period.
type InclusionMarkFacts struct {
	PeriodID uuid.UUID `json:"period_id"`
	Row      string    `json:"row"`
}

// OpenEconomyRecord saves one new open record. A nil character makes it the
// whole campaign's.
func OpenEconomyRecord(ctx context.Context, database statedb.DBTX, campaignID uuid.UUID, characterID *uuid.UUID, kind, subject string, facts any) (*EconomyRecord, error) {
	encoded, err := json.Marshal(facts)
	if err != nil {
		return nil, err
	}
	record := &EconomyRecord{Kind: kind, CharacterID: characterID, Subject: subject, Status: "open", Facts: encoded}
	if err := database.QueryRow(ctx, `INSERT INTO srd521_economy_records(campaign_id,character_id,kind,subject,facts) VALUES($1,$2,$3,$4,$5) RETURNING id`, campaignID, characterID, kind, subject, encoded).Scan(&record.ID); err != nil {
		return nil, err
	}
	return record, nil
}

// openRecords reads the campaign's open records of one kind, in ID order.
func openRecords(ctx context.Context, database statedb.DBTX, campaignID uuid.UUID, kind string, lock bool) ([]EconomyRecord, error) {
	locking := ""
	if lock {
		locking = " FOR UPDATE"
	}
	rows, err := database.Query(ctx, `SELECT id,kind,character_id,subject,status,facts FROM srd521_economy_records WHERE campaign_id=$1 AND kind=$2 AND status='open' ORDER BY id`+locking, campaignID, kind)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (EconomyRecord, error) {
		var r EconomyRecord
		err := row.Scan(&r.ID, &r.Kind, &r.CharacterID, &r.Subject, &r.Status, &r.Facts)
		return r, err
	})
}

// forCharacter keeps the records of one character.
func forCharacter(records []EconomyRecord, characterID uuid.UUID) []EconomyRecord {
	out := []EconomyRecord{}
	for _, r := range records {
		if r.CharacterID != nil && *r.CharacterID == characterID {
			out = append(out, r)
		}
	}
	return out
}

// OpenRecords reads the campaign's open records of one kind.
func OpenRecords(ctx context.Context, database statedb.DBTX, campaignID uuid.UUID, kind string, lock bool) ([]EconomyRecord, error) {
	return openRecords(ctx, database, campaignID, kind, lock)
}

// LifestyleState is the open period and one character's choice in it.
type LifestyleState struct {
	Period EconomyRecord
	Facts  LifestylePeriodFacts
	Choice *LifestyleChoiceFacts
	// ChoiceRecord is the saved choice, when there is one.
	ChoiceRecord *EconomyRecord
}

// ReadLifestyle returns nil when the GM has no period open.
func ReadLifestyle(ctx context.Context, database statedb.DBTX, campaignID, characterID uuid.UUID, lock bool) (*LifestyleState, error) {
	periods, err := openRecords(ctx, database, campaignID, RecordLifestylePeriod, lock)
	if err != nil || len(periods) == 0 {
		return nil, err
	}
	state := &LifestyleState{Period: periods[0]}
	if err := json.Unmarshal(periods[0].Facts, &state.Facts); err != nil {
		return nil, err
	}
	choices, err := openRecords(ctx, database, campaignID, RecordLifestyleChoice, lock)
	if err != nil {
		return nil, err
	}
	for _, r := range forCharacter(choices, characterID) {
		if r.Subject != state.Period.ID.String() {
			continue
		}
		var facts LifestyleChoiceFacts
		if err := json.Unmarshal(r.Facts, &facts); err != nil {
			return nil, err
		}
		record := r
		state.Choice, state.ChoiceRecord = &facts, &record
	}
	return state, nil
}

// readInclusionMarks returns the character's unused marks for the period.
func readInclusionMarks(ctx context.Context, database statedb.DBTX, campaignID, characterID, periodID uuid.UUID, lock bool) (map[string]EconomyRecord, error) {
	records, err := openRecords(ctx, database, campaignID, RecordInclusionMark, lock)
	if err != nil {
		return nil, err
	}
	marks := map[string]EconomyRecord{}
	for _, r := range forCharacter(records, characterID) {
		var facts InclusionMarkFacts
		if err := json.Unmarshal(r.Facts, &facts); err != nil {
			return nil, err
		}
		if facts.PeriodID == periodID {
			marks[facts.Row] = r
		}
	}
	return marks, nil
}
