package tools

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/llm"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// The nearest and farthest a staged fight may start, in feet.
const (
	stagedFightNear = 5
	stagedFightFar  = 80
)

// FightStatBlock is one stat block a staged creature can fight with.
type FightStatBlock struct {
	Name, ChallengeRating string
	XP                    int
}

// FightPlan is what the storyteller puts in front of the character.
type FightPlan struct {
	Foes []PlannedFoe
	// Allies fight beside the character.
	Allies       []PlannedFoe
	DistanceFeet int
	Light        string
	// Water says that they fight underwater, and in which water, or is "".
	Water string
}

// PlannedFoe is a creature of either side that is here already, or a new one with
// a name and a description.
type PlannedFoe struct {
	NPCID             uuid.UUID
	Name, Description string
	// StatBlock is the slug of its stat block.
	StatBlock string
	// Training is the skill a commoner is trained in, or "".
	Training string
}

// FightStager keeps the fight ready for the player's sheet.
type FightStager interface {
	StageFight(ctx context.Context, campaign, actor uuid.UUID, plan FightPlan) (map[string]any, error)
}

// StageFightTool returns the stage_fight tool definition and JSON schema.
func StageFightTool(blocks []FightStatBlock, maxFoes, maxAllies int) llm.Tool {
	creature := func(statBlock string) map[string]any {
		return map[string]any{
			"type": "object",
			"properties": map[string]any{
				"npc_id":      map[string]any{"type": "string", "description": "UUID of a creature at the character's location."},
				"name":        map[string]any{"type": "string", "description": "What the player sees it called, in letters, digits, spaces, hyphens and apostrophes. Creatures that share a name are numbered."},
				"description": map[string]any{"type": "string", "description": "What a new creature looks like and wants."},
				"stat_block":  map[string]any{"type": "string", "description": statBlock},
				"training":    map[string]any{"type": "string", "description": "Only for a commoner: the one skill that its work or life has trained it in, such as athletics or animal-handling. It keeps that skill."},
			},
			"required":             []string{"stat_block"},
			"additionalProperties": false,
		}
	}
	return llm.Tool{
		Name:        domain.StageFightTool,
		Description: "Put hostile creatures in front of the character, ready to fight. Nothing starts now: the player starts the fight on their character sheet, or writes something else. It replaces a fight that is already waiting, and it lasts until your next turn unless you call it again. Call it at most once per turn. In the answer, fight_leaves_out names what a creature will not do in the fight: do not build the threat on it.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"foes": map[string]any{
					"type":        "array",
					"minItems":    1,
					"maxItems":    maxFoes,
					"description": "The creatures. Give each one either npc_id, for someone who is here already, or name and description, for a new creature.",
					"items":       creature("The name of the stat block it fights with. It may look like something else. By Challenge Rating, with the XP of one creature: " + statBlockList(blocks)),
				},
				"allies": map[string]any{
					"type":        "array",
					"maxItems":    maxAllies,
					"description": "People or animals who fight beside the character, given the same way. Name only someone who is with the character and willing to fight. A creature that the character summoned or commands by a spell joins by itself: leave it out.",
					"items":       creature("The name of the stat block it fights with, from the list for foes."),
				},
				"distance_feet": map[string]any{
					"type":        "integer",
					"description": fmt.Sprintf("How far away the foes are, from %d to %d feet. The character sees them, with nothing in between.", stagedFightNear, stagedFightFar),
				},
				"light": map[string]any{
					"type":        "string",
					"enum":        []string{"bright", "dim"},
					"description": "The light there.",
				},
				"underwater": map[string]any{
					"type":        "string",
					"enum":        srd521.Water(),
					"description": "Give this only when everybody fights underwater: strong-current where the water would sweep ink away, else calm. Edda then plays the rules for it: worse attacks with most weapons, half damage from fire and slower movement for creatures that don't swim well. Who can breathe there is yours to tell.",
				},
			},
			"required":             []string{"foes", "distance_feet", "light"},
			"additionalProperties": false,
		},
	}
}

// statBlockList names the stat blocks, the weakest first and one line for each Challenge
// Rating.
func statBlockList(blocks []FightStatBlock) string {
	blocks = slices.Clone(blocks)
	slices.SortStableFunc(blocks, func(a, b FightStatBlock) int { return a.XP - b.XP })
	var text strings.Builder
	for i, b := range blocks {
		switch {
		case i > 0 && blocks[i-1].XP == b.XP && blocks[i-1].ChallengeRating == b.ChallengeRating:
			text.WriteString(", ")
		default:
			fmt.Fprintf(&text, "\nCR %s (%d XP): ", b.ChallengeRating, b.XP)
		}
		text.WriteString(b.Name)
	}
	return text.String()
}

// RegisterStageFight registers the stage_fight tool and handler.
func RegisterStageFight(reg *Registry, stager FightStager, blocks []FightStatBlock, maxFoes, maxAllies int) error {
	if stager == nil || len(blocks) == 0 {
		return errors.New("stage_fight needs a store and stat blocks")
	}
	return reg.Register(StageFightTool(blocks, maxFoes, maxAllies), func(ctx context.Context, args map[string]any) (*ToolResult, error) {
		campaign, actor, err := storyActor(ctx, domain.StageFightTool)
		if err != nil {
			return nil, err
		}
		plan, err := parseFightPlan(args, maxFoes, maxAllies)
		if err != nil {
			return nil, err
		}
		data, err := stager.StageFight(ctx, campaign, actor, plan)
		if err != nil {
			return nil, err
		}
		data["next"] = "The fight has not started. End your reply with the threat, before the first blow, and leave what the character does open."
		return &ToolResult{Success: true, Data: data, Narrative: "A fight is ready to start."}, nil
	})
}

// storyActor returns the campaign and the acting character of a story tool.
func storyActor(ctx context.Context, tool string) (campaign, actor uuid.UUID, err error) {
	campaign, inCampaign := CurrentCampaignIDFromContext(ctx)
	actor, acting := CurrentPlayerCharacterIDFromContext(ctx)
	if !inCampaign || !acting {
		return uuid.Nil, uuid.Nil, fmt.Errorf("%s requires the current campaign and player character in context", tool)
	}
	return campaign, actor, nil
}

func parseFightPlan(args map[string]any, maxFoes, maxAllies int) (FightPlan, error) {
	var plan FightPlan
	raw, ok := args["foes"].([]any)
	if !ok || len(raw) == 0 || len(raw) > maxFoes {
		return plan, fmt.Errorf("foes must be a list of 1 to %d creatures", maxFoes)
	}
	var allies []any
	if given := args["allies"]; given != nil {
		if allies, ok = given.([]any); !ok || len(allies) > maxAllies {
			return plan, fmt.Errorf("allies must be a list of at most %d creatures", maxAllies)
		}
	}
	named := map[uuid.UUID]bool{}
	var err error
	if plan.Foes, err = parsePlanned("foes", raw, named); err != nil {
		return plan, err
	}
	if plan.Allies, err = parsePlanned("allies", allies, named); err != nil {
		return plan, err
	}
	distance, err := parseIntArg(args, "distance_feet")
	if err != nil {
		return plan, err
	}
	if distance < stagedFightNear || distance > stagedFightFar {
		return plan, fmt.Errorf("distance_feet must be from %d to %d", stagedFightNear, stagedFightFar)
	}
	plan.DistanceFeet, plan.Light = distance, optionalText(args, "light")
	if plan.Light != "bright" && plan.Light != "dim" {
		return plan, errors.New("light must be bright or dim")
	}
	plan.Water = optionalText(args, "underwater")
	if plan.Water != "" && !slices.Contains(srd521.Water(), plan.Water) {
		return plan, fmt.Errorf("underwater must be %s, or left out", strings.Join(srd521.Water(), " or "))
	}
	return plan, nil
}

// parsePlanned reads the creatures of one list. named holds the ones that an
// earlier list or item named by npc_id.
func parsePlanned(list string, raw []any, named map[uuid.UUID]bool) ([]PlannedFoe, error) {
	var planned []PlannedFoe
	for i, item := range raw {
		fields, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%s[%d] must be an object", list, i)
		}
		foe := PlannedFoe{Name: strings.TrimSpace(optionalText(fields, "name")), Description: strings.TrimSpace(optionalText(fields, "description"))}
		block, err := srd521.StatBlockNamed(strings.TrimSpace(optionalText(fields, "stat_block")))
		if err != nil {
			return nil, fmt.Errorf("%s[%d].stat_block: %w", list, i, err)
		}
		foe.StatBlock = block.Slug
		if skill := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(optionalText(fields, "training"))), " ", "-"); skill != "" {
			if !srd521.TrainsIn(block.Slug) {
				return nil, fmt.Errorf("%s[%d].training is only for a commoner", list, i)
			}
			training, err := srd521.ResolveCommonerTraining([]string{skill}, true)
			if err != nil {
				return nil, fmt.Errorf("%s[%d].training: %w; choose one of %s", list, i, err, strings.Join(srd521.SkillNames(), ", "))
			}
			foe.Training = training.Skill
		}
		if id := optionalText(fields, "npc_id"); id != "" {
			parsed, err := uuid.Parse(id)
			if err != nil || parsed == uuid.Nil {
				return nil, fmt.Errorf("%s[%d].npc_id must be a valid UUID", list, i)
			}
			if named[parsed] {
				return nil, fmt.Errorf("%s[%d] names the same creature twice", list, i)
			}
			named[parsed], foe.NPCID = true, parsed
		} else if foe.Name == "" || foe.Description == "" {
			return nil, fmt.Errorf("%s[%d] needs npc_id, or a name and a description", list, i)
		}
		planned = append(planned, foe)
	}
	return planned, nil
}
