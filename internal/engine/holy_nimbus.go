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

// resolveHolyNimbus manifests, ends or restores the Oath of Devotion Paladin's
// Holy Nimbus in the active encounter; the caller already spent the Bonus
// Action a manifestation takes.
func resolveHolyNimbus(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, encounter *combat.Encounter, entry string, now int) (*srd521.HolyNimbusReceipt, string, error) {
	if !activeEncounter(encounter) {
		return nil, "", ErrActionRefresh
	}
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
		return nil, "", err
	}
	r, err := srd521.UseHolyNimbus(&envelope.Build, sheet, now, entry)
	if err != nil {
		return nil, "", ErrActionRefresh
	}
	features, err := json.Marshal(envelope.Build.Features)
	if err != nil {
		return nil, "", err
	}
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, features, db.ToPgUUID(pc.ID), db.ToPgUUID(campaignID)); err != nil {
		return nil, "", err
	}
	switch entry {
	case srd521.HolyNimbusDismissEntry:
		return r, "You end your Holy Nimbus with no action. The use stays spent.", nil
	case srd521.HolyNimbusRestoreEntry:
		return r, "You expend a level 5 spell slot with no action to restore your Holy Nimbus use.", nil
	}
	return r, fmt.Sprintf("Holy Nimbus with a Bonus Action: your aura shines with holy power for 10 minutes, until campaign second %d. An enemy that starts its turn in the aura takes %d Radiant damage. Its Bright Light is sunlight.", r.EndsAt, srd521.HolyNimbusDamage(sheet)), nil
}

// holyNimbusTurn burns a foe that starts its turn in the Paladin's aura while
// a Holy Nimbus shines and the aura is active: Radiant damage equal to the
// Paladin's Charisma modifier plus Proficiency Bonus. A foe whose distance is
// not ruled, beyond the aura or fallen takes none.
func (r *emanationRun) holyNimbusTurn(ctx context.Context, encounter *combat.Encounter, creature uuid.UUID) error {
	player := encounterPlayer(encounter)
	if player == nil || !encounter.IsFoe(creature) || encounterActor(encounter, creature).HP <= 0 || player.Conditions.IsIncapacitated() {
		return nil
	}
	var stats []byte
	var level, hp, maxHP, xp int
	if err := r.tx.QueryRow(ctx, `SELECT stats,level,hp,max_hp,experience FROM player_characters WHERE id=$1 AND campaign_id=$2`, player.ID, r.campaignID).Scan(&stats, &level, &hp, &maxHP, &xp); err != nil {
		return err
	}
	var envelope struct {
		Build *srd521.Build `json:"srd521"`
	}
	if json.Unmarshal(stats, &envelope) != nil || envelope.Build == nil || envelope.Build.Features == nil || envelope.Build.Features.HolyNimbusUntil == nil {
		return nil
	}
	now, err := r.now(ctx, encounter)
	if err != nil {
		return err
	}
	sheet, err := srd521.Project(stats, level, hp, maxHP, xp)
	if err != nil {
		return nil
	}
	if _, active := srd521.HolyNimbusActiveUntil(envelope.Build, now); !active || !srd521.HasFeature(sheet, srd521.FeatureHolyNimbus) {
		return nil
	}
	radius := srd521.AuraRadius(srd521.PaladinLevel(sheet))
	if distance := encounter.DistanceTo(creature); distance < 0 || distance > radius {
		return nil
	}
	amount := srd521.HolyNimbusDamage(sheet)
	name := actorName(encounter, creature)
	if amount == 0 {
		return nil
	}
	hurt, err := damageAreaTarget(ctx, r.tx, r.campaignID, creature, false, []srd521.DamagePart{{Type: "radiant", Amount: amount}}, "holy-nimbus", encounter, r.dice)
	if err != nil {
		return err
	}
	r.areaNotes = append(r.areaNotes, fmt.Sprintf("Holy Nimbus burns %s for %d radiant damage as its turn starts in your aura%s.", name, hurt.Taken, hurt.Note))
	return nil
}

// encounterPlayer is the player's actor in the encounter, or nil.
func encounterPlayer(encounter *combat.Encounter) *combat.EncounterActor {
	for i := range encounter.Actors {
		if encounter.Actors[i].Player {
			return &encounter.Actors[i]
		}
	}
	return nil
}
