package engine

import (
	"context"
	"encoding/json"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// commitSpellbookCopy rolls the check that copies a scroll's spell, uses up the
// scroll, writes the spell into the book when the check succeeds, and advances
// the campaign clock by the hours the copying took.
func commitSpellbookCopy(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, plan *game.EconomyPlan, dice srd521.Dice) error {
	p := plan.Copy
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		return ErrActionRefresh
	}
	conditions, err := srd521.DecodeConditions(pc.Stats)
	if err != nil {
		return ErrActionRefresh
	}
	check := srd521.CopyCheck()
	check.Conditions = &conditions
	if check.Guidance, err = game.GuidanceCastID(ctx, tx, campaignID, pc.ID, check.Skill, p.Now); err != nil {
		return err
	}
	if check.Enhanced, err = game.EnhanceAbilityCastID(ctx, tx, campaignID, pc.ID, check.Ability, p.Now); err != nil {
		return err
	}
	resolution, err := srd521.ResolveCheck(sheet, check, srd521.Difficulty{Value: p.Copy.DC, PlayerKnown: true, OutcomeKnown: true}, dice)
	if err != nil {
		return err
	}
	r := &srd521.SpellbookCopyReceipt{ScrollCopy: p.Copy, Check: resolution.PlayerReceipt(), Copied: resolution.Success(), TimeFrom: p.Now, TimeAfter: p.Now + p.Copy.Hours*3600}
	if err := consumeItem(ctx, tx, campaignID, pc.ID, p.Item.ID, p.Item.Quantity); err != nil {
		return err
	}
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
		return err
	}
	if r.Copied {
		if _, err := srd521.CopyFoundSpell(&envelope.Build, pc.Level, p.Copy.Spell, p.Copy.Hours, int(p.Copy.PriceCP/100)); err != nil {
			return ErrActionRefresh
		}
		book, err := json.Marshal(envelope.Build.Features.Spellbook.Book)
		if err != nil {
			return err
		}
		if err := guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,spellbook,book}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, book, pc.ID, campaignID); err != nil {
			return err
		}
	}
	if err := saveSpellClock(ctx, tx, campaignID, r.TimeAfter); err != nil {
		return err
	}
	if r.Recharges, err = rechargeAtDawn(ctx, tx, campaignID, r.TimeFrom, r.TimeAfter, dice); err != nil {
		return err
	}
	if r.Expired, err = expireConcentration(ctx, tx, campaignID, pc, &envelope.Build, r.TimeAfter); err != nil {
		return err
	}
	outcome := fmt.Sprintf("%s copies %s from the scroll into the spellbook", pc.Name, p.Copy.Name)
	if !r.Copied {
		outcome = fmt.Sprintf("%s fails to copy %s from the scroll", pc.Name, p.Copy.Name)
	}
	plan.Receipt.Copy = r
	plan.Receipt.Reason = fmt.Sprintf("%s: Intelligence (Arcana) check %d against DC %d. The scroll is destroyed, and %d hours and %s are spent.", outcome, r.Check.Total, p.Copy.DC, p.Copy.Hours, srd521.FormatCoinValue(p.Copy.PriceCP))
	plan.Narrative = plan.Receipt.Reason + dawnText(r.Recharges)
	if r.Expired != "" {
		plan.Narrative += " " + r.Expired + " expired."
	}
	return nil
}
