package game

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

const (
	prisonReason = "It is imprisoned, where nothing reaches it."
	// prisonUnseenReason is about a spell that would find or perceive it.
	prisonUnseenReason = "It is imprisoned, and no Divination spell finds it."
)

func init() {
	cohortRules[srd521.ImprisonmentSpell] = "A creature you can see within 30 feet makes a Wisdom saving throw. On a success the spell can't affect it for 24 hours. On a failure it is imprisoned until something ends the spell: entombed beneath the earth, chained, trapped in a demiplane or a gemstone, or asleep. It needs no air, food or drink, doesn't age, can't teleport, and no Divination spell finds it. Say what ends the spell; the storyteller says whether somebody could see that happen and whether it is likely within the next ten years. You need a statuette of the creature worth 5,000+ GP, which the spell doesn't use up. Dispel Magic ends it only with a level 9 slot."
}

// imprisonedCreatures are the creatures of a campaign that Imprisonment holds, each with
// its prison, and those whose souls a Magic Jar keeps from their bodies.
func imprisonedCreatures(ctx context.Context, database statedb.DBTX, campaign uuid.UUID) (map[uuid.UUID]string, error) {
	rows, err := database.Query(ctx, `SELECT m->>'choice',m->'held' FROM player_characters p, jsonb_array_elements(p.stats->'`+StoryMagicKey+`') m WHERE p.campaign_id=$1 AND p.stats->'`+StoryMagicKey+`' @> '[{"spell":"`+srd521.ImprisonmentSpell+`"}]' AND m->>'spell'='`+srd521.ImprisonmentSpell+`'`, campaign)
	if err != nil {
		return nil, fmt.Errorf("read who is imprisoned: %w", err)
	}
	defer rows.Close()
	out := map[uuid.UUID]string{}
	for rows.Next() {
		var prison string
		var raw []byte
		var held []HeldOne
		if err := rows.Scan(&prison, &raw); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &held); err != nil {
			return nil, fmt.Errorf("read who is imprisoned: %w", err)
		}
		for _, one := range held {
			out[one.ID] = prison
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	away, err := awayFromBody(ctx, database, campaign)
	for _, id := range away {
		out[id] = srd521.PrisonJar
	}
	return out, err
}

// WithdrawImprisoned takes a creature out of the fight it was to join: nobody
// meets it in its prison.
func WithdrawImprisoned(ctx context.Context, database statedb.DBTX, campaign, creature uuid.UUID) error {
	if _, err := database.Exec(ctx, `UPDATE srd521_bandit_admissions SET admitted=false,fresh_uninjured=false,revision=gen_random_uuid() WHERE campaign_id=$1 AND npc_id=$2 AND admitted AND joined_encounter_id IS NULL`, campaign, creature); err != nil {
		return fmt.Errorf("take the creature out of the waiting fight: %w", err)
	}
	return nil
}

// prisonGate takes the creatures that Imprisonment keeps out of the scene from an
// action's targets, and from a spell that would find or perceive one those that
// it holds in the scene. It names why nobody is left, or "".
func prisonGate(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, intent ActionIntent, result *StoredAction) (string, error) {
	imprisoned, err := imprisonedCreatures(ctx, database, campaign)
	if err != nil || len(imprisoned) == 0 {
		return "", err
	}
	spell, _, cast := srd521.ParseCohortEntry(intent.EntryID)
	perceives := cast && intent.Kind == srd521.SpellCast && srd521.PerceivesCreature(spell.ID)
	gone, reason := map[uuid.UUID]bool{}, possessedReason
	for id, prison := range imprisoned {
		if !perceives && !srd521.PrisonHides(prison) {
			continue
		}
		gone[id] = true
		switch {
		case prison == srd521.PrisonJar:
		case perceives:
			reason = prisonUnseenReason
		default:
			reason = prisonReason
		}
	}
	if !result.without(gone) {
		return "", nil
	}
	return reason, nil
}

// prepareImprisonment checks the statuette and who the spell can't affect. It
// returns why it can't be cast, or "".
func prepareImprisonment(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, now int, lock bool) (string, error) {
	var err error
	if plan.Material, err = plan.costly(ctx, database, campaign.ID, pc.ID, srd521.StatuetteID, srd521.StatuetteMinGP, lock); err != nil {
		return "", err
	}
	if !plan.Material.Worth(srd521.StatuetteMinGP) {
		return fmt.Sprintf("Imprisonment needs a statuette of the creature that you own recorded at %d GP or more.", srd521.StatuetteMinGP), nil
	}
	for _, id := range plan.Held.Who {
		var name string
		var properties []byte
		if err := database.QueryRow(ctx, `SELECT name,COALESCE(properties,'{}'::jsonb) FROM npcs WHERE id=$1 AND campaign_id=$2`, id, campaign.ID).Scan(&name, &properties); err != nil {
			return "", fmt.Errorf("read the creature: %w", err)
		}
		if left := srd521.PrisonImmune(properties, now); left > 0 {
			return fmt.Sprintf("%s saved against Imprisonment. The spell can't affect it for another %s.", name, srd521.TimeLeft(left)), nil
		}
	}
	return "", nil
}

// ConditionImmune reports a creature whose stat block refuses condition.
func ConditionImmune(ctx context.Context, database statedb.DBTX, campaign, id uuid.UUID, condition string) (bool, error) {
	var target []byte
	if err := database.QueryRow(ctx, `SELECT properties->'srd521_target' FROM npcs WHERE id=$1 AND campaign_id=$2`, id, campaign).Scan(&target); err != nil {
		return false, fmt.Errorf("read the creature: %w", err)
	}
	block, err := creatureBlock(ctx, database, campaign, id, target)
	return block != nil && slices.ContainsFunc(block.ConditionImmunities, func(c string) bool { return strings.EqualFold(c, condition) }), err
}
