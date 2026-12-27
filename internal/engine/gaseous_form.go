package engine

import (
	"context"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// enterMist ends what a cloud of mist can't be: Prone. Everything else is read
// from the live Gaseous Form.
func enterMist(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, encounter *combat.Encounter) error {
	if actor := encounterActor(encounter, actorID); actor != nil {
		if !actor.Conditions.IsUnconscious() {
			actor.EndProne()
		}
	}
	var stats []byte
	if err := tx.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, actorID, campaignID).Scan(&stats); err != nil {
		return err
	}
	conditions := game.ReadConditions(stats)
	if !conditions.IsProne() || conditions.IsUnconscious() {
		return nil
	}
	conditions.EndProne()
	return saveConditions(ctx, tx, campaignID, actorID, conditions)
}

// endMist ends every Gaseous Form on a character, and a height it was ruled to
// float at becomes a fall unless something else holds it up.
func endMist(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, now int, encounter *combat.Encounter) (bool, error) {
	live, err := game.GaseousFormOn(ctx, tx, campaignID, actorID, now)
	if err != nil || live == nil {
		return false, err
	}
	if err := endPotionSpell(ctx, tx, campaignID, actorID, srd521.GaseousFormSpell); err != nil {
		return false, err
	}
	if err := endSpellsOn(ctx, tx, campaignID, actorID, uuid.Nil, []string{srd521.GaseousFormSpell}); err != nil {
		return false, err
	}
	return true, mistEnded(ctx, tx, campaignID, actorID, encounter)
}

// mistEnded settles what a Gaseous Form that just ended held up.
func mistEnded(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, encounter *combat.Encounter) error {
	if _, err := flightLost(ctx, tx, campaignID, actorID); err != nil {
		return err
	}
	return game.MarkSpellInvisible(ctx, tx, campaignID, encounter)
}

// leaveMist ends Gaseous Form on a character that spent the action to end it: the
// potion's when it has one, which takes a Bonus Action, and the spell's otherwise.
func leaveMist(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, prepared *game.StoredAction, actionID uuid.UUID) (*srd521.OwnShapeReceipt, error) {
	r := &srd521.OwnShapeReceipt{RulesVersion: "srd-5.2.1", Kind: srd521.EndGaseousForm, Potion: prepared.EndsPotionMist, SourceIDs: prepared.Preview.SourceIDs}
	var err error
	action := "a Magic action"
	if r.Potion {
		action = "a Bonus Action"
		err = endPotionSpell(ctx, tx, campaignID, pc.ID, srd521.GaseousFormSpell)
	} else {
		if err = endSpellsOn(ctx, tx, campaignID, pc.ID, actionID, []string{srd521.GaseousFormSpell}); err != nil {
			return nil, err
		}
		// A glyph's Gaseous Form is kept like a potion's.
		err = endPotionSpell(ctx, tx, campaignID, pc.ID, srd521.GaseousFormSpell)
	}
	if err != nil {
		return nil, err
	}
	if err := mistEnded(ctx, tx, campaignID, pc.ID, prepared.Encounter); err != nil {
		return nil, err
	}
	left, err := game.GaseousFormOn(ctx, tx, campaignID, pc.ID, prepared.Clock)
	if err != nil {
		return nil, err
	}
	r.Reason = pc.Name + " ends Gaseous Form with " + action + " and takes its own shape again."
	if left != nil {
		r.Reason = pc.Name + " ends one Gaseous Form with " + action + "; another still holds it."
	}
	return r, nil
}
