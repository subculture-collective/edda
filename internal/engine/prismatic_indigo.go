package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const prismaticIndigoKey = "srd521_prismatic_indigo"

// prismaticIndigoPending is kept on a ruled NPC until it next enters an
// encounter. NPC condition state otherwise exists only on an encounter actor.
type prismaticIndigoPending struct {
	RayID    string    `json:"ray_id"`
	CasterID uuid.UUID `json:"caster_id"`
	DC       int       `json:"dc"`
}

// confirmPrismaticIndigo applies Indigo's source-bound Restrained instance
// after its own failed initial Dexterity save. rayID must distinguish each
// Indigo ray, including the two rays produced by an eighth-ray result.
func confirmPrismaticIndigo(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, caster domain.PlayerCharacter, target game.CohortTarget, encounter *combat.Encounter, rayID string, dc int, dice srd521.Dice) (string, error) {
	if rayID == "" || dc < 1 || target.ID == uuid.Nil {
		return "", ErrActionRefresh
	}
	if encounter == nil || encounter.Status != "active" || encounterActor(encounter, target.ID) == nil {
		if err := storePrismaticIndigo(ctx, tx, campaignID, target.ID, prismaticIndigoPending{RayID: rayID, CasterID: caster.ID, DC: dc}); err != nil {
			return "", err
		}
		return "is Restrained when it next enters an encounter and then repeats a Constitution save at the end of each turn", nil
	}
	instance := prismaticIndigoInstance(rayID, srd521.ConditionRestrained)
	applied, err := ApplyConditionInstance(ctx, tx, campaignID, target.ID, encounter, instance, dice)
	if err != nil {
		return "", err
	}
	if !applied.Applied {
		return "is immune to the Restrained condition", nil
	}
	encounter.StartAffliction(combat.Affliction{
		CastID:     rayID,
		Spell:      srd521.PrismaticSpraySpell,
		CasterID:   caster.ID,
		TargetID:   target.ID,
		InstanceID: instance.ID,
		Source:     instance.Source,
		Ability:    "constitution",
		DC:         dc,
		Persistent: true,
	}, 0)
	return "is Restrained and repeats a Constitution save at the end of each turn", nil
}

func storePrismaticIndigo(ctx context.Context, tx pgx.Tx, campaignID, target uuid.UUID, record prismaticIndigoPending) error {
	for _, table := range []string{"npcs", "player_characters"} {
		column := "properties"
		if table == "player_characters" {
			column = "stats"
		}
		var raw []byte
		query := fmt.Sprintf(`SELECT %s->$3::text FROM %s WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, column, table)
		err := tx.QueryRow(ctx, query, target, campaignID, prismaticIndigoKey).Scan(&raw)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		var records []prismaticIndigoPending
		if len(raw) > 0 && string(raw) != "null" && json.Unmarshal(raw, &records) != nil {
			return ErrActionRefresh
		}
		if slices.ContainsFunc(records, func(r prismaticIndigoPending) bool { return r.RayID == record.RayID }) {
			return ErrActionRefresh
		}
		records = append(records, record)
		encoded, err := json.Marshal(records)
		if err != nil {
			return err
		}
		update := fmt.Sprintf(`UPDATE %s SET %s=jsonb_set(COALESCE(%s,'{}'::jsonb),ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, table, column, column)
		tag, err := tx.Exec(ctx, update, target, campaignID, prismaticIndigoKey, encoded)
		if err != nil || tag.RowsAffected() != 1 {
			return ErrActionRefresh
		}
		return nil
	}
	return ErrActionRefresh
}

// materializePrismaticIndigo moves pending NPC effects into the encounter as
// it starts. Every record is bound to this exact NPC row and removed only once
// its condition was added to that actor.
func materializePrismaticIndigo(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, dice srd521.Dice) error {
	if encounter == nil || encounter.Status != "active" {
		return nil
	}
	for _, actor := range encounter.Actors {
		if actor.ID == uuid.Nil {
			continue
		}
		if err := materializePrismaticIndigoActor(ctx, tx, campaignID, encounter, actor, dice); err != nil {
			return err
		}
	}
	return nil
}

func materializePrismaticIndigoActor(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, actor combat.EncounterActor, dice srd521.Dice) error {
	table, column := "npcs", "properties"
	if actor.Player {
		table, column = "player_characters", "stats"
	}
	var raw, saved []byte
	query := fmt.Sprintf(`SELECT %[1]s->$3::text,%[1]s FROM %[2]s WHERE id=$1 AND campaign_id=$2 AND (%[1]s ? $3 OR %[1]s ? 'srd521_conditions') FOR UPDATE`, column, table)
	err := tx.QueryRow(ctx, query, actor.ID, campaignID, prismaticIndigoKey).Scan(&raw, &saved)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if !actor.Player {
		conditions, err := srd521.DecodeConditions(saved)
		if err != nil {
			return err
		}
		for _, instance := range conditions.Instances {
			if instance.Condition != srd521.ConditionPetrified || instance.Source != srd521.PrismaticSpraySource || slices.Contains(actor.Instances, instance) {
				continue
			}
			if _, err := ApplyConditionInstance(ctx, tx, campaignID, actor.ID, encounter, instance, dice); err != nil {
				return err
			}
		}
	}
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var records []prismaticIndigoPending
	if json.Unmarshal(raw, &records) != nil || len(records) == 0 {
		return ErrActionRefresh
	}
	for _, pending := range records {
		if pending.RayID == "" || pending.CasterID == uuid.Nil || pending.DC < 1 {
			return ErrActionRefresh
		}
		instance := prismaticIndigoInstance(pending.RayID, srd521.ConditionRestrained)
		applied, err := ApplyConditionInstance(ctx, tx, campaignID, actor.ID, encounter, instance, dice)
		if err != nil {
			return err
		}
		if applied.Applied {
			encounter.StartAffliction(combat.Affliction{CastID: pending.RayID, Spell: srd521.PrismaticSpraySpell, CasterID: pending.CasterID, TargetID: actor.ID, InstanceID: instance.ID, Source: instance.Source, Ability: "constitution", DC: pending.DC, Persistent: true}, 0)
		}
	}
	update := fmt.Sprintf(`UPDATE %s SET %s=%s-$3::text,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, table, column, column)
	tag, err := tx.Exec(ctx, update, actor.ID, campaignID, prismaticIndigoKey)
	if err != nil || tag.RowsAffected() != 1 {
		return ErrActionRefresh
	}
	return nil
}

func persistPrismaticPetrified(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, target uuid.UUID, instance srd521.ConditionInstance) error {
	var properties []byte
	if err := tx.QueryRow(ctx, `SELECT properties FROM npcs WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, target, campaignID).Scan(&properties); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrActionRefresh
		}
		return err
	}
	conditions, err := srd521.DecodeConditions(properties)
	if err != nil {
		return err
	}
	for _, existing := range conditions.Instances {
		if existing.ID == instance.ID {
			return nil
		}
	}
	receipt, _, err := srd521.ResolveInstanceApply(conditions, instance, nil)
	if err != nil || !receipt.Applied {
		return err
	}
	return saveIndigoConditions(ctx, tx, campaignID, target, receipt.After)
}

func saveIndigoConditions(ctx context.Context, tx pgx.Tx, campaignID, target uuid.UUID, conditions srd521.Conditions) error {
	encoded, err := json.Marshal(conditions)
	if err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `UPDATE npcs SET properties=CASE WHEN $4 THEN properties-'srd521_conditions' ELSE jsonb_set(properties,'{srd521_conditions}',$3::jsonb) END,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, target, campaignID, encoded, conditions.IsZero())
	if err != nil || tag.RowsAffected() != 1 {
		return ErrActionRefresh
	}
	return nil
}

// endIndigoPetrification accepts only a qualified condition-ending effect.
// Remove it from both the durable NPC record and any current encounter.
func endIndigoPetrification(ctx context.Context, tx pgx.Tx, campaignID, id uuid.UUID, encounter *combat.Encounter, event srd521.ConditionEndEvent) (*srd521.ConditionEndReceipt, error) {
	var saved []byte
	err := tx.QueryRow(ctx, `SELECT n.properties FROM npcs n JOIN campaigns c ON c.id=n.campaign_id WHERE n.campaign_id=$1 AND n.id=$2 AND c.rules_version=$3 AND n.properties ? 'srd521_conditions' FOR UPDATE OF n`, campaignID, id, string(domain.RulesVersionSRD521)).Scan(&saved)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrConditionActor
	}
	if err != nil {
		return nil, err
	}
	before, err := srd521.DecodeConditions(saved)
	if err != nil {
		return nil, err
	}
	receipt, err := srd521.ResolveConditionEnd(before, event)
	if err != nil || len(receipt.Ended) == 0 {
		return receipt, err
	}
	if activeEncounter(encounter) {
		actor := encounterActor(encounter, id)
		if actor == nil || actor.Player {
			return nil, ErrConditionActor
		}
		current, err := srd521.ResolveConditionEnd(actor.Conditions, event)
		if err != nil {
			return nil, err
		}
		actor.Conditions = current.After
	}
	return receipt, saveIndigoConditions(ctx, tx, campaignID, id, receipt.After)
}

func prismaticIndigoInstance(rayID, condition string) srd521.ConditionInstance {
	return srd521.ConditionInstance{
		ID:        srd521.PrismaticSpraySpell + ":indigo:" + rayID + ":" + condition,
		Condition: condition,
		Source:    srd521.PrismaticSpraySource,
	}
}

// prismaticIndigoRepeat resolves the independent save track of one Indigo ray.
// It must stay separate from Flesh to Stone and every other ray on the target.
func (r *emanationRun) prismaticIndigoRepeat(ctx context.Context, encounter *combat.Encounter, a combat.Affliction, receipt *srd521.AreaSaveReceipt, success bool) error {
	record, outcome := encounter.TallyStone(a.TargetID, a.CastID, success)
	if record == nil {
		return nil
	}
	word := "fails"
	if success {
		word = "succeeds on"
	}
	receipt.Reason = fmt.Sprintf("%s %s the repeated Constitution save (%d successes, %d failures).", receipt.Creature, word, record.Successes, record.Failures)
	switch outcome {
	case srd521.StoneEnds:
		encounter.EndAffliction(a.TargetID, a.CastID)
		receipt.Reason += " Indigo ends on it."
	case srd521.StonePetrifies:
		instance := prismaticIndigoInstance(a.CastID, srd521.ConditionPetrified)
		applied, err := ApplyConditionInstance(ctx, r.tx, r.campaignID, a.TargetID, encounter, instance, r.dice)
		if err != nil {
			return err
		}
		if !applied.Applied {
			encounter.EndAffliction(a.TargetID, a.CastID)
			receipt.Reason += " It is immune to the Petrified condition, and Indigo ends on it."
			break
		}
		encounter.Petrify(a.TargetID, a.CastID, instance.ID)
		encounter.PetrifyForever(a.TargetID, a.CastID)
		if actor := encounterActor(encounter, a.TargetID); actor != nil && !actor.Player {
			if err := persistPrismaticPetrified(ctx, r.tx, r.campaignID, a.TargetID, instance); err != nil {
				return err
			}
		}
		receipt.Reason += " It turns to stone and is Petrified until an effect such as Greater Restoration ends it."
		receipt.SourceIDs = append(receipt.SourceIDs, applied.SourceIDs...)
	}
	r.areaSaves = append(r.areaSaves, receipt)
	return nil
}
