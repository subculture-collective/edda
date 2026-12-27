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

// resolveFirstAid rolls the Wisdom (Medicine) check of one first aid action on
// a knocked-out creature. A success ends its Unconscious condition and leaves
// it Prone; a failure changes nothing. The action, or 6 seconds outside an
// encounter, is spent either way.
func resolveFirstAid(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, prepared *game.StoredAction, targetID uuid.UUID, dice srd521.Dice) (*srd521.FirstAidReceipt, string, error) {
	target := prepared.FirstAidTarget(targetID)
	if target == nil || sheet == nil {
		return nil, "", ErrActionRefresh
	}
	var saved, raw []byte
	if err := tx.QueryRow(ctx, `SELECT properties,properties->'`+srd521.KnockOutKey+`' FROM npcs WHERE id=$1 AND campaign_id=$2 AND alive AND hp>0 FOR UPDATE`, targetID, campaignID).Scan(&saved, &raw); err != nil {
		return nil, "", ErrActionRefresh
	}
	record, err := srd521.DecodeKnockOut(raw)
	if err != nil || !record.Live() {
		return nil, "", ErrActionRefresh
	}
	creature, err := srd521.DecodeConditions(saved)
	if err != nil {
		return nil, "", ErrActionRefresh
	}
	encounter := prepared.Encounter
	conditions, err := srd521.DecodeConditions(pc.Stats)
	if err != nil {
		return nil, "", ErrActionRefresh
	}
	check := srd521.Check{Kind: srd521.AbilityCheck, Tester: pc.ID.String(), Ability: "wisdom", Skill: "medicine", Conditions: &conditions, Roller: pc.ID.String()}
	if activeEncounter(encounter) {
		conditions = encounter.Active().Clone()
		check.Sees, check.Raging = encounter.Sees, encounter.RageOf(pc.ID) != nil
	}
	if check.Guidance, err = game.GuidanceCastID(ctx, tx, campaignID, pc.ID, "medicine", prepared.Clock); err != nil {
		return nil, "", err
	}
	if check.Enhanced, err = game.EnhanceAbilityCastID(ctx, tx, campaignID, pc.ID, "wisdom", prepared.Clock); err != nil {
		return nil, "", err
	}
	resolution, err := srd521.ResolveCheck(sheet, check, srd521.Difficulty{Value: srd521.FirstAidDC, PlayerKnown: true, OutcomeKnown: true}, dice)
	if err != nil {
		return nil, "", ErrActionRefresh
	}
	r := &srd521.FirstAidReceipt{RulesVersion: "srd-5.2.1", Kind: srd521.FirstAid, TargetID: targetID.String(), Target: target.Name, Check: resolution.PlayerReceipt(), Woke: resolution.Success(), TimeBefore: prepared.Clock, TimeAfter: prepared.Clock, SourceIDs: []string{srd521.KnockOutSource}}
	text := fmt.Sprintf("First aid for %s: Wisdom (Medicine) total %d vs DC %d.", target.Name, r.Check.Total, srd521.FirstAidDC)
	if r.Woke {
		creature = creature.WithoutKnockOut()
		if actor := encounterActor(encounter, targetID); activeEncounter(encounter) && actor != nil {
			// The encounter holds the awake creature's Prone from here on.
			actor.Conditions = actor.WithoutKnockOut()
			creature.Prone = false
		}
		record.Ended = srd521.KnockOutEndedFirstAid
		if err := saveKnockOut(ctx, tx, campaignID, targetID, creature, *record); err != nil {
			return nil, "", err
		}
		text += " It wakes and stays Prone."
	} else {
		text += " It stays Unconscious."
	}
	if !activeEncounter(encounter) {
		r.TimeAfter += 6
		if err := saveSpellClock(ctx, tx, campaignID, r.TimeAfter); err != nil {
			return nil, "", err
		}
	}
	return r, text, nil
}

// PreviewFirstAid prepares first aid for the trusted TUI.
func (e *Engine) PreviewFirstAid(ctx context.Context, campaign uuid.UUID) (*game.ActionPreview, error) {
	p, err := e.previewActorAction(ctx, campaign, game.ActionIntent{Kind: srd521.FirstAid})
	if err != nil {
		return nil, err
	}
	return p.Preview, nil
}
