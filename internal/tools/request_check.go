package tools

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"unicode/utf8"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/llm"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// RequestCheckToolName asks the player for one ability check or saving throw.
const RequestCheckToolName = domain.RequestCheckTool

// checkReasonLimit keeps the reason short enough for a client's check card.
const checkReasonLimit = 200

// RequestCheckTool returns the request_check tool definition and JSON schema.
func RequestCheckTool() llm.Tool {
	return llm.Tool{
		Name:        RequestCheckToolName,
		Description: "Ask the player to roll one ability check or saving throw on their character sheet. Nothing is rolled now: you learn the outcome at the start of your next turn. Call it at most once per turn.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"kind": map[string]any{
					"type":        "string",
					"enum":        []string{srd521.AbilityCheck, srd521.SavingThrow},
					"description": "ability-check for something the character attempts; saving-throw to resist or avoid something.",
				},
				"skill": map[string]any{
					"type":        "string",
					"enum":        srd521.SkillNames(),
					"description": "The skill an ability check uses. Its usual ability applies. Leave it out for a plain ability check or a saving throw.",
				},
				"ability": map[string]any{
					"type":        "string",
					"enum":        srd521.AbilityNames(),
					"description": "The ability, for a saving throw or an ability check without a skill.",
				},
				"dc": map[string]any{
					"type":        "integer",
					"description": "Difficulty Class: 5 very easy, 10 easy, 15 medium, 20 hard, 25 very hard, 30 nearly impossible. The player never sees it.",
				},
				"reason": map[string]any{
					"type":        "string",
					"description": "What the character is trying to do or avoid, in a few words. The player sees it, so give away nothing hidden.",
				},
			},
			"required":             []string{"kind", "dc", "reason"},
			"additionalProperties": false,
		},
	}
}

// RegisterRequestCheck registers the request_check tool and handler.
func RegisterRequestCheck(reg *Registry) error {
	return reg.Register(RequestCheckTool(), requestCheck)
}

func requestCheck(ctx context.Context, args map[string]any) (*ToolResult, error) {
	actor, ok := CurrentPlayerCharacterIDFromContext(ctx)
	if !ok {
		return nil, errors.New("request_check requires current player character id in context")
	}
	kind, err := parseStringArg(args, "kind")
	if err != nil {
		return nil, err
	}
	reason, err := parseStringArg(args, "reason")
	if err != nil {
		return nil, err
	}
	if utf8.RuneCountInString(reason) > checkReasonLimit {
		return nil, fmt.Errorf("reason must be at most %d characters", checkReasonLimit)
	}
	dc, err := parseIntArg(args, "dc")
	if err != nil {
		return nil, err
	}
	if dc < 1 || dc > 30 {
		return nil, errors.New("dc must be from 1 to 30")
	}
	skill, ability := optionalText(args, "skill"), optionalText(args, "ability")
	switch {
	case kind != srd521.AbilityCheck && kind != srd521.SavingThrow:
		return nil, fmt.Errorf("kind must be %s or %s", srd521.AbilityCheck, srd521.SavingThrow)
	case skill != "" && kind == srd521.SavingThrow:
		return nil, errors.New("a saving throw uses an ability, not a skill")
	case skill != "":
		// The sheet rolls a skill with its usual ability.
		if ability, ok = srd521.AbilityForSkill(skill); !ok {
			return nil, fmt.Errorf("unknown skill %q", skill)
		}
	case !slices.Contains(srd521.AbilityNames(), ability):
		return nil, errors.New("name a skill or one of the six abilities")
	}
	return &ToolResult{
		Success: true,
		Data: map[string]any{
			"actor_id": actor.String(),
			"kind":     kind,
			"ability":  ability,
			"skill":    skill,
			"dc":       dc,
			"reason":   reason,
			"next":     "The player has not rolled yet. End your reply at the moment of the attempt and leave its outcome open.",
		},
		Narrative: "The player is asked to roll.",
	}, nil
}

func optionalText(args map[string]any, key string) string {
	value, _ := args[key].(string)
	return value
}
