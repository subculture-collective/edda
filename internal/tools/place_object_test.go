package tools

import (
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestParsePlacedObjects(t *testing.T) {
	id := uuid.New()
	yes, no, feet, near, pints := true, false, 20, 5, 1.5
	bottle := func(more map[string]any) map[string]any {
		o := map[string]any{"name": " Glass Bottle ", "made_of": "glass", "size": "tiny", "fragile": true, "distance_feet": 20}
		for k, v := range more {
			if o[k] = v; v == nil {
				delete(o, k)
			}
		}
		return o
	}
	placed := func(set func(*PlacedObject)) PlacedObject {
		o := PlacedObject{Name: "Glass Bottle", MadeOf: "glass", Size: "tiny", Fragile: true, DistanceFeet: &feet}
		set(&o)
		return o
	}
	for name, tc := range map[string]struct {
		object map[string]any
		want   PlacedObject
	}{
		"new":    {bottle(nil), placed(func(*PlacedObject) {})},
		"rolled": {bottle(map[string]any{"hit_points": "rolled", "description": "Green, corked."}), placed(func(o *PlacedObject) { o.Rolled, o.Description = true, "Green, corked." })},
		"facts": {bottle(map[string]any{"flammable": true, "worn_or_carried": false, "magical": true, "container": "bottle-glass", "pints": 1.5}), placed(func(o *PlacedObject) {
			o.Flammable, o.Carried, o.Magical, o.Container, o.Pints = &yes, &no, &yes, "bottle-glass", &pints
		})},
		"potion":  {bottle(map[string]any{"potion_or_scroll": true}), placed(func(o *PlacedObject) { o.Consumable, o.Magical = &yes, &yes })},
		"moved":   {map[string]any{"object_id": id.String(), "distance_feet": 5}, PlacedObject{ID: id, DistanceFeet: &near}},
		"put out": {map[string]any{"object_id": id.String(), "put_out": true}, PlacedObject{ID: id, PutOut: true}},
		"gone":    {map[string]any{"object_id": id.String(), "gone": true}, PlacedObject{ID: id, Gone: true}},
	} {
		got, err := parsePlacedObjects(map[string]any{"objects": []any{tc.object}})
		if err != nil || !reflect.DeepEqual(got, []PlacedObject{tc.want}) {
			t.Errorf("%s: %+v %v", name, got, err)
		}
	}
	many := make([]any, maxPlacedObjects+1)
	for want, objects := range map[string][]any{
		"a list of 1 to 6":             {},
		"list of 1 to 6 things":        many,
		"must be an object":            {"bottle"},
		"name must be a short name":    {bottle(map[string]any{"name": ""})},
		"made_of must be one of cloth": {bottle(map[string]any{"made_of": "cheese"})},
		"place one section":            {bottle(map[string]any{"size": "huge"})},
		"fragile must be true":         {bottle(map[string]any{"fragile": nil})},
		"distance_feet is required":    {bottle(map[string]any{"distance_feet": nil})},
		"distance_feet must be from":   {bottle(map[string]any{"distance_feet": -5})},
		"pints must be a number":       {bottle(map[string]any{"pints": "some"})},
		"hit_points must be average":   {bottle(map[string]any{"hit_points": "40"})},
		"description must be at most":  {bottle(map[string]any{"description": strings.Repeat("x", objectTextLimit+1)})},
		"a Potion or a Scroll is":      {bottle(map[string]any{"potion_or_scroll": true, "magical": false})},
		"put_out and gone need":        {bottle(map[string]any{"gone": true})},
		"in the list twice":            {bottle(nil), bottle(map[string]any{"name": "glass bottle"})},
		"must be the UUID of a thing":  {map[string]any{"object_id": "the bottle", "gone": true}},
		"a thing keeps its name":       {map[string]any{"object_id": id.String(), "size": "large"}},
		"say what changed about it":    {map[string]any{"object_id": id.String()}},
	} {
		if _, err := parsePlacedObjects(map[string]any{"objects": objects}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want %q: %v", want, err)
		}
	}
}
