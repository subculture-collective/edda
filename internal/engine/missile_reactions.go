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

// Reactions of worn items to a missile: Gloves of Missile Snaring weaken a hit on their
// wearer, and an Arrow-Catching Shield draws one meant for somebody close by
// (srd521/worn_fight.go).

// snareReady reports a hit that the player's gloves can weaken, with a hand free to do it.
func snareReady(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, player uuid.UUID, attack *srd521.AttackReceipt) (bool, error) {
	if attack.Missile != srd521.MissileWeapon {
		return false, nil
	}
	var stats []byte
	if err := tx.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2`, player, campaignID).Scan(&stats); err != nil {
		return false, err
	}
	now, err := game.ReadSpellClock(ctx, tx, campaignID)
	if err != nil || !srd521.CanSnare(stats, attack, now) {
		return false, err
	}
	held, err := game.ReadHeldObjects(ctx, tx, campaignID, player, true)
	if err != nil {
		return false, err
	}
	_, busy := game.FreeHand(held, game.GrapplingHands(encounter, player))
	return busy == nil, nil
}

// confirmSnare lowers the waiting hit's damage and lets the hit resolve.
func confirmSnare(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, encounter *combat.Encounter, dice srd521.Dice) (*srd521.SnareReceipt, string, *npcResume, error) {
	attack, index := encounter.WaitingHit()
	if attack == nil {
		return nil, "", nil, ErrActionRefresh
	}
	if ready, err := snareReady(ctx, tx, campaignID, encounter, pc.ID, attack); err != nil {
		return nil, "", nil, err
	} else if !ready || encounter.SpendSnare() != nil {
		return nil, "", nil, ErrActionRefresh
	}
	r, err := srd521.Snare(sheet, attack, dice)
	if err != nil {
		return nil, "", nil, err
	}
	encounter.Reaction.Pending = nil
	text := fmt.Sprintf("Gloves of Missile Snaring: d10 %d %+d (Dexterity) = %d; the damage drops from %d to %d, before any Resistance. One reaction spent.", r.Die, r.Dexterity, r.Reduction, r.DamageBefore, r.DamageAfter)
	if r.DamageAfter == 0 {
		text += " You catch the missile in your free hand."
	}
	return r, text, &npcResume{attack: attack, index: index}, nil
}

// arrowOffered reports a hit on the creature that the player can take on itself with an
// Arrow-Catching Shield.
func arrowOffered(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, target uuid.UUID, attack *srd521.AttackReceipt) (bool, error) {
	player := playerActor(encounter)
	if attack.Missile == "" || attack.Outcome == "miss" || player == nil || player.HP <= 0 || player.IsIncapacitated() || player.Wards.Cloud != "" || player.Wards.Mist != "" || encounter.Reaction == nil || !encounter.Reaction.Available || !encounter.InReach(player.ID, target, srd521.ArrowShieldFeet) {
		return false, nil
	}
	var stats []byte
	if err := tx.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2`, player.ID, campaignID).Scan(&stats); err != nil {
		return false, err
	}
	now, err := game.ReadSpellClock(ctx, tx, campaignID)
	return err == nil && srd521.CatchesArrows(stats, now) != "", err
}

// confirmCatchArrow makes the player the target of the hit that waits, against its own
// Armor Class.
func confirmCatchArrow(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, encounter *combat.Encounter) (*srd521.AttackReceipt, string, *npcResume, error) {
	if encounter == nil || !encounter.FamiliarWardPending() || !encounter.Reaction.Pending.FamiliarWard.Shield || encounter.SpendFamiliarWard() != nil {
		return nil, "", nil, ErrActionRefresh
	}
	waiting := encounter.Reaction.Pending.FamiliarWard
	ac, err := armorNow(ctx, tx, campaignID, encounter, encounter.Active().ID, pc.ID, waiting.Attack.Missile)
	if err != nil {
		return nil, "", nil, err
	}
	was := waiting.Attack.Target
	srd521.CatchArrow(waiting.Attack, pc.ID.String(), pc.Name, ac)
	encounter.Reaction.Pending = nil
	text := fmt.Sprintf("Arrow-Catching Shield: the attack on %s turns to you, with its total of %d against your Armor Class %d. One reaction spent.", was, waiting.Attack.Total, ac)
	return waiting.Attack, text, &npcResume{attack: waiting.Attack, index: waiting.Index}, nil
}
