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

// maxWallDamage is the most damage that one call deals to a section of a wall.
const maxWallDamage = 200

// WallHarm is what the story does with a wall or a Magic Circle that the character
// cast: it damages a section, brings the wall down, or takes creatures to its other
// side. Teleports says that they go there by magic, and Character that the character
// goes too. Means is what besides damage works on the next layer of a Prismatic Wall,
// and Near says that the creatures only come near it.
type WallHarm struct {
	Spell, Which, Reason string
	Damage               int
	DamageType           string
	Collapses            bool
	Creatures            []WardedCreature
	Character, Teleports bool
	Means                string
	Near                 bool
}

// WallHarmer changes the walls of the character.
type WallHarmer interface {
	HarmWall(ctx context.Context, campaign, actor uuid.UUID, plan WallHarm) (map[string]any, error)
}

// HarmWallTool returns the harm_wall tool definition and JSON schema.
func HarmWallTool() llm.Tool {
	return llm.Tool{
		Name:        domain.HarmWallTool,
		Description: "Change a wall that the Magic lines of the Player Character section say the character has cast: Wall of Stone, Wall of Ice, Wall of Force, Forcecage, Resilient Sphere, Prismatic Wall or Magic Circle. Use it for one of three things: damage to a section of a Wall of Stone or a Wall of Ice, more of a broken Wall of Stone falling down, or creatures that get to its other side. For a Magic Circle, its other side is in or out of the circle. For a Prismatic Wall, also use it for what could destroy its next layer (damage or means), and for creatures that come near it (creatures with near). An Arcane Hand that the character has cast can only take damage. Edda knows what the wall withstands, rolls the saving throws and deals the damage. Tell the result it returns. In a fight Edda does this itself.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"spell":       map[string]any{"type": "string", "description": "The spell's name, such as Wall of Ice."},
				"which":       map[string]any{"type": "string", "description": "A few words of the quoted text in its Magic line, when the character has cast the same spell more than once."},
				"damage":      map[string]any{"type": "integer", "minimum": 1, "maximum": maxWallDamage, "description": "How much damage one section takes from what the story does to it. A strong blow with a weapon deals about 10."},
				"damage_type": map[string]any{"type": "string", "enum": srd521.DamageTypeIDs(), "description": "The type of that damage."},
				"collapses":   map[string]any{"type": "boolean", "description": "Only for a Wall of Stone with a destroyed section: the rest of it falls down too."},
				"creatures":   storyCreatures("The creatures that get to its other side.", "UUID of a creature where the wall is."),
				"character":   map[string]any{"type": "boolean", "description": "Whether the player's character gets to its other side too."},
				"teleports":   map[string]any{"type": "boolean", "description": "Whether they get there by teleportation or travel between planes. On foot they get past a wall only where a section is destroyed, through a Prismatic Wall by taking its layers, and past a Magic Circle only when it doesn't stop their kind."},
				"means":       map[string]any{"type": "string", "enum": srd521.PrismaticMeans(), "description": "Only for a Prismatic Wall: what else could destroy its next layer. A strong wind such as the one of Gust of Wind, a passage that Passwall or another spell of level 5 or higher opens, the light of the Daylight spell, or Dispel Magic."},
				"near":        map[string]any{"type": "boolean", "description": "Only for a Prismatic Wall: the creatures don't go through. They can see the wall and come within 20 feet of it, or stay there."},
				"reason":      map[string]any{"type": "string", "description": "What happens to the wall, in a few words. The player sees it."},
			},
			"required":             []string{"spell", "reason"},
			"additionalProperties": false,
		},
	}
}

// RegisterHarmWall registers the harm_wall tool and handler.
func RegisterHarmWall(reg *Registry, harmer WallHarmer) error {
	if harmer == nil {
		return errors.New("harm_wall needs a rules engine")
	}
	return reg.Register(HarmWallTool(), func(ctx context.Context, args map[string]any) (*ToolResult, error) {
		campaign, actor, err := storyActor(ctx, domain.HarmWallTool)
		if err != nil {
			return nil, err
		}
		plan, err := parseWallHarm(args)
		if err != nil {
			return nil, err
		}
		data, err := harmer.HarmWall(ctx, campaign, actor, plan)
		if err != nil {
			return nil, err
		}
		return &ToolResult{Success: true, Data: data, Narrative: "Something happens to a wall."}, nil
	})
}

func parseWallHarm(args map[string]any) (WallHarm, error) {
	plan := WallHarm{Which: strings.TrimSpace(optionalText(args, "which")), DamageType: optionalText(args, "damage_type"), Means: optionalText(args, "means")}
	var err error
	if plan.Spell, err = parseStringArg(args, "spell"); err != nil {
		return plan, err
	}
	if plan.Reason, err = parseReason(args); err != nil {
		return plan, err
	}
	if args["damage"] != nil {
		if plan.Damage, err = parseIntArg(args, "damage"); err != nil {
			return plan, err
		}
		if plan.Damage < 1 || plan.Damage > maxWallDamage {
			return plan, fmt.Errorf("damage must be from 1 to %d", maxWallDamage)
		}
		if !slices.Contains(srd521.DamageTypeIDs(), plan.DamageType) {
			return plan, fmt.Errorf("damage_type must be one of %s", strings.Join(srd521.DamageTypeIDs(), ", "))
		}
	}
	for name, flag := range map[string]*bool{"collapses": &plan.Collapses, "character": &plan.Character, "teleports": &plan.Teleports, "near": &plan.Near} {
		if *flag, err = parseFlag(args, name); err != nil {
			return plan, err
		}
	}
	if plan.Creatures, err = parseStoryCreatures(args); err != nil {
		return plan, err
	}
	if plan.Means != "" && !slices.Contains(srd521.PrismaticMeans(), plan.Means) {
		return plan, fmt.Errorf("means must be one of %s", strings.Join(srd521.PrismaticMeans(), ", "))
	}
	if plan.Near && (plan.Teleports || len(plan.Creatures) == 0) {
		return plan, errors.New("near needs the creatures that come near the wall, and they don't go through it")
	}
	things := 0
	for _, given := range []bool{plan.Damage > 0, plan.Means != "", plan.Collapses, plan.Character || len(plan.Creatures) > 0} {
		if given {
			things++
		}
	}
	if things != 1 {
		return plan, errors.New("say one thing about the wall: the damage a section or a layer takes, the means that works on a layer, that it collapses, or who gets to its other side")
	}
	return plan, nil
}
