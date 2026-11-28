package game

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
)

// Allocations are the feats and skill points a character has been given in
// play. Clients show them for crunch campaigns only.
type Allocations struct {
	Feats  []CharacterFeat
	Skills []CharacterSkill
}

// CharacterFeat is a feat granted to a character.
type CharacterFeat struct {
	// ID identifies the grant, and FeatID the campaign's definition of the feat.
	ID, FeatID    uuid.UUID
	Name          string
	Description   string
	BonusType     string
	BonusValue    int
	Prerequisites string
}

// CharacterSkill is a character's points in a skill.
type CharacterSkill struct {
	// ID identifies the allocation, and SkillID the campaign's definition of
	// the skill.
	ID, SkillID uuid.UUID
	Name        string
	Description string
	BaseAbility string
	Points      int
}

// ListCharacterFeats reads a character's feats, ordered by name.
func ListCharacterFeats(ctx context.Context, database statedb.DBTX, characterID uuid.UUID) ([]CharacterFeat, error) {
	rows, err := database.Query(ctx,
		`SELECT cf.id, cf.feat_id, fd.name, fd.description, fd.bonus_type, fd.bonus_value, fd.prerequisites
		 FROM character_feats cf
		 JOIN feat_definitions fd ON fd.id = cf.feat_id
		 WHERE cf.character_id = $1
		 ORDER BY fd.name`,
		characterID,
	)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (f CharacterFeat, err error) {
		err = row.Scan(&f.ID, &f.FeatID, &f.Name, &f.Description, &f.BonusType, &f.BonusValue, &f.Prerequisites)
		return f, err
	})
}

// ListCharacterSkills reads a character's skill points, ordered by skill name.
func ListCharacterSkills(ctx context.Context, database statedb.DBTX, characterID uuid.UUID) ([]CharacterSkill, error) {
	rows, err := database.Query(ctx,
		`SELECT cs.id, cs.skill_id, sd.name, sd.description, sd.base_ability, cs.points
		 FROM character_skills cs
		 JOIN skill_definitions sd ON sd.id = cs.skill_id
		 WHERE cs.character_id = $1
		 ORDER BY sd.name`,
		characterID,
	)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (s CharacterSkill, err error) {
		err = row.Scan(&s.ID, &s.SkillID, &s.Name, &s.Description, &s.BaseAbility, &s.Points)
		return s, err
	})
}
