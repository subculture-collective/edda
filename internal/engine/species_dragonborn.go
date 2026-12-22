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

// resolveBreathWeapon plays a Dragonborn's exhalation in the caller's
// transaction, whose attack the caller already spent: one use, one damage roll
// shared by every creature in the area, and each creature's own Dexterity save.
// A success halves the roll before any Resistance halves the rest.
func resolveBreathWeapon(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, prepared *game.StoredAction, encounter *combat.Encounter, request PreparedAction, dice srd521.Dice) (*srd521.BreathWeaponReceipt, string, error) {
	_, area, ok := srd521.BreathArea(request.Intent.EntryID)
	if !ok || !activeEncounter(encounter) || prepared.Breath == nil || len(prepared.Breath.Creatures) == 0 {
		return nil, "", ErrActionRefresh
	}
	var envelope struct {
		Build *srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
		return nil, "", err
	}
	if srd521.BreathWeaponReason(envelope.Build, sheet, prepared.Clock) != "" || srd521.SpendSpecies(envelope.Build, pc.Level, srd521.TraitDragonbornBreath) != nil {
		return nil, "", ErrActionRefresh
	}
	if err := saveSpecies(ctx, tx, campaignID, pc.ID, envelope.Build); err != nil {
		return nil, "", err
	}
	// Forcing a saving throw extends a Rage, like an attack roll.
	if err := encounter.PlayerAttackRoll(false, false); err != nil {
		return nil, "", ErrActionRefresh
	}
	// Thirsting Blade's other attack stays the bonded pact weapon's.
	if srd521.ThirstingOnly(sheet) {
		encounter.Budget.PactExtra = encounter.Budget.Attacks > 0
	}
	left := srd521.SpeciesUsesLeft(sheet, srd521.TraitDragonbornBreath)
	r := &srd521.BreathWeaponReceipt{RulesVersion: "srd-5.2.1", Kind: srd521.TraitDragonbornBreath, Shape: area.Shape, SizeFeet: area.SizeFeet, DC: srd521.BreathWeaponDC(sheet), DamageType: srd521.BreathWeaponType(sheet), UsesBefore: left, UsesAfter: left - 1, Results: []srd521.ChannelResult{}, SourceIDs: []string{srd521.DragonbornSource}}
	var err error
	if r.Dice, r.Total, err = srd521.RollBreathWeapon(pc.Level, dice); err != nil {
		return nil, "", err
	}
	var lines []string
	for _, t := range prepared.Breath.Creatures {
		saver, err := saverFor(ctx, tx, campaignID, pc.ID, pc.CurrentLocationID, t.ID, "dexterity", t.Cover, r.DC, encounter)
		if err != nil {
			return nil, "", err
		}
		saved, err := saver.Save.Resolve(dice)
		if err != nil {
			return nil, "", err
		}
		amount := r.Total
		if saved {
			amount /= 2
		}
		hurt, err := damageAreaTarget(ctx, tx, campaignID, t.ID, saver.Character, []srd521.DamagePart{{Type: r.DamageType, Amount: amount}}, "breath-weapon-"+request.ActionID.String(), encounter, dice)
		if err != nil {
			return nil, "", err
		}
		result := srd521.ChannelResult{TargetID: t.ID.String(), Target: t.Name, Saved: &saved, Damage: hurt.Taken}
		result.Outcome = fmt.Sprintf("%s and takes %d %s damage%s", saveWord(saved, "dexterity"), hurt.Taken, r.DamageType, hurt.Note)
		if len(saver.Notes) > 0 {
			result.Outcome += " (" + strings.Join(saver.Notes, "; ") + ")"
		}
		r.Results = append(r.Results, result)
		lines = append(lines, t.Name+" "+result.Outcome)
	}
	return r, fmt.Sprintf("Breath Weapon in place of an attack: a %d-foot %s of %s damage, %dd10 = %d, Dexterity save DC %d. %s. %d of %d uses remain.", r.SizeFeet, area.Shape, r.DamageType, len(r.Dice), r.Total, r.DC, strings.Join(lines, "; "), r.UsesAfter, r.UsesBefore), nil
}

// resolveDraconicFlight brings a Dragonborn's spectral wings out or retracts
// them; in an encounter the caller already spent the Bonus Action the wings
// take. The Fly Speed equals the Speed, so the encounter's Speed stays.
func resolveDraconicFlight(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, entry string, now int) (*srd521.DraconicFlightReceipt, string, error) {
	var envelope struct {
		Build *srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
		return nil, "", err
	}
	switch entry {
	case "":
		r, err := srd521.StartDraconicFlight(envelope.Build, sheet, pc.Level, now)
		if err != nil {
			return nil, "", ErrActionRefresh
		}
		return r, fmt.Sprintf("Draconic Flight: spectral wings give you a Fly Speed of %d feet for 10 minutes, until campaign second %d. They vanish if you are Incapacitated. You can't use it again until you finish a Long Rest.", r.FlySpeedFeet, r.EndsAt), saveSpecies(ctx, tx, campaignID, pc.ID, envelope.Build)
	case srd521.DraconicFlightDismissEntry:
		r, err := srd521.EndDraconicFlight(envelope.Build, now)
		if err != nil {
			return nil, "", ErrActionRefresh
		}
		note, err := endDraconicFlight(ctx, tx, campaignID, pc.ID)
		return r, "You retract your spectral wings with no action. The use stays spent." + note, err
	}
	return nil, "", ErrActionRefresh
}

// endDraconicFlight ends a character's Draconic Flight, if it has one. A height
// the GM ruled for it becomes a fall to resolve when nothing else keeps the
// character aloft. The note says what ended, or is empty.
func endDraconicFlight(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID) (string, error) {
	tag, err := tx.Exec(ctx, `UPDATE player_characters SET stats=stats #- '{srd521,species,flight_until}',updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2
 AND (stats#>>'{srd521,species,flight_until}')::bigint>COALESCE((SELECT (t.day-1)::bigint*86400+t.hour*3600+t.minute*60+t.second FROM campaign_time t WHERE t.campaign_id=$2),28800)`, db.ToPgUUID(actorID), db.ToPgUUID(campaignID))
	if err != nil || tag.RowsAffected() == 0 {
		return "", err
	}
	var aloft, falling bool
	const read = `SELECT stats ? 'srd521_fly_landing' FROM player_characters WHERE id=$1 AND campaign_id=$2`
	if err := tx.QueryRow(ctx, read, db.ToPgUUID(actorID), db.ToPgUUID(campaignID)).Scan(&aloft); err != nil {
		return "", err
	}
	if aloft {
		if err := db.ExpireCastingEffects(ctx, tx, campaignID); err != nil {
			return "", err
		}
		if err := tx.QueryRow(ctx, read, db.ToPgUUID(actorID), db.ToPgUUID(campaignID)).Scan(&aloft); err != nil {
			return "", err
		}
		falling = !aloft
	}
	if falling {
		return " Draconic Flight ends, and nothing else holds you up: resolve the fall.", nil
	}
	return " Draconic Flight ends.", nil
}
