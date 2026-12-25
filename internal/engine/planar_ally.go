package engine

import (
	"context"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// callAlly has the creature that a Planar Ally brings appear (srd521/planar_ally.go): a row
// of its own, with no bond to the caster.
func callAlly(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, plan *game.ServantPlan, cast *game.StoryMagic) (srd521.CohortResult, error) {
	m, version, err := srd521.FoeRecord(plan.Slug)
	if err != nil || pc.CurrentLocationID == nil {
		return srd521.CohortResult{}, ErrActionRefresh
	}
	id, hp := uuid.Nil, m.HP.Average
	if err := tx.QueryRow(ctx, `INSERT INTO npcs(campaign_id,name,description,hp,location_id) VALUES($1,$2,$3,$4,$5) RETURNING id`,
		campaign, plan.Name, fmt.Sprintf("%s that came when %s cast Planar Ally.", "A"+srd521.AllyKind(m)[1:], pc.Name), hp, *pc.CurrentLocationID).Scan(&id); err != nil {
		return srd521.CohortResult{}, err
	}
	if err := logSummoned(ctx, tx, campaign, "Planar Ally", plan.Name+" appears.", id); err != nil {
		return srd521.CohortResult{}, err
	}
	cast.Servant = &game.ServantRecord{ID: id, Name: plan.Name, Block: plan.Slug, Version: version, Feet: plan.Feet}
	if err := game.JoinCompany(ctx, tx, campaign, pc, *cast.Servant); err != nil {
		return srd521.CohortResult{}, err
	}
	return srd521.CohortResult{TargetID: id.String(), Target: plan.Name, Outcome: fmt.Sprintf("appears %d feet from you. It is %s, and it waits to hear what you ask of it", plan.Feet, srd521.AllyKind(m))}, nil
}

// hireAlly takes the ally of m into its caster's service from campaign second now on. It is
// paid already.
func hireAlly(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, plan *game.ServantPlan, task string, m *game.StoryMagic, now int) (srd521.CohortResult, error) {
	s := m.Servant
	summon, err := srd521.NewHiredAlly(s.Block, pc.ID.String(), m.Cast.String(), now+plan.Seconds)
	if err != nil || plan.Seconds < 1 || pc.CurrentLocationID == nil {
		return srd521.CohortResult{}, ErrActionRefresh
	}
	summon.Stays = plan.Stays
	bond, facts, err := servantFacts(pc.ID, s.Feet, summon)
	if err != nil {
		return srd521.CohortResult{}, err
	}
	if err := guarded(ctx, tx, `UPDATE npcs SET properties=COALESCE(properties,'{}'::jsonb)||jsonb_build_object('`+srd521.SummonKey+`',$3::jsonb,'srd521_target',$4::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND alive AND location_id=$5 AND NOT COALESCE(properties,'{}'::jsonb) ? '`+srd521.SummonKey+`'`,
		s.ID, campaign, bond, facts, *pc.CurrentLocationID); err != nil {
		return srd521.CohortResult{}, err
	}
	m.What, m.Until, s.Paid = task, now+plan.Seconds, plan.Paid
	return srd521.CohortResult{TargetID: s.ID.String(), Target: s.Name, Outcome: fmt.Sprintf("agrees to serve you for up to %s: “%s”. It gets %s for that", srd521.TimeLeft(plan.Seconds), task, plan.Paid)}, nil
}
