package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// confirmRestoration resolves Mass Heal, Regenerate, Resurrection, True Resurrection
// and Reincarnate.
func confirmRestoration(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, plan *game.CohortPlan, targets []game.CohortTarget, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	switch plan.Spell.ID {
	case srd521.MassHealSpell:
		return confirmMassHeal(ctx, tx, campaignID, pc, sheet, targets, encounter, r, dice)
	case srd521.RegenerateSpell:
		return confirmRegenerate(ctx, tx, campaignID, pc, sheet, targets, encounter, request, r, dice)
	case srd521.ReincarnateSpell:
		return confirmReincarnate(ctx, tx, campaignID, pc, plan, targets[0], r, dice)
	}
	return confirmResurrection(ctx, tx, campaignID, pc, plan, targets[0], request, r, dice)
}

// confirmMassHeal shares the pool in the order the creatures were chosen: each
// regains what it's missing until the pool is spent. A creature's missing Hit
// Points are private, so neither its share nor what is left is ever stated.
func confirmMassHeal(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, targets []game.CohortTarget, encounter *combat.Encounter, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	slot, pool, others := r.SlotLevel, srd521.MassHealPool, 0
	r.Total = pool
	extra := srd521.DiscipleOfLifeBonus(sheet, slot)
	for _, t := range targets {
		hp, maxHP := t.HP, t.MaxHP
		if t.Kind != "creature" {
			if err := tx.QueryRow(ctx, `SELECT hp,max_hp FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, t.ID, campaignID).Scan(&hp, &maxHP); err != nil {
				return err
			}
		}
		missing := max(0, maxHP-hp)
		copied, err := isSimulacrum(ctx, tx, campaignID, t)
		if err != nil {
			return err
		}
		reason, err := cannotHeal(ctx, tx, campaignID, t.ID, encounter)
		if err != nil {
			return err
		}
		blocked := copied || reason != ""
		share := min(missing, pool)
		if blocked {
			share = 0
		}
		pool -= share
		total := share
		if share > 0 {
			total += extra
		}
		entry, err := healCohortTarget(ctx, tx, campaignID, t, total, encounter, dice)
		if err != nil {
			return err
		}
		switch {
		case blocked:
		case share == 0 && missing > 0:
			entry.Outcome = "regains nothing: the 700 Hit Points are spent"
		case share == 0:
			entry.Outcome = "is missing no Hit Points"
		case t.Kind == "creature" && share < missing:
			entry.Outcome = "regains as many of its missing Hit Points as were left of the 700"
		case t.Kind == "creature":
			entry.Outcome = "regains the Hit Points it's missing"
		}
		if share > 0 {
			ended, err := endMassHealConditions(ctx, tx, campaignID, pc, t, encounter)
			if err != nil {
				return err
			}
			if ended {
				entry.Outcome += "; its Blinded, Deafened and Poisoned conditions end"
			}
			if t.ID != pc.ID {
				others++
			}
		}
		entry.Outcome += " (the 700 Hit Points are shared in the order you chose)"
		r.Results = append(r.Results, entry)
	}
	if heal := srd521.BlessedHealerBonus(sheet, slot, others); heal > 0 {
		entry, err := healCohortTarget(ctx, tx, campaignID, game.CohortTarget{ID: pc.ID, Kind: "character", Name: pc.Name}, heal, encounter, dice)
		if err != nil {
			return err
		}
		entry.Outcome = "Blessed Healer: " + entry.Outcome
		r.Results = append(r.Results, entry)
	}
	return nil
}

// endMassHealConditions ends Blinded, Deafened and Poisoned on one healed
// creature and reports whether it had any.
func endMassHealConditions(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, t game.CohortTarget, encounter *combat.Encounter) (bool, error) {
	event := srd521.ConditionEndEvent{Source: srd521.SourceID(srd521.MassHealSpell), Conditions: []string{srd521.ConditionBlinded, srd521.ConditionDeafened, srd521.ConditionPoisoned}}
	if t.Kind == "creature" {
		return endCreatureConditions(ctx, tx, campaignID, t.ID, event)
	}
	// Only the caster's own character stands in the encounter.
	if t.ID != pc.ID {
		encounter = nil
	}
	receipt, err := EndConditionsByEffect(ctx, tx, campaignID, t.ID, encounter, event)
	if err != nil {
		return false, err
	}
	return len(receipt.Ended) > 0, nil
}

// endCreatureConditions is EndConditionsByEffect for an NPC's saved conditions.
func endCreatureConditions(ctx context.Context, tx pgx.Tx, campaignID, id uuid.UUID, event srd521.ConditionEndEvent) (bool, error) {
	var properties []byte
	if err := tx.QueryRow(ctx, `SELECT properties FROM npcs WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, id, campaignID).Scan(&properties); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			err = ErrActionRefresh
		}
		return false, err
	}
	before, err := srd521.DecodeConditions(properties)
	if err != nil {
		return false, err
	}
	receipt, err := srd521.ResolveConditionEnd(before, event)
	if err != nil || len(receipt.Ended) == 0 {
		return false, err
	}
	return true, saveIndigoConditions(ctx, tx, campaignID, id, receipt.After)
}

// confirmRegenerate gives the first healing and leaves the record that pays
// the rest.
func confirmRegenerate(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, targets []game.CohortTarget, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	var err error
	if r.Dice, r.Total, err = srd521.RegenerateRoll(srd521.HealingDice(sheet, dice)); err != nil {
		return err
	}
	_, maximum, err := srd521.RegenerateRoll(srd521.BeaconDice(true, dice))
	if err != nil {
		return err
	}
	return healSpellRecipients(ctx, tx, campaignID, pc, sheet, targets, r, encounter, dice, maximum, func(t game.CohortTarget, entry *srd521.CohortResult) error {
		if entry.Outcome == onlyRepaired {
			return nil
		}
		once := ""
		if unhealed(entry.Outcome) {
			once = ", once it can regain any,"
		}
		record := srd521.RegenerateRecord{CastID: request.ActionID.String(), EndsAt: r.TimeAfter + srd521.RegenerateSeconds, PaidAt: r.TimeAfter}
		query := `UPDATE player_characters SET stats=jsonb_set(stats,'{` + srd521.RegenerateKey + `}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`
		if t.Kind == "creature" {
			record.MaxHP = t.MaxHP
			query = `UPDATE npcs SET properties=jsonb_set(properties,'{` + srd521.RegenerateKey + `}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 AND alive`
		}
		encoded, err := json.Marshal(record)
		if err != nil {
			return err
		}
		if err := guarded(ctx, tx, query, encoded, t.ID, campaignID); err != nil {
			return err
		}
		entry.Outcome += "; for 1 hour" + once + " it regains 1 Hit Point at the start of each of its turns in a fight, or every 6 seconds outside one, and any severed body part grows back after 2 minutes"
		return nil
	})
}

// regenerationTurn pays a live Regenerate as its creature's turn starts.
// Outside a fight the campaign clock pays it (db.SettleRegeneration).
func (r *emanationRun) regenerationTurn(ctx context.Context, encounter *combat.Encounter) error {
	actor := encounter.Active()
	var raw []byte
	var character bool
	err := r.tx.QueryRow(ctx, `SELECT stats->'`+srd521.RegenerateKey+`',true FROM player_characters WHERE id=$1 AND campaign_id=$2 AND stats ? '`+srd521.RegenerateKey+`' AND NOT COALESCE(stats#>'{srd521_death_saves,dead}'='true'::jsonb,false)
		UNION ALL SELECT properties->'`+srd521.RegenerateKey+`',false FROM npcs WHERE id=$1 AND campaign_id=$2 AND alive AND properties ? '`+srd521.RegenerateKey+`'`, actor.ID, r.campaignID).Scan(&raw, &character)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var record srd521.RegenerateRecord
	if err := json.Unmarshal(raw, &record); err != nil {
		return fmt.Errorf("invalid saved Regenerate: %w", err)
	}
	now, err := r.now(ctx, encounter)
	if err != nil {
		return err
	}
	// A creature joins an encounter with its current Hit Points as its maximum,
	// so its ruled maximum comes from the record.
	maximum := actor.MaxHP
	if !character {
		maximum = record.MaxHP
	}
	if now >= record.EndsAt || actor.HP >= maximum || encounter.HealingBlocked(actor.ID) {
		return nil
	}
	target := game.CohortTarget{ID: actor.ID, Kind: "character", Name: actorName(encounter, actor.ID)}
	if !character {
		target.Kind, target.HP, target.MaxHP = "creature", actor.HP, maximum
	}
	if _, err := healCohortTarget(ctx, r.tx, r.campaignID, target, 1, encounter, r.dice); err != nil {
		return err
	}
	r.areaNotes = append(r.areaNotes, fmt.Sprintf("Regenerate: %s regains 1 Hit Point.", target.Name))
	return nil
}

// clearedDeath removes from a revived creature's stats or properties its death and what
// was ruled about it.
const clearedDeath = `-'srd521_death'-'srd521_gentle_repose'-'` + srd521.SpeakDeadTargetKey + `'-'` + srd521.ResurrectionKey + `'` + game.ClearedBody

// reviveCharacter ends the death of one of the owner's characters: it is conscious and
// has one level of Exhaustion fewer, which the returned words say.
func reviveCharacter(ctx context.Context, tx pgx.Tx, campaignID, id uuid.UUID, dice srd521.Dice) (string, error) {
	if err := guarded(ctx, tx, `UPDATE player_characters SET hp=max_hp,stats=stats`+clearedDeath+`,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND stats#>'{srd521_death_saves,dead}'='true'::jsonb`, id, campaignID); err != nil {
		return "", err
	}
	if err := saveDeathSaves(ctx, tx, campaignID, id, srd521.DeathSaves{}); err != nil {
		return "", err
	}
	if _, err := ApplyConditionChange(ctx, tx, campaignID, id, nil, srd521.ConditionChange{Condition: srd521.ConditionUnconscious}, dice); err != nil {
		return "", err
	}
	exhaustion, removed, err := ReduceExhaustion(ctx, tx, campaignID, id, nil, srd521.RevivifyExhaustionSource)
	if err != nil {
		return "", err
	}
	if exhaustion.Before > 0 && !removed {
		return "", ErrActionRefresh
	}
	if removed {
		return fmt.Sprintf(". It returns with Exhaustion level %d, one fewer than it died with", exhaustion.After), nil
	}
	return "", nil
}

// confirmResurrection returns one dead creature with all its Hit Points.
func confirmResurrection(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, t game.CohortTarget, request PreparedAction, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	if err := consumeMaterial(ctx, tx, campaignID, pc.ID, plan.Material); err != nil {
		return err
	}
	truly := plan.Spell.ID == srd521.TrueResurrectionSpell
	outcome := "returns to life with all its Hit Points; its mortal wounds close, its poisons are neutralized and its missing body parts are restored. One diamond consumed"
	if t.Lost {
		outcome = "returns to life beside you in a new body, whole and with all its Hit Points; its poisons are neutralized. One diamond consumed"
	}
	dead, known := srd521.DeadSeconds(t.Raw, r.TimeBefore)
	strains := !truly && known && dead >= srd521.ResurrectionTaxSeconds
	if strains {
		strain, err := json.Marshal(srd521.ResurrectionStrain{CastID: request.ActionID.String()})
		if err != nil {
			return err
		}
		if err := guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(stats,'{`+srd521.ResurrectionStrainKey+`}',$3::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, pc.ID, campaignID, strain); err != nil {
			return err
		}
	}
	poison := srd521.ConditionEndEvent{Source: srd521.SourceID(plan.Spell.ID), Conditions: []string{srd521.ConditionPoisoned}}
	before := 0
	result := func() {
		after := t.MaxHP
		entry := srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: outcome}
		// Another creature's Hit Points stay private.
		if t.Kind == "character" {
			entry.HPBefore, entry.HPAfter = &before, &after
		}
		r.Results = append(r.Results, entry)
		if strains {
			r.Results = append(r.Results, srd521.CohortResult{TargetID: pc.ID.String(), Target: pc.Name, Outcome: "is strained by raising the long dead: until a finished Long Rest it can't cast spells and has Disadvantage on every D20 Test"})
		}
	}
	if t.Kind == "remains" {
		if err := reviveCreature(ctx, tx, campaignID, t, pc.CurrentLocationID, ""); err != nil {
			return err
		}
		if _, err := endCreatureConditions(ctx, tx, campaignID, t.ID, poison); err != nil {
			return err
		}
		result()
		return nil
	}
	// As with every revival, it returns with one level of Exhaustion fewer.
	exhaustion, err := reviveCharacter(ctx, tx, campaignID, t.ID, dice)
	if err != nil {
		return err
	}
	outcome += exhaustion
	if t.Lost {
		if err := game.MakeTrip(ctx, tx, campaignID, t.ID, *pc.CurrentLocationID, nil); err != nil {
			return err
		}
	}
	if _, err := EndConditionsByEffect(ctx, tx, campaignID, t.ID, nil, poison); err != nil {
		return err
	}
	if truly {
		ended, err := endCurses(ctx, tx, campaignID, t.ID, nil, func(srd521.Curse) bool { return true })
		if err != nil {
			return err
		}
		if len(ended) > 0 {
			outcome += ". Its curses end: " + curseWords(ended)
		}
	} else {
		penalty, err := json.Marshal(srd521.RaiseDeadPenalty{Penalty: srd521.RaiseDeadPenaltyInitial, CastID: request.ActionID.String()})
		if err != nil {
			return err
		}
		if err := guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(stats,'{`+srd521.RaiseDeadPenaltyKey+`}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, penalty, t.ID, campaignID); err != nil {
			return err
		}
		outcome += ". It takes a -4 penalty on every D20 Test until its own completed Long Rests remove it, one for each"
	}
	// What ended can raise the maximum, and it returns with all of it.
	if err := tx.QueryRow(ctx, `UPDATE player_characters SET hp=max_hp,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 RETURNING max_hp`, t.ID, campaignID).Scan(&t.MaxHP); err != nil {
		return err
	}
	result()
	return nil
}
