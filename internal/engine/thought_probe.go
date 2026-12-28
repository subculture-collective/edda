package engine

import (
	"context"
	"encoding/json"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func storeThoughtAttention(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, a game.ThoughtAttention) error {
	raw, err := json.Marshal(a)
	if err != nil {
		return err
	}
	return guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2`, campaign, actor, game.ThoughtAttentionKey, raw)
}
func rememberThought(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, e *combat.Encounter, r *srd521.CohortCastReceipt) error {
	t := plan.SurfaceThought
	if t == nil || r.After == nil || pc.CurrentLocationID == nil {
		return ErrActionRefresh
	}
	a := game.ThoughtAttention{Cast: r.After.ID, Target: t.Target, Scene: t.Scene}
	if e != nil && e.Status == "active" && e.Active().ID == pc.ID {
		a.Encounter = e.ID
		a.Round = e.Round
	}
	prior := game.ReadThoughtAttention(pc.Stats)
	if prior.Cast == a.Cast && prior.Target == a.Target && prior.Scene == a.Scene && prior.Encounter == a.Encounter {
		a.Aware = prior.Aware
		a.TryArcana = prior.TryArcana
		a.Save = prior.Save
		a.Arcana = prior.Arcana
	}
	return storeThoughtAttention(ctx, tx, campaign, pc.ID, a)
}
func finishThoughtProbe(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, plan *game.CohortPlan, e *combat.Encounter, b *srd521.Build, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	t := plan.SurfaceThought
	if plan.ThoughtAttention == nil || t == nil || b.Casting == nil || e == nil {
		return ErrActionRefresh
	}
	a := *plan.ThoughtAttention
	// The Magic action was already spent by the confirmation owner. Recheck
	// every remaining source/target/turn predicate without a second spend.
	current := *e
	current.Budget.Action = true
	if !game.ProbeAttention(&current, pc.ID, a, t, b.Casting.Concentration) {
		return ErrActionRefresh
	}
	saver, err := saverFor(ctx, tx, campaign, pc.ID, pc.CurrentLocationID, t.Target, "wisdom", "none", srd521.SpellSaveDC(sheet), e)
	if err != nil || saver.Defense == nil {
		return cmpErr(err)
	}
	save, err := saver.Save.Roll(dice)
	if err != nil {
		return err
	}
	a.Aware = true
	a.Save = &save
	a.TryArcana = t.AttemptArcana && !save.Success
	a.Arcana = nil
	// No private target identity, save DC or defense enters the result.
	r.Dice = save.Dice
	outcome := "The creature knows you probed its thoughts. Its Wisdom save succeeds; Detect Thoughts ends."
	if save.Success {
		b.Casting.Concentration = nil
		r.After = nil
		if err := saveCaster(ctx, tx, campaign, pc.ID, b, pc.HP); err != nil {
			return err
		}
	} else {
		outcome = "The creature knows you probed its thoughts. Its Wisdom save fails. " + t.DeepText
	}
	r.Results = append(r.Results, srd521.CohortResult{Target: "Deeper thought", Outcome: outcome})
	return storeThoughtAttention(ctx, tx, campaign, pc.ID, a)
}

// thoughtArcana is the target's explicitly GM-elected action, never a free
// check or a caster action. It runs only in its actual turn.
func thoughtArcana(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, e *combat.Encounter, run *emanationRun) (bool, error) {
	if !e.Budget.Action || e.Active().Player || e.Active().Ally {
		return false, nil
	}
	caster, err := run.readAreaCaster(ctx, e)
	if err != nil {
		return false, err
	}
	if caster.Build.Casting == nil {
		return false, nil
	}
	c := caster.Build.Casting.Concentration
	a := game.ReadThoughtAttention(caster.Stats)
	now, err := game.ReadSpellClock(ctx, tx, campaign)
	if err != nil {
		return false, err
	}
	if c == nil || c.Spell != srd521.DetectThoughtsSpell || c.ID != a.Cast || c.ExpiresAt <= now || !a.Aware || !a.TryArcana || a.Target != e.Active().ID || a.Encounter != e.ID || caster.Location == nil || a.Scene != *caster.Location {
		return false, nil
	}
	check, ok := game.ThoughtArcanaCheck(e, a.Target)
	if !ok {
		return false, nil
	}
	dc, err := caster.saveDC(srd521.DetectThoughtsSpell)
	if err != nil {
		return false, err
	}
	rolled, err := foeChecks(ctx, tx, campaign, e, "intelligence", check, dc, run.dice)
	if err != nil {
		return false, err
	}
	a.Arcana = &rolled
	if rolled.Success {
		caster.Build.Casting.Concentration = nil
		a.TryArcana = false
		if err := saveCaster(ctx, tx, campaign, caster.ID, &caster.Build, caster.HP); err != nil {
			return false, err
		}
	}
	if err := storeThoughtAttention(ctx, tx, campaign, caster.ID, a); err != nil {
		return false, err
	}
	// No raw identity, check modifier/DC or deep text in public history.
	if rolled.Success {
		run.areaNotes = append(run.areaNotes, "Detect Thoughts ends.")
	} else {
		run.areaNotes = append(run.areaNotes, "A creature takes its action; no spell ends.")
	}
	return true, nil
}

// foeChecks is the ability check of the active foe's Study or Search action. It
// spends the creature's action: no attack, spell or extra action goes with it.
func foeChecks(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, e *combat.Encounter, ability string, brings game.CreatureCheck, dc int, dice srd521.Dice) (srd521.SaveRoll, error) {
	foe := e.Active()
	// A checked Hex or curse modifies the actual check, not a save.
	hex, err := hexedAbility(ctx, tx, campaign, e, foe.ID, ability)
	if err != nil {
		return srd521.SaveRoll{}, err
	}
	check := srd521.AreaSave{Creature: creatureRoller(foe), Test: srd521.AbilityLabel(ability) + " check", DC: dc, Modifier: brings.Modifier, Advantage: brings.Advantage, Disadvantage: brings.Disadvantage || hex || e.Cursed(foe.ID) == ability || e.Seared(foe.ID) || foe.Has(srd521.ConditionPoisoned) || e.SunlightSensitive(foe.ID)}
	rolled, err := check.Roll(dice)
	if err != nil {
		return rolled, err
	}
	e.Budget.Action = false
	e.Budget.Attacks = 0
	return rolled, nil
}
