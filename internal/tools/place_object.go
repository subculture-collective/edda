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

const (
	// maxPlacedObjects is how many objects one call places or changes.
	maxPlacedObjects = 6
	// objectFar is the farthest that an object can be, in feet.
	objectFar       = 1000
	objectNameLimit = 60
	objectTextLimit = 300
)

// PlacedObject is an object that the storyteller puts in the scene, or a change to one
// that is there already, which ID names. A pointer is nil for what a change leaves alone.
type PlacedObject struct {
	ID                uuid.UUID
	Name, Description string
	// MadeOf and Size are entries of the tables of Breaking Objects.
	MadeOf, Size string
	Fragile      bool
	// Rolled rolls the Hit Points instead of taking the average.
	Rolled                      bool
	DistanceFeet                *int
	Flammable, Carried, Magical *bool
	// Consumable is a Potion or a Scroll, which breaks as easily as an ordinary thing.
	Consumable   *bool
	Container    string
	Pints        *float64
	PutOut, Gone bool
}

// ObjectPlacer keeps the objects of a scene.
type ObjectPlacer interface {
	PlaceObjects(ctx context.Context, campaign, actor uuid.UUID, objects []PlacedObject) (map[string]any, error)
}

// PlaceObjectTool returns the place_object tool definition and JSON schema.
func PlaceObjectTool() llm.Tool {
	yesNo := func(text string) map[string]any { return map[string]any{"type": "boolean", "description": text} }
	text := func(description string) map[string]any {
		return map[string]any{"type": "string", "description": description}
	}
	return llm.Tool{
		Name:        domain.PlaceObjectTool,
		Description: "Put things in the scene that the character may aim a spell at, set alight or break, such as a glass bottle on a shelf, a rope that holds a chandelier, a barrel of oil or a stack of papers. The player's sheet then offers them as targets, and Edda keeps their Hit Points. Use it for things that matter here, not for all the furniture, and call it also to change such a thing: when it is nearer or farther away now, picked up, emptied, put out or gone.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"objects": map[string]any{
					"type":        "array",
					"minItems":    1,
					"maxItems":    maxPlacedObjects,
					"description": "The things. For a new one give name, made_of, size, fragile and distance_feet. For one that the Things Here section lists give object_id and only what changed.",
					"items": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"object_id":        text("UUID of a thing from the Things Here section, to change it."),
							"name":             text("What the player sees it called, different from the other things here. Use the same words in your reply."),
							"description":      text("What it looks like, in a few words."),
							"made_of":          map[string]any{"type": "string", "enum": srd521.ObjectMaterials(), "description": "What must break for it to break. It decides the Armor Class."},
							"size":             map[string]any{"type": "string", "enum": srd521.ObjectSizes(), "description": "tiny: a bottle or a lock; small: a chest or a lute; medium: a barrel or a chandelier; large: a cart or a dining table. Of something bigger, place one section."},
							"fragile":          yesNo("True for something that breaks easily, false for something sturdy. Size and this decide its Hit Points."),
							"hit_points":       map[string]any{"type": "string", "enum": []string{"average", "rolled"}, "description": "average unless you want this one to differ from others of its kind."},
							"distance_feet":    map[string]any{"type": "integer", "minimum": 0, "maximum": objectFar, "description": "How far it is from the character, who sees it, with nothing in between."},
							"flammable":        yesNo("True when a flame would set it alight, such as paper, cloth, dry wood or oil."),
							"worn_or_carried":  yesNo("True while somebody wears or carries it. Most spells then leave it alone."),
							"magical":          yesNo("True for a magic item. It takes half damage, and some spells leave it alone. Don't place an Artifact: no spell harms one."),
							"potion_or_scroll": yesNo("True for a Potion or a Spell Scroll: magical, but it takes full damage."),
							"container":        map[string]any{"type": "string", "enum": srd521.LiquidContainers(), "description": "Give this only when it is one of these containers."},
							"pints":            map[string]any{"type": "number", "minimum": 0, "description": "How many pints of liquid are in that container; a gallon is 8. Edda refuses more than it holds."},
							"put_out":          yesNo("True when it was burning and somebody puts it out."),
							"gone":             yesNo("True when it isn't in the scene any more: taken along, used up, burned down, or broken without a spell. What a spell breaks leaves the list by itself."),
						},
						"additionalProperties": false,
					},
				},
			},
			"required":             []string{"objects"},
			"additionalProperties": false,
		},
	}
}

// RegisterPlaceObject registers the place_object tool and handler.
func RegisterPlaceObject(reg *Registry, placer ObjectPlacer) error {
	if placer == nil {
		return errors.New("place_object needs a store")
	}
	return reg.Register(PlaceObjectTool(), func(ctx context.Context, args map[string]any) (*ToolResult, error) {
		campaign, actor, err := storyActor(ctx, domain.PlaceObjectTool)
		if err != nil {
			return nil, err
		}
		objects, err := parsePlacedObjects(args)
		if err != nil {
			return nil, err
		}
		data, err := placer.PlaceObjects(ctx, campaign, actor, objects)
		if err != nil {
			return nil, err
		}
		data["next"] = "Name each new thing in your reply as you named it here, and say where it is. The player decides what to do with it."
		return &ToolResult{Success: true, Data: data, Narrative: "The scene's things are up to date."}, nil
	})
}

func parsePlacedObjects(args map[string]any) ([]PlacedObject, error) {
	raw, ok := args["objects"].([]any)
	if !ok || len(raw) == 0 || len(raw) > maxPlacedObjects {
		return nil, fmt.Errorf("objects must be a list of 1 to %d things", maxPlacedObjects)
	}
	objects := make([]PlacedObject, len(raw))
	for i, item := range raw {
		fields, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("objects[%d] must be an object", i)
		}
		o, err := parsePlacedObject(fields)
		if err != nil {
			return nil, fmt.Errorf("objects[%d]: %w", i, err)
		}
		if slices.ContainsFunc(objects[:i], func(p PlacedObject) bool {
			return o.ID != uuid.Nil && p.ID == o.ID || o.ID == uuid.Nil && strings.EqualFold(p.Name, o.Name)
		}) {
			return nil, fmt.Errorf("objects[%d] is in the list twice; give each thing a name of its own", i)
		}
		objects[i] = o
	}
	return objects, nil
}

func parsePlacedObject(fields map[string]any) (PlacedObject, error) {
	o := PlacedObject{
		Name: strings.TrimSpace(optionalText(fields, "name")), Description: strings.TrimSpace(optionalText(fields, "description")),
		MadeOf: optionalText(fields, "made_of"), Size: optionalText(fields, "size"), Container: optionalText(fields, "container"),
	}
	for _, flag := range []struct {
		key  string
		into **bool
	}{{"flammable", &o.Flammable}, {"worn_or_carried", &o.Carried}, {"magical", &o.Magical}, {"potion_or_scroll", &o.Consumable}} {
		if fields[flag.key] == nil {
			continue
		}
		is, err := parseBoolArg(fields, flag.key)
		if err != nil {
			return o, err
		}
		*flag.into = &is
	}
	if o.Consumable != nil && *o.Consumable {
		if o.Magical != nil && !*o.Magical {
			return o, errors.New("a Potion or a Scroll is magical")
		}
		o.Magical = o.Consumable
	}
	for key, into := range map[string]*bool{"fragile": &o.Fragile, "put_out": &o.PutOut, "gone": &o.Gone} {
		is, err := parseBoolArg(fields, key)
		if err != nil {
			return o, err
		}
		*into = is
	}
	if fields["distance_feet"] != nil {
		feet, err := parseIntArg(fields, "distance_feet")
		if err != nil {
			return o, err
		}
		if feet < 0 || feet > objectFar {
			return o, fmt.Errorf("distance_feet must be from 0 to %d", objectFar)
		}
		o.DistanceFeet = &feet
	}
	if fields["pints"] != nil {
		pints, ok := toFloat64(fields["pints"])
		if !ok {
			return o, errors.New("pints must be a number")
		}
		o.Pints = &pints
	}
	switch hp := optionalText(fields, "hit_points"); hp {
	case "", "average", "rolled":
		o.Rolled = hp == "rolled"
	default:
		return o, errors.New("hit_points must be average or rolled")
	}
	if fields["object_id"] != nil {
		id, err := parseUUIDArg(fields, "object_id")
		if err != nil || id == uuid.Nil {
			return o, errors.New("object_id must be the UUID of a thing from the Things Here section")
		}
		if o.ID = id; o.Name != "" || o.MadeOf != "" || o.Size != "" || fields["fragile"] != nil || o.Rolled {
			return o, errors.New("a thing keeps its name, what it is made of, its size and its Hit Points; give object_id with only what changed, or place a new thing without it")
		}
		if o == (PlacedObject{ID: o.ID}) {
			return o, errors.New("say what changed about it")
		}
		return o, o.described()
	}
	return o, o.new(fields["fragile"] != nil)
}

// new says what is missing or wrong in an object that isn't there yet.
func (o PlacedObject) new(sturdiness bool) error {
	switch {
	case o.PutOut || o.Gone:
		return errors.New("put_out and gone need the object_id of a thing that is here")
	case !printable(o.Name, objectNameLimit):
		return fmt.Errorf("name must be a short name of at most %d characters on one line", objectNameLimit)
	case !slices.Contains(srd521.ObjectMaterials(), o.MadeOf):
		return errors.New("made_of must be one of " + strings.Join(srd521.ObjectMaterials(), ", "))
	case !slices.Contains(srd521.ObjectSizes(), o.Size):
		return errors.New("size must be one of " + strings.Join(srd521.ObjectSizes(), ", ") + "; of something bigger, place one section")
	case !sturdiness:
		return errors.New("fragile must be true or false")
	case o.DistanceFeet == nil:
		return errors.New("distance_feet is required")
	}
	return o.described()
}

func (o PlacedObject) described() error {
	if o.Description != "" && !printable(o.Description, objectTextLimit) {
		return fmt.Errorf("description must be at most %d characters on one line", objectTextLimit)
	}
	return nil
}
