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

// confirmDispelLow ends what the cast can end on one target. by is the ID of the
// character whose failed check a feature may answer, or "".
func confirmDispelLow(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, target game.CohortTarget, links []game.DispelLink, ongoing []game.OngoingSpell, encounter *combat.Encounter, by string, sheet *srd521.CharacterSheet, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	if target.ScriptDispel != nil {
		return confirmScriptDispel(ctx, tx, campaign, target, by, sheet, r, dice)
	}
	if !game.DispelLinksSupported(links) || target.Kind == "object" {
		return ErrActionRefresh
	}
	for _, link := range links {
		c := link.Effect
		if link.Level > r.SlotLevel {
			result, err := srd521.ResolveCheck(sheet, srd521.Check{Kind: srd521.AbilityCheck, Tester: by, Ability: sheet.Spellcasting.Ability},
				srd521.Difficulty{Value: 10 + link.Level, OutcomeKnown: true}, dice)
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
		if len(remaining) == 0 {
			forgetFocus(r, c.ID)
		} else if activeEncounter(encounter) {
			encounter.EndTurnEffect(c.ID, target.ID)
		}
		r.Results = append(r.Results, srd521.CohortResult{TargetID: target.ID.String(), Target: srd521.ConcentrationLabel(c.Spell), Outcome: "ends on " + target.Name})
		r.SourceIDs = append(r.SourceIDs, srd521.SourceID(c.Spell))
		r.Dispelled = append(r.Dispelled, srd521.DispelledLink{CastID: c.ID, Spell: c.Spell, RecipientID: target.ID.String()})
	}
	for _, o := range ongoing {
		if err := confirmDispelOngoing(ctx, tx, campaign, target, o, encounter, by, sheet, r, dice); err != nil {
			return err
		}
	}
	if target.Kind == game.MagicEffect {
		return nil
	}
	word := "no eligible linked spell ended"
	if len(r.DispelChecks) > 0 {
		word = fmt.Sprintf("%s ended on this target after %s", counted(len(r.Dispelled), "spell effect"), counted(len(r.DispelChecks), "separate ability check"))
	} else if len(r.Dispelled) > 0 {
		word = counted(len(r.Dispelled), "spell effect") + " ended on this target"
	}
	r.Results = append(r.Results, srd521.CohortResult{TargetID: target.ID.String(), Target: target.Name, Outcome: word})
	return nil
}

// counted is a number of things in words, such as "1 spell effect".
func counted(n int, word string) string {
	if n != 1 {
		word += "s"
	}
	return fmt.Sprintf("%d %s", n, word)
}

// confirmDispelOngoing ends a lasting spell, or the hold a spell has on the
// target, unless it was cast at a higher level and the check fails.
func confirmDispelOngoing(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, target game.CohortTarget, o game.OngoingSpell, encounter *combat.Encounter, by string, sheet *srd521.CharacterSheet, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	if o.Refuses != "" || o.Level < 0 || o.Level > 9 || o.Fight && !activeEncounter(encounter) {
		return ErrActionRefresh
	}
	label := srd521.ConcentrationLabel(o.Spell)
	if spell, ok := srd521.CohortSpellByID(o.Spell); ok {
		label = spell.Label
	}
	result := func(outcome string) {
		r.Results = append(r.Results, srd521.CohortResult{TargetID: target.ID.String(), Target: label, Outcome: outcome})
	}
	if o.Level > r.SlotLevel {
		rolled, err := srd521.ResolveCheck(sheet, srd521.Check{Kind: srd521.AbilityCheck, Tester: by, Ability: sheet.Spellcasting.Ability}, srd521.Difficulty{Value: 10 + o.Level, OutcomeKnown: true}, dice)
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
	if o.Spell == srd521.AnimalShapesSpell || o.Spell == srd521.TruePolymorphSpell || o.Shape && o.Spell == srd521.PolymorphSpell {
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
	} else if o.Kept != "" {
		if err := endKept(ctx, tx, campaign, target, o, encounter, r); err != nil {
			return err
		}
		if target.Kind != game.MagicEffect {
			outcome = "ends on " + target.Name
		}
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

// forgetFocus has the receipt say that the caster of this Dispel Magic no longer
// concentrates, when it ended the caster's own spell.
func forgetFocus(r *srd521.CohortCastReceipt, cast string) {
	if r.After != nil && r.After.ID == cast {
		r.After = nil
	}
}

// endKept ends a spell where Edda keeps it, when that is no lasting story spell. What a
// fight drew from the record goes when its areas are settled (syncAreas).
func endKept(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, target game.CohortTarget, o game.OngoingSpell, encounter *combat.Encounter, r *srd521.CohortCastReceipt) error {
	focus := func() error {
		cast, err := uuid.Parse(o.Cast)
		if err != nil {
			return ErrActionRefresh
		}
		forgetFocus(r, o.Cast)
		return game.EndCast(ctx, tx, campaign, o.Caster, cast)
	}
	switch o.Kept {
	case game.KeptInMind:
		// Whom an area such as Web holds is kept as a lasting spell besides.
		if ended, err := game.DispelStoryMagic(ctx, tx, campaign, o, target.ID, r.TimeBefore); ended || err != nil {
			forgetFocus(r, o.Cast)
			return err
		}
		return focus()
	case game.KeptOnTurns:
		if !activeEncounter(encounter) {
			return ErrActionRefresh
		}
		i := slices.IndexFunc(encounter.TurnEffects, func(t combat.TurnEffect) bool { return t.ID == o.Cast && t.TargetID == target.ID })
		if i < 0 {
			return ErrActionRefresh
		}
		others := func(t combat.TurnEffect) bool { return t.ID == o.Cast && t.TargetID != target.ID }
		if encounter.TurnEffects[i].Concentration && !slices.ContainsFunc(encounter.TurnEffects, others) &&
			!slices.ContainsFunc(encounter.Afflictions, func(a combat.Affliction) bool { return a.OfCast(o.Cast) && a.TargetID != target.ID }) {
			return focus()
		}
		encounter.EndTurnEffect(o.Cast, target.ID)
		return nil
	case game.KeptOnGround:
		if !activeEncounter(encounter) {
			return ErrActionRefresh
		}
		before := len(encounter.Ground)
		encounter.Ground = slices.DeleteFunc(slices.Clone(encounter.Ground), func(z *combat.SpellZone) bool { return z.CastID == o.Cast })
		if len(encounter.Ground) == before {
			return ErrActionRefresh
		}
		return nil
	case game.KeptOnCharacter:
		if o.Path == srd521.AidKey || o.Path == srd521.FeastKey {
			return endRaisedHP(ctx, tx, campaign, o, encounter)
		}
		return endRecord(ctx, tx, "player_characters", "stats", campaign, o)
	case game.KeptOnCreature:
		if a := encounterActor(encounter, o.Holder); a != nil && o.Spell == srd521.GeasSpell {
			a.Conditions, _ = a.Without(func(c srd521.ConditionInstance) bool {
				return c.ID == srd521.GeasEffect{CastID: o.Cast}.Charm().ID
			})
		}
		return endRecord(ctx, tx, "npcs", "properties", campaign, o)
	case game.KeptOnItem:
		return endRecord(ctx, tx, "items", "properties", campaign, o)
	}
	return ErrActionRefresh
}

// endRecord removes the record of a spell from the column of its holder, or its entry from a
// list of them.
func endRecord(ctx context.Context, tx pgx.Tx, table, column string, campaign uuid.UUID, o game.OngoingSpell) error {
	if !o.List {
		return guarded(ctx, tx, `UPDATE `+table+` SET `+column+`=`+column+` #- string_to_array($3,','),updated_at=clock_timestamp()
 WHERE id=$1 AND campaign_id=$2 AND `+column+` #> string_to_array($3,',') IS NOT NULL`, o.Holder, campaign, o.Path)
	}
	return guarded(ctx, tx, `UPDATE `+table+` h SET `+column+`=CASE WHEN l.left_over IS NULL THEN h.`+column+` #- string_to_array($3,',') ELSE jsonb_set(h.`+column+`,string_to_array($3,','),l.left_over) END,updated_at=clock_timestamp()
 FROM (SELECT o.id,jsonb_agg(e.value ORDER BY e.n) FILTER (WHERE COALESCE(e.value->>'cast_id',e.value->>'id')<>$4) AS left_over
  FROM `+table+` o CROSS JOIN LATERAL jsonb_array_elements(o.`+column+` #> string_to_array($3,',')) WITH ORDINALITY e(value,n)
  WHERE o.id=$1 AND o.campaign_id=$2 GROUP BY o.id HAVING bool_or(COALESCE(e.value->>'cast_id',e.value->>'id')=$4)) l
 WHERE h.id=l.id`, o.Holder, campaign, o.Path, o.Cast)
}

// endRaisedHP ends Aid or Heroes' Feast on a character, which takes the Hit Points it added
// to the maximum with it. An Aid that a stronger one suppressed ends too.
func endRaisedHP(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, o game.OngoingSpell, encounter *combat.Encounter) error {
	if err := guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(stats #- ARRAY[$3::text,'suppressed'],ARRAY[$3::text,'expires_at'],'0'),updated_at=clock_timestamp()
 WHERE id=$1 AND campaign_id=$2 AND stats ? $3::text`, o.Holder, campaign, o.Path); err != nil {
		return err
	}
	if err := db.ExpireAid(ctx, tx, campaign); err != nil {
		return err
	}
	var hp, maxHP int
	if err := tx.QueryRow(ctx, `SELECT hp,max_hp FROM player_characters WHERE id=$1 AND campaign_id=$2`, o.Holder, campaign).Scan(&hp, &maxHP); err != nil {
		return err
	}
	return moveHPMaximum(ctx, tx, campaign, o.Holder, encounter, hp, maxHP)
}

// confirmScriptDispel removes both scripts, keeping the physical item and
// unrelated source properties. A higher-level effect uses the same ability
// check owner as the creature-link Dispel path.
func confirmScriptDispel(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, target game.CohortTarget, by string, sheet *srd521.CharacterSheet, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	p := target.ScriptDispel
	if target.Kind != "script-effect" || p.Target.ID != target.ID || p.Target.Mark == nil || !p.Target.Mark.Live(r.TimeBefore) || p.CastLevel < 1 || p.CastLevel > 9 {
		return ErrActionRefresh
	}
	if p.CastLevel > r.SlotLevel {
		result, err := srd521.ResolveCheck(sheet, srd521.Check{Kind: srd521.AbilityCheck, Tester: by, Ability: sheet.Spellcasting.Ability}, srd521.Difficulty{Value: 10 + p.CastLevel, OutcomeKnown: true}, dice)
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
