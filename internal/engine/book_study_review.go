package engine

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type reviewableBook struct {
	item, purchase uuid.UUID
	name           string
}

// BookStudyReview is an opaque, local-only snapshot. Clients may render the
// GM's numbered choices and whether a ruling exists, never receipt or rule IDs.
type BookStudyReview struct {
	campaign, owner, actor uuid.UUID
	actorName              string
	updated                time.Time
	prior                  uuid.UUID
	books                  []reviewableBook
}

func (r *BookStudyReview) Options() (actor string, books []string, replaces bool) {
	if r == nil {
		return "", nil, false
	}
	for _, book := range r.books {
		books = append(books, book.name)
	}
	return r.actorName, books, r.prior != uuid.Nil
}

func (r *BookStudyReview) InScope(campaign, owner, actor uuid.UUID) bool {
	return r != nil && campaign != uuid.Nil && owner != uuid.Nil && actor != uuid.Nil &&
		r.campaign == campaign && r.owner == owner && r.actor == actor
}

func (r *BookStudyReview) Matches(fresh *BookStudyReview, choice int) bool {
	return r != nil && fresh.InScope(r.campaign, r.owner, r.actor) &&
		fresh.actorName == r.actorName && fresh.updated.Equal(r.updated) && fresh.prior == r.prior &&
		choice > 0 && choice <= len(r.books) && choice <= len(fresh.books) &&
		r.books[choice-1] == fresh.books[choice-1]
}

func bookPriorMarker(pc domain.PlayerCharacter) (uuid.UUID, error) {
	var saved struct {
		Book json.RawMessage `json:"srd521_book_check"`
	}
	if err := json.Unmarshal(pc.Stats, &saved); err != nil {
		return uuid.Nil, conflict("The current Book ruling could not be verified.")
	}
	if saved.Book == nil {
		return uuid.Nil, nil
	}
	var prior game.BookConsultation
	if err := json.Unmarshal(saved.Book, &prior); err != nil || prior.Actor != pc.ID || prior.Item == uuid.Nil || prior.ID == uuid.Nil {
		return uuid.Nil, conflict("The current Book ruling could not be verified.")
	}
	if _, ok := prior.BookStudy.Roll(); !ok {
		return uuid.Nil, conflict("The current Book ruling could not be verified.")
	}
	return prior.ID, nil
}

func readBookStudyActor(ctx context.Context, tx pgx.Tx, campaign, owner, actor uuid.UUID, lock bool) (domain.PlayerCharacter, error) {
	c, pc, err := game.ReadActionSnapshot(ctx, tx, campaign, actor, owner, lock)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.PlayerCharacter{}, ErrRulingNotFound
	}
	if err != nil {
		return domain.PlayerCharacter{}, err
	}
	if c.Status != domain.CampaignStatusActive || c.RulesVersion != domain.RulesVersionSRD521 || pc.Status != "active" {
		return domain.PlayerCharacter{}, ErrRulingNotFound
	}
	return pc, nil
}

// reviewedBooks reads the real purchase ledger, not a display name or an
// acquisition property alone. A confirmation locks only the reviewed item.
func reviewedBooks(ctx context.Context, tx pgx.Tx, campaign, actor, item uuid.UUID, lock bool) ([]reviewableBook, error) {
	query := `SELECT i.id,i.name,r.action_id,i.properties,i.item_type,i.rarity,i.equipped,i.quantity
	  FROM items i JOIN srd521_coin_receipts r ON r.campaign_id=i.campaign_id AND r.character_id=i.player_character_id
		AND r.action_id::text=i.properties#>>'{srd521_acquisition,receipt}'
		AND r.operands->>'granted_item_id'=i.id::text AND r.operands->>'price_cp'='2500' AND r.kind='trade-buy'
	  WHERE i.campaign_id=$1 AND i.player_character_id=$2 AND ($3::uuid IS NULL OR i.id=$3)
		AND i.properties->>'srd521_item'=$4 AND i.properties#>>'{srd521_acquisition,kind}'='purchase'
		AND i.properties#>>'{srd521_acquisition,price_cp}'='2500'
	  ORDER BY i.name,i.id`
	if lock {
		query += " FOR UPDATE OF i"
	}
	var selected any
	if item != uuid.Nil {
		selected = item
	}
	rows, err := tx.Query(ctx, query, campaign, actor, selected, srd521.EquipmentIdentityForSlug("book"))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var books []reviewableBook
	for rows.Next() {
		var book reviewableBook
		var raw []byte
		var kind, rarity string
		var equipped bool
		var quantity int
		if err := rows.Scan(&book.item, &book.name, &book.purchase, &raw, &kind, &rarity, &equipped, &quantity); err != nil {
			return nil, err
		}
		if game.OrdinaryBook(raw, kind, rarity, equipped, quantity) {
			books = append(books, book)
		}
	}
	return books, rows.Err()
}

// ReadBookStudyReview reads one explicitly selected active owned actor and
// exact purchased books in one snapshot without acquiring the write lane.
func (e *Engine) ReadBookStudyReview(ctx context.Context, campaign, owner, actor uuid.UUID) (*BookStudyReview, error) {
	if owner == uuid.Nil || campaign == uuid.Nil || actor == uuid.Nil {
		return nil, ErrRulingNotFound
	}
	if e.turnDB == nil {
		return nil, ErrActionRefresh
	}
	tx, err := e.turnDB.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer rollbackTurnTx(tx)
	if _, err = tx.Exec(ctx, "SET TRANSACTION ISOLATION LEVEL REPEATABLE READ READ ONLY"); err != nil {
		return nil, err
	}
	pc, err := readBookStudyActor(ctx, tx, campaign, owner, actor, false)
	if err != nil {
		return nil, err
	}
	prior, err := bookPriorMarker(pc)
	if err != nil {
		return nil, err
	}
	books, err := reviewedBooks(ctx, tx, campaign, actor, uuid.Nil, false)
	if err != nil {
		return nil, err
	}
	return &BookStudyReview{campaign: campaign, owner: owner, actor: actor, actorName: pc.Name, updated: pc.UpdatedAt, prior: prior, books: books}, nil
}

type expectedBookStudy struct {
	updated time.Time
	prior   uuid.UUID
	book    reviewableBook
}

// DeclareReviewedBookCheck uses the same native writer as legacy signed HTTP,
// but refuses stale review state before touching the ruling or its history.
func (e *Engine) DeclareReviewedBookCheck(ctx context.Context, campaign, owner, actor uuid.UUID, review *BookStudyReview, choice int, study srd521.BookStudy) error {
	if !review.InScope(campaign, owner, actor) || choice < 1 || choice > len(review.books) {
		return ErrRulingNotFound
	}
	book := review.books[choice-1]
	expected := expectedBookStudy{updated: review.updated, prior: review.prior, book: book}
	return e.declareBookCheck(ctx, campaign, owner, game.BookRuling{Actor: actor, Item: book.item, BookStudy: study}, &expected)
}

func checkReviewedBookStudy(ctx context.Context, tx pgx.Tx, campaign, owner uuid.UUID, b game.BookRuling, expected expectedBookStudy) error {
	pc, err := readBookStudyActor(ctx, tx, campaign, owner, b.Actor, true)
	if err != nil {
		return err
	}
	prior, err := bookPriorMarker(pc)
	if err != nil {
		return err
	}
	if !pc.UpdatedAt.Equal(expected.updated) || prior != expected.prior {
		return conflict("The reviewed Book ruling changed. Review it again.")
	}
	books, err := reviewedBooks(ctx, tx, campaign, b.Actor, b.Item, true)
	if err != nil {
		return err
	}
	if len(books) != 1 || books[0] != expected.book {
		return conflict("The reviewed Book selection changed. Review it again.")
	}
	return nil
}
