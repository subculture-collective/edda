package game

import (
	"context"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func init() {
	cohortRules[srd521.EnthrallSpell] = "Choose creatures you can see within 60 feet. Each makes a Wisdom saving throw. On a failed save it has -10 to Wisdom (Perception) checks and Passive Perception while you concentrate, up to 1 minute. A creature that you or your companions are fighting succeeds automatically."
	cohortEncounterSpells = append(cohortEncounterSpells, srd521.EnthrallSpell)
}
func prepareEnthrall(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, p *CohortPlan, lock bool) (string, error) {
	conditions, err := srd521.DecodeConditions(pc.Stats)
	if err != nil || conditions.Has(srd521.ConditionBlinded) {
		return "Enthrall needs visible creatures.", nil
	}
	found, err := readCohortCharacters(ctx, db, campaign, pc, cohortNeeds{rangeFeet: 60, visible: true}, lock)
	if err != nil {
		return "", err
	}
	for _, t := range found {
		if t.HP > 0 {
			p.Targets = append(p.Targets, t)
		}
	}
	enc, err := ReadEncounter(ctx, db, campaign.ID)
	if err != nil {
		return "", err
	}
	creatures, err := readCohortCreatures(ctx, db, campaign, pc, cohortNeeds{rangeFeet: 60, visible: true}, lock)
	if err != nil {
		return "", err
	}
	if enc == nil || enc.Status != "active" {
		creatures, err = withDefense(ctx, db, campaign.ID, creatures, lock)
		p.Targets = append(p.Targets, creatures...)
		return "", err
	}
	for _, t := range creatures {
		for _, a := range enc.Actors {
			if a.ID == t.ID && !a.Player && !a.Ally && a.HP > 0 && a.Hidden == nil {
				p.Targets = append(p.Targets, t)
				break
			}
		}
	}
	return "", nil
}

// enthralledLine tells the storyteller whom the character's Enthrall distracts, or is "".
func enthralledLine(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, c *srd521.Concentration, now int) (string, error) {
	if c == nil || c.Spell != srd521.EnthrallSpell || c.ExpiresAt <= now || len(c.RecipientIDs) == 0 {
		return "", nil
	}
	rows, err := db.Query(ctx, `SELECT name FROM npcs WHERE campaign_id=$1 AND id::text=ANY($2) AND alive UNION ALL SELECT name FROM player_characters WHERE campaign_id=$1 AND id::text=ANY($2) ORDER BY 1`, campaign, c.RecipientIDs)
	if err != nil {
		return "", err
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || len(names) == 0 {
		return "", err
	}
	return "distracts " + strings.Join(names, ", ") + " with words (Enthrall), for another " + srd521.TimeLeft(c.ExpiresAt-now) + " at most: each has -10 to Wisdom (Perception) checks and Passive Perception, so it hardly notices anything else", nil
}

func ApplyEnthrallEffect(ctx context.Context, db statedb.DBTX, campaign, actor uuid.UUID, now int, sheet *srd521.CharacterSheet) error {
	effects, err := ReadCohortEffects(ctx, db, campaign, actor, srd521.EnthrallSpell, now)
	if err != nil {
		return err
	}
	if len(effects) > 0 {
		srd521.ApplyEnthrall(sheet)
	}
	return nil
}
