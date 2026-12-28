package tools

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/llm"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// RequestCheckToolName asks the player for one ability check or saving throw.
const RequestCheckToolName = domain.RequestCheckTool

// CheckJudge compares what the storyteller says about a check with the
// character's records.
type CheckJudge interface {
	// JudgeCheck says what the records don't allow.
	JudgeCheck(ctx context.Context, campaign, actor uuid.UUID, check srd521.Check, said srd521.Circumstances) error
}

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
				"involves": map[string]any{
					"type":        "array",
					"items":       map[string]any{"type": "string", "enum": srd521.CheckInvolves()},
					"description": "For an ability check: every one of these it involves. sight or hearing when it can't be done without that sense. examining-within-1-foot for a close look at something. dealing-with-dwarves also covers duergar. finding-marked-quarry for finding the creature under the character's Hunter's Mark. The sheet applies what the character's items, spells and conditions do for it.",
				},
				"against": map[string]any{
					"type":        "string",
					"enum":        srd521.SaveAgainst(),
					"description": "For a saving throw: the condition it avoids or ends, or the weather it is made in, if it is one of these. Extreme cold is 0 degrees Fahrenheit or lower, and extreme heat 100 or higher without drinkable water.",
				},
				"spell": map[string]any{
					"type":        "boolean",
					"description": "For a saving throw: true when it is against a spell.",
				},
				"undead": map[string]any{
					"type":        "boolean",
					"description": "For a saving throw: true when it is against a Necromancy spell or a harmful effect that comes from an Undead.",
				},
				"gear": map[string]any{
					"type":        "string",
					"description": "The name of one item in the inventory that the character uses for it, such as a tool or a Crowbar. The sheet applies the item's own rule and the tool proficiency, so don't give Advantage for it. A Map goes with Survival, and a Book with Arcana, History, Nature or Religion. Rope, lights and most other gear have no such rule: leave them out.",
				},
				"advantage": map[string]any{
					"type":        "string",
					"description": "Give it Advantage for what in the scene helps, named in a few words, such as \"a friend's steady hands on the ladder\". The player sees it.",
				},
				"disadvantage": map[string]any{
					"type":        "string",
					"description": "Give it Disadvantage for what in the scene hinders, named in a few words, such as \"the icy ledge\". The player sees it.",
				},
			},
			"required":             []string{"kind", "dc", "reason"},
			"additionalProperties": false,
		},
	}
}

// RegisterRequestCheck registers the request_check tool and handler. Without a
// judge a check has no circumstances.
func RegisterRequestCheck(reg *Registry, judge CheckJudge) error {
	return reg.Register(RequestCheckTool(), func(ctx context.Context, args map[string]any) (*ToolResult, error) {
		return requestCheck(ctx, args, judge)
	})
}

func requestCheck(ctx context.Context, args map[string]any, judge CheckJudge) (*ToolResult, error) {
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
	data := map[string]any{
		"actor_id": actor.String(),
		"kind":     kind,
		"ability":  ability,
		"skill":    skill,
		"dc":       dc,
		"reason":   reason,
		"next":     "The player has not rolled yet. End your reply at the moment of the attempt and leave its outcome open.",
	}
	said, err := circumstances(args)
	if err != nil {
		return nil, err
	}
	if said.Any() {
		if err := said.Validate(kind); err != nil {
			return nil, err
		}
		campaign, ok := CurrentCampaignIDFromContext(ctx)
		if !ok || judge == nil {
			return nil, errors.New("this game plays no circumstances of a check: leave them out")
		}
		if err := judge.JudgeCheck(ctx, campaign, actor, srd521.Check{Kind: kind, Ability: ability, Skill: skill}, said); err != nil {
			return nil, err
		}
		for key, value := range map[string]string{"against": said.Against, "gear": said.Gear, "advantage": said.Advantage, "disadvantage": said.Disadvantage} {
			if value != "" {
				data[key] = value
			}
		}
		if len(said.Involves) > 0 {
			data["involves"] = said.Involves
		}
		if said.Spell {
			data["spell"] = true
		}
		if said.Deathly {
			data["undead"] = true
		}
	}
	return &ToolResult{Success: true, Data: data, Narrative: "The player is asked to roll."}, nil
}

// circumstances reads what the storyteller says about a check beside its DC.
func circumstances(args map[string]any) (srd521.Circumstances, error) {
	said := srd521.Circumstances{Against: optionalText(args, "against")}
	said.Spell, _ = args["spell"].(bool)
	said.Deathly, _ = args["undead"].(bool)
	for key, into := range map[string]*string{"gear": &said.Gear, "advantage": &said.Advantage, "disadvantage": &said.Disadvantage} {
		*into = strings.TrimSpace(optionalText(args, key))
	}
	raw, given := args["involves"]
	if !given || raw == nil {
		return said, nil
	}
	list, ok := raw.([]any)
	if !ok {
		return said, errors.New("involves must be a list")
	}
	for _, value := range list {
		what, ok := value.(string)
		if !ok {
			return said, errors.New("involves must be a list of names")
		}
		if !slices.Contains(said.Involves, what) {
			said.Involves = append(said.Involves, what)
		}
	}
	return said, nil
}

func optionalText(args map[string]any, key string) string {
	value, _ := args[key].(string)
	return value
}
