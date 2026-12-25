package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// Shapechange and Animal Shapes (srd521/shape_spells.go; docs/spell-cohort.md; True
// Polymorph is in true_polymorph.go). The form asks which creature takes which shape. A
// shape is the marker that Polymorph saves on a creature, too. The storyteller says
// whether the caster of Shapechange has seen such a creature, and a yes is remembered.

const (
	// shapesSeenKey holds the creatures the storyteller said the character has seen, by
	// slug.
	shapesSeenKey = "srd521_shapes_seen"
	// shapeOther is the option of a creature that isn't among those.
	shapeOther = "other"
	// shapeFits and shapeFalls are what becomes of the gear of a caster who takes another
	// shape with Shapechange.
	shapeFits  = "fits"
	shapeFalls = "falls"
	// shapeNameMax is the longest name of a creature a form takes.
	shapeNameMax = 60
	// shapeField starts the name of the field that asks what a creature becomes.
	shapeField = "shape:"
)

// ShapeRecord is what a live Animal Shapes keeps: whom it holds. db.SettlePolymorphs
// drops the ones that have their own shape again.
type ShapeRecord struct {
	Ones []ShapedOne `json:"ones"`
}

// ShapedOne is a creature that Animal Shapes holds.
type ShapedOne struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	// Form is the slug of its shape.
	Form string `json:"form"`
}

// shapeName is the name of the shape with this slug.
func shapeName(slug string) string {
	f, err := srd521.ShapeFormRecord(slug)
	if err != nil {
		return slug
	}
	return f.Monster.Name
}

// shapedNames names whom an Animal Shapes holds and as what, or "".
func (m StoryMagic) shapedNames() string {
	if m.Shape == nil {
		return ""
	}
	names := make([]string, 0, len(m.Shape.Ones))
	for _, one := range m.Shape.Ones {
		names = append(names, fmt.Sprintf("%s (%s)", one.Name, shapeName(one.Form)))
	}
	return joinNames(names)
}

// shapeRuling is which creature takes which shape.
type shapeRuling struct {
	Ones []shapeWish `json:"ones"`
	// Falls says that the caster's gear drops instead of changing with it.
	Falls bool `json:"falls,omitempty"`
	// Thing is the object of a True Polymorph.
	Thing *shapeThing `json:"thing,omitempty"`
}

type shapeWish struct {
	ID   uuid.UUID `json:"id"`
	Form string    `json:"form"`
}

// ShapePlan is what a casting of a shape spell, or a later use of one, gives.
type ShapePlan struct {
	Falls bool
	Ones  []ShapeGift
	// Thing is the object of a True Polymorph (true_polymorph.go).
	Thing *shapeThing
}

// ShapeGift is the shape that one creature gets.
type ShapeGift struct {
	ID   uuid.UUID
	Name string
	// Character says it has a character sheet.
	Character bool
	Form      string
}

// shapesSeen are the creatures the storyteller said the character has seen.
func shapesSeen(stats []byte) []string {
	var stored struct {
		Seen []string `json:"srd521_shapes_seen"`
	}
	_ = json.Unmarshal(stats, &stored)
	return stored.Seen
}

// readShapes are the live shapes in the campaign, by creature.
func readShapes(ctx context.Context, database statedb.DBTX, campaign uuid.UUID) (map[uuid.UUID]Shifted, error) {
	all, err := ReadShifted(ctx, database, campaign)
	if err != nil {
		return nil, err
	}
	out := map[uuid.UUID]Shifted{}
	for _, s := range all {
		out[s.ID] = s
	}
	return out, nil
}

// shapeable lists the creatures the caster can see within reach of a spell that gives
// another shape, the caster first, and says why it can't give one to others.
func shapeable(ctx context.Context, database statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, self CohortTarget, needs cohortNeeds, lock bool) (all []CohortTarget, refused []string, err error) {
	live, err := readShapes(ctx, database, c.ID)
	if err != nil {
		return nil, nil, err
	}
	shape := func(t CohortTarget, willing bool, limit string, own *srd521.Monster) CohortTarget {
		t.Shape = &ShapeTarget{Willing: willing, Limit: limit, Own: own}
		if s, ok := live[t.ID]; ok {
			t.Shape.Live = &s.Shape
		}
		return t
	}
	all = []CohortTarget{shape(self, true, srd521.PolymorphLimit(pc.Level), nil)}
	party, err := readCohortCharacters(ctx, database, c, pc, needs, lock)
	if err != nil {
		return nil, nil, err
	}
	for _, t := range party {
		var stored map[string]json.RawMessage
		if t.HP <= 0 || json.Unmarshal(t.Raw, &stored) != nil {
			continue
		}
		var level int
		if err := database.QueryRow(ctx, `SELECT level FROM player_characters WHERE id=$1 AND campaign_id=$2`, t.ID, c.ID).Scan(&level); err != nil {
			return nil, nil, err
		}
		if f, ok := parseSpellTarget(stored[spellTargetKey], pc.ID, pc.CurrentLocationID, false); ok {
			all = append(all, shape(t, *f.Willing, srd521.PolymorphLimit(level), nil))
		}
	}
	creatures, err := readCohortCreatures(ctx, database, c, pc, needs, lock)
	if err != nil {
		return nil, nil, err
	}
	ruled, err := readRuledSpellFacts(ctx, database, c.ID, pc.ID)
	if err != nil {
		return nil, nil, err
	}
	for _, t := range creatures {
		facts, known := ruled[t.ID]
		f, ok := parseSpellTarget(t.Raw, pc.ID, pc.CurrentLocationID, true)
		if !ok {
			continue
		}
		if !known {
			refused = append(refused, fmt.Sprintf("Edda has no stat block to give %s back.", t.Name))
			continue
		}
		one := shape(t, *f.Willing, facts.own.CR, &facts.own)
		one.Shape.Serves = facts.serves
		all = append(all, one)
	}
	return all, refused, nil
}

// barred says why a creature can't be given a shape, or "". own are the casts that the
// new one ends.
func (s *ShapeTarget) barred(name string, own ...string) string {
	if s.Serves {
		return name + " is a servant, and Edda can't give those another shape."
	}
	return s.heldElsewhere(name, own...)
}

// heldElsewhere says that a creature is in a shape another spell gave it, or "". own are
// the casts the new one ends.
func (s *ShapeTarget) heldElsewhere(name string, own ...string) string {
	if s.Live == nil || slices.Contains(own, s.Live.Cast) {
		return ""
	}
	return fmt.Sprintf("%s is already in the shape that %s gives it.", name, s.Live.Label())
}

// animalShapeTargets are the creatures that a casting of Animal Shapes can turn. live
// are the caster's spells: a new casting ends an earlier one.
func animalShapeTargets(ctx context.Context, database statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, self CohortTarget, live []StoryMagic, lock bool) (able []CohortTarget, refused []string, err error) {
	spell, _ := srd521.StorySpellByID(srd521.AnimalShapesSpell)
	own := []string{}
	for _, m := range live {
		if m.Spell == srd521.AnimalShapesSpell {
			own = append(own, m.Cast.String())
		}
	}
	all, refused, err := shapeable(ctx, database, c, pc, self, cohortNeeds{rangeFeet: spell.RangeFeet, visible: true, willing: true}, lock)
	if err != nil {
		return nil, nil, err
	}
	for _, t := range all {
		if reason := t.Shape.barred(t.Name, own...); reason != "" {
			refused = append(refused, reason)
			continue
		}
		able = append(able, t)
	}
	return able, refused, nil
}

// inShape are the creatures a live Animal Shapes holds, with the shapes they have.
func (m StoryMagic) inShape(live map[uuid.UUID]Shifted) []Shifted {
	var out []Shifted
	if m.Shape == nil {
		return nil
	}
	for _, one := range m.Shape.Ones {
		if s, ok := live[one.ID]; ok && s.Shape.Cast == m.Cast.String() {
			out = append(out, s)
		}
	}
	return out
}

// shapes is the form of Shapechange and Animal Shapes: which creature takes which shape,
// for a casting or for a later Magic action.
func (b *sceneBuilder) shapes(s SceneSubject) (*SceneForm, error) {
	choice := storyChoice(s.Choice)
	spell, _ := srd521.StorySpellByID(s.Spell)
	if !spell.StoryAsks(choice) {
		return nil, nil
	}
	live := StoryMagicOn(b.pc.Stats, b.pc.CurrentLocationID, b.now)
	at := slices.IndexFunc(live, func(m StoryMagic) bool { return m.Spell == spell.ID })
	if choice == srd521.StoryShift && at < 0 {
		return nil, nil
	}
	level := b.pc.Level
	form := &SceneForm{Title: "What you do with " + spell.Label, StatBlocks: srd521.ShapeNames(spell.ID, level)}
	now := readStoryRuling(b.pc.Stats, b.pc.CurrentLocationID, spell, choice, 0)
	var read func(v SceneAnswers) (*shapeRuling, string, error)
	var err error
	if spell.ID == srd521.ShapechangeSpell {
		read = b.shapechange(form, now, level)
	} else if read, err = b.animalShapes(form, now, live, at, choice == srd521.StoryShift); err != nil || read == nil {
		if err != nil || !form.company {
			return nil, err
		}
		return form, nil
	}
	form.own = func(v SceneAnswers) error {
		_, _, err := read(v)
		return err
	}
	b.settle(form, storyRulingKey, "", func(stats []byte) bool {
		return readStoryRuling(stats, b.pc.CurrentLocationID, spell, choice, 0) == nil
	}, func(v SceneAnswers) (any, error) {
		shape, what, err := read(v)
		if err != nil {
			return nil, err
		}
		return storyRuling{Profile: storyRulingProfile, Location: *b.pc.CurrentLocationID, Spell: spell.ID, Choice: choice, What: what, Possible: v.one("possible") != no, Why: v.one("why"), Shape: shape}, nil
	})
	settled := form.answer
	form.answer = func(v SceneAnswers) (*SceneRuling, error) {
		ruling, err := settled(v)
		if err != nil {
			return nil, err
		}
		shape, what, err := read(v)
		if err != nil {
			return nil, err
		}
		switch v.one("possible") {
		case yes:
			slug := shape.Ones[0].Form
			ruling.Text = fmt.Sprintf("The GM ruled that you have seen %s before.", what)
			if seen := shapesSeen(b.pc.Stats); !slices.Contains(seen, slug) {
				ruling.Facts[shapesSeenKey] = append(slices.Clone(seen), slug)
			}
		case no:
			ruling.Text = fmt.Sprintf("The GM ruled that you can't become %s. %s", what, sentence(v.one("why")))
		default:
			ruling.Text = "You chose for " + spell.Label + ": " + what + "."
		}
		return ruling, nil
	}
	form.Needed = now == nil || !now.Possible || spell.ID == srd521.AnimalShapesSpell && slices.ContainsFunc(now.Shape.Ones, func(w shapeWish) bool {
		// A creature that was chosen has left since.
		return !slices.ContainsFunc(form.Fields, func(f SceneField) bool { return f.ID == shapeField+w.ID.String() })
	})
	return form, nil
}

// shapechange asks which creature the caster becomes. One the storyteller has said the
// character has seen needs no new answer.
func (b *sceneBuilder) shapechange(form *SceneForm, now *storyRuling, level int) func(SceneAnswers) (*shapeRuling, string, error) {
	form.Help = fmt.Sprintf("You take the shape of a creature of Challenge Rating %d or lower that your character has seen. A Construct or an Undead is none of them.", level)
	known := SceneField{ID: "known", Player: true, Label: "The creature you become", Kind: SceneOne, Value: []string{shapeOther}}
	for _, slug := range shapesSeen(b.pc.Stats) {
		if f, err := srd521.ShapeFormRecord(slug); err == nil && srd521.ShapeReason(srd521.ShapechangeSpell, f, level) == "" {
			known.Options = append(known.Options, SceneOption{ID: slug, Label: f.Monster.Name})
		}
	}
	slices.SortFunc(known.Options, func(a, b SceneOption) int { return strings.Compare(a.Label, b.Label) })
	what := SceneField{ID: "what", Player: true, Label: "The creature you become", Kind: SceneText, Max: shapeNameMax, StatBlock: true}
	possible := SceneField{ID: "possible", about: "what", Label: "Has the character seen this sort of creature before?", Kind: SceneOne, Options: []SceneOption{{ID: yes, Label: "Yes"}, {ID: no, Label: "No"}}}
	why := SceneField{ID: "why", about: "what", When: &SceneWhen{Field: "possible", Option: no}, Label: "What stands in the way", Kind: SceneText, Max: storyTextMax}
	gear := SceneField{ID: "gear", Player: true, Label: "Your gear", Kind: SceneOne, Value: []string{shapeFits}, Options: []SceneOption{
		{ID: shapeFits, Label: "Changes with you to fit the new shape"}, {ID: shapeFalls, Label: "Falls to the ground"}}}
	if now != nil {
		slug := now.Shape.Ones[0].Form
		what.Value, possible.Value = []string{shapeName(slug)}, []string{no}
		if now.Possible {
			possible.Value = []string{yes}
		}
		if now.Why != "" {
			why.Value = []string{now.Why}
		}
		if now.Shape.Falls {
			gear.Value = []string{shapeFalls}
		}
		if slices.ContainsFunc(known.Options, func(o SceneOption) bool { return o.ID == slug }) {
			known.Value = []string{slug}
		}
	}
	if len(known.Options) > 0 {
		known.Options = append(known.Options, SceneOption{ID: shapeOther, Label: "Another creature"})
		what.Label = "The other creature"
		what.When, possible.When = &SceneWhen{Field: "known", Option: shapeOther}, &SceneWhen{Field: "known", Option: shapeOther}
		form.Fields = append(form.Fields, known)
	}
	form.Fields = append(form.Fields, what, gear, possible, why)
	return func(v SceneAnswers) (*shapeRuling, string, error) {
		var f srd521.CreatureForm
		var err error
		if slug := v.one("known"); slug != "" && slug != shapeOther {
			f, err = srd521.ShapeFormRecord(slug)
		} else {
			f, err = srd521.ShapeNamed(srd521.ShapechangeSpell, v.one("what"), level)
		}
		if err != nil {
			return nil, "", err
		}
		if live := CharacterShape(b.pc.Stats); live.Shapechanged() && live.Form == f.Slug {
			return nil, "", fmt.Errorf("You are %s already.", f.WithArticle())
		}
		return &shapeRuling{Ones: []shapeWish{{ID: b.pc.ID, Form: f.Slug}}, Falls: v.one("gear") == shapeFalls}, f.WithArticle(), nil
	}
}

// animalShapes asks what each willing creature becomes: any of them for a casting, and
// the ones it holds for a later use. The answer is nil when there is nobody to ask about,
// or while the owner still has to say who is here.
func (b *sceneBuilder) animalShapes(form *SceneForm, now *storyRuling, live []StoryMagic, at int, again bool) (func(SceneAnswers) (*shapeRuling, string, error), error) {
	form.Help = "Each creature takes the shape of a Beast, Large or smaller, of Challenge Rating 4 or lower. Leave out whoever stays as they are."
	have := map[uuid.UUID]string{}
	var ones []shapeWish
	names := map[uuid.UUID]string{}
	if again {
		shapes, err := readShapes(b.ctx, b.db, b.campaign.ID)
		if err != nil {
			return nil, err
		}
		for _, s := range live[at].inShape(shapes) {
			ones, names[s.ID], have[s.ID] = append(ones, shapeWish{ID: s.ID, Form: s.Shape.Form}), s.Name, s.Shape.Form
		}
	} else {
		company, err := b.companyFirst()
		if err != nil {
			return nil, err
		}
		if company != nil {
			*form = *company
			return nil, nil
		}
		self := CohortTarget{ID: b.pc.ID, Kind: "self", Name: b.pc.Name, HP: b.pc.HP, MaxHP: b.pc.MaxHP, Raw: b.pc.Stats}
		able, _, err := animalShapeTargets(b.ctx, b.db, b.campaign, b.pc, self, live, b.lock)
		if err != nil {
			return nil, err
		}
		for _, t := range able {
			ones, names[t.ID] = append(ones, shapeWish{ID: t.ID}), t.Name
		}
	}
	for _, one := range ones {
		field := SceneField{ID: shapeField + one.ID.String(), Player: true, Label: "What " + names[one.ID] + " becomes", Kind: SceneText, Max: shapeNameMax, StatBlock: true, Optional: true}
		if one.ID == b.pc.ID {
			field.Label = "What you become"
		}
		if one.Form != "" {
			field.Value = []string{shapeName(one.Form)}
		}
		if now != nil {
			if i := slices.IndexFunc(now.Shape.Ones, func(w shapeWish) bool { return w.ID == one.ID }); i >= 0 {
				field.Value = []string{shapeName(now.Shape.Ones[i].Form)}
			}
		}
		form.Fields = append(form.Fields, field)
	}
	if len(form.Fields) == 0 {
		return nil, nil
	}
	return func(v SceneAnswers) (*shapeRuling, string, error) {
		r, said := &shapeRuling{}, []string{}
		for _, one := range ones {
			name := v.one(shapeField + one.ID.String())
			if name == "" {
				continue
			}
			f, err := srd521.ShapeNamed(srd521.AnimalShapesSpell, name, b.pc.Level)
			if err != nil {
				return nil, "", err
			}
			if have[one.ID] == f.Slug {
				continue
			}
			r.Ones = append(r.Ones, shapeWish{ID: one.ID, Form: f.Slug})
			said = append(said, names[one.ID]+" becomes "+f.WithArticle())
		}
		if len(r.Ones) == 0 {
			return nil, "", errors.New("Give at least one creature another shape.")
		}
		return r, joinNames(said), nil
	}, nil
}

// prepareShapes prepares a casting of Shapechange or Animal Shapes, or a Magic action
// that gives other shapes. It returns why that can't be done, or "".
func prepareShapes(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, self CohortTarget, lock bool) (string, error) {
	story := plan.Story
	spell, again := story.Spell, plan.Choice == srd521.StoryShift
	ask := "Say which creature you become, and ask the storyteller whether your character has seen one."
	if spell.ID == srd521.AnimalShapesSpell {
		ask = "Say which creature becomes which Beast."
	}
	self.Shape = &ShapeTarget{Live: CharacterShape(pc.Stats)}
	able := []CohortTarget{self}
	if spell.ID == srd521.AnimalShapesSpell {
		able = nil
		if again {
			live, err := readShapes(ctx, database, campaign.ID)
			if err != nil {
				return "", err
			}
			i := slices.IndexFunc(story.Live, func(m StoryMagic) bool { return m.Cast == plan.Targets[0].ID })
			for _, s := range story.Live[i].inShape(live) {
				t := CohortTarget{ID: s.ID, Kind: "creature", Name: s.Name, Shape: &ShapeTarget{Live: &s.Shape}}
				if s.Character {
					t.Kind = "character"
				}
				able = append(able, t)
			}
		} else {
			conditions, err := casterConditions(ctx, database, campaign, pc)
			if err != nil {
				return "", err
			}
			if conditions.Has(srd521.ConditionBlinded) {
				return "Animal Shapes needs creatures you can see.", nil
			}
			if able, plan.Form, err = animalShapeTargets(ctx, database, campaign, pc, self, story.Live, lock); err != nil {
				return "", err
			}
			if len(able) == 0 {
				return strings.Join(append(plan.Form, "No willing creature you can see is within range."), " "), nil
			}
		}
	}
	r := story.Ruling
	if r == nil {
		return ask, nil
	}
	if !r.Possible {
		return "The storyteller says that can't be done: " + sentence(r.Why), nil
	}
	story.Shapes = &ShapePlan{Falls: r.Shape.Falls}
	for _, one := range r.Shape.Ones {
		i := slices.IndexFunc(able, func(t CohortTarget) bool { return t.ID == one.ID })
		f, err := srd521.ShapeFormRecord(one.Form)
		if i < 0 || err != nil || srd521.ShapeReason(spell.ID, f, pc.Level) != "" {
			// The scene or the records have changed since.
			story.Ruling, story.Shapes = nil, nil
			return ask, nil
		}
		t := able[i]
		if again && t.Shape.Live != nil && t.Shape.Live.Form == one.Form {
			continue
		}
		story.Shapes.Ones = append(story.Shapes.Ones, ShapeGift{ID: one.ID, Name: t.Name, Character: t.Kind != "creature", Form: f.Slug})
		lines := f.Describe()
		if spell.ID == srd521.AnimalShapesSpell {
			lines = []string{t.Name + " becomes " + f.WithArticle() + ". " + lines[0]}
		}
		plan.Form = append(plan.Form, lines...)
	}
	if len(story.Shapes.Ones) == 0 {
		story.Shapes = nil
		return "Everybody has the shape you chose. Choose another one.", nil
	}
	return "", nil
}

// shapeRules says what a later use of a shape spell does.
func (p *StoryPlan) shapeRules() string {
	if p.Spell.ID == srd521.AnimalShapesSpell {
		return "As a Magic action you transform the creatures again. Their Temporary Hit Points stay as they are."
	}
	out := "As a Magic action you take another shape. Your Temporary Hit Points stay as they are."
	if p.Shapes != nil && p.Shapes.Falls {
		out += " Your gear falls to the ground."
	}
	return out
}

// prepareEndAnimalShape previews a creature's own way out of Animal Shapes: a Bonus
// Action.
func prepareEndAnimalShape(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent) (*StoredAction, error) {
	p, err := PrepareCharacterAction(ctx, campaign, pc, ActionIntent{ActorID: intent.ActorID, Kind: srd521.AbilityCheck, Ability: "wisdom"})
	if err != nil {
		return nil, err
	}
	result := &StoredAction{Preview: p}
	p.Intent = intent
	if !p.Available {
		return result, nil
	}
	p.Available, p.Modifier, p.Targets = false, nil, []ActionTarget{}
	p.Reason = "Animal Shapes doesn't hold you."
	live := CharacterShape(pc.Stats)
	if live == nil || live.Spell != srd521.AnimalShapesSpell || intent != (ActionIntent{ActorID: intent.ActorID, Kind: srd521.EndAnimalShape}) {
		return result, nil
	}
	if result.Clock, err = ReadSpellClock(ctx, database, campaign.ID); err != nil {
		return nil, err
	}
	encounter, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return nil, err
	}
	if encounter != nil && encounter.Status == "active" {
		if reason := speciesTurnReason(encounter, pc.ID, intent.Kind); reason != "" {
			p.Reason = reason
			return result, nil
		}
		result.Encounter = encounter
	}
	encoded, err := json.Marshal([]any{p.ExpectedRevision, result.Clock, encounter, live, intent})
	if err != nil {
		return nil, err
	}
	p.ExpectedRevision = fmt.Sprintf("%s-v1:%x", srd521.EndAnimalShape, sha256.Sum256(encoded))
	p.CostStatus = "fixture-only"
	p.SourceIDs = []string{live.Source()}
	p.Costs = []ActionCost{{ResourceID: "bonus-action", Amount: 1}}
	p.Options = []string{"End Animal Shapes on yourself with a Bonus Action and take your own shape again. Your Hit Points stay as they are, and the Temporary Hit Points of the spell are gone."}
	p.Available, p.Reason = true, ""
	return result, nil
}
