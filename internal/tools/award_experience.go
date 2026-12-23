package tools

import (
	"context"
	"errors"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/llm"
	"github.com/google/uuid"
)

// questRewards are how much a finished quest is worth, as the difficulty of
// the fight that gives the same experience.
var questRewards = []string{"low", "moderate", "high"}

// ExperienceGrant names what the character earned: a completed quest with the
// size of its reward, or creatures it overcame without a fight.
type ExperienceGrant struct {
	QuestID uuid.UUID
	Reward  string
	NPCIDs  []uuid.UUID
}

// ExperienceGiver adds earned experience to the character sheet.
type ExperienceGiver interface {
	AwardStoryExperience(ctx context.Context, campaign, actor uuid.UUID, grant ExperienceGrant) (map[string]any, error)
}

// AwardExperienceTool returns the award_experience tool definition and JSON
// schema.
func AwardExperienceTool() llm.Tool {
	return llm.Tool{
		Name:        domain.AwardExperienceTool,
		Description: "Give the character experience for a completed quest, or for creatures from a fight you staged that they overcame without fighting: talked down, tricked, driven off or slipped past. Fights on the character sheet give their experience by themselves. Each quest and each creature gives it once. Call it at most once per turn.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"quest_id": map[string]any{
					"type":        "string",
					"description": "UUID of a quest that is completed, now or earlier. Give this with reward, or give npc_ids.",
				},
				"reward": map[string]any{
					"type":        "string",
					"enum":        questRewards,
					"description": "How demanding the quest was. The sheet turns it into experience for the character's level.",
				},
				"npc_ids": map[string]any{
					"type":        "array",
					"items":       map[string]any{"type": "string"},
					"description": "UUIDs of the creatures that were overcome.",
				},
			},
			"additionalProperties": false,
		},
	}
}

// RegisterAwardExperience registers the award_experience tool and handler.
func RegisterAwardExperience(reg *Registry, giver ExperienceGiver) error {
	if giver == nil {
		return errors.New("award_experience needs a store")
	}
	return reg.Register(AwardExperienceTool(), func(ctx context.Context, args map[string]any) (*ToolResult, error) {
		campaign, actor, err := storyActor(ctx, domain.AwardExperienceTool)
		if err != nil {
			return nil, err
		}
		grant, err := parseExperienceGrant(args)
		if err != nil {
			return nil, err
		}
		data, err := giver.AwardStoryExperience(ctx, campaign, actor, grant)
		if err != nil {
			return nil, err
		}
		data["next"] = "The player sees the experience beside your reply. Don't name the number."
		return &ToolResult{Success: true, Data: data, Narrative: "The character gains experience."}, nil
	})
}

func parseExperienceGrant(args map[string]any) (ExperienceGrant, error) {
	var grant ExperienceGrant
	var err error
	if optionalText(args, "quest_id") != "" {
		if grant.QuestID, err = parseUUIDArg(args, "quest_id"); err != nil {
			return grant, err
		}
	}
	if args["npc_ids"] != nil {
		if grant.NPCIDs, err = parseUUIDArrayArg(args, "npc_ids"); err != nil {
			return grant, err
		}
	}
	grant.Reward = optionalText(args, "reward")
	switch {
	case (grant.QuestID == uuid.Nil) == (len(grant.NPCIDs) == 0):
		return grant, errors.New("give either quest_id with reward, or npc_ids")
	case grant.QuestID != uuid.Nil && !slices.Contains(questRewards, grant.Reward):
		return grant, errors.New("reward must be low, moderate or high")
	}
	for i, id := range grant.NPCIDs {
		if slices.Contains(grant.NPCIDs[:i], id) {
			return grant, errors.New("npc_ids names the same creature twice")
		}
	}
	return grant, nil
}
