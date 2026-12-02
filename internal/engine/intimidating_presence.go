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

// resolveIntimidatingPresence plays the Berserker's Intimidating Presence in
// the caller's transaction, whose Bonus Action (or none, for a restoration) the
// caller already spent. A use spends the one use and makes each chosen creature
// save; a restoration expends a Rage use. The ledger, the conditions and the
// encounter's saved records commit together, and the receipt lists no creature's
// Hit Points.
func resolveIntimidatingPresence(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, prepared *game.StoredAction, encounter *combat.Encounter, request PreparedAction, dice srd521.Dice) (*srd521.PresenceReceipt, string, error) {
	if !activeEncounter(encounter) || srd521.PresenceReason(sheet, request.Intent.EntryID) != "" {
		return nil, "", ErrActionRefresh
	}
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &envelope); err != nil || envelope.Build.Features == nil {
		return nil, "", ErrActionRefresh
	}
	selected, ok := game.ChannelSelection(prepared, request.TargetID, request.TargetIDs)
	if !ok {
		return nil, "", ErrActionRefresh
	}
	b := &envelope.Build
	if request.Intent.EntryID == srd521.PresenceRestoreEntry {
		if len(selected) != 0 {
			return nil, "", ErrActionRefresh
		}
		receipt, err := srd521.RestorePresence(b, sheet)
		if err != nil {
			return nil, "", ErrActionRefresh
		}
		if err := savePresence(ctx, tx, campaignID, pc, b); err != nil {
			return nil, "", err
		}
		return receipt, fmt.Sprintf("Intimidating Presence: you expend a Rage use (%d left) and regain the use, with no action.", receipt.RageAfter), nil
	}
	if len(selected) < 1 {
		return nil, "", ErrActionRefresh
	}
	receipt := &srd521.PresenceReceipt{RulesVersion: "srd-5.2.1", Kind: srd521.FeatureIntimidatingPresence, Mode: "use", DC: srd521.IntimidatingPresenceDC(sheet), UsesBefore: 1, UsesAfter: 0, Results: []srd521.ChannelResult{}, SourceIDs: prepared.Preview.SourceIDs}
	if err := srd521.SpendPresence(b, sheet); err != nil {
		return nil, "", ErrActionRefresh
	}
	var lines []string
	for _, id := range selected {
		a := encounterActor(encounter, id)
		if a == nil || a.Player || a.HP <= 0 {
			return nil, "", ErrActionRefresh
		}
		result, err := presenceFear(ctx, tx, campaignID, pc, encounter, id, receipt.DC, request, dice)
		if err != nil {
			return nil, "", err
		}
		receipt.Results = append(receipt.Results, result)
		lines = append(lines, result.Target+" "+result.Outcome)
	}
	if err := savePresence(ctx, tx, campaignID, pc, b); err != nil {
		return nil, "", err
	}
	return receipt, "Intimidating Presence with a Bonus Action: " + strings.Join(lines, "; ") + ".", nil
}

// presenceFear makes one creature save and, on a failure, gives it the
// Frightened condition for 1 minute with a repeated save at the end of each of
// its turns, which a success ends.
func presenceFear(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, encounter *combat.Encounter, id uuid.UUID, dc int, request PreparedAction, dice srd521.Dice) (srd521.ChannelResult, error) {
	a := encounterActor(encounter, id)
	result := srd521.ChannelResult{TargetID: id.String(), Target: a.Name}
	saver, err := channelSaver(ctx, tx, campaignID, pc, id, "wisdom", dc, encounter)
	if err != nil {
		return result, err
	}
	saved, err := saver.Save.Resolve(dice)
	if err != nil {
		return result, err
	}
	result.Saved = &saved
	if saved {
		result.Outcome = saveWord(true, "wisdom") + ": no effect"
		return result, nil
	}
	instance := srd521.ConditionInstance{ID: srd521.FeatureIntimidatingPresence + ":" + request.ActionID.String() + ":" + id.String(), Condition: srd521.ConditionFrightened, Source: srd521.IntimidatingPresenceSource, Creator: pc.ID.String()}
	applied, err := ApplyConditionInstance(ctx, tx, campaignID, id, encounter, instance, dice)
	if err != nil {
		return result, err
	}
	if !applied.Applied {
		result.Outcome = saveWord(false, "wisdom") + ": it is immune to the Frightened condition"
		return result, nil
	}
	encounter.StartAffliction(combat.Affliction{CastID: request.ActionID.String() + ":" + id.String(), Spell: srd521.FeatureIntimidatingPresence, CasterID: pc.ID, TargetID: id, InstanceID: instance.ID, Source: instance.Source, Ability: "wisdom", DC: dc}, srd521.EncounterRoundsPerMinute)
	result.Outcome = saveWord(false, "wisdom") + ": it is Frightened for 1 minute and saves again at the end of each of its turns"
	return result, nil
}

// savePresence saves the Intimidating Presence use and the Rage uses.
func savePresence(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, b *srd521.Build) error {
	features, err := json.Marshal(map[string]any{"intimidating_presence_spent": b.Features.IntimidatingPresenceSpent, "rage_spent": b.Features.RageSpent})
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features}',(stats->'srd521'->'features')||$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, features, db.ToPgUUID(pc.ID), db.ToPgUUID(campaignID))
	return err
}
