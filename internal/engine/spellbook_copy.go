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
	check.Conditions, check.Tester = &conditions, pc.ID.String()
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
		if err := saveSpellbook(ctx, tx, campaignID, pc.ID, envelope.Build.Features.Spellbook); err != nil {
			return err
		}
	}
	if err := saveSpellClock(ctx, tx, campaignID, r.TimeAfter); err != nil {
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
	plan.Narrative = plan.Receipt.Reason
	if r.Expired != "" {
		plan.Narrative += " " + r.Expired + " expired."
	}
	return nil
}

// saveSpellbook writes the Wizard's spellbook record. Whether the book is with
// the character is read each time (game.WithSpellbook) and never saved.
func saveSpellbook(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, book *srd521.WizardSpellbook) error {
	saved := *book
	saved.Away = false
	encoded, err := json.Marshal(saved)
	if err != nil {
		return err
	}
	return guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,spellbook}',((stats#>'{srd521,features,spellbook}')-'away'-'unwritten'-'remembered') || $1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, encoded, actorID, campaignID)
}

// makeSpellbook gives the Wizard a spellbook of its own. spells are written on
// the item unless it is the current book, whose spells the sheet holds.
func makeSpellbook(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, name string, spells []string, item *uuid.UUID) error {
	own := map[string]any{"srd521_id": srd521.SpellbookID, srd521.WizardOwnerKey: actorID.String()}
	if len(spells) > 0 {
		own[srd521.BookSpellsKey] = spells
	}
	properties, err := json.Marshal(own)
	if err != nil {
		return err
	}
	if err := tx.QueryRow(ctx, `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,properties,equipped,quantity) VALUES($1,$2,$3,'misc','common',$4,false,1) RETURNING id`, campaignID, actorID, name, properties).Scan(item); err != nil {
		return fmt.Errorf("make a spellbook: %w", err)
	}
	return nil
}

// commitBookWork writes the spells, uses up the blank Book of a new or second
// spellbook, and advances the campaign clock by the hours the writing took.
func commitBookWork(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, plan *game.EconomyPlan) error {
	p := plan.Book
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &envelope); err != nil || envelope.Build.Features == nil || envelope.Build.Features.Spellbook == nil {
		return ErrActionRefresh
	}
	old, item := envelope.Build.Features.Spellbook.Item, p.Item.ID
	made := p.Work.Work == srd521.WorkNew || p.Work.Work == srd521.WorkBackup
	if made {
		if err := consumeItem(ctx, tx, campaignID, pc.ID, p.Item.ID, p.Item.Quantity); err != nil {
			return err
		}
		name := "Spellbook"
		if p.Work.Work == srd521.WorkBackup {
			name = "Spellbook (copy)"
		}
		if err := makeSpellbook(ctx, tx, campaignID, pc.ID, name, nil, &item); err != nil {
			return err
		}
	}
	previous, holds, err := srd521.ApplyBookWork(&envelope.Build, pc.Level, &p.Work, item.String(), p.Book)
	if err != nil {
		return ErrActionRefresh
	}
	if err := saveSpellbook(ctx, tx, campaignID, pc.ID, envelope.Build.Features.Spellbook); err != nil {
		return err
	}
	pages := func(spells []string, id string) error {
		// The previous spellbook may be gone for good, so no row is required.
		_, err := tx.Exec(ctx, `UPDATE items SET properties=jsonb_set(properties,ARRAY[$1::text],to_jsonb($2::text[])),updated_at=clock_timestamp() WHERE id::text=$3 AND campaign_id=$4`, srd521.BookSpellsKey, spells, id, campaignID)
		return err
	}
	switch p.Work.Work {
	case srd521.WorkNew, srd521.WorkSwitch:
		// A spellbook from before books were items becomes one now.
		if old == "" {
			var id uuid.UUID
			if err := makeSpellbook(ctx, tx, campaignID, pc.ID, "Spellbook", previous, &id); err != nil {
				return err
			}
		} else if err := pages(previous, old); err != nil {
			return err
		}
		// The sheet holds the current book's spells from now on.
		if err := guarded(ctx, tx, `UPDATE items SET properties=properties-$1::text,updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 AND player_character_id=$4`, srd521.BookSpellsKey, item, campaignID, pc.ID); err != nil {
			return err
		}
	case srd521.WorkBackup, srd521.WorkAdd:
		if err := pages(holds, item.String()); err != nil {
			return err
		}
	}
	r := &srd521.BookWorkReceipt{BookWork: p.Work, TimeFrom: p.Now, TimeAfter: p.Now + p.Work.Hours*3600}
	if p.Work.Hours > 0 {
		if err := saveSpellClock(ctx, tx, campaignID, r.TimeAfter); err != nil {
			return err
		}
		if r.Expired, err = expireConcentration(ctx, tx, campaignID, pc, &envelope.Build, r.TimeAfter); err != nil {
			return err
		}
	}
	plan.Receipt.Book = r
	plan.Receipt.Reason = game.BookWorkOutcome(pc.Name, &p.Work)
	plan.Narrative = plan.Receipt.Reason
	if r.Expired != "" {
		plan.Narrative += " " + r.Expired + " expired."
	}
	return nil
}
