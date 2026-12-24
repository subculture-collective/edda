package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// confirmPowerWordHeal restores every Hit Point of each target and ends the
// Charmed, Frightened, Paralyzed, Poisoned and Stunned conditions on it from
// every source, through the shared condition-ending adapter. Other conditions
// stay.
func confirmPowerWordHeal(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, targets []game.CohortTarget, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	for _, t := range targets {
		if t.Kind == "creature" {
			return ErrActionRefresh
		}
		entry, err := healCohortTarget(ctx, tx, campaignID, t, srd521.PowerWordHealAll, encounter, dice)
		if err != nil {
			return err
		}
		ended, err := EndConditionsByEffect(ctx, tx, campaignID, t.ID, encounter, srd521.ConditionEndEvent{Source: srd521.PowerWordHealSource, Conditions: srd521.PowerWordHealConditions})
		if err != nil {
			return err
		}
		names := []string{}
		for _, i := range ended.Ended {
			if !slices.Contains(names, i.Condition) {
				names = append(names, i.Condition)
			}
		}
		if len(names) > 0 {
			entry.Outcome += "; no longer " + strings.Join(names, ", ")
		}
		if _, choice, _ := srd521.ParseCohortEntry(request.Intent.EntryID); choice == srd521.PowerWordHealStand {
			note, err := standWithReaction(ctx, tx, campaignID, t, encounter)
			if err != nil {
				return err
			}
			entry.Outcome += "; " + note
		}
		for _, id := range ended.SourceIDs {
			if !slices.Contains(r.SourceIDs, id) {
				r.SourceIDs = append(r.SourceIDs, id)
			}
		}
		r.Results = append(r.Results, entry)
	}
	return nil
}

// standWithReaction has a Prone target spend its Reaction to stand up, the
// option Power Word Heal gives and never does on its own. The target must be
// the encounter's player character, Prone, with its Reaction available; one
// still Incapacitated after the spell takes no Reaction, so it stays Prone and
// keeps the Reaction.
func standWithReaction(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, t game.CohortTarget, encounter *combat.Encounter) (string, error) {
	i := -1
	if encounter != nil && encounter.Status == "active" {
		i = slices.IndexFunc(encounter.Actors, func(a combat.EncounterActor) bool { return a.Player && a.ID == t.ID })
	}
	if i < 0 || !encounter.Actors[i].IsProne() || encounter.Reaction == nil || !encounter.Reaction.Available || encounter.Reaction.Pending != nil {
		return "", ErrActionRefresh
	}
	var stats []byte
	if err := tx.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, t.ID, campaignID).Scan(&stats); err != nil {
		return "", err
	}
	conditions := game.ReadConditions(stats)
	if conditions.IsIncapacitated() {
		return "is still Incapacitated, so it can't use its Reaction and stays Prone", nil
	}
	conditions.EndProne()
	if err := saveConditions(ctx, tx, campaignID, t.ID, conditions); err != nil {
		return "", err
	}
	encounter.Actors[i].EndProne()
	encounter.Reaction.Available = false
	return "spends its Reaction to stand up from Prone", nil
}

// confirmPowerWordKill kills a creature of 100 Hit Points or fewer outright,
// whatever its Resistances; a stronger one takes 12d12 Psychic damage after
// them. There is no saving throw, and the receipt does not state its Hit
// Points.
func confirmPowerWordKill(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, t game.CohortTarget, encounter *combat.Encounter, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	if t.Kind != "creature" {
		return ErrActionRefresh
	}
	entry := srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name}
	if srd521.PowerWordKillKills(t.HP) {
		if err := killCreatureOutright(ctx, tx, campaignID, t.ID, encounter); err != nil {
			return err
		}
		entry.Outcome = "dies"
		r.Results = append(r.Results, entry)
		return nil
	}
	rolls, total, err := srd521.RollCohortDice(srd521.PowerWordKillDice, 12, dice)
	if err != nil {
		return err
	}
	entry.DamageDice = rolls
	r.Dice, r.Total = append(r.Dice, rolls...), r.Total+total
	h, err := damageAreaTarget(ctx, tx, campaignID, t.ID, false, []srd521.DamagePart{{Type: "psychic", Amount: total}}, srd521.PowerWordKillSpell, encounter, dice)
	if err != nil {
		return err
	}
	entry.Outcome = fmt.Sprintf("takes %d psychic damage", h.Taken) + h.Note
	if h.Killed {
		entry.Outcome += " and dies"
	}
	r.Results = append(r.Results, entry)
	return nil
}

// killCreatureOutright ends an NPC's life as a direct-death effect: no damage,
// so no Resistance, Immunity or concentration check applies. It records the
// death for revival rules, as damage does.
func killCreatureOutright(ctx context.Context, tx pgx.Tx, campaignID, creatureID uuid.UUID, encounter *combat.Encounter) error {
	now, err := damageClock(ctx, tx, campaignID, encounter)
	if err != nil {
		return err
	}
	death, err := json.Marshal(srd521.NewDeathRecord(now, srd521.DeathByInstantEffect))
	if err != nil {
		return err
	}
	var before int
	if err := tx.QueryRow(ctx, `SELECT COALESCE(hp,0) FROM npcs WHERE id=$1 AND campaign_id=$2 AND alive FOR UPDATE`, creatureID, campaignID).Scan(&before); err != nil {
		return ErrActionRefresh
	}
	if _, err := tx.Exec(ctx, `UPDATE npcs SET hp=0,alive=false,properties=jsonb_set(COALESCE(properties,'{}'::jsonb),'{`+srd521.DeathRecordKey+`}',$3::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, creatureID, campaignID, death); err != nil {
		return err
	}
	if before > 0 {
		recordKill(ctx, creatureID)
	}
	if encounterActor(encounter, creatureID) != nil {
		encounter.SetHP(creatureID, 0)
	}
	encounter.WakeOnDamage(creatureID)
	encounter.EndFriendshipOnDamage(creatureID)
	encounter.EndKnockOutOnDamage(creatureID)
	if err := game.HurtHeld(ctx, tx, campaignID, creatureID); err != nil {
		return err
	}
	return recordCharmEnded(ctx, tx, campaignID, encounter.EndOnDamage(creatureID))
}
