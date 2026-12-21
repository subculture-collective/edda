package engine

import (
	"context"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Roster foes (docs/foe-roster.md): the Priest Acolyte's Healing Word and the
// player's Counterspell against it.

// foeCasts starts the active roster foe's spell at the start of its turn: a
// Priest Acolyte missing Hit Points casts Healing Word on itself with its
// Bonus Action and spends Divine Aid; a Cultist Fanatic casts Hold Person on
// the player with its Action. When the player could answer with Counterspell,
// the spell waits for that decision and foeCasts reports true; otherwise it
// resolves at once.
func foeCasts(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, dice srd521.Dice) (bool, error) {
	foe := encounter.Active()
	if encounter.Foe == nil || foe.ID != encounter.FocusFoe().ID {
		return false, nil
	}
	if err := game.SyncBefuddlement(ctx, tx, campaignID, encounter, true); err != nil {
		return false, err
	}
	if foe.BefuddlementCast != "" {
		return false, nil
	}
	var spell string
	switch {
	case encounter.Budget.BonusAction && !encounter.Silenced(foe.ID) && srd521.FoeCastsHealingWord(*encounter.Foe, foe.HP, foe.MaxHP, foe.UseSpent(srd521.FoeHealingWord)):
		spell = srd521.HealingWordSpell
		encounter.Budget.BonusAction = false
		foe.SpentUses = append(foe.SpentUses, srd521.FoeHealingWord)
	case encounter.FoeHoldPersonNow():
		spell = srd521.HoldPersonSpell
		encounter.Budget.Action = false
		foe.SpentUses = append(foe.SpentUses, srd521.FoeHoldPerson)
	default:
		return false, nil
	}
	ready, err := counterspellReady(ctx, tx, campaignID, encounter)
	if err != nil {
		return false, err
	}
	if ready {
		encounter.Reaction.Pending = &combat.ReactionTrigger{ID: uuid.New(), TargetID: foe.ID, SpaceRevision: encounter.Space.Revision, FoeSpell: &combat.FoeSpellTrigger{Spell: spell}}
		return true, nil
	}
	_, err = settleFoeSpell(ctx, tx, campaignID, encounter, spell, 0, dice)
	return false, err
}

// counterspellReady reports a player that could cast Counterspell at the
// active foe now: its Reaction, a qualifying slot and the components, above
// 0 Hit Points and not Incapacitated, seeing the caster within 60 feet.
func counterspellReady(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter) (bool, error) {
	var player *combat.EncounterActor
	for i := range encounter.Actors {
		if encounter.Actors[i].Player {
			player = &encounter.Actors[i]
		}
	}
	if player == nil || encounter.Reaction == nil || !encounter.Reaction.Available || player.IsIncapacitated() || !encounter.Space.SeenWithin(srd521.CounterspellRangeFeet) || encounter.Unseen(encounter.Active().ID) || !encounter.PlayerSeesFoe() {
		return false, nil
	}
	var stats []byte
	var level, hp, maxHP, xp int
	if err := tx.QueryRow(ctx, `SELECT stats,level,hp,max_hp,experience FROM player_characters WHERE id=$1 AND campaign_id=$2`, player.ID, campaignID).Scan(&stats, &level, &hp, &maxHP, &xp); err != nil {
		return false, err
	}
	if hp <= 0 {
		return false, nil
	}
	sheet, err := srd521.Project(stats, level, hp, maxHP, xp)
	if err != nil {
		return false, nil
	}
	slot, _ := game.CounterspellSlot(stats, sheet, 0)
	return slot > 0, nil
}

// settleFoeSpell resolves the active foe's spell once, against a Counterspell
// with save DC dc (0 for none): Healing Word saves its healing, Hold Person
// rolls the player's save.
func settleFoeSpell(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, spell string, dc int, dice srd521.Dice) (*srd521.FoeSpellReceipt, error) {
	foe := encounter.Active()
	if encounter.Foe == nil {
		return nil, ErrActionRefresh
	}
	if err := game.SyncBefuddlement(ctx, tx, campaignID, encounter, true); err != nil {
		return nil, err
	}
	if foe.BefuddlementCast != "" {
		return nil, ErrActionRefresh
	}
	if spell == srd521.HoldPersonSpell {
		r, err := srd521.ResolveFoeHoldPerson(*encounter.Foe, foe.Name, foe.ID.String(), dc, dice)
		if err != nil {
			return nil, ErrActionRefresh
		}
		if !r.Countered {
			if err := holdPlayer(ctx, tx, campaignID, encounter, foe, r, dice); err != nil {
				return nil, err
			}
		}
		encounter.NoteFoeSpell(r)
		return r, nil
	}
	now, err := damageClock(ctx, tx, campaignID, encounter)
	if err != nil {
		return nil, err
	}
	healDice, err := beaconDice(ctx, tx, campaignID, foe.ID, now, dice)
	if err != nil {
		return nil, err
	}
	r, err := srd521.ResolveFoeHealingWord(*encounter.Foe, foe.Name, foe.ID.String(), foe.HP, foe.MaxHP, dc, healDice)
	if err != nil {
		return nil, ErrActionRefresh
	}
	if r.Healing > 0 {
		if encounter.HealingBlocked(foe.ID) {
			r.HPAfter, r.Healing = r.HPBefore, 0
		} else {
			tag, err := tx.Exec(ctx, `UPDATE npcs SET hp=$1,updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 AND alive AND hp=$4`, r.HPAfter, foe.ID, campaignID, r.HPBefore)
			if err != nil {
				return nil, err
			}
			if tag.RowsAffected() != 1 {
				return nil, ErrActionRefresh
			}
			encounter.SetHP(foe.ID, r.HPAfter)
		}
	}
	encounter.NoteFoeSpell(r)
	return r, nil
}

// confirmCounterspell casts Counterspell as the player's Reaction to the
// pending foe spell: the slot through the shared cohort cast, then the
// caster's Constitution save against the player's spell save DC. It returns
// the receipt, the narrative and the resume that runs the rest of the foe's
// turn.
func confirmCounterspell(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, encounter *combat.Encounter, request PreparedAction, now int, dice srd521.Dice) (*srd521.CohortCastReceipt, string, *npcResume, error) {
	if !activeEncounter(encounter) || !encounter.FoeSpellPending() || sheet == nil || sheet.Spellcasting == nil {
		return nil, "", nil, ErrActionRefresh
	}
	slot := request.Intent.SlotLevel
	if _, reason := game.CounterspellSlot(pc.Stats, sheet, slot); reason != "" || !encounter.Space.SeenWithin(srd521.CounterspellRangeFeet) || encounter.Unseen(encounter.Active().ID) || encounter.SpendCounterspell() != nil {
		return nil, "", nil, ErrActionRefresh
	}
	dc := srd521.SpellSaveDC(sheet)
	build, err := bardBuild(pc)
	if err != nil {
		return nil, "", nil, err
	}
	r, err := srd521.BeginCohortCast(build, sheet, srd521.CounterspellSpell, slot, request.ActionID.String(), now)
	if err != nil {
		return nil, "", nil, ErrActionRefresh
	}
	if err := saveCaster(ctx, tx, campaignID, pc.ID, build, pc.HP); err != nil {
		return nil, "", nil, err
	}
	cast := encounter.Reaction.Pending.FoeSpell.Spell
	encounter.Reaction.Pending = nil
	spell, err := settleFoeSpell(ctx, tx, campaignID, encounter, cast, dc, dice)
	if err != nil {
		return nil, "", nil, err
	}
	outcome := "the spell takes effect"
	if spell.Countered {
		outcome = "the spell dissipates with no effect"
	}
	r.Reason = fmt.Sprintf("Counterspell (Reaction; one level %d slot).", slot)
	r.Results = append(r.Results, srd521.CohortResult{TargetID: spell.CasterID, Target: spell.Caster, Outcome: outcome})
	r.SourceIDs = append(r.SourceIDs, "srd-5.2.1:content/combat/reactions")
	text := fmt.Sprintf("Counterspell (level %d slot, Reaction):", slot) + spell.Note()
	return r, text, &npcResume{cast: true}, nil
}

// declineCounterspell lets the pending foe spell take effect and resumes the
// foe's turn.
func declineCounterspell(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, dice srd521.Dice) (string, *npcResume, error) {
	cast := encounter.Reaction.Pending.FoeSpell.Spell
	encounter.Reaction.Pending = nil
	spell, err := settleFoeSpell(ctx, tx, campaignID, encounter, cast, 0, dice)
	if err != nil {
		return "", nil, err
	}
	return "Counterspell declined. No reaction or spell slot spent." + spell.Note(), &npcResume{cast: true}, nil
}
