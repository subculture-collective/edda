package engine

import (
	"context"
	"encoding/json"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func confirmContactOtherPlane(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, request PreparedAction, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	if plan.Contact == nil {
		return ErrActionRefresh
	}
	contact := &srd521.ContactReceipt{}
	r.Contact = contact
	if plan.Contact.Dismiss {
		w := plan.Contact.Window
		if w == nil || !w.Active(r.TimeAfter) || request.Intent.SlotLevel != 0 {
			return ErrActionRefresh
		}
		if err := guarded(ctx, tx, `UPDATE player_characters SET stats=stats-$3,updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2 AND stats#>>'{srd521_contact_window,cast_id}'=$4`, campaign, pc.ID, srd521.ContactWindowKey, w.CastID.String()); err != nil {
			return err
		}
		r.Reason = "Contact Other Plane: the caster dismissed the contact (no action or slot)."
		return nil
	}
	if plan.Contact.Ruling == nil {
		return ErrActionRefresh
	}
	if question := plan.Contact.Question; question != nil {
		w := plan.Contact.Window
		if w == nil || !w.Live(r.TimeAfter) || w.EntityID != plan.Contact.Ruling.EntityID || request.Intent.SlotLevel != 0 {
			return ErrActionRefresh
		}
		next := *w
		next.Asked++
		raw, err := json.Marshal(next)
		if err != nil {
			return err
		}
		if err := guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2 AND stats#>>'{srd521_contact_window,cast_id}'=$5 AND (stats#>>'{srd521_contact_window,asked}')::int=$6`, campaign, pc.ID, srd521.ContactWindowKey, raw, w.CastID.String(), w.Asked); err != nil {
			return err
		}
		contact.Window = next.PlayerView()
		contact.Question = question.Question
		contact.Answer = question.Answer
		r.Reason = "Contact Other Plane: one question, no action or slot."
		r.Results = append(r.Results, srd521.CohortResult{Target: "Question", Outcome: question.Question}, srd521.CohortResult{Target: "Answer", Outcome: question.Answer})
		return nil
	}
	// The save occurs at casting completion, not at the earlier preview's
	// clock. Existing effects that expire during the long cast no longer count.
	if err := saveSpellClock(ctx, tx, campaign, r.TimeAfter); err != nil {
		return err
	}
	row, err := statedb.New(tx).GetPlayerCharacterByID(ctx, dbutil.ToPgtype(pc.ID))
	if err != nil {
		return err
	}
	sheet, err := game.ProjectCharacterSheet(ctx, tx, row)
	if err != nil {
		return err
	}
	conditions, err := srd521.DecodeConditions(row.Stats)
	if err != nil {
		return ErrActionRefresh
	}
	automatic := plan.Choice == srd521.ContactPatronChoice
	var roll srd521.CheckReceipt
	success := automatic
	if automatic {
		if !plan.Contact.Ruling.OwnPatron() || srd521.WarlockLevel(sheet) < srd521.ContactPatronLevel {
			return ErrActionRefresh
		}
		contact.PatronAutomaticSuccess = true
		contact.PatronUses = &srd521.UsesChange{Before: 1, After: 0}
	} else {
		held, err := srd521.DecodeHeldInspiration(row.Stats)
		heroic, heroicErr := srd521.DecodeHeroicInspiration(row.Stats)
		if err != nil || heroicErr != nil || heroic || len(srd521.FailedSaveOptions(sheet, held, r.TimeAfter, nil)) > 0 {
			return ErrActionRefresh
		}
		bless, err := game.BlessCastID(ctx, tx, campaign, pc.ID, r.TimeAfter)
		if err != nil {
			return err
		}
		save, err := srd521.ResolveCheck(sheet, srd521.Check{Kind: srd521.SavingThrow, Ability: "intelligence", Bless: bless, Conditions: &conditions}, srd521.Difficulty{Value: srd521.ContactDC, PlayerKnown: true, OutcomeKnown: true}, dice)
		if err != nil {
			return err
		}
		roll = save.PlayerReceipt()
		contact.Save = &roll
		success = save.Success()
	}
	if success {
		w := srd521.ContactWindow{CastID: request.ActionID, EntityID: plan.Contact.Ruling.EntityID, StartedAt: r.TimeAfter, ExpiresAt: r.TimeAfter + srd521.ContactWindowSeconds}
		raw, err := json.Marshal(w)
		if err != nil {
			return err
		}
		if err := guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2`, campaign, pc.ID, srd521.ContactWindowKey, raw); err != nil {
			return err
		}
		contact.Window = w.PlayerView()
		if automatic {
			r.Results = append(r.Results, srd521.CohortResult{Target: pc.Name, Outcome: fmt.Sprintf("Contact Patron: the Intelligence saving throw automatically succeeds; one Contact Patron use spent, no spell slot; five questions before campaign second %d.", w.ExpiresAt)})
		} else {
			r.Results = append(r.Results, srd521.CohortResult{Target: pc.Name, Outcome: fmt.Sprintf("Intelligence save %d succeeds; you can ask up to five questions before campaign second %d.", roll.Total, w.ExpiresAt)})
		}
		for _, q := range plan.Contact.Ruling.Questions {
			r.Results = append(r.Results, srd521.CohortResult{Target: "Ask", Outcome: "/spell contact-other-plane:ask-" + q.ID.String() + " — " + q.Question})
		}
		return nil
	}
	diceRolled, total, damage, applied, err := contactShatters(ctx, tx, campaign, pc.ID, request.ActionID, dice)
	if err != nil {
		return err
	}
	contact.DamageDice = diceRolled
	contact.RawDamage = total
	contact.Damage = damage.Taken
	contact.TempHPAbsorbed, contact.Resistance, contact.ZeroHP = damage.TempHPAbsorbed, damage.Resistance, damage.ZeroHP
	contact.HPBefore = &damage.HPBefore
	contact.HPAfter = &damage.HP
	r.Dice = diceRolled
	r.Total = total
	contact.Incapacitated = applied
	if err := guarded(ctx, tx, `UPDATE player_characters SET stats=stats-$3,updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2`, campaign, pc.ID, srd521.ContactWindowKey); err != nil {
		return err
	}
	r.Results = append(r.Results, srd521.CohortResult{Target: pc.Name, Outcome: fmt.Sprintf("Intelligence save %d fails. Six d6 total %d Psychic damage; %d taken. Incapacitated until your completed Long Rest or Greater Restoration.", roll.Total, total, damage.Taken), HPBefore: &damage.HPBefore, HPAfter: &damage.HP})
	return nil
}

// contactShatters is what a failed save against Contact Other Plane does to its caster:
// Psychic damage and the Incapacitated condition. It returns the dice, their total, the
// damage and what the condition did.
func contactShatters(ctx context.Context, tx pgx.Tx, campaign, actor, action uuid.UUID, dice srd521.Dice) ([]int, int, *playerDamage, *srd521.ConditionInstanceReceipt, error) {
	rolled, total, err := srd521.RollContactDamage(dice)
	if err != nil {
		return nil, 0, nil, nil, err
	}
	damage, err := damagePlayer(ctx, tx, campaign, actor, srd521.DamagePart{Type: "psychic", Amount: total}, false, srd521.ContactOtherPlaneSource, nil, dice)
	if err != nil {
		return nil, 0, nil, nil, err
	}
	applied, err := ApplyConditionInstance(ctx, tx, campaign, actor, nil, srd521.ConditionInstance{ID: "contact-other-plane:" + action.String(), Condition: srd521.ConditionIncapacitated, Source: srd521.ContactOtherPlaneSource}, dice)
	return rolled, total, damage, applied, err
}

// reachesPlane rolls the saving throw of a character who casts Contact Other Plane, for a
// casting that the storyteller answers. It reports whether the mind holds.
func reachesPlane(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, encounter *combat.Encounter, action uuid.UUID, r *srd521.CohortCastReceipt, dice srd521.Dice) (bool, error) {
	// The save comes at the end of the casting time. What ends before then doesn't help.
	if err := saveSpellClock(ctx, tx, campaign, r.TimeAfter); err != nil {
		return false, err
	}
	saver, err := saverFor(ctx, tx, campaign, pc.ID, pc.CurrentLocationID, pc.ID, "intelligence", "", srd521.ContactDC, encounter)
	if err != nil {
		return false, err
	}
	save, err := saver.Save.Roll(dice)
	if err != nil {
		return false, err
	}
	said := fmt.Sprintf("on an Intelligence saving throw (%d against DC %d)%s", save.Total, srd521.ContactDC, saver.from())
	if save.Success {
		r.Results = append(r.Results, srd521.CohortResult{Target: pc.Name, Outcome: "succeeds " + said})
		return true, nil
	}
	rolled, total, damage, incapacitated, err := contactShatters(ctx, tx, campaign, pc.ID, action, dice)
	if err != nil {
		return false, err
	}
	said = fmt.Sprintf("fails %s, gets no answer and takes %d Psychic damage", said, damage.Taken)
	if incapacitated != nil && incapacitated.Applied {
		said += ". You are Incapacitated until you finish a Long Rest or Greater Restoration ends it"
	}
	r.Dice, r.Total = rolled, total
	r.Results = append(r.Results, srd521.CohortResult{Target: pc.Name, Outcome: said, HPBefore: &damage.HPBefore, HPAfter: &damage.HP})
	return false, nil
}

// Only a real completed-rest or Greater Restoration resolution calls this
// source-specific end. Independent incapacitation and legacy flags remain.
func endContactIncapacitation(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, encounter *combat.Encounter) (bool, error) {
	_, _, _, conditions, err := conditionHolder(ctx, tx, campaign, actor, encounter)
	if err != nil {
		return false, err
	}
	ended := false
	for _, i := range conditions.Instances {
		if i.Condition != srd521.ConditionIncapacitated || i.Source != srd521.ContactOtherPlaneSource {
			continue
		}
		if _, err := ExpireConditionInstance(ctx, tx, campaign, actor, encounter, i.ID, i.Source); err != nil {
			return false, err
		}
		ended = true
	}
	return ended, nil
}
