package engine

import (
	"context"
	"encoding/json"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// saveSpecies writes the build's species record. It leaves the rest of the
// stats alone, which the same transaction may have changed since b was read.
func saveSpecies(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, b *srd521.Build) error {
	encoded, err := json.Marshal(b.Species)
	if err != nil {
		return err
	}
	return guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,species}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, encoded, db.ToPgUUID(actorID), db.ToPgUUID(campaignID))
}

// relentlessEndurance replaces an Orc's drop to 0 HP without dying outright
// with 1 HP, once per Long Rest. The caller tries it last, after everything
// else that keeps the character up. It returns the HP and 0 HP receipt to
// apply. The caller holds the character's row lock.
func relentlessEndurance(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, now int, zero *srd521.ZeroHPReceipt) (int, *srd521.ZeroHPReceipt, error) {
	var level, hp, maxHP, xp int
	var stats []byte
	if err := tx.QueryRow(ctx, `SELECT level,hp,max_hp,experience,stats FROM player_characters WHERE id=$1 AND campaign_id=$2`, actorID, campaignID).Scan(&level, &hp, &maxHP, &xp, &stats); err != nil {
		return 0, nil, err
	}
	sheet, err := srd521.Project(stats, level, hp, maxHP, xp)
	if err != nil {
		// A character without a supported sheet has no species trait.
		return 0, zero, nil
	}
	var envelope struct {
		Build *srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(stats, &envelope); err != nil {
		return 0, nil, err
	}
	if !srd521.SpendRelentlessEndurance(envelope.Build, sheet, level, now) {
		return 0, zero, nil
	}
	return 1, srd521.EnduranceDrop(zero), saveSpecies(ctx, tx, campaignID, actorID, envelope.Build)
}

// resolveAdrenalineRush spends the Orc's use and grants the Temporary Hit
// Points; the caller already spent the Bonus Action and added the Dash.
func resolveAdrenalineRush(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, encounter *combat.Encounter, now int) (*srd521.AdrenalineRushReceipt, string, error) {
	var envelope struct {
		Build *srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
		return nil, "", err
	}
	if srd521.AdrenalineRushReason(envelope.Build, sheet, now) != "" || srd521.SpendSpecies(envelope.Build, pc.Level, srd521.TraitAdrenalineRush) != nil {
		return nil, "", ErrActionRefresh
	}
	if err := saveSpecies(ctx, tx, campaignID, pc.ID, envelope.Build); err != nil {
		return nil, "", err
	}
	grant, err := grantTempHP(ctx, tx, campaignID, pc.ID, sheet.Proficiency.Value, srd521.OrcSource, now)
	if err != nil {
		return nil, "", err
	}
	left := srd521.SpeciesUsesLeft(sheet, srd521.TraitAdrenalineRush)
	r := &srd521.AdrenalineRushReceipt{RulesVersion: "srd-5.2.1", Kind: srd521.TraitAdrenalineRush, UsesBefore: left, UsesAfter: left - 1, TempHP: grant, SourceIDs: []string{srd521.OrcSource}}
	return r, fmt.Sprintf("Adrenaline Rush: Dash with a Bonus Action; %d feet added to this turn's movement. It gives %d Temporary Hit Points: %s %s. %d of %d uses remain.", encounter.BaseSpeed(), grant.Granted, pc.Name, tempHPOutcome(grant), r.UsesAfter, r.UsesBefore), nil
}
