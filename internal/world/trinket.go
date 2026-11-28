package world

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
)

// The optional creation trinket happens in two confirmations, because row 47's
// choice depends on the die. The first rolls and saves the die. The second is
// creation itself: it grants the saved row, with any choice, to the new
// character in the creation transaction. Not taking a saved roll grants
// nothing and keeps the die, so it can't be rolled again.

var (
	// ErrTrinketRefresh means the preview no longer matches the saved state.
	ErrTrinketRefresh = errors.New("the trinket roll changed; reload it and confirm again")
	// ErrTrinketRequestConflict means a request ID was reused for another request.
	ErrTrinketRequestConflict = errors.New("this request ID belongs to a different trinket request")
	// ErrTrinketRolled refuses a second die while one is saved.
	ErrTrinketRolled = errors.New("a trinket roll is already saved; it can't be rolled again")
	// ErrTrinketMissing means the creation named no saved roll of this user.
	ErrTrinketMissing = errors.New("no saved trinket roll matches; a trinket needs its saved die")
	// ErrTrinketGranted refuses a second grant of one roll.
	ErrTrinketGranted = errors.New("this trinket was already granted to a created character")
	// ErrTrinketChoice means row 47's choice is missing or unlisted, or another
	// row named a choice.
	ErrTrinketChoice = errors.New("invalid trinket choice")
	// ErrTrinketRules keeps the trinket to SRD 5.2.1 character creation.
	ErrTrinketRules = errors.New("a creation trinket needs an SRD 5.2.1 character")
)

// TrinketSelection is the player's choice to take a saved roll at creation. It
// names no row: the saved die does.
type TrinketSelection struct {
	RollID           uuid.UUID
	ExpectedRevision string
	Choice           string
}

// SavedTrinketRoll is one saved die and its row, as its player sees it.
type SavedTrinketRoll struct {
	RollID uuid.UUID `json:"roll_id"`
	// ExpectedRevision is what creation must send to take this roll.
	ExpectedRevision string                `json:"expected_revision"`
	Receipt          srd521.TrinketReceipt `json:"receipt"`
}

// TrinketOffer is the inert preview: whether the user can roll, or the roll
// that is saved and not yet taken.
type TrinketOffer struct {
	RulesVersion string            `json:"rules_version"`
	CanRoll      bool              `json:"can_roll"`
	Reason       string            `json:"reason,omitempty"`
	SourceIDs    []string          `json:"source_ids"`
	Roll         *SavedTrinketRoll `json:"roll,omitempty"`
	// ExpectedRevision is what a roll confirmation must send.
	ExpectedRevision string `json:"expected_revision"`
}

func trinketRevision(kind string, parts ...any) (string, error) {
	data, err := json.Marshal(append(parts, srd521.TrinketSourcePin))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s:%x", kind, sha256.Sum256(data)), nil
}

func savedTrinketRoll(userID, rollID uuid.UUID, die int) (*SavedTrinketRoll, error) {
	row, err := srd521.TrinketForRoll(die)
	if err != nil {
		return nil, err
	}
	revision, err := trinketRevision("trinket-roll-v1", userID, rollID, die)
	if err != nil {
		return nil, err
	}
	return &SavedTrinketRoll{RollID: rollID, ExpectedRevision: revision, Receipt: row.Receipt("")}, nil
}

// ReadTrinketOffer previews the optional roll. It rolls and writes nothing.
func ReadTrinketOffer(ctx context.Context, database statedb.DBTX, userID uuid.UUID) (*TrinketOffer, error) {
	var granted int
	var pending pgtype.UUID
	var die pgtype.Int4
	var source pgtype.Text
	err := database.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM srd521_creation_trinkets WHERE user_id=$1 AND granted_at IS NOT NULL),
		p.id, p.die, p.source_sha256
		FROM (SELECT 1) one LEFT JOIN srd521_creation_trinkets p ON p.user_id=$1 AND p.granted_at IS NULL`, userID).Scan(&granted, &pending, &die, &source)
	if err != nil {
		return nil, fmt.Errorf("read creation trinket: %w", err)
	}
	revision, err := trinketRevision("trinket-offer-v1", userID, granted, dbutil.FromPgtype(pending))
	if err != nil {
		return nil, err
	}
	offer := &TrinketOffer{RulesVersion: "srd-5.2.1", CanRoll: !pending.Valid, SourceIDs: []string{srd521.TrinketSourceID}, ExpectedRevision: revision}
	if !pending.Valid {
		return offer, nil
	}
	offer.Reason = "Your roll is saved. Take it with the next character you create, or leave it; it can't be rolled again."
	if source.String != srd521.TrinketSourcePin {
		offer.Reason = "The saved roll was made from another source version and needs adjudication."
		return offer, nil
	}
	offer.Roll, err = savedTrinketRoll(userID, dbutil.FromPgtype(pending), int(die.Int32))
	if err != nil {
		return nil, err
	}
	return offer, nil
}

// ConfirmTrinketRoll rolls the d100 once and saves it. The same request ID
// returns the saved die without rolling, also after it was granted.
func ConfirmTrinketRoll(ctx context.Context, pool interface {
	Begin(context.Context) (pgx.Tx, error)
}, userID, requestID uuid.UUID, expectedRevision string, dice srd521.Dice) (*SavedTrinketRoll, error) {
	if userID == uuid.Nil || requestID == uuid.Nil || expectedRevision == "" {
		return nil, ErrTrinketRefresh
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin trinket roll: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	// One roll confirmation per user runs at a time.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('srd521-creation-trinket:'||$1::text, 0))`, userID.String()); err != nil {
		return nil, fmt.Errorf("lock trinket roll: %w", err)
	}
	var owner uuid.UUID
	var savedRevision, source string
	var die int
	err = tx.QueryRow(ctx, `SELECT user_id,offer_revision,source_sha256,die FROM srd521_creation_trinkets WHERE id=$1`, requestID).Scan(&owner, &savedRevision, &source, &die)
	switch {
	case err == nil:
		if owner != userID || savedRevision != expectedRevision {
			return nil, ErrTrinketRequestConflict
		}
		if source != srd521.TrinketSourcePin {
			return nil, ErrTrinketRefresh
		}
		return savedTrinketRoll(userID, requestID, die)
	case !errors.Is(err, pgx.ErrNoRows):
		return nil, fmt.Errorf("read trinket roll: %w", err)
	}
	offer, err := ReadTrinketOffer(ctx, tx, userID)
	if err != nil {
		return nil, err
	}
	if !offer.CanRoll {
		return nil, ErrTrinketRolled
	}
	if offer.ExpectedRevision != expectedRevision {
		return nil, ErrTrinketRefresh
	}
	row, err := srd521.RollTrinket(dice)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO srd521_creation_trinkets(id,user_id,offer_revision,source_sha256,die) VALUES($1,$2,$3,$4,$5)`, requestID, userID, expectedRevision, srd521.TrinketSourcePin, row.Roll); err != nil {
		return nil, fmt.Errorf("save trinket roll: %w", err)
	}
	saved, err := savedTrinketRoll(userID, requestID, row.Roll)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit trinket roll: %w", err)
	}
	return saved, nil
}

// CheckTrinketSelection validates that userID can take the selected roll with
// that choice, and returns its row. Creation checks it before any model
// request and again, with lock, in its transaction.
func CheckTrinketSelection(ctx context.Context, database statedb.DBTX, userID uuid.UUID, selection TrinketSelection, lock bool) (srd521.Trinket, error) {
	var die int
	var source string
	var granted bool
	query := `SELECT die,source_sha256,granted_at IS NOT NULL FROM srd521_creation_trinkets WHERE id=$1 AND user_id=$2`
	if lock {
		query += ` FOR UPDATE`
	}
	err := database.QueryRow(ctx, query, selection.RollID, userID).Scan(&die, &source, &granted)
	if errors.Is(err, pgx.ErrNoRows) {
		return srd521.Trinket{}, ErrTrinketMissing
	}
	if err != nil {
		return srd521.Trinket{}, fmt.Errorf("read trinket roll: %w", err)
	}
	if granted {
		return srd521.Trinket{}, ErrTrinketGranted
	}
	saved, err := savedTrinketRoll(userID, selection.RollID, die)
	if err != nil {
		return srd521.Trinket{}, err
	}
	if source != srd521.TrinketSourcePin || saved.ExpectedRevision != selection.ExpectedRevision {
		return srd521.Trinket{}, ErrTrinketRefresh
	}
	row, err := srd521.TrinketForRoll(die)
	if err != nil {
		return srd521.Trinket{}, err
	}
	if err := row.ValidateChoice(selection.Choice); err != nil {
		return srd521.Trinket{}, fmt.Errorf("%w: %w", ErrTrinketChoice, err)
	}
	return row, nil
}

// grantTrinket gives the saved row to the character being created. It runs in
// the creation transaction, after the opening scene's history is saved, and
// puts the public receipt on that history entry.
func grantTrinket(ctx context.Context, queries statedb.Querier, tx statedb.DBTX, userID, campaignID uuid.UUID, characterID pgtype.UUID, selection TrinketSelection) error {
	row, err := CheckTrinketSelection(ctx, tx, userID, selection, true)
	if err != nil {
		return err
	}
	identity := map[string]any{"id": row.ID, "die": row.Roll}
	description := fmt.Sprintf("A Tiny trinket: SRD 5.2.1 Trinkets table, roll %s.", row.Printed)
	if selection.Choice != "" {
		identity["choice"] = selection.Choice
		description += fmt.Sprintf(" It sounds as if it is filled with %s.", selection.Choice)
	}
	properties, err := json.Marshal(map[string]any{"srd521_trinket": identity, "size": srd521.TrinketSize})
	if err != nil {
		return fmt.Errorf("encode trinket: %w", err)
	}
	if _, err := queries.CreateItem(ctx, statedb.CreateItemParams{CampaignID: dbutil.ToPgtype(campaignID), PlayerCharacterID: characterID, Name: row.Description, Description: pgtype.Text{String: description, Valid: true}, ItemType: "misc", Rarity: "common", Quantity: 1, Properties: properties}); err != nil {
		return fmt.Errorf("grant trinket: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE srd521_creation_trinkets SET granted_at=clock_timestamp(),choice=$2,campaign_id=$3 WHERE id=$1`, selection.RollID, selection.Choice, campaignID); err != nil {
		return fmt.Errorf("save trinket grant: %w", err)
	}
	// The history reader takes the engine's tool call field names.
	call, err := json.Marshal([]map[string]any{{"Tool": TrinketTool, "Result": map[string]any{"receipt": row.Receipt(selection.Choice)}}})
	if err != nil {
		return fmt.Errorf("encode trinket history: %w", err)
	}
	tag, err := tx.Exec(ctx, `UPDATE session_logs SET tool_calls=tool_calls||$2::jsonb WHERE campaign_id=$1 AND turn_number=1`, campaignID, call)
	if err != nil {
		return fmt.Errorf("save trinket history: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("save trinket history: the opening history entry is missing")
	}
	return nil
}

// TrinketTool names the granted trinket's receipt in public history.
const TrinketTool = "srd_trinket"
