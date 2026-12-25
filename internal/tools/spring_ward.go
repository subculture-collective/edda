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

// maxWardedCreatures is how many creatures one ward takes in at once, and how many
// vehicles one wave strikes.
const maxWardedCreatures = 10

// WardSpring is a ward of the character, or another spell that waits for creatures,
// that something in the story sets off. Which tells two of the same spell apart, and
// Effect names one effect of Guards and Wards, or the attempt to swim out of a
// whirlpool. Character says that the ward takes in the character too, and Vehicles how
// many vehicles the wave of Control Water strikes.
type WardSpring struct {
	Spell, Which, Effect string
	Creatures            []WardedCreature
	Character            bool
	Vehicles             int
	Reason               string
}

// WardedCreature is a creature of the story in a ward. StatBlock names what it is,
// for one whose stat block Edda doesn't know.
type WardedCreature struct {
	NPCID     uuid.UUID
	StatBlock string
}

// WardSetter rolls what a ward does and keeps whom it holds.
type WardSetter interface {
	SpringWard(ctx context.Context, campaign, actor uuid.UUID, plan WardSpring) (map[string]any, error)
}

// wardEffects are the effects of Guards and Wards that a creature can set off, and the
// attempt to swim out of Control Water's whirlpool.
var wardEffects = []string{srd521.WardCorridors, srd521.WardStairs, srd521.WardOther, srd521.WhirlpoolSwim}

// SpringWardTool returns the spring_ward tool definition and JSON schema.
func SpringWardTool() llm.Tool {
	return llm.Tool{
		Name:        domain.SpringWardTool,
		Description: "Set off a ward that the Magic lines of the Player Character section say the character has cast, such as Glyph of Warding, Symbol, Guards and Wards or Antipathy/Sympathy, when a creature in the story does what triggers it. Call it also when a creature is in the whirlpool of Control Water, gets close to a Faithful Hound or examines a Project Image, as that spell's Magic line says. A Contingency goes off the moment what the player named for it happens to the character, whether or not the player wants it: call it then with character true and no creatures, and Edda puts the spell it holds into effect. Edda rolls the saving throws and checks, deals the damage and keeps the conditions. Tell the result it returns. Call it only for what the player said sets the ward off, and never for a creature that the player spared. In a fight the player sets off wards on the character sheet.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"spell":     map[string]any{"type": "string", "description": "The spell's name, such as Glyph of Warding."},
				"which":     map[string]any{"type": "string", "description": "A few words of the quoted text in its Magic line, when the character has cast the same spell more than once."},
				"effect":    map[string]any{"type": "string", "enum": wardEffects, "description": "Only for Guards and Wards and the whirlpool of Control Water. For Guards and Wards: the corridors when a creature chooses a way there, the stairs when it is in their webs, or the other effect. For the whirlpool: swim-away when a creature takes an action to swim out of it."},
				"creatures": storyCreatures("The creatures it takes in, the one that set it off first.", "UUID of a creature where the ward is."),
				"character": map[string]any{"type": "boolean", "description": "Whether it takes in the player's character too."},
				"vehicles":  map[string]any{"type": "integer", "minimum": 0, "maximum": maxWardedCreatures, "description": "Only for the wave of Control Water: how many vehicles it strikes. Leave creatures empty then."},
				"reason":    map[string]any{"type": "string", "description": "What set it off, in a few words. The player sees it."},
			},
			"required":             []string{"spell", "creatures", "reason"},
			"additionalProperties": false,
		},
	}
}

// RegisterSpringWard registers the spring_ward tool and handler.
func RegisterSpringWard(reg *Registry, setter WardSetter) error {
	if setter == nil {
		return errors.New("spring_ward needs a rules engine")
	}
	return reg.Register(SpringWardTool(), func(ctx context.Context, args map[string]any) (*ToolResult, error) {
		campaign, actor, err := storyActor(ctx, domain.SpringWardTool)
		if err != nil {
			return nil, err
		}
		plan, err := parseWardSpring(args)
		if err != nil {
			return nil, err
		}
		data, err := setter.SpringWard(ctx, campaign, actor, plan)
		if err != nil {
			return nil, err
		}
		return &ToolResult{Success: true, Data: data, Narrative: "A spell takes effect."}, nil
	})
}

func parseWardSpring(args map[string]any) (WardSpring, error) {
	plan := WardSpring{Which: strings.TrimSpace(optionalText(args, "which")), Effect: optionalText(args, "effect")}
	var err error
	if plan.Spell, err = parseStringArg(args, "spell"); err != nil {
		return plan, err
	}
	if plan.Reason, err = parseReason(args); err != nil {
		return plan, err
	}
	if plan.Effect != "" && !slices.Contains(wardEffects, plan.Effect) {
		return plan, fmt.Errorf("effect must be one of %s", strings.Join(wardEffects, ", "))
	}
	if plan.Character, err = parseFlag(args, "character"); err != nil {
		return plan, err
	}
	if plan.Creatures, err = parseStoryCreatures(args); err != nil {
		return plan, err
	}
	if args["vehicles"] != nil {
		if plan.Vehicles, err = parseIntArg(args, "vehicles"); err != nil {
			return plan, err
		}
	}
	if plan.Vehicles < 0 || plan.Vehicles > maxWardedCreatures {
		return plan, fmt.Errorf("vehicles must be a number from 0 to %d", maxWardedCreatures)
	}
	if len(plan.Creatures) == 0 && !plan.Character && plan.Vehicles == 0 {
		return plan, errors.New("say in creatures who set the ward off, or set character")
	}
	return plan, nil
}

// storyCreatures is the schema of a list of creatures in the story.
func storyCreatures(list, id string) map[string]any {
	return map[string]any{
		"type": "array", "maxItems": maxWardedCreatures, "description": list,
		"items": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"npc_id":     map[string]any{"type": "string", "description": id},
				"stat_block": map[string]any{"type": "string", "description": "What it is, by the name of a stat block in the SRD, such as Commoner, Guard, Bandit or Wolf."},
			},
			"required":             []string{"npc_id", "stat_block"},
			"additionalProperties": false,
		},
	}
}

// parseStoryCreatures reads the argument creatures.
func parseStoryCreatures(args map[string]any) ([]WardedCreature, error) {
	raw, ok := args["creatures"].([]any)
	if !ok && args["creatures"] != nil || len(raw) > maxWardedCreatures {
		return nil, fmt.Errorf("creatures must be a list of at most %d creatures", maxWardedCreatures)
	}
	var out []WardedCreature
	for i, item := range raw {
		fields, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("creatures[%d] must be an object", i)
		}
		id, err := uuid.Parse(optionalText(fields, "npc_id"))
		if err != nil || id == uuid.Nil {
			return nil, fmt.Errorf("creatures[%d].npc_id must be a valid UUID", i)
		}
		if slices.ContainsFunc(out, func(other WardedCreature) bool { return other.NPCID == id }) {
			return nil, fmt.Errorf("creatures[%d] names the same creature twice", i)
		}
		out = append(out, WardedCreature{NPCID: id, StatBlock: strings.TrimSpace(optionalText(fields, "stat_block"))})
	}
	return out, nil
}

// parseFlag reads an optional true or false.
func parseFlag(args map[string]any, name string) (bool, error) {
	value, given := args[name]
	if !given || value == nil {
		return false, nil
	}
	flag, ok := value.(bool)
	if !ok {
		return false, fmt.Errorf("%s must be true or false", name)
	}
	return flag, nil
}
