package game

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
	"github.com/google/uuid"
)

// readObjectBody reads what an object is made of and what is left of it
// (docs/scene-objects.md). It is nil for one that nobody ruled, and ok is false for one
// that can't be read.
func readObjectBody(raw []byte) (body *srd521.ObjectBody, ok bool) {
	if len(raw) == 0 {
		return nil, true
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var b srd521.ObjectBody
	if dec.Decode(&b) != nil || !b.Valid() {
		return nil, false
	}
	return &b, true
}

// maxSceneObjects is how many objects one place keeps for a character.
const maxSceneObjects = 20

// SceneObject is an object at the character's place that the storyteller put there.
type SceneObject struct {
	ID                uuid.UUID
	Name, Description string
	Facts             ObjectFacts
	Body              srd521.ObjectBody
	Burning           bool
}

// ReadSceneObjects lists the objects that the storyteller put at the character's place
// and that aren't broken.
func ReadSceneObjects(ctx context.Context, db statedb.DBTX, campaign, actor uuid.UUID, lock bool) ([]SceneObject, error) {
	locking := ""
	if lock {
		locking = " FOR UPDATE OF n"
	}
	rows, err := db.Query(ctx, `SELECT n.id,n.name,COALESCE(n.description,''),n.properties->$3,n.properties->$4,n.properties ? $5::text FROM npcs n JOIN player_characters p ON p.id=$2 AND p.campaign_id=n.campaign_id AND p.current_location_id=n.location_id
 WHERE n.campaign_id=$1 AND n.properties ? $3::text AND n.properties ? $4::text AND NOT n.properties ? $6::text ORDER BY n.created_at,n.name`+locking, campaign, actor, objectKey, srd521.ObjectBodyKey, BurningKey, srd521.RevertedObjectKey)
	if err != nil {
		return nil, fmt.Errorf("read the things here: %w", err)
	}
	defer rows.Close()
	var out []SceneObject
	for rows.Next() {
		var o SceneObject
		var facts, made []byte
		if err := rows.Scan(&o.ID, &o.Name, &o.Description, &facts, &made, &o.Burning); err != nil {
			return nil, fmt.Errorf("read the things here: %w", err)
		}
		body, ok := readObjectBody(made)
		if !ok || body == nil || body.HP == 0 || json.Unmarshal(facts, &o.Facts) != nil || !o.Facts.whole() || !slices.Contains(o.Facts.Actors, actor) {
			continue
		}
		o.Body = *body
		out = append(out, o)
	}
	return out, rows.Err()
}

// whole reports facts with nothing missing.
func (o *ObjectFacts) whole() bool {
	return o.Distance != nil && o.Sight != nil && o.Hidden != nil && o.Flammable != nil && o.Attended != nil && o.Magical != nil
}

// Line tells the storyteller what the object is now.
func (o SceneObject) Line() string {
	out := fmt.Sprintf("%s (object_id: %s): %s, %d feet from the character", o.Name, o.ID, o.Body.Left(), *o.Facts.Distance)
	for _, fact := range []struct {
		is   bool
		text string
	}{{*o.Facts.Attended, "worn or carried"}, {*o.Facts.Magical, "magical"}, {o.Body.Consumable, "a Potion or a Scroll"}, {*o.Facts.Flammable && !o.Burning, "catches fire easily"}, {o.Burning, "burning"}} {
		if fact.is {
			out += ", " + fact.text
		}
	}
	return out
}

// SceneObjectLines tells the storyteller which things are at the character's place.
func SceneObjectLines(ctx context.Context, db statedb.DBTX, campaign, actor uuid.UUID) ([]string, error) {
	objects, err := ReadSceneObjects(ctx, db, campaign, actor, false)
	if err != nil {
		return nil, err
	}
	out := make([]string, len(objects))
	for i, o := range objects {
		out[i] = o.Line()
	}
	return out, nil
}

// PlaceObjects puts things at the character's place, or changes those that are there. A
// thing that is gone stays in the history, at no place. dice rolls the Hit Points of a
// thing that doesn't have the average.
func (s *StoryService) PlaceObjects(ctx context.Context, campaign, actor uuid.UUID, objects []tools.PlacedObject, dice srd521.Dice) (map[string]any, error) {
	pc, err := s.storyCharacter(ctx, campaign, actor)
	if err != nil {
		return nil, err
	}
	if pc.CurrentLocationID == nil {
		return nil, errors.New("the character is at no known place; move them to one first")
	}
	here, err := ReadSceneObjects(ctx, s.db, campaign, actor, true)
	if err != nil {
		return nil, err
	}
	var placed []map[string]any
	for _, o := range objects {
		i := slices.IndexFunc(here, func(h SceneObject) bool { return h.ID == o.ID })
		if o.ID != uuid.Nil && i < 0 {
			return nil, fmt.Errorf("no thing here has the object_id %s; the Things Here section lists them", o.ID)
		}
		if o.ID == uuid.Nil {
			now, err := s.placeObject(ctx, campaign, actor, *pc.CurrentLocationID, o, here, dice)
			if err != nil {
				return nil, err
			}
			here = append(here, now)
			placed = append(placed, now.told("new"))
			continue
		}
		if o.Gone {
			if _, err := s.db.Exec(ctx, `UPDATE npcs SET location_id=NULL,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, o.ID, campaign); err != nil {
				return nil, fmt.Errorf("take away %s: %w", here[i].Name, err)
			}
			placed = append(placed, map[string]any{"object_id": o.ID.String(), "name": here[i].Name, "state": "gone"})
			here = slices.Delete(here, i, i+1)
			continue
		}
		if err := s.changeObject(ctx, campaign, &here[i], o); err != nil {
			return nil, err
		}
		placed = append(placed, here[i].told("changed"))
	}
	return map[string]any{"objects": placed}, nil
}

// told is what the tool answers about an object.
func (o SceneObject) told(state string) map[string]any {
	return map[string]any{"object_id": o.ID.String(), "name": o.Name, "state": state, "distance_feet": *o.Facts.Distance, "is": o.Body.Left()}
}

func (s *StoryService) placeObject(ctx context.Context, campaign, actor, location uuid.UUID, o tools.PlacedObject, here []SceneObject, dice srd521.Dice) (SceneObject, error) {
	if len(here) >= maxSceneObjects {
		return SceneObject{}, fmt.Errorf("there are %d things here already; say which are gone first", len(here))
	}
	var taken bool
	if err := s.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM npcs WHERE campaign_id=$1 AND location_id=$2 AND lower(name)=lower($3) AND COALESCE((properties->$4->>'hp')::int,1)>0)`, campaign, location, o.Name, srd521.ObjectBodyKey).Scan(&taken); err != nil {
		return SceneObject{}, fmt.Errorf("read the names here: %w", err)
	}
	if taken {
		return SceneObject{}, fmt.Errorf("something called %q is here already; give its object_id to change it, or choose another name", o.Name)
	}
	if !o.Rolled {
		dice = nil
	}
	body, err := srd521.NewObjectBody(o.MadeOf, o.Size, o.Fragile, dice)
	if err != nil {
		return SceneObject{}, err
	}
	yes, no := true, false
	is := func(b *bool) *bool {
		if b == nil {
			return &no
		}
		return b
	}
	now := SceneObject{Name: o.Name, Description: o.Description, Body: body, Facts: ObjectFacts{
		Profile: objectProfile, Actors: []uuid.UUID{actor}, Location: location, Hidden: &no, Distance: o.DistanceFeet, Sight: &yes, Cover: "none",
		ArmorClass: srd521.ObjectArmorClass(o.MadeOf), Flammable: is(o.Flammable), Attended: is(o.Carried), Magical: is(o.Magical),
	}}
	now.Body.Consumable = *is(o.Consumable)
	if err := now.fill(o); err != nil {
		return SceneObject{}, err
	}
	properties, err := json.Marshal(map[string]any{objectKey: now.Facts, srd521.ObjectBodyKey: now.Body})
	if err != nil {
		return SceneObject{}, err
	}
	err = s.db.QueryRow(ctx, `INSERT INTO npcs(campaign_id,name,description,hp,location_id,properties) VALUES($1,$2,NULLIF($3,''),1,$4,$5) RETURNING id`, campaign, o.Name, o.Description, location, properties).Scan(&now.ID)
	if err != nil {
		return SceneObject{}, fmt.Errorf("place %s: %w", o.Name, err)
	}
	return now, nil
}

// fill puts liquid in a container, up to what it holds.
func (o *SceneObject) fill(change tools.PlacedObject) error {
	if change.Container != "" {
		o.Body.Holds = change.Container
	}
	if change.Pints != nil {
		o.Body.Pints = *change.Pints
	}
	if o.Body.Holds == "" {
		if change.Pints != nil {
			return errors.New("say which container it is before you say how many pints are in it")
		}
		return nil
	}
	if reason := srd521.FillContainer(o.Body.Holds, o.Body.Pints); reason != "" {
		return errors.New(reason)
	}
	return nil
}

func (s *StoryService) changeObject(ctx context.Context, campaign uuid.UUID, now *SceneObject, o tools.PlacedObject) error {
	if o.DistanceFeet != nil {
		now.Facts.Distance = o.DistanceFeet
	}
	for _, change := range []struct{ to, from *(*bool) }{{&now.Facts.Flammable, &o.Flammable}, {&now.Facts.Attended, &o.Carried}, {&now.Facts.Magical, &o.Magical}} {
		if *change.from != nil {
			*change.to = *change.from
		}
	}
	if o.Consumable != nil {
		now.Body.Consumable = *o.Consumable
	}
	if err := now.fill(o); err != nil {
		return err
	}
	if o.PutOut {
		if !now.Burning {
			return fmt.Errorf("%s isn't burning", now.Name)
		}
		now.Burning = false
	}
	if o.Description != "" {
		now.Description = o.Description
	}
	facts, err := json.Marshal(now.Facts)
	if err != nil {
		return err
	}
	body, err := json.Marshal(now.Body)
	if err != nil {
		return err
	}
	tag, err := s.db.Exec(ctx, `UPDATE npcs SET description=NULLIF($3,''),properties=(CASE WHEN $4 THEN properties ELSE properties-$5::text END)||jsonb_build_object($6::text,$7::jsonb,$8::text,$9::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`,
		now.ID, campaign, now.Description, now.Burning, BurningKey, objectKey, facts, srd521.ObjectBodyKey, body)
	if err != nil || tag.RowsAffected() != 1 {
		return fmt.Errorf("change %s: %w", now.Name, errors.Join(err, errors.New("it changed meanwhile")))
	}
	return nil
}

// PlacedObjectsText tells the player what the storyteller did with the things of the
// scene, from the result of place_object.
func PlacedObjectsText(result json.RawMessage) string {
	var placed struct {
		Objects []struct {
			Name     string `json:"name"`
			State    string `json:"state"`
			Distance int    `json:"distance_feet"`
		} `json:"objects"`
	}
	if json.Unmarshal(result, &placed) != nil {
		return ""
	}
	out := make([]string, len(placed.Objects))
	for i, o := range placed.Objects {
		where := fmt.Sprintf("%d feet away", o.Distance)
		if o.State == "gone" {
			where = "gone"
		} else if o.Distance <= 5 {
			where = "within reach"
		}
		out[i] = o.Name + ", " + where
	}
	return strings.Join(out, "; ")
}
