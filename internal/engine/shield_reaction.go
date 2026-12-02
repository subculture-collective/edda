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

// shieldReady reports a player that could cast Shield now: the spell entitled
// and prepared, a slot left and the components at hand, above 0 Hit Points.
func shieldReady(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID) (bool, error) {
	var stats []byte
	var level, hp, maxHP, xp int
	if err := tx.QueryRow(ctx, `SELECT stats,level,hp,max_hp,experience FROM player_characters WHERE id=$1 AND campaign_id=$2`, actorID, campaignID).Scan(&stats, &level, &hp, &maxHP, &xp); err != nil {
		return false, err
	}
	if hp <= 0 {
		return false, nil
	}
	sheet, err := srd521.Project(stats, level, hp, maxHP, xp)
	if err != nil {
		return false, nil
	}
	slot, _ := game.ShieldSlot(stats, sheet, 0)
	return slot > 0, nil
}

// confirmShield casts Shield as the player's Reaction to the pending hit: the
// slot through the shared cohort cast, then +5 Armor Class until the start of
// the caster's next turn, including against the waiting hit, which becomes a
// miss when its total falls below the new Armor Class. It returns the receipt,
// the narrative and the hit the creature's action resumes from.
func confirmShield(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, encounter *combat.Encounter, request PreparedAction, now int, dice srd521.Dice) (*srd521.CohortCastReceipt, string, *npcResume, error) {
	if !activeEncounter(encounter) || !encounter.ShieldPending() || sheet == nil {
		return nil, "", nil, ErrActionRefresh
	}
	slot := request.Intent.SlotLevel
	if _, reason := game.ShieldSlot(pc.Stats, sheet, slot); reason != "" || encounter.SpendShield() != nil {
		return nil, "", nil, ErrActionRefresh
	}
	hit := encounter.Reaction.Pending.Shield
	build, err := bardBuild(pc)
	if err != nil {
		return nil, "", nil, err
	}
	r, err := srd521.BeginCohortCast(build, sheet, srd521.ShieldSpell, slot, request.ActionID.String(), now)
	if err != nil {
		return nil, "", nil, ErrActionRefresh
	}
	if err := srd521.RecallSpellSlot(build, sheet, r, dice); err != nil {
		return nil, "", nil, err
	}
	if err := saveCaster(ctx, tx, campaignID, pc.ID, build, pc.HP); err != nil {
		return nil, "", nil, err
	}
	encounter.AddShield(pc.ID, request.ActionID.String())
	shield := srd521.ApplyShield(hit.Attack, hit.ArmorClass)
	undoProne(encounter, hit.Attack)
	encounter.Reaction.Pending = nil
	outcome := fmt.Sprintf("Armor Class %d to %d until the start of your next turn", shield.ArmorClassBefore, shield.ArmorClassAfter)
	text := fmt.Sprintf("Shield (level %d slot, Reaction): %s.", slot, outcome)
	if shield.OutcomeBefore != shield.OutcomeAfter {
		text += " The attack misses."
	} else {
		text += " The attack still hits."
	}
	r.Reason = fmt.Sprintf("Shield (Reaction; one level %d slot).", slot)
	r.Results = append(r.Results, srd521.CohortResult{TargetID: pc.ID.String(), Target: pc.Name, Outcome: outcome})
	r.SourceIDs = append(r.SourceIDs, "srd-5.2.1:content/combat/reactions")
	return r, text, &npcResume{attack: hit.Attack, index: hit.Index}, nil
}

// undoProne takes back the Prone condition a hit gave the player when a
// reaction has since turned it into a miss.
func undoProne(encounter *combat.Encounter, attack *srd521.AttackReceipt) {
	if attack.Outcome != "miss" || attack.Condition != "prone-applied" {
		return
	}
	attack.Condition = ""
	for i := range encounter.Actors {
		if encounter.Actors[i].Player {
			encounter.Actors[i].Prone = false
		}
	}
}
