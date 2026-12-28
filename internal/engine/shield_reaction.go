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
// and prepared, a slot left and the components at hand, or a scroll of it, above
// 0 Hit Points. On its own turn it may already have cast what the turn allows.
func shieldReady(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, actorID uuid.UUID) (bool, error) {
	ready := game.ShieldSlot
	if encounter.ReactionCastReason(false) != "" || encounter.RageCastReason() != "" {
		return false, nil
	}
	if reason := encounter.ReactionCastReason(true); reason != "" {
		ready = func([]byte, *srd521.CharacterSheet, int) (int, string) { return 0, reason }
	}
	return reactionSpellReady(ctx, tx, campaignID, actorID, srd521.ShieldSpell, ready)
}

// reactionSpellReady reports a player above 0 Hit Points that has a slot for the
// Reaction spell, as ready says, or a scroll of it that they can read.
func reactionSpellReady(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, spell string, ready func([]byte, *srd521.CharacterSheet, int) (int, string)) (bool, error) {
	pc := domain.PlayerCharacter{ID: actorID, CampaignID: campaignID}
	if err := tx.QueryRow(ctx, `SELECT stats,level,hp,max_hp,experience FROM player_characters WHERE id=$1 AND campaign_id=$2`, actorID, campaignID).Scan(&pc.Stats, &pc.Level, &pc.HP, &pc.MaxHP, &pc.Experience); err != nil {
		return false, err
	}
	if pc.HP <= 0 {
		return false, nil
	}
	if srd521.Quelled(pc.Stats) {
		return false, nil // nor can anybody inside an Antimagic Field
	}
	now, err := game.ReadSpellClock(ctx, tx, campaignID)
	if err != nil {
		return false, err
	}
	if !game.CastsInShape(pc.Stats, pc.Level, spell, now) {
		return false, nil // a Beast can't cast
	}
	if mist, err := game.GaseousFormOn(ctx, tx, campaignID, actorID, now); err != nil || mist != nil {
		return false, err // nor can a cloud of mist
	}
	if srd521.WindWalkOn(pc.Stats, now).IsCloud(now) {
		return false, nil // nor can a wisp of cloud
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		return false, nil
	}
	if slot, _ := ready(pc.Stats, sheet, 0); slot > 0 {
		return true, nil
	}
	return game.ItemReacts(ctx, tx, pc, spell)
}

// confirmShield casts Shield as the player's Reaction to the pending hit: the
// slot or scroll through the shared cohort cast, then +5 Armor Class until the start of
// the caster's next turn, including against the waiting hit, which becomes a
// miss when its total falls below the new Armor Class. A scroll that fails its
// check leaves the hit as it was. It returns the receipt, the narrative and the
// hit the creature's action resumes from.
func confirmShield(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, scroll *game.ItemCast, sheet *srd521.CharacterSheet, encounter *combat.Encounter, request PreparedAction, now int, dice srd521.Dice) (*srd521.CohortCastReceipt, string, *npcResume, error) {
	if !activeEncounter(encounter) || !encounter.ShieldPending() || sheet == nil {
		return nil, "", nil, ErrActionRefresh
	}
	if encounter.ReactionCastReason(scroll == nil) != "" || encounter.SpendShield() != nil {
		return nil, "", nil, ErrActionRefresh
	}
	hit := encounter.Reaction.Pending.Shield
	r, with, cast, err := castReaction(ctx, tx, campaignID, pc, sheet, encounter, request, scroll, srd521.ShieldSpell, now, dice)
	if err != nil {
		return nil, "", nil, err
	}
	r.SourceIDs = append(r.SourceIDs, "srd-5.2.1:content/combat/reactions")
	if !cast {
		encounter.Reaction.Pending = nil
		return r, r.Reason + " Your Reaction is spent and the attack still hits.", &npcResume{attack: hit.Attack, index: hit.Index}, nil
	}
	if err := encounter.SpendReactionCast(scroll == nil); err != nil {
		return nil, "", nil, ErrActionRefresh
	}
	encounter.AddShield(pc.ID, request.ActionID.String())
	shield := srd521.ApplyShield(hit.Attack, hit.ArmorClass)
	undoProne(encounter, hit.Attack)
	encounter.Reaction.Pending = nil
	outcome := fmt.Sprintf("Armor Class %d to %d until the start of your next turn", shield.ArmorClassBefore, shield.ArmorClassAfter)
	text := fmt.Sprintf("Shield (%s, Reaction):%s %s.", with, reactionNote(r), outcome)
	if shield.OutcomeBefore != shield.OutcomeAfter {
		text += " The attack misses."
	} else {
		text += " The attack still hits."
	}
	r.Reason = fmt.Sprintf("Shield (Reaction; %s).%s", paidWith(r, with), reactionNote(r))
	r.Results = append(r.Results, srd521.CohortResult{TargetID: pc.ID.String(), Target: pc.Name, Outcome: outcome})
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
