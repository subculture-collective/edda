package game

import (
	"context"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// train records the one skill that the storyteller chose for a Commoner. The choice is
// made once: another skill is refused.
func (s *StoryService) train(ctx context.Context, campaign, id uuid.UUID, name, skill string) error {
	var trained string
	if err := s.db.QueryRow(ctx, `UPDATE npcs SET properties=jsonb_build_object('`+srd521.TrainingKey+`',$3::text)||COALESCE(properties,'{}'),updated_at=clock_timestamp()
 WHERE id=$1 AND campaign_id=$2 RETURNING properties->>'`+srd521.TrainingKey+`'`, id, db.ToPgUUID(campaign), skill).Scan(&trained); err != nil {
		return fmt.Errorf("save the training of %s: %w", name, err)
	}
	if trained != skill {
		return fmt.Errorf("%s is trained in %s already; leave training out", name, trained)
	}
	return nil
}

// trainTargets gives every Commoner among the targets the skill it is trained in.
func trainTargets(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, targets []MartialTarget) error {
	commoners := map[uuid.UUID]*srd521.FoeStatBlock{}
	ids := []uuid.UUID{}
	for _, t := range targets {
		if t.Foe != nil && srd521.TrainsIn(t.Foe.Slug) && t.Foe.Shape() == nil {
			commoners[t.ID] = t.Foe
			ids = append(ids, t.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := database.Query(ctx, `SELECT id,properties->>'`+srd521.TrainingKey+`' FROM npcs WHERE campaign_id=$1 AND id=ANY($2) AND properties ? '`+srd521.TrainingKey+`'`, campaign, ids)
	if err != nil {
		return fmt.Errorf("read the training of commoners: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var skill string
		if err := rows.Scan(&id, &skill); err != nil {
			return fmt.Errorf("read the training of commoners: %w", err)
		}
		commoners[id].Training = skill
	}
	return rows.Err()
}
