package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// DeclareBookCheck records one public, owner-adjudicated check. A new
// declaration supersedes an earlier question and invalidates its preview.
func (e *Engine) DeclareBookCheck(ctx context.Context, campaign, owner uuid.UUID, b game.BookRuling) error {
	return e.declareBookCheck(ctx, campaign, owner, b, nil)
}

func (e *Engine) declareBookCheck(ctx context.Context, campaign, owner uuid.UUID, b game.BookRuling, expected *expectedBookStudy) error {
	if owner == uuid.Nil {
		return ErrRulingNotFound
	}
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return err
	}
	defer done()
	if _, ok := b.BookStudy.Roll(); !ok {
		return RulingRefusal{Reason: "Declare an accurate nonfiction source, matching topic, supported Intelligence skill and public DC."}
	}
	if expected != nil {
		if err := checkReviewedBookStudy(ctx, tx, campaign, owner, b, *expected); err != nil {
			return err
		}
	} else if err := rulingCharacter(ctx, tx, campaign, owner, b.Actor); err != nil {
		return err
	}
	var raw []byte
	var kind, rarity string
	var equipped bool
	var quantity int
	err = tx.QueryRow(ctx, `SELECT properties,item_type,rarity,equipped,quantity FROM items WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 FOR UPDATE`, b.Item, campaign, b.Actor).Scan(&raw, &kind, &rarity, &equipped, &quantity)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrRulingNotFound
	}
	if err != nil {
		return err
	}
	if !game.OrdinaryBook(raw, kind, rarity, equipped, quantity) {
		return RulingRefusal{Reason: "Select one ordinary Book."}
	}
	study := game.BookConsultation{BookRuling: b, ID: uuid.New()}
	encoded, err := json.Marshal(study)
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_book_check}',$3::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, b.Actor, campaign, encoded); err != nil {
		return err
	}
	return recordRuling(ctx, tx, campaign, "gm_book_check", study, fmt.Sprintf("The GM approved a Book on %s for one Intelligence (%s) check against DC %d.", b.Topic, b.Skill, b.DC))
}

func (e *Engine) PreviewConsult(ctx context.Context, campaign, id uuid.UUID) (*game.ActionPreview, error) {
	a, err := e.previewActorAction(ctx, campaign, game.ActionIntent{Kind: srd521.ItemUse, EntryID: id.String() + ":consult"})
	if err != nil {
		return nil, err
	}
	return a.Preview, nil
}

func consultBook(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, b *game.BookConsultation, sheet *srd521.CharacterSheet, dice srd521.Dice, r *srd521.ItemReceipt) (*srd521.ItemReceipt, error) {
	roll := b.Roll
	roll.Tester = actor.String()
	result, err := srd521.ResolveCheck(sheet, roll, srd521.Difficulty{Value: b.DC, PlayerKnown: true, OutcomeKnown: true}, dice)
	if err != nil {
		return nil, err
	}
	tag, err := tx.Exec(ctx, `UPDATE player_characters SET stats=stats-'srd521_book_check',updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND stats#>>'{srd521_book_check,id}'=$3`, actor, campaign, b.ID.String())
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() != 1 {
		return nil, ErrActionRefresh
	}
	check := result.PlayerReceipt()
	r.Item, r.Action, r.Task, r.Utilize, r.SourceIDs = "Book", "consult", b.Topic, &check, check.SourceIDs
	r.Reason = fmt.Sprintf("Consulted the Book on %s. Intelligence (%s) %d vs DC %d, %s. Includes +5 for accurate nonfiction.", b.Topic, b.Skill, check.Total, b.DC, check.Outcome)
	return r, nil
}
