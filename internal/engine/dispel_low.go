package engine

import (
	"context"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func confirmDispelLow(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, target game.CohortTarget, links []game.DispelLink, ongoing []game.OngoingSpell, encounter *combat.Encounter, sheet *srd521.CharacterSheet, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	if target.ScriptDispel != nil {
		return confirmScriptDispel(ctx, tx, campaign, target, sheet, r, dice)
	}
	if !game.DispelLinksSupported(links) || target.Kind == "object" {
		return ErrActionRefresh
	}
	for _, link := range links {
		c := link.Effect
		if c.CastSlotLevel > r.SlotLevel {
			result, err := srd521.ResolveCheck(sheet, srd521.Check{Kind: srd521.AbilityCheck, Ability: sheet.Spellcasting.Ability},
				srd521.Difficulty{Value: 10 + c.CastSlotLevel, OutcomeKnown: true}, dice)
			if err != nil {
				return err
			}
			check := result.PlayerReceipt()
			r.DispelChecks = append(r.DispelChecks, srd521.DispelCheck{CastID: c.ID, Spell: c.Spell, Check: check})
			source, _ := srd521.CohortSpellByID(c.Spell)
			r.Results = append(r.Results, srd521.CohortResult{TargetID: target.ID.String(), Target: source.Label,
				Outcome: fmt.Sprintf("%s check total %d: %s", abilityLabel(check.Ability), check.Total, check.Outcome)})
			if !result.Success() {
				continue
			}
		}
		if link.Linked {
			tag, err := tx.Exec(ctx, `DELETE FROM concentration_recipients WHERE cast_id=$1 AND recipient_id=$2`, c.ID, target.ID)
			if err != nil {
				return err
			}
			if tag.RowsAffected() != 1 {
				return ErrActionRefresh
			}
		}
		// Both the normalized link and the caster's saved list must lose the
		// recipient. Otherwise the next normal saveCaster would resurrect it.
		remaining := slices.DeleteFunc(slices.Clone(c.RecipientIDs), func(id string) bool { return id == target.ID.String() })
		query := `UPDATE player_characters SET stats=stats#-'{srd521,casting,concentration}',updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2 AND stats#>>'{srd521,casting,concentration,id}'=$3`
		args := []any{campaign, link.Caster, c.ID}
		if len(remaining) > 0 {
			query, args = `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,concentration,recipient_ids}',to_jsonb($4::text[])),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2 AND stats#>>'{srd521,casting,concentration,id}'=$3`, append(args, remaining)
		}
		tag, err := tx.Exec(ctx, query, args...)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrActionRefresh
		}
		r.SourceIDs = append(r.SourceIDs, srd521.SourceID(c.Spell))
		r.Dispelled = append(r.Dispelled, srd521.DispelledLink{CastID: c.ID, Spell: c.Spell, RecipientID: target.ID.String()})
	}
	for _, o := range ongoing {
		if err := confirmDispelOngoing(ctx, tx, campaign, target, o, encounter, sheet, r, dice); err != nil {
			return err
		}
	}
	if target.Kind == game.MagicEffect {
		return nil
	}
	word := "no eligible linked spell ended"
	if len(r.DispelChecks) > 0 {
		word = fmt.Sprintf("%d spell effects ended on this target after %d separate ability checks", len(r.Dispelled), len(r.DispelChecks))
	} else if len(r.Dispelled) > 0 {
		word = fmt.Sprintf("%d spell effects ended on this target", len(r.Dispelled))
	}
	r.Results = append(r.Results, srd521.CohortResult{TargetID: target.ID.String(), Target: target.Name, Outcome: word})
	return nil
}

// confirmDispelOngoing ends a lasting spell, or the hold a spell has on the
// target, unless it was cast at a higher level and the check fails.
func confirmDispelOngoing(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, target game.CohortTarget, o game.OngoingSpell, encounter *combat.Encounter, sheet *srd521.CharacterSheet, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	if o.Refuses != "" || o.Level < 1 || o.Level > 9 || !o.Shape && !o.Service && o.Fight != activeEncounter(encounter) {
		return ErrActionRefresh
	}
	label := o.Spell
	if spell, ok := srd521.CohortSpellByID(o.Spell); ok {
		label = spell.Label
	}
	result := func(outcome string) {
		r.Results = append(r.Results, srd521.CohortResult{TargetID: target.ID.String(), Target: label, Outcome: outcome})
	}
	if o.Level > r.SlotLevel {
		rolled, err := srd521.ResolveCheck(sheet, srd521.Check{Kind: srd521.AbilityCheck, Ability: sheet.Spellcasting.Ability}, srd521.Difficulty{Value: 10 + o.Level, OutcomeKnown: true}, dice)
		if err != nil {
			return err
		}
		check := rolled.PlayerReceipt()
		r.DispelChecks = append(r.DispelChecks, srd521.DispelCheck{CastID: o.Cast, Spell: o.Spell, Check: check})
		result(fmt.Sprintf("%s check total %d: %s", abilityLabel(check.Ability), check.Total, check.Outcome))
		if !rolled.Success() {
			if target.Kind == game.MagicEffect {
				result("the spell lasts")
			}
			return nil
		}
	}
	outcome := "the spell ends"
	if o.Spell == srd521.AnimalShapesSpell || o.Spell == srd521.TruePolymorphSpell {
		// The one goes on for the others, and the other may have outlasted its casting.
		if err := db.ReleasePolymorph(ctx, tx, campaign, target.ID); err != nil {
			return err
		}
		outcome = "ends on " + target.Name
	} else if o.Spell == srd521.WindWalkSpell {
		if err := game.LeaveWindWalk(ctx, tx, campaign, o.Caster, o.Cast, target.ID, r.TimeBefore); err != nil {
			return err
		}
		outcome = "ends on " + target.Name
	} else if o.Fight {
		ended, err := game.EndOngoing(ctx, tx, campaign, encounter, o, target.ID)
		if err != nil {
			return err
		}
		if len(ended) == 0 {
			return ErrActionRefresh
		}
		if err := recordCharmEnded(ctx, tx, campaign, ended); err != nil {
			return err
		}
		outcome = "ends on " + target.Name
	} else {
		ended, err := game.DispelStoryMagic(ctx, tx, campaign, o, target.ID, r.TimeBefore)
		if err != nil {
			return err
		}
		if !ended {
			return ErrActionRefresh
		}
		if target.Kind != game.MagicEffect {
			outcome = "ends on " + target.Name
		}
	}
	result(outcome)
	r.SourceIDs = append(r.SourceIDs, srd521.SourceID(o.Spell))
	r.Dispelled = append(r.Dispelled, srd521.DispelledLink{CastID: o.Cast, Spell: o.Spell, RecipientID: target.ID.String()})
	return nil
}

// confirmScriptDispel removes both scripts, keeping the physical item and
// unrelated source properties. A higher-level effect uses the same ability
// check owner as the creature-link Dispel path.
func confirmScriptDispel(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, target game.CohortTarget, sheet *srd521.CharacterSheet, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	p := target.ScriptDispel
	if target.Kind != "script-effect" || p.Target.ID != target.ID || p.Target.Mark == nil || !p.Target.Mark.Live(r.TimeBefore) || p.CastLevel < 1 || p.CastLevel > 9 {
		return ErrActionRefresh
	}
	if p.CastLevel > r.SlotLevel {
		result, err := srd521.ResolveCheck(sheet, srd521.Check{Kind: srd521.AbilityCheck, Ability: sheet.Spellcasting.Ability}, srd521.Difficulty{Value: 10 + p.CastLevel, OutcomeKnown: true}, dice)
		if err != nil {
			return err
		}
		check := result.PlayerReceipt()
		r.DispelChecks = append(r.DispelChecks, srd521.DispelCheck{CastID: p.Target.Mark.CastID.String(), Spell: srd521.IllusoryScriptSpell, Check: check})
		if !result.Success() {
			r.Results = append(r.Results, srd521.CohortResult{TargetID: target.ID.String(), Target: target.Name, Outcome: "Dispel Magic check failed; the writing remains unchanged."})
			return nil
		}
	}
	tag, err := tx.Exec(ctx, `UPDATE items SET properties=properties-$4::text,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity=1 AND properties=$5::jsonb`, target.ID, campaign, p.Target.Holder, srd521.ScriptItemKey, p.Target.Raw)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrActionRefresh
	}
	r.SourceIDs = append(r.SourceIDs, srd521.ScriptSource)
	r.Dispelled = append(r.Dispelled, srd521.DispelledLink{CastID: p.Target.Mark.CastID.String(), Spell: srd521.IllusoryScriptSpell, RecipientID: target.ID.String()})
	r.Results = append(r.Results, srd521.CohortResult{TargetID: target.ID.String(), Target: target.Name, Outcome: "Both original and illusory writing disappear; the physical material remains."})
	return nil
}
