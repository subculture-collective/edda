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

// resolveWildShape takes, replaces or leaves a Druid's Wild Shape form. In a fight the
// caller already spent the Bonus Action. The use, the form, the Temporary Hit Points, the
// equipment that falls and what the encounter knows of the Druid change together.
func resolveWildShape(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, encounter *combat.Encounter, entry string, now int) (*srd521.WildShapeReceipt, error) {
	var stats []byte
	if err := tx.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, db.ToPgUUID(pc.ID), db.ToPgUUID(campaignID)).Scan(&stats); err != nil {
		return nil, err
	}
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(stats, &envelope); err != nil {
		return nil, err
	}
	var r *srd521.WildShapeReceipt
	if entry == srd521.WildShapeEndEntry {
		var err error
		if r, err = srd521.LeaveWildShape(&envelope.Build, now); err != nil {
			return nil, ErrActionRefresh
		}
	} else {
		pool, err := srd521.DecodeTempHP(stats)
		if err != nil {
			return nil, ErrActionRefresh
		}
		var worn []srd521.WornThing
		if form, equipment, _ := srd521.ParseWildShapeEntry(entry); equipment == srd521.EquipmentWear {
			worn, _ = srd521.ReadFormWear(stats, form)
		}
		after, offer, assumed, err := srd521.AssumeWildShape(&envelope.Build, sheet, pool, entry, now, worn...)
		if err != nil {
			return nil, ErrActionRefresh
		}
		r = assumed
		if err := saveGrant(ctx, tx, campaignID, pc.ID, *r.TempHP, after, offer); err != nil {
			return nil, err
		}
		if r.Equipment == srd521.EquipmentFall {
			var err error
			if r.Fallen, err = dropGear(ctx, tx, campaignID, pc.ID); err != nil {
				return nil, err
			}
		}
		// The form has no wings of its species' own.
		if _, err := endDraconicFlight(ctx, tx, campaignID, pc.ID); err != nil {
			return nil, err
		}
	}
	features, err := json.Marshal(envelope.Build.Features)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, features, db.ToPgUUID(pc.ID), db.ToPgUUID(campaignID)); err != nil {
		return nil, err
	}
	if !activeEncounter(encounter) {
		return r, nil
	}
	return r, syncShapes(ctx, tx, campaignID, encounter, now)
}

// dropGear makes everything a character has equipped fall in its space: unequipped, and
// still the character's. A weapon let go of loses its Shillelagh and its Sacred Weapon.
// It returns the items.
func dropGear(ctx context.Context, tx pgx.Tx, campaignID, id uuid.UUID) ([]string, error) {
	rows, err := tx.Query(ctx, `UPDATE items SET equipped=false,properties=properties-'`+srd521.ShillelaghKey+`'-'`+srd521.SacredWeaponKey+`',updated_at=clock_timestamp() WHERE campaign_id=$1 AND player_character_id=$2 AND equipped RETURNING id::text`, db.ToPgUUID(campaignID), db.ToPgUUID(id))
	if err != nil {
		return nil, err
	}
	fallen, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	_, err = tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(jsonb_set(stats,'{srd521,armor}','"none"'::jsonb),'{srd521,shield}','false'::jsonb) WHERE id=$1 AND campaign_id=$2`, db.ToPgUUID(id), db.ToPgUUID(campaignID))
	return fallen, err
}

// wildShapeNarrative describes a confirmed form change.
func wildShapeNarrative(r *srd521.WildShapeReceipt, level int) string {
	if r.Mode == "end" {
		return fmt.Sprintf("You leave your %s form. Your Hit Points stay as they are, and your own statistics return.", r.FormName)
	}
	text := fmt.Sprintf("Wild Shape: you become %s for %s. %d of %d Wild Shape uses remain. You %s. Armor Class %d, Speed %d feet. %s", r.Is(), srd521.TimeLeft(r.EndsAt-r.StartedAt), r.UsesAfter, r.UsesBefore, tempHPOutcome(*r.TempHP), r.ArmorClass, r.SpeedFeet, srd521.WildShapeCastingNote(level))
	if r.Mode == "replace" {
		text += " The new form replaces your previous one."
	}
	switch r.Equipment {
	case srd521.EquipmentFall:
		text += fmt.Sprintf(" %d equipped items fall in your space.", len(r.Fallen))
	case srd521.EquipmentWear:
		text += fmt.Sprintf(" The form wears your %s, and the rest of your equipment merges into it.", strings.Join(r.Worn, " and "))
	default:
		text += " Your equipment merges into the form."
	}
	return text
}

// endWildShapeOnIncapacitated ends the form in force when the Druid gains the
// Incapacitated condition, in the caller's transaction, and returns the form's
// name, or "" when no form was in force. In a fight the Druid is itself again too.
func endWildShapeOnIncapacitated(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, stats []byte, encounter *combat.Encounter) (string, error) {
	var envelope struct {
		Build *srd521.Build `json:"srd521"`
	}
	if json.Unmarshal(stats, &envelope) != nil || envelope.Build == nil || envelope.Build.Features == nil || envelope.Build.Features.WildShape == nil {
		return "", nil
	}
	now, err := game.ReadSpellClock(ctx, tx, campaignID)
	if err != nil {
		return "", err
	}
	r, err := srd521.LeaveWildShape(envelope.Build, now)
	if err != nil {
		return "", nil
	}
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=stats #- '{srd521,features,wild_shape}',updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, db.ToPgUUID(actorID), db.ToPgUUID(campaignID)); err != nil {
		return "", err
	}
	if activeEncounter(encounter) && encounterActor(encounter, actorID) != nil {
		if err := refit(ctx, tx, campaignID, encounter, actorID, now); err != nil {
			return "", err
		}
		encounter.Slips(actorID)
	}
	return r.FormName, nil
}

// resolveWildResurgence makes one Wild Resurgence or Nature Magician
// conversion and saves the Wild Shape uses, the spent slots, the created slots
// and the lock together. The caller already spent the turn's marker.
func resolveWildResurgence(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, kind string, slotLevel int) (*srd521.WildResurgenceReceipt, error) {
	var stats []byte
	if err := tx.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, db.ToPgUUID(pc.ID), db.ToPgUUID(campaignID)).Scan(&stats); err != nil {
		return nil, err
	}
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(stats, &envelope); err != nil || envelope.Build.Features == nil {
		return nil, ErrActionRefresh
	}
	// The sheet the preview used may be stale; the locked row decides.
	current, err := srd521.Project(stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		return nil, ErrActionRefresh
	}
	var receipt *srd521.WildResurgenceReceipt
	switch kind {
	case srd521.WildResurgenceUse:
		receipt, err = srd521.UseWildResurgenceUse(&envelope.Build, current, slotLevel)
	case srd521.WildResurgenceSlot:
		receipt, err = srd521.UseWildResurgenceSlot(&envelope.Build, current, slotLevel)
	default:
		receipt, err = srd521.UseNatureMagician(&envelope.Build, current, slotLevel)
	}
	if err != nil {
		return nil, ErrActionRefresh
	}
	features, err := json.Marshal(envelope.Build.Features)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features}',$3::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, db.ToPgUUID(pc.ID), db.ToPgUUID(campaignID), features); err != nil {
		return nil, err
	}
	return receipt, nil
}

// wildShapeOver says that the hours of the form the character was in are up, or "".
func wildShapeOver(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, was *srd521.Polymorphed) (string, error) {
	if !was.WildShaped() {
		return "", nil
	}
	now, err := damageClock(ctx, tx, campaignID, encounter)
	if err != nil || now < was.Until {
		return "", err
	}
	form, err := was.Shape()
	if err != nil {
		return "", nil
	}
	return fmt.Sprintf(" Your Wild Shape has run out: you are no longer %s.", form.WithArticle()), nil
}
