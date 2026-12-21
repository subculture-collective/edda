package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// resolveLandsAid plays the Circle of the Land Druid's Land's Aid in the
// caller's transaction, whose Magic action the caller already spent: one Wild
// Shape use, one damage roll shared by the damaged creatures (each with its own
// Constitution save) and one healing roll for the creature healed. The ledger,
// the Hit Points and the encounter's records commit together; the receipt lists
// no creature's Hit Points.
func resolveLandsAid(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, prepared *game.StoredAction, encounter *combat.Encounter, request PreparedAction, dice srd521.Dice) (*srd521.LandsAidReceipt, string, error) {
	if !activeEncounter(encounter) || srd521.LandsAidReason(sheet) != "" {
		return nil, "", ErrActionRefresh
	}
	heal, healing, err := srd521.LandsAidHeal(request.Intent.EntryID)
	if err != nil {
		return nil, "", ErrActionRefresh
	}
	selected, ok := game.ChannelSelection(prepared, request.TargetID, request.TargetIDs)
	if !ok || (!healing && len(selected) == 0) {
		return nil, "", ErrActionRefresh
	}
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &envelope); err != nil || envelope.Build.Features == nil {
		return nil, "", ErrActionRefresh
	}
	level := srd521.DruidLevel(sheet)
	current, _ := srd521.LandsAidUses(sheet)
	envelope.Build.Features.WildShapeSpent++
	receipt := &srd521.LandsAidReceipt{RulesVersion: "srd-5.2.1", Kind: srd521.FeatureLandsAid, DC: srd521.LandsAidDC(sheet), UsesBefore: current, UsesAfter: current - 1, Results: []srd521.ChannelResult{}, SourceIDs: prepared.Preview.SourceIDs}
	healSource := dice
	if healing {
		if healSource, err = beaconDice(ctx, tx, campaignID, heal, prepared.Clock, dice); err != nil {
			return nil, "", err
		}
	}
	damageDice, healDice, damageTotal, healTotal, err := srd521.LandsAidRolls(level, dice, healSource, healing)
	if err != nil {
		return nil, "", err
	}
	receipt.DamageDice, receipt.DamageTotal, receipt.HealingDice, receipt.Healing = damageDice, damageTotal, healDice, healTotal
	var lines []string
	for _, id := range selected {
		a := encounterActor(encounter, id)
		if a == nil || a.Player || a.HP <= 0 {
			return nil, "", ErrActionRefresh
		}
		result := srd521.ChannelResult{TargetID: id.String(), Target: a.Name}
		saver, err := channelSaver(ctx, tx, campaignID, pc, id, "constitution", receipt.DC, encounter)
		if err != nil {
			return nil, "", err
		}
		saved, err := saver.Save.Resolve(dice)
		if err != nil {
			return nil, "", err
		}
		result.Saved = &saved
		hurt, err := damageAreaTarget(ctx, tx, campaignID, id, false, []srd521.DamagePart{{Type: "necrotic", Amount: srd521.LandsAidDamage(damageTotal, saved)}}, "lands-aid-"+request.ActionID.String(), encounter, dice)
		if err != nil {
			return nil, "", err
		}
		result.Damage = hurt.Taken
		result.Outcome = fmt.Sprintf("%s and takes %d necrotic damage%s", saveWord(saved, "constitution"), hurt.Taken, hurt.Note)
		receipt.Results = append(receipt.Results, result)
		lines = append(lines, result.Target+" "+result.Outcome)
		if !activeEncounter(encounter) {
			break
		}
	}
	pcHP := pc.HP
	if healing {
		line, hp, err := landsAidHeal(ctx, tx, campaignID, pc, sheet, encounter, heal, healTotal, receipt)
		if err != nil {
			return nil, "", err
		}
		pcHP = hp
		lines = append(lines, line)
	}
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET hp=$1,stats=jsonb_set(stats,'{srd521,features,wild_shape_spent}',to_jsonb($2::int)),updated_at=clock_timestamp() WHERE id=$3 AND campaign_id=$4`, pcHP, envelope.Build.Features.WildShapeSpent, db.ToPgUUID(pc.ID), db.ToPgUUID(campaignID)); err != nil {
		return nil, "", err
	}
	encounter.SetHP(pc.ID, pcHP)
	return receipt, "Land's Aid with a Magic action: " + strings.Join(lines, "; ") + ".", nil
}

// landsAidHeal restores the one creature's Hit Points and returns the line for
// the narrative and the Druid's Hit Points. The creature is the Druid itself,
// or one the preview offered in reach (an ally or a foe).
func landsAidHeal(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, encounter *combat.Encounter, id uuid.UUID, total int, receipt *srd521.LandsAidReceipt) (string, int, error) {
	result := srd521.ChannelResult{TargetID: id.String(), Healing: total}
	pcHP := pc.HP
	if id == pc.ID {
		result.Target = pc.Name
		healed := min(sheet.MaxHP.Value-sheet.HP.Value, total)
		if encounter.HealingBlocked(id) || sheet.HP.Value <= 0 {
			healed = 0
		}
		pcHP += max(0, healed)
		result.Outcome = fmt.Sprintf("regains %d Hit Points", total)
	} else {
		a := encounterActor(encounter, id)
		if a == nil || a.Player || a.HP <= 0 {
			return "", 0, ErrActionRefresh
		}
		if _, reason := game.ChannelReach(encounter, id, srd521.LandsAidFeet, false); reason != "" {
			return "", 0, ErrActionRefresh
		}
		result.Target = a.Name
		result.Outcome = fmt.Sprintf("regains %d Hit Points", total)
		if hp := min(a.MaxHP, a.HP+total); !encounter.HealingBlocked(id) && hp != a.HP {
			tag, err := tx.Exec(ctx, `UPDATE npcs SET hp=$1,updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 AND alive`, hp, id, db.ToPgUUID(campaignID))
			if err == nil && tag.RowsAffected() != 1 {
				err = ErrActionRefresh
			}
			if err != nil {
				return "", 0, err
			}
			encounter.SetHP(id, hp)
		}
	}
	receipt.Results = append(receipt.Results, result)
	return result.Target + " " + result.Outcome, pcHP, nil
}
