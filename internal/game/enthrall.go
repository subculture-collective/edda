package game

import (
	"context"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

func init() {
	cohortRules[srd521.EnthrallSpell] = "Choose visible creatures within 60 feet: those fighting you or companions automatically succeed; others make a Wisdom save or take -10 to Wisdom (Perception) and Passive Perception up to one minute of concentration. Known owned characters and actual encounter foes only."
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
	if enc != nil && enc.Status == "active" {
		creatures, err := readCohortCreatures(ctx, db, campaign, pc, cohortNeeds{rangeFeet: 60, visible: true}, lock)
		if err != nil {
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
	}
	return "", nil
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
