package game

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// The rules an experience award follows: the XP of each creature's Challenge
// Rating, or for a quest the XP budget of a fight of the same difficulty.
const (
	CreatureXPSource = "srd-5.2.1:monsters/experience-points-by-challenge-rating"
	questXPSource    = srd521.EncounterBudgetSourceID
)

// StoryCoinReceipt is the kind of the private receipt of coins the storyteller
// gave.
const StoryCoinReceipt = "story-coins"

// ExperienceAward is the public receipt of XP a character earned. A fight's
// award names no creature, because a foe's identity can be private to the
// action receipt.
type ExperienceAward struct {
	XP       int    `json:"xp"`
	Before   int    `json:"before"`
	After    int    `json:"after"`
	SourceID string `json:"source_id"`
}

// ErrExperienceNotHeld reports a character sheet that can't hold the new total.
var ErrExperienceNotHeld = errors.New("the character sheet can't hold that much experience")

// GrantExperience adds xp to the character's total.
func GrantExperience(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, xp int, source string) (*ExperienceAward, error) {
	var stats []byte
	var level, hp, maxHP, before int
	if err := database.QueryRow(ctx, `SELECT stats,level,hp,max_hp,experience FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, actor, dbutil.ToPgtype(campaign)).Scan(&stats, &level, &hp, &maxHP, &before); err != nil {
		return nil, err
	}
	award := &ExperienceAward{XP: xp, Before: before, After: before + xp, SourceID: source}
	if _, err := srd521.Project(stats, level, hp, maxHP, award.After); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrExperienceNotHeld, err)
	}
	if _, err := database.Exec(ctx, `UPDATE player_characters SET experience=$1,updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, award.After, actor, dbutil.ToPgtype(campaign)); err != nil {
		return nil, err
	}
	return award, nil
}

// MarkExperienceAwarded records on each creature that it already gave its XP,
// so one that recovers and falls again gives nothing more.
func MarkExperienceAwarded(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, source string, creatures []uuid.UUID) error {
	_, err := database.Exec(ctx, `UPDATE npcs SET properties=jsonb_set(COALESCE(properties,'{}'::jsonb),'{`+ExperienceAwardedKey+`}',to_jsonb($1::text)),updated_at=clock_timestamp() WHERE id=ANY($2) AND campaign_id=$3`, source, creatures, dbutil.ToPgtype(campaign))
	return err
}

// AwardStoryExperience gives actor the XP of a completed quest, or of creatures
// that were overcome without a fight.
func (s *StoryService) AwardStoryExperience(ctx context.Context, campaign, actor uuid.UUID, grant tools.ExperienceGrant) (map[string]any, error) {
	c, pc, err := ReadActionSnapshot(ctx, s.db, campaign, actor, uuid.Nil, true)
	if err != nil {
		return nil, fmt.Errorf("read the character: %w", err)
	}
	if c.RulesVersion != domain.RulesVersionSRD521 {
		return nil, errors.New("experience is awarded this way only in an SRD 5.2.1 campaign")
	}
	data := map[string]any{}
	xp, source := 0, CreatureXPSource
	if grant.QuestID != uuid.Nil {
		source = questXPSource
		var title string
		if xp, title, err = s.questXP(ctx, campaign, pc.Level, grant); err != nil {
			return nil, err
		}
		data["quest_id"], data["quest"], data["reward"] = grant.QuestID.String(), title, grant.Reward
	} else {
		if xp, err = s.creatureXP(ctx, campaign, actor, grant.NPCIDs); err != nil {
			return nil, err
		}
		if err := MarkExperienceAwarded(ctx, s.db, campaign, "story", grant.NPCIDs); err != nil {
			return nil, fmt.Errorf("mark the creatures: %w", err)
		}
		data["npc_ids"] = grant.NPCIDs
	}
	award, err := GrantExperience(ctx, s.db, campaign, actor, xp, source)
	if err != nil {
		return nil, fmt.Errorf("award experience: %w", err)
	}
	data["xp"], data["before"], data["after"], data["source_id"] = award.XP, award.Before, award.After, award.SourceID
	data["level_ready"] = srd521.LevelReady(pc.Level, award.After)
	return data, nil
}

// questXP is the reward for a completed quest that has not been rewarded yet.
func (s *StoryService) questXP(ctx context.Context, campaign uuid.UUID, level int, grant tools.ExperienceGrant) (int, string, error) {
	var title, status string
	err := s.db.QueryRow(ctx, `SELECT title,status FROM quests WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, grant.QuestID, dbutil.ToPgtype(campaign)).Scan(&title, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, "", errors.New("no quest has that quest_id")
	}
	if err != nil {
		return 0, "", fmt.Errorf("read the quest: %w", err)
	}
	if status != string(domain.QuestStatusCompleted) {
		return 0, "", fmt.Errorf("the quest %q is %s; complete it first", title, status)
	}
	earlier, err := json.Marshal([]map[string]any{{"Tool": domain.AwardExperienceTool, "Result": map[string]any{"quest_id": grant.QuestID.String()}}})
	if err != nil {
		return 0, "", err
	}
	var rewarded bool
	if err := s.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM session_logs WHERE campaign_id=$1 AND tool_calls @> $2::jsonb)`, dbutil.ToPgtype(campaign), earlier).Scan(&rewarded); err != nil {
		return 0, "", fmt.Errorf("read earlier rewards: %w", err)
	}
	if rewarded {
		return 0, "", fmt.Errorf("the quest %q already gave its experience", title)
	}
	budget, err := encounterBudget(level)
	if err != nil {
		return 0, "", err
	}
	switch grant.Reward {
	case "low":
		return int(budget.Low), title, nil
	case "moderate":
		return int(budget.Moderate), title, nil
	case "high":
		return int(budget.High), title, nil
	}
	return 0, "", errors.New("reward must be low, moderate or high")
}

// creatureXP totals the XP of creatures that have stood against actor with a
// stat block and have not given theirs.
func (s *StoryService) creatureXP(ctx context.Context, campaign, actor uuid.UUID, creatures []uuid.UUID) (int, error) {
	xp := 0
	for _, id := range creatures {
		var name, slug string
		var awarded bool
		err := s.db.QueryRow(ctx, `SELECT n.name,COALESCE(a.stat_block,''),COALESCE(n.properties,'{}'::jsonb) ? '`+ExperienceAwardedKey+`' FROM npcs n
 LEFT JOIN srd521_bandit_admissions a ON a.campaign_id=n.campaign_id AND a.npc_id=n.id AND a.actor_id=$3
 WHERE n.campaign_id=$1 AND n.id=$2 FOR UPDATE OF n`, dbutil.ToPgtype(campaign), id, actor).Scan(&name, &slug, &awarded)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return 0, fmt.Errorf("no creature has the npc_id %s", id)
		case err != nil:
			return 0, fmt.Errorf("read the creatures: %w", err)
		case slug == "":
			return 0, fmt.Errorf("%s never stood against the character in a fight you staged, so it has no experience to give; reward a quest instead", name)
		case awarded:
			return 0, fmt.Errorf("%s already gave its experience", name)
		}
		block, err := readRuledFoe(slug, "")
		if err != nil {
			return 0, err
		}
		xp += block.monster.XP
	}
	return xp, nil
}

// storyCoinCaps is the most one gift of coins can be worth, in Gold Pieces, by
// character level.
var storyCoinCaps = []struct{ level, gp int }{{17, 50_000}, {11, 10_000}, {5, 1_000}, {1, 100}}

// GiveCoins adds coins the character found or was paid to its purse.
func (s *StoryService) GiveCoins(ctx context.Context, campaign, actor uuid.UUID, coins srd521.Coins, reason string) (map[string]any, error) {
	c, pc, err := ReadActionSnapshot(ctx, s.db, campaign, actor, uuid.Nil, true)
	if err != nil {
		return nil, fmt.Errorf("read the character: %w", err)
	}
	if c.RulesVersion != domain.RulesVersionSRD521 {
		return nil, errors.New("coins are given this way only in an SRD 5.2.1 campaign")
	}
	worth, err := coins.ValueCP()
	if err != nil {
		return nil, err
	}
	for _, limit := range storyCoinCaps {
		if pc.Level >= limit.level {
			if worth > int64(limit.gp)*100 {
				return nil, fmt.Errorf("that is more than the %d GP a level %d character can be given at once", limit.gp, pc.Level)
			}
			break
		}
	}
	holding, unavailable, err := ReadCoinHolding(ctx, s.db, campaign, actor, true)
	if err != nil {
		return nil, fmt.Errorf("read the purse: %w", err)
	}
	if holding == nil {
		return nil, errors.New(unavailable)
	}
	after, err := holding.Coins.Credit(coins)
	if err != nil {
		return nil, err
	}
	written, err := WriteCoinHolding(ctx, s.db, campaign, actor, holding, after)
	if err != nil {
		return nil, fmt.Errorf("fill the purse: %w", err)
	}
	if !written {
		return nil, errors.New("the purse changed at the same moment; try again")
	}
	operands, err := json.Marshal(map[string]any{"received": coins, "holding_before": holding.Coins, "holding_after": after, "coin_record_id": holding.ItemID, "reason": reason})
	if err != nil {
		return nil, err
	}
	if _, err := s.db.Exec(ctx, `INSERT INTO srd521_coin_receipts(action_id,campaign_id,character_id,kind,operands) VALUES(gen_random_uuid(),$1,$2,$3,$4)`,
		dbutil.ToPgtype(campaign), actor, StoryCoinReceipt, operands); err != nil {
		return nil, fmt.Errorf("record the coins: %w", err)
	}
	return map[string]any{"item_id": holding.ItemID.String(), "coins": coins.String(), "purse": after.String(), "reason": reason}, nil
}
