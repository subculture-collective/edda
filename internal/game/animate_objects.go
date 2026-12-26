package game

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func init() {
	cohortRules[srd521.AnimateObjectsSpell] = "Objects within 120 feet that are nonmagical, not worn or carried, not fixed to a surface and not Gargantuan become Constructs while you concentrate, up to 1 minute. You can animate as many as your spellcasting ability modifier; a Large object counts as two and a Huge one as three. Each has AC 15 and 10 Hit Points (Medium or smaller), 20 (Large) or 40 (Huge), acts right after you, and takes the Dodge action until you command it. A Bonus Action commands all of them within 500 feet: animate-objects:attack or animate-objects:dodge. Slam: your spell attack, 1d4 + 3 Force damage (Medium or smaller), 2d6 + 3 + your modifier (Large) or 2d12 + 3 + your modifier (Huge), with one more die for each slot level above 5. At 0 Hit Points one is an ordinary object again, and the damage that is left carries over to it."
	cohortEncounterSpells = append(cohortEncounterSpells, srd521.AnimateObjectsSpell)
}

const (
	// objectsRulingKey, in the caster's stats, says which objects its next
	// Animate Objects takes hold of.
	objectsRulingKey     = "srd521_objects_to_animate"
	objectsRulingProfile = "srd521-objects-to-animate-v1"

	// objectNameMax keeps an animated object's name short enough for a fight.
	objectNameMax = 60
	// objectsAskedMax is the most objects one form asks about: a caster's
	// modifier with its ability at 30.
	objectsAskedMax = 10

	// What an object can be instead of one the spell animates.
	objectGargantuan = "gargantuan"
	objectMagic      = "magic"
	objectHeld       = "held"
	objectFixed      = "fixed"
	objectOutOfReach = "out-of-reach"
)

// objectKinds are the answers to what an object is, with why the spell can't
// animate it, for one it can't.
var objectKinds = []struct{ ID, Label, Bars string }{
	{srd521.ObjectMedium, "Medium or smaller, loose and nonmagical", ""},
	{srd521.ObjectLarge, "Large, loose and nonmagical", ""},
	{srd521.ObjectHuge, "Huge, loose and nonmagical", ""},
	{objectGargantuan, "Gargantuan", "it is Gargantuan"},
	{objectMagic, "Magical", "it is magical"},
	{objectHeld, "Worn or carried by somebody", "somebody is wearing or carrying it"},
	{objectFixed, "Fixed to a surface", "it is fixed to a surface"},
	{objectOutOfReach, "Not here, or farther than 120 feet away", "nothing like it is within 120 feet"},
}

// ObjectToAnimate is one object of the ruling. Kind is its size when the spell
// can animate it, or what bars it.
type ObjectToAnimate struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
	Feet int    `json:"feet"`
}

func (o ObjectToAnimate) bars() string {
	i := slices.IndexFunc(objectKinds, func(k struct{ ID, Label, Bars string }) bool { return k.ID == o.Kind })
	if i < 0 {
		return "nothing says what it is"
	}
	return objectKinds[i].Bars
}

// objectsRuling is what the objects the caster named are. In a fight it holds
// until somebody moves.
type objectsRuling struct {
	Profile  string            `json:"profile"`
	Location uuid.UUID         `json:"location_id"`
	Pose     string            `json:"pose"`
	Objects  []ObjectToAnimate `json:"objects"`
}

// readObjectsRuling is the ruling that holds for this scene, or nil.
func readObjectsRuling(stats []byte, location *uuid.UUID, pose string) *objectsRuling {
	var stored map[string]json.RawMessage
	var r objectsRuling
	if location == nil || json.Unmarshal(stats, &stored) != nil || json.Unmarshal(stored[objectsRulingKey], &r) != nil ||
		r.Profile != objectsRulingProfile || r.Location != *location || r.Pose != pose || len(r.Objects) < 1 || len(r.Objects) > objectsAskedMax {
		return nil
	}
	return &r
}

// blocked says why a caster with this spellcasting ability modifier can't animate
// the objects, or "".
func (r objectsRuling) blocked(modifier int) string {
	count := 0
	for _, o := range r.Objects {
		if why := o.bars(); why != "" {
			return fmt.Sprintf("Animate Objects can't take hold of the %s: %s. Name other objects.", o.Name, why)
		}
		if o.Feet < 0 || o.Feet > srd521.AnimateObjectsRangeFeet {
			return fmt.Sprintf("Animate Objects reaches 120 feet, and the %s is farther away.", o.Name)
		}
		count += srd521.ObjectCount(o.Kind)
	}
	if count > modifier {
		return fmt.Sprintf("Those count as %d objects, and you can animate %d. A Large object counts as two and a Huge one as three.", count, max(0, modifier))
	}
	return ""
}

// objectNames reads the names as the objects of a sentence: "the broom and the
// oak table".
func objectNames(objects []ObjectToAnimate) string {
	names := make([]string, len(objects))
	for i, o := range objects {
		names[i] = "the " + o.Name
	}
	if n := len(names); n > 1 {
		return strings.Join(names[:n-1], ", ") + " and " + names[n-1]
	}
	return names[0]
}

// bareObjectName is the player's name of an object without its article.
func bareObjectName(name string) string {
	first, rest, more := strings.Cut(name, " ")
	if more && slices.Contains([]string{"the", "a", "an", "my"}, strings.ToLower(first)) && strings.TrimSpace(rest) != "" {
		return strings.TrimSpace(rest)
	}
	return name
}

// objects asks which objects the caster animates, and what each one is.
func (b *sceneBuilder) objects() *SceneForm {
	sheet, err := srd521.Project(b.pc.Stats, b.pc.Level, b.pc.HP, b.pc.MaxHP, b.pc.Experience)
	if err != nil || sheet.Spellcasting == nil || sheet.Spellcasting.Modifier.Value < 1 {
		return nil
	}
	modifier, pose := sheet.Spellcasting.Modifier.Value, ScenePose(b.pc.CurrentLocationID, b.enc)
	read := func(stats []byte) *objectsRuling { return readObjectsRuling(stats, b.pc.CurrentLocationID, pose) }
	now := read(b.pc.Stats)
	name := func(i int) string { return fmt.Sprintf("object_%d", i+1) }
	kind := func(i int) string { return fmt.Sprintf("kind_%d", i+1) }
	feet := func(i int) string { return fmt.Sprintf("feet_%d", i+1) }
	form := &SceneForm{Title: "The objects you animate",
		Help: fmt.Sprintf("Animate Objects gives life to objects within 120 feet. You can animate %d: a Large object counts as two and a Huge one as three. An object must be nonmagical, not worn or carried, not fixed to a surface and not Gargantuan. Name something that is in the scene.", modifier)}
	options := []SceneOption{}
	for _, k := range objectKinds {
		options = append(options, SceneOption{ID: k.ID, Label: k.Label})
	}
	rows := min(modifier, objectsAskedMax)
	for i := range rows {
		what := SceneField{ID: name(i), Player: true, Label: fmt.Sprintf("Object %d", i+1), Kind: SceneText, Max: objectNameMax, Optional: i > 0}
		is := SceneField{ID: kind(i), about: name(i), Label: fmt.Sprintf("What object %d is", i+1), Kind: SceneOne, Options: options, Optional: i > 0}
		away := SceneField{ID: feet(i), about: name(i), Label: fmt.Sprintf("How many feet object %d is from you", i+1), Kind: SceneNumber, Max: srd521.AnimateObjectsRangeFeet, Optional: true}
		if now != nil && i < len(now.Objects) {
			o := now.Objects[i]
			what.Value, is.Value = []string{o.Name}, []string{o.Kind}
			if o.bars() == "" {
				away.Value = []string{fmt.Sprint(o.Feet)}
			}
		}
		form.Fields = append(form.Fields, what, is, away)
	}
	answered := func(v SceneAnswers) ([]ObjectToAnimate, error) {
		out := []ObjectToAnimate{}
		for i := range rows {
			o := ObjectToAnimate{Name: bareObjectName(v.one(name(i))), Kind: v.one(kind(i)), Feet: v.number(feet(i))}
			switch {
			case o.Name == "" && o.Kind == "" && v.one(feet(i)) == "":
				continue
			case o.Name == "":
				return nil, fmt.Errorf("Say what object %d is called.", i+1)
			case o.Kind == "":
				return nil, fmt.Errorf("Say what the %s is.", o.Name)
			case o.bars() == "" && v.one(feet(i)) == "":
				return nil, fmt.Errorf("Say how many feet the %s is from the caster.", o.Name)
			case o.bars() != "":
				o.Feet = 0
			}
			out = append(out, o)
		}
		return out, nil
	}
	form.own = func(v SceneAnswers) error {
		if v.one(name(0)) == "" {
			return errors.New("Name an object to animate.")
		}
		return nil
	}
	b.settle(form, objectsRulingKey, "", func(stats []byte) bool { return read(stats) == nil }, func(v SceneAnswers) (any, error) {
		objects, err := answered(v)
		if err != nil {
			return nil, err
		}
		return objectsRuling{Profile: objectsRulingProfile, Location: *b.pc.CurrentLocationID, Pose: pose, Objects: objects}, nil
	})
	settled := form.answer
	form.answer = func(v SceneAnswers) (*SceneRuling, error) {
		ruling, err := settled(v)
		if err != nil {
			return nil, err
		}
		objects, err := answered(v)
		if err != nil {
			return nil, err
		}
		said := make([]string, len(objects))
		for i, o := range objects {
			said[i] = "the " + o.Name
			if why := o.bars(); why != "" {
				said[i] += " can't be animated (" + why + ")"
				continue
			}
			size := "Medium or smaller"
			if o.Kind != srd521.ObjectMedium {
				size = strings.ToUpper(o.Kind[:1]) + o.Kind[1:]
			}
			said[i] += fmt.Sprintf(" is %s and %d feet away", size, o.Feet)
		}
		ruling.Text = "The GM ruled on the objects for Animate Objects: " + strings.Join(said, ", ") + "."
		return ruling, nil
	}
	// The player can name other objects when these won't do.
	form.Needed = now == nil || now.blocked(modifier) != ""
	return form
}

// prepareAnimateObjects reads which objects the cast animates, and returns what
// blocks it. The one target stands for all of them.
func prepareAnimateObjects(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, sheet *srd521.CharacterSheet) (string, error) {
	if sheet.Spellcasting == nil {
		return "Animate Objects needs a spellcasting ability.", nil
	}
	modifier := sheet.Spellcasting.Modifier.Value
	if modifier < 1 {
		return "You can animate as many objects as your spellcasting ability modifier, and yours is below 1.", nil
	}
	encounter, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return "", err
	}
	ruling := readObjectsRuling(pc.Stats, pc.CurrentLocationID, ScenePose(pc.CurrentLocationID, encounter))
	if ruling == nil {
		return "Name the objects you want to animate first, and the GM says what each one is.", nil
	}
	if why := ruling.blocked(modifier); why != "" {
		return why, nil
	}
	raw, err := json.Marshal(ruling)
	if err != nil {
		return "", err
	}
	plan.Animates = ruling.Objects
	plan.Targets = []CohortTarget{{ID: pc.ID, Kind: "objects", Name: objectNames(ruling.Objects), Raw: raw}}
	return "", nil
}

// fleeting is a creature of a character that is gone when its spell ends: an animated object,
// a giant insect or a Draconic Spirit. A Phantom Steed is one while it fades.
type fleeting struct {
	Name, Spell string
	Until       int
}

// readFleeting reads the objects at a character's place that it animated, its giant insect,
// its Draconic Spirits and its fading steeds.
func readFleeting(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, now int) ([]fleeting, error) {
	rows, err := database.Query(ctx, `SELECT n.name,n.properties->'`+srd521.SummonKey+`'->>'source',(n.properties->'`+srd521.SummonKey+`'->>'controlled_until')::int FROM npcs n
 JOIN player_characters c ON c.id=$2 AND c.campaign_id=n.campaign_id AND c.current_location_id=n.location_id
 WHERE n.campaign_id=$1 AND n.alive AND n.hp>0 AND (n.properties->'`+srd521.SummonKey+`'->>'source' IN ('`+srd521.AnimateObjectsSpell+`','`+srd521.GiantInsectSpell+`','`+srd521.SummonDragonSpell+`') OR n.properties->'`+srd521.SummonKey+`' ? 'fading') AND n.properties->'`+srd521.SummonKey+`'->>'caster_id'=$2::uuid::text
 AND (n.properties->'`+srd521.SummonKey+`'->>'controlled_until')::int>$3 ORDER BY n.name,n.id`, campaign, actor, now)
	if err != nil {
		return nil, fmt.Errorf("read animated objects: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[fleeting])
}

// fleetingLines tell the storyteller of a character's animated objects, giant insect and
// Draconic Spirits.
func fleetingLines(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, now int) ([]string, error) {
	found, err := readFleeting(ctx, database, campaign, actor, now)
	if err != nil {
		return nil, err
	}
	var objects, out []string
	for _, f := range found {
		if f.Spell == srd521.AnimateObjectsSpell {
			objects = append(objects, f.Name)
			continue
		}
		if f.Spell == srd521.PhantomSteedSpell {
			out = append(out, fmt.Sprintf("a steed that fades, because the spell that made it is over: whoever rides it has another %s to dismount, and then it is gone: %s", srd521.TimeLeft(f.Until-now), f.Name))
			continue
		}
		if f.Spell == srd521.SummonDragonSpell {
			out = append(out, fmt.Sprintf("a Draconic Spirit it called, a Large Dragon that obeys its spoken orders, knows Draconic and the languages it knows, flies, and fights on its side, for another %s at most: %s", srd521.TimeLeft(f.Until-now), f.Name))
			continue
		}
		out = append(out, fmt.Sprintf("a giant insect it summoned, which obeys it and fights on its side while it concentrates, for another %s at most: %s", srd521.TimeLeft(f.Until-now), f.Name))
	}
	if len(objects) > 0 {
		out = append(out, "objects it has given life to, for a minute at most, which fight on its side: "+strings.Join(objects, ", "))
	}
	return out, nil
}

// projectFleeting lists the objects beside a character that it animated, its giant insect
// and its Draconic Spirits on its sheet. Their entries say that it can command them in a
// fight.
func projectFleeting(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, sheet *srd521.CharacterSheet, now int) error {
	found, err := readFleeting(ctx, database, campaign, actor, now)
	if err != nil {
		return err
	}
	var objects []string
	for _, f := range found {
		if f.Spell == srd521.AnimateObjectsSpell {
			objects = append(objects, f.Name)
			continue
		}
		if f.Spell == srd521.PhantomSteedSpell {
			sheet.Capabilities = append(sheet.Capabilities, srd521.Capability{ID: "fading:" + f.Spell, Label: fmt.Sprintf("%s fades: %s left to dismount", f.Name, srd521.TimeLeft(f.Until-now)), SourceID: srd521.SourceID(f.Spell)})
			continue
		}
		kind := "giant insect"
		if f.Spell == srd521.SummonDragonSpell {
			kind = "Draconic Spirit"
		}
		sheet.Capabilities = append(sheet.Capabilities, srd521.Capability{ID: UndeadCapability(f.Spell), Label: fmt.Sprintf("Your %s: %s (%s left)", kind, f.Name, srd521.TimeLeft(f.Until-now)), SourceID: srd521.SourceID(f.Spell)})
	}
	if len(objects) > 0 {
		sheet.Capabilities = append(sheet.Capabilities, srd521.Capability{ID: UndeadCapability(srd521.AnimateObjectsSpell), Label: "Your animated objects: " + strings.Join(objects, ", "), SourceID: srd521.SourceID(srd521.AnimateObjectsSpell)})
	}
	return nil
}
