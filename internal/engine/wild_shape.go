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

// resolveWildShape takes, replaces or leaves a Druid's Wild Shape
// form in the active encounter; the caller already spent the Bonus Action.
// The use, the form, the Temporary Hit Points, the equipment that falls and
// the encounter's Speed change together.
func resolveWildShape(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, encounter *combat.Encounter, entry string, now int) (*srd521.WildShapeReceipt, error) {
	if encounter == nil || encounter.Status != "active" {
		return nil, ErrActionRefresh
	}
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
		encounter.SetActiveSpeed(sheet.WalkingSpeed())
	} else {
		pool, err := srd521.DecodeTempHP(stats)
		if err != nil {
			return nil, ErrActionRefresh
		}
		after, offer, assumed, err := srd521.AssumeWildShape(&envelope.Build, sheet, pool, entry, now)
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
		encounter.SetActiveSpeed(r.SpeedFeet)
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
	return r, nil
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
		return fmt.Sprintf("You leave your %s form with a Bonus Action. Your Hit Points stay as they are; your own Armor Class and Speed return.", r.FormName)
	}
	text := fmt.Sprintf("Wild Shape with a Bonus Action: you become a %s until campaign second %d. %d of %d Wild Shape uses remain. You %s. Armor Class %d, Speed %d feet. %s", r.FormName, r.EndsAt, r.UsesAfter, r.UsesBefore, tempHPOutcome(*r.TempHP), r.ArmorClass, r.SpeedFeet, srd521.WildShapeCastingNote(level))
	if r.Mode == "replace" {
		text += " The new form replaces your previous one."
	}
	if r.Equipment == srd521.EquipmentFall {
		text += fmt.Sprintf(" %d equipped items fall in your space.", len(r.Fallen))
	} else {
		text += " Your equipment merges into the form."
	}
	return text
}

// confirmWildShapeAttack makes the form's action against the target: each
// attack in the stat block's order, with its printed bonus and damage. A hit
// within the size gate leaves the target Prone. A target that is down or
// knocked out is not attacked again.
func confirmWildShapeAttack(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, prepared *game.StoredAction, encounter *combat.Encounter, request PreparedAction, dice srd521.Dice) (*srd521.WildShapeAttackReceipt, error) {
	target := preparedTarget(prepared, request.TargetID)
	if target == nil || encounter == nil || encounter.Status != "active" {
		return nil, ErrActionRefresh
	}
	var foe *combat.EncounterActor
	for i := range encounter.Actors {
		if encounter.Actors[i].ID == target.ID && !encounter.Actors[i].Player {
			foe = &encounter.Actors[i]
		}
	}
	var envelope struct {
		Build *srd521.Build `json:"srd521"`
	}
	if foe == nil || json.Unmarshal(pc.Stats, &envelope) != nil {
		return nil, ErrActionRefresh
	}
	shape := srd521.ActiveWildShape(envelope.Build, prepared.Clock)
	actionID, primal, ok := srd521.ParseWildShapeAttackEntry(request.Intent.EntryID)
	if !ok {
		return nil, ErrActionRefresh
	}
	var sheet *srd521.CharacterSheet
	if primal != "" {
		var perr error
		if sheet, perr = srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience); perr != nil || !srd521.HasFeature(sheet, srd521.FeaturePrimalStrike) {
			return nil, ErrActionRefresh
		}
	}
	action, attacks, err := srd521.WildShapeAttacks(shape, actionID)
	if err != nil {
		return nil, ErrActionRefresh
	}
	size := ""
	if shape.Form != srd521.RidingHorseForm {
		if size, err = target.TargetSize(); err != nil {
			return nil, ErrActionRefresh
		}
		size = encounter.SizeNow(target.ID, size)
	}
	if err := encounter.PlayerAttackRoll(true, false); err != nil {
		return nil, ErrActionRefresh
	}
	m, _, _ := srd521.WildShapeRecord(shape.Form)
	r := &srd521.WildShapeAttackReceipt{RulesVersion: "srd-5.2.1", Kind: "wild-shape-attack", Form: shape.Form, Action: action.Name, TargetID: target.ID.String(), Target: target.Name, Attacks: []*srd521.AttackReceipt{}, SourceIDs: []string{"srd-5.2.1:character/feature/druid/wild-shape", m.ID}}
	texts := []string{}
	knockedOut := false
	for i, a := range attacks {
		if i > 0 && (encounter.Status != "active" || foe.HP <= 0 || knockedOut) {
			texts = append(texts, "The creature is down, so the remaining attacks are not made.")
			break
		}
		inItsShape(encounter, target)
		ac, err := targetArmorClass(ctx, tx, campaignID, target, prepared.Clock)
		if err != nil {
			return nil, err
		}
		// Slow takes 2 off its Armor Class.
		ac -= encounter.ArmorPenalty(target.ID)
		facts, conditionSources, err := encounter.PlayerAttack()
		if err != nil {
			return nil, ErrActionRefresh
		}
		if facts.AttackerBless, err = game.BlessCastID(ctx, tx, campaignID, pc.ID, prepared.Clock); err != nil {
			return nil, err
		}
		attack, err := srd521.ResolveWildShapeAttack(shape, actionID, a.ID, size, ac, facts, foe.IsProne(), dice)
		if err != nil {
			return nil, ErrActionRefresh
		}
		if err := srd521.ApplyResize(attack, encounter.ResizedBy(pc.ID), dice); err != nil {
			return nil, err
		}
		encounter.SpendAdvantageAgainst(target.ID, pc.ID)
		encounter.EndHide(srd521.HideEndAttack)
		attack.SourceIDs = append(attack.SourceIDs, conditionSources...)
		attack.TargetID, attack.Target = r.TargetID, r.Target
		hitCtx, knockOut := ctx, (*knockOutStrike)(nil)
		if srd521.KnockOutEntry(request.Intent.EntryID) && attack.Outcome != "miss" {
			hitCtx, knockOut = withKnockOut(ctx, target.ID)
		}
		hp, taken, resisted, err := damageCreature(withCriticalHit(hitCtx, attack.Outcome == "critical-hit"), tx, campaignID, target.ID, srd521.DamagePart{Type: attack.DamageType, Amount: attack.Damage}, encounter)
		if err != nil {
			return nil, err
		}
		attack.Damage, attack.Resistance = taken, resisted
		text := fmt.Sprintf("%s %s against %s: %s (total %d), %d %s damage.", m.Name, a.Name, target.Name, attack.Outcome, attack.Total, attack.Damage, attack.DamageType)
		// Primal Strike: the first hit of the turn, on the Druid's own turn.
		if primal != "" && hp > 0 && srd521.PrimalStrikeReason(sheet, attack.Outcome != "miss", true, encounter.Budget.PrimalStrikeUsed) == "" {
			if err := srd521.ApplyPrimalStrike(sheet, attack, primal, dice); err != nil {
				return nil, err
			}
			encounter.Budget.PrimalStrikeUsed = true
			part := attack.PrimalStrike
			if hp, part.Taken, part.Resistance, err = damageCreature(hitCtx, tx, campaignID, target.ID, srd521.DamagePart{Type: part.DamageType, Amount: part.Damage}, encounter); err != nil {
				return nil, err
			}
			text += fmt.Sprintf(" Primal Strike adds %d (%s) %s damage; it takes %d.", part.Damage, joinFaces(part.Dice), strings.ToUpper(part.DamageType[:1])+part.DamageType[1:], part.Taken)
		}
		if note := attack.RollNote(); note != "" {
			text += " " + note
		}
		text += srd521.ResistanceNote(attack.Resistance)
		if knockOut.landed() {
			if hp, attack.KnockOut, err = applyKnockOut(ctx, tx, campaignID, request.ActionID, target, encounter, dice); err != nil {
				return nil, err
			}
			attack.SourceIDs = append(attack.SourceIDs, attack.KnockOut.SourceIDs...)
			text += " " + attack.KnockOut.Effect
			knockedOut = attack.KnockOut.Applied
		}
		encounter.SetHP(target.ID, knockOut.hitPoints(hp))
		if attack.Condition == "prone-applied" && hp > 0 {
			foe.Prone = true
			text += " It has the Prone condition."
		}
		r.Attacks = append(r.Attacks, attack)
		texts = append(texts, text)
	}
	r.Effect = strings.Join(texts, " ")
	return r, nil
}

// endWildShapeOnIncapacitated ends the form in force when the Druid gains the
// Incapacitated condition, in the caller's transaction, and returns the form's
// name, or "" when no form was in force. The encounter actor, when given,
// returns to the Druid's own Speed.
func endWildShapeOnIncapacitated(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, stats []byte, actor *combat.EncounterActor) (string, error) {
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
	if actor != nil {
		var level, hp, maxHP, xp int
		if err := tx.QueryRow(ctx, `SELECT level,hp,max_hp,experience FROM player_characters WHERE id=$1 AND campaign_id=$2`, db.ToPgUUID(actorID), db.ToPgUUID(campaignID)).Scan(&level, &hp, &maxHP, &xp); err != nil {
			return "", err
		}
		if sheet, err := srd521.Project(stats, level, hp, maxHP, xp); err == nil {
			actor.Speed = sheet.WalkingSpeed() + largeFormFeet(stats, now)
		}
	}
	return r.FormName, nil
}

// applyWildShape projects the actor's Wild Shape form in force at now onto
// sheet.
func applyWildShape(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, now int, sheet *srd521.CharacterSheet) error {
	var stats []byte
	if err := tx.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2`, db.ToPgUUID(actorID), db.ToPgUUID(campaignID)).Scan(&stats); err != nil {
		return err
	}
	var envelope struct {
		Build *srd521.Build `json:"srd521"`
	}
	if json.Unmarshal(stats, &envelope) == nil {
		srd521.ApplyWildShape(envelope.Build, sheet, now)
	}
	return nil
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
