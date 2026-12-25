package game

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
	"github.com/google/uuid"
)

// True Polymorph (srd521/true_polymorph.go; docs/spell-cohort.md). The form asks what
// becomes what. The storyteller says what an object is that comes to life, and which AC
// and Hit Points one has that a creature becomes. A creature is the target of the cast,
// so the scene decides whom the caster can reach.

const objectReason = "It is an object now, and True Polymorph has to end before you can target it."

// shapeThing is the object of a True Polymorph: the one that becomes a creature, or the
// one that a creature becomes.
type shapeThing struct {
	Name string `json:"name"`
	// Size is what the object is: a size, or for one that can't come to life what bars it.
	Size string `json:"size"`
	// Feet is how far away an object is that comes to life, and Pose the scene it was in.
	Feet int    `json:"feet,omitempty"`
	Pose string `json:"pose,omitempty"`
	// AC and HP are those of an object that a creature becomes.
	AC int `json:"ac,omitempty"`
	HP int `json:"hp,omitempty"`
}

// shaped is what the marker on the creature keeps of the object.
func (t shapeThing) shaped() srd521.ShapedObject {
	return srd521.ShapedObject{Name: t.Name, Size: t.Size, AC: t.AC, HP: t.HP}
}

// Object is the object of a True Polymorph, or nil.
func (p *ShapePlan) Object() *srd521.ShapedObject {
	if p.Thing == nil {
		return nil
	}
	o := p.Thing.shaped()
	return &o
}

// thingSizes are the sizes of an object.
var thingSizes = []string{"tiny", "small", "medium", "large", "huge", "gargantuan"}

// thingBars are the objects that True Polymorph can't bring to life, with why.
var thingBars = []struct{ ID, Label, Bars string }{
	{objectMagic, "Magical", "it is magical"},
	{objectHeld, "Worn or carried by somebody", "somebody is wearing or carrying it"},
	{objectOutOfReach, "Not here, out of sight, or farther than 30 feet away", "the character sees nothing like it within 30 feet"},
}

// objectCreatures are the creatures of a campaign that True Polymorph has made objects of.
func objectCreatures(ctx context.Context, database statedb.DBTX, campaign uuid.UUID) (map[uuid.UUID]bool, error) {
	all, err := ReadShifted(ctx, database, campaign)
	if err != nil {
		return nil, fmt.Errorf("read which creatures are objects: %w", err)
	}
	out := map[uuid.UUID]bool{}
	for _, s := range all {
		if s.Shape.IsObject() {
			out[s.ID] = true
		}
	}
	return out, nil
}

// objectsHere are the creatures at a location that are objects, as what a Dispel Magic can
// target.
func objectsHere(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, location *uuid.UUID) ([]CohortTarget, error) {
	if location == nil {
		return nil, nil
	}
	rows, err := database.Query(ctx, `SELECT id,name,properties FROM npcs WHERE campaign_id=$1 AND location_id=$2 AND alive AND properties ? '`+srd521.PolymorphKey+`' ORDER BY name,id`, campaign, *location)
	if err != nil {
		return nil, fmt.Errorf("read which creatures are objects: %w", err)
	}
	defer rows.Close()
	var out []CohortTarget
	for rows.Next() {
		t := CohortTarget{Kind: "creature"}
		if err := rows.Scan(&t.ID, &t.Name, &t.Raw); err != nil {
			return nil, err
		}
		if p := shapeMarker(t.Raw); p.IsObject() {
			t.Name += " (" + p.Object.Is() + ")"
			out = append(out, t)
		}
	}
	return out, rows.Err()
}

// endLastingShape ends a True Polymorph of the character that has outlasted its
// Concentration, when that is what end names: the creature, or the only one there is. It
// returns nothing when end means another spell.
func (s *StoryService) endLastingShape(ctx context.Context, campaign, actor uuid.UUID, end tools.MagicEnd, live []StoryMagic, now int) (map[string]any, error) {
	spell, _ := srd521.StorySpellByID(srd521.TruePolymorphSpell)
	if !strings.EqualFold(end.Spell, spell.Label) {
		return nil, nil
	}
	all, err := ReadShifted(ctx, s.db, campaign)
	if err != nil {
		return nil, fmt.Errorf("read the shapes: %w", err)
	}
	var lasting []Shifted
	var names []string
	for _, one := range all {
		if one.Shape.Lasting(now) && one.Shape.Caster == actor.String() {
			lasting, names = append(lasting, one), append(names, one.Name)
		}
	}
	at := slices.IndexFunc(lasting, func(one Shifted) bool { return strings.EqualFold(one.Name, strings.TrimSpace(end.Which)) })
	if at < 0 {
		switch working := slices.ContainsFunc(live, func(m StoryMagic) bool { return m.Spell == spell.ID }); {
		case len(lasting) == 0 || working && end.Which == "":
			return nil, nil
		case len(lasting) > 1 || working:
			return nil, fmt.Errorf("%s of the character lasts on %s; say in which one of them you mean", spell.Label, joinNames(names))
		}
		at = 0
	}
	encounter, err := ReadEncounter(ctx, s.db, campaign)
	if err != nil {
		return nil, err
	}
	if encounter != nil && encounter.Status == "active" {
		return nil, fmt.Errorf("the fight's own rules decide when %s ends", spell.Label)
	}
	if err := db.ReleasePolymorph(ctx, s.db, campaign, lasting[at].ID); err != nil {
		return nil, err
	}
	_, err = db.SettlePolymorphs(ctx, s.db, campaign, now)
	return map[string]any{"name": spell.Label, "reason": end.Reason, "what": "its hold on " + lasting[at].Name}, err
}

// objectGate takes creatures that are objects out of an action's targets, and names why
// nobody is left, or "". Dispel Magic is what can reach one.
func objectGate(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, intent ActionIntent, result *StoredAction) (string, error) {
	if spell, _, ok := srd521.ParseCohortEntry(intent.EntryID); ok && intent.Kind == srd521.SpellCast && spell.ID == srd521.DispelMagicLow {
		return "", nil
	}
	objects, err := objectCreatures(ctx, database, campaign)
	if err != nil || len(objects) == 0 || !result.without(objects) {
		return "", err
	}
	return objectReason, nil
}

// thingStands reports that the scene is still the one in which the storyteller said what
// the object is that comes to life.
func (r *storyRuling) thingStands(location *uuid.UUID, enc *combat.Encounter) bool {
	if r.Spell != srd521.TruePolymorphSpell || r.Choice == srd521.TrueCreature {
		return true
	}
	return r.Shape.Thing != nil && (r.Choice != srd521.TrueAnimate || r.Shape.Thing.Pose == ScenePose(location, enc))
}

// trueTargets are the creatures that a casting can turn, and why it can't turn others.
// held is the caster's Concentration, which the new cast ends.
func trueTargets(ctx context.Context, database statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, self CohortTarget, choice string, now int, lock bool) (able []CohortTarget, refused []string, err error) {
	spell, _ := srd521.StorySpellByID(srd521.TruePolymorphSpell)
	all, refused, err := shapeable(ctx, database, c, pc, self, cohortNeeds{rangeFeet: spell.RangeFeet, visible: true}, lock)
	if err != nil {
		return nil, nil, err
	}
	var own []string
	if held := liveConcentration(pc.Stats, now); held != nil {
		own = append(own, held.ID)
	}
	for _, t := range all {
		if choice == srd521.TrueObject && t.Shape.Own == nil {
			continue
		}
		if reason := t.Shape.heldElsewhere(t.Name, own...); reason != "" {
			refused = append(refused, reason)
			continue
		}
		able = append(able, t)
	}
	return able, refused, nil
}

// liveConcentration is what the character concentrates on at campaign second now, or nil.
func liveConcentration(stats []byte, now int) *srd521.Concentration {
	var stored struct {
		Build struct {
			Casting *srd521.CastingBuild `json:"casting"`
		} `json:"srd521"`
	}
	if json.Unmarshal(stats, &stored) != nil || stored.Build.Casting == nil || stored.Build.Casting.Concentration == nil || stored.Build.Casting.Concentration.ExpiresAt <= now {
		return nil
	}
	return stored.Build.Casting.Concentration
}

// size is the size of a creature that has no character sheet.
func (s *ShapeTarget) size() string { return srd521.LargestSize(s.Own.Sizes) }

// truePolymorph is the form of True Polymorph: what the creature becomes, or which object
// becomes which creature.
func (b *sceneBuilder) truePolymorph(s SceneSubject) (*SceneForm, error) {
	spell, _ := srd521.StorySpellByID(s.Spell)
	choice := storyChoice(s.Choice)
	form := &SceneForm{Title: "What you do with " + spell.Label}
	now := readStoryRuling(b.pc.Stats, b.pc.CurrentLocationID, spell, choice, 0)
	if now != nil && !now.thingStands(b.pc.CurrentLocationID, b.enc) {
		now = nil
	}
	// read gives the ruling, what it does and why it can't be done.
	var read func(v SceneAnswers) (r *shapeRuling, what, why string, err error)
	switch choice {
	case srd521.TrueAnimate:
		read = b.animateThing(form, spell, now)
	case srd521.TrueCreature, srd521.TrueObject:
		if company, err := b.companyFirst(); company != nil || err != nil {
			return company, err
		}
		self := CohortTarget{ID: b.pc.ID, Kind: "self", Name: b.pc.Name, HP: b.pc.HP, MaxHP: b.pc.MaxHP, Raw: b.pc.Stats}
		able, _, err := trueTargets(b.ctx, b.db, b.campaign, b.pc, self, choice, b.now, b.lock)
		if err != nil || len(able) == 0 {
			return nil, err
		}
		if choice == srd521.TrueObject {
			read = becomeThing(form, now, able)
		} else {
			read = becomeCreature(form, now, able)
		}
	default:
		return nil, nil
	}
	return b.settleShape(form, spell, choice, now, func(v SceneAnswers) (*shapeRuling, string, string, error) { return read(v) }), nil
}

// settleShape finishes a form of True Polymorph.
func (b *sceneBuilder) settleShape(form *SceneForm, spell srd521.StorySpell, choice string, now *storyRuling, read func(SceneAnswers) (*shapeRuling, string, string, error)) *SceneForm {
	b.settle(form, storyRulingKey, "", func(stats []byte) bool {
		r := readStoryRuling(stats, b.pc.CurrentLocationID, spell, choice, 0)
		return r == nil || !r.thingStands(b.pc.CurrentLocationID, b.enc)
	}, func(v SceneAnswers) (any, error) {
		shape, what, why, err := read(v)
		if err != nil {
			return nil, err
		}
		return storyRuling{Profile: storyRulingProfile, Location: *b.pc.CurrentLocationID, Spell: spell.ID, Choice: choice, What: what, Possible: why == "", Why: why, Shape: shape}, nil
	})
	settled := form.answer
	form.answer = func(v SceneAnswers) (*SceneRuling, error) {
		ruling, err := settled(v)
		if err != nil {
			return nil, err
		}
		_, what, why, err := read(v)
		if err != nil {
			return nil, err
		}
		switch {
		case why != "":
			ruling.Text = fmt.Sprintf("The GM ruled that %s can't do this: %s. %s", spell.Label, what, sentence(capitalized(why)))
		case choice == srd521.TrueCreature:
			ruling.Text = "You chose for " + spell.Label + ": " + what + "."
		default:
			ruling.Text = "The GM ruled that " + spell.Label + " can do this: " + what + "."
		}
		return ruling, nil
	}
	form.Needed = now == nil || !now.Possible
	return form
}

// becomeCreature asks which creature the target becomes.
func becomeCreature(form *SceneForm, now *storyRuling, able []CohortTarget) func(SceneAnswers) (*shapeRuling, string, string, error) {
	most := "0"
	for _, t := range able {
		most = srd521.HigherLimit(most, t.Shape.Limit)
	}
	form.Help = "A creature you can see within 30 feet becomes another one, of a Challenge Rating no higher than its own or its level. You choose the target when you cast the spell."
	form.StatBlocks = srd521.TrueShapeNames(most)
	what := SceneField{ID: "what", Player: true, Label: "The creature it becomes", Kind: SceneText, Max: shapeNameMax, StatBlock: true}
	if now != nil {
		what.Value = []string{shapeName(now.Shape.Ones[0].Form)}
	}
	form.Fields = []SceneField{what}
	read := func(v SceneAnswers) (*shapeRuling, string, string, error) {
		f, err := srd521.ShapeNamed(srd521.TruePolymorphSpell, v.one("what"), 0)
		if err != nil {
			return nil, "", "", err
		}
		return &shapeRuling{Ones: []shapeWish{{Form: f.Slug}}}, f.WithArticle(), "", nil
	}
	form.own = func(v SceneAnswers) error {
		_, _, _, err := read(v)
		return err
	}
	return read
}

// animateThing asks which object comes to life as which creature, and what the object is.
func (b *sceneBuilder) animateThing(form *SceneForm, spell srd521.StorySpell, now *storyRuling) func(SceneAnswers) (*shapeRuling, string, string, error) {
	pose := ScenePose(b.pc.CurrentLocationID, b.enc)
	form.Help = "A nonmagical object that you can see within 30 feet, and that nobody wears or carries, becomes a creature no larger than itself, of Challenge Rating 9 or lower."
	form.StatBlocks = srd521.TrueShapeNames(srd521.TrueAnimateCR)
	thing := SceneField{ID: "thing", Player: true, Label: "The object", Kind: SceneText, Max: objectNameMax}
	what := SceneField{ID: "what", Player: true, Label: "The creature it becomes", Kind: SceneText, Max: shapeNameMax, StatBlock: true}
	is := SceneField{ID: "is", about: "thing", Label: "What the object is", Kind: SceneOne}
	for _, size := range thingSizes {
		is.Options = append(is.Options, SceneOption{ID: size, Label: capitalized(size) + ", nonmagical, not worn or carried"})
	}
	for _, bar := range thingBars {
		is.Options = append(is.Options, SceneOption{ID: bar.ID, Label: bar.Label})
	}
	feet := SceneField{ID: "feet", about: "thing", Label: "How many feet the object is from you", Kind: SceneNumber, Max: spell.RangeFeet, Optional: true}
	if now != nil {
		thing.Value, what.Value, is.Value = []string{now.Shape.Thing.Name}, []string{shapeName(now.Shape.Ones[0].Form)}, []string{now.Shape.Thing.Size}
		if slices.Contains(thingSizes, now.Shape.Thing.Size) {
			feet.Value = []string{fmt.Sprint(now.Shape.Thing.Feet)}
		}
	}
	form.Fields = []SceneField{thing, what, is, feet}
	named := func(v SceneAnswers, size string) (srd521.CreatureForm, error) {
		f, err := srd521.ShapeNamed(srd521.TruePolymorphSpell, v.one("what"), 0)
		if err == nil {
			_, err = srd521.TrueAnimateSize(f, size)
		}
		return f, err
	}
	form.own = func(v SceneAnswers) error {
		// The storyteller has still to say how large the object is.
		_, err := named(v, thingSizes[len(thingSizes)-1])
		return err
	}
	return func(v SceneAnswers) (*shapeRuling, string, string, error) {
		if err := form.own(v); err != nil {
			return nil, "", "", err
		}
		f, err := srd521.ShapeNamed(srd521.TruePolymorphSpell, v.one("what"), 0)
		if err != nil {
			return nil, "", "", err
		}
		t := shapeThing{Name: bareObjectName(v.one("thing")), Size: v.one("is"), Pose: pose}
		what := "the " + t.Name + " becomes " + f.WithArticle()
		r := &shapeRuling{Ones: []shapeWish{{Form: f.Slug}}, Thing: &t}
		if i := slices.IndexFunc(thingBars, func(k struct{ ID, Label, Bars string }) bool { return k.ID == t.Size }); i >= 0 {
			return r, what, thingBars[i].Bars, nil
		}
		if v.one("feet") == "" {
			return nil, "", "", fmt.Errorf("Say how many feet the %s is from the caster.", t.Name)
		}
		t.Feet = v.number("feet")
		if _, err := named(v, t.Size); err != nil {
			return r, what, err.Error(), nil
		}
		return r, what, "", nil
	}
}

// becomeThing asks which object the target becomes, and which AC and Hit Points it has.
func becomeThing(form *SceneForm, now *storyRuling, able []CohortTarget) func(SceneAnswers) (*shapeRuling, string, string, error) {
	most := 0
	for _, t := range able {
		most = max(most, srd521.SizeRank(t.Shape.size()))
	}
	form.Help = "A creature you can see within 30 feet becomes a nonmagical object no larger than itself, with everything it wears and carries. You choose the target when you cast the spell. Typical objects: " + srd521.ObjectStatistics
	thing := SceneField{ID: "thing", Player: true, Label: "The object it becomes", Kind: SceneText, Max: objectNameMax}
	size := SceneField{ID: "size", Player: true, Label: "How large the object is", Kind: SceneOne}
	for _, s := range thingSizes[:most+1] {
		size.Options = append(size.Options, SceneOption{ID: s, Label: capitalized(s)})
	}
	possible := SceneField{ID: "possible", about: "thing", Label: "Is that a nonmagical object of that size?", Kind: SceneOne, Options: []SceneOption{{ID: yes, Label: "Yes"}, {ID: no, Label: "No"}}}
	why := SceneField{ID: "why", about: "thing", When: &SceneWhen{Field: "possible", Option: no}, Label: "What stands in the way", Kind: SceneText, Max: storyTextMax}
	ac := SceneField{ID: "ac", about: "thing", When: &SceneWhen{Field: "possible", Option: yes}, Label: "The object's Armor Class", Kind: SceneNumber, Min: 1, Max: 30}
	hp := SceneField{ID: "hp", about: "thing", When: &SceneWhen{Field: "possible", Option: yes}, Label: "The object's Hit Points", Kind: SceneNumber, Min: 1, Max: 999}
	if now != nil {
		t := now.Shape.Thing
		thing.Value, size.Value, possible.Value = []string{t.Name}, []string{t.Size}, []string{no}
		if now.Possible {
			possible.Value, ac.Value, hp.Value = []string{yes}, []string{fmt.Sprint(t.AC)}, []string{fmt.Sprint(t.HP)}
		} else {
			why.Value = []string{now.Why}
		}
	}
	form.Fields = []SceneField{thing, size, possible, why, ac, hp}
	return func(v SceneAnswers) (*shapeRuling, string, string, error) {
		t := &shapeThing{Name: bareObjectName(v.one("thing")), Size: v.one("size"), AC: v.number("ac"), HP: v.number("hp")}
		object := t.shaped()
		return &shapeRuling{Ones: []shapeWish{{}}, Thing: t}, fmt.Sprintf("%s (%s)", object.Is(), object.Facts()), v.one("why"), nil
	}
}

// prepareTruePolymorph prepares a casting of True Polymorph. It returns why that can't be
// done, or "".
func prepareTruePolymorph(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, self CohortTarget, now int, lock bool) (string, error) {
	story, ask := plan.Story, "Say which creature the target becomes."
	var able []CohortTarget
	plan.MaxTargets, plan.Targets = 1, nil
	conditions, err := casterConditions(ctx, database, campaign, pc)
	if err != nil {
		return "", err
	}
	if conditions.Has(srd521.ConditionBlinded) {
		return "True Polymorph needs a creature or an object that you can see.", nil
	}
	switch plan.Choice {
	case srd521.TrueAnimate:
		ask = "Name the object and the creature it becomes, and ask the storyteller what the object is."
	case srd521.TrueObject:
		ask = "Say which object the target becomes, and ask the storyteller which Armor Class and Hit Points it has."
	}
	if plan.Choice != srd521.TrueAnimate {
		if able, plan.Form, err = trueTargets(ctx, database, campaign, pc, self, plan.Choice, now, lock); err != nil {
			return "", err
		}
		if plan.Choice == srd521.TrueObject {
			plan.Form = append(plan.Form, "Edda can't play a character as an object, so it offers only the other creatures.")
		}
		if len(able) == 0 {
			return strings.Join(append(plan.Form, "No creature that you can see within 30 feet can be turned."), " "), nil
		}
	}
	enc, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return "", err
	}
	r := story.Ruling
	if r == nil || !r.thingStands(pc.CurrentLocationID, enc) {
		story.Ruling = nil
		return ask, nil
	}
	if !r.Possible {
		return "The storyteller says that can't be done: " + sentence(capitalized(r.Why)), nil
	}
	story.Shapes = &ShapePlan{Ones: []ShapeGift{{Form: r.Shape.Ones[0].Form}}, Thing: r.Shape.Thing}
	var form srd521.CreatureForm
	if plan.Choice != srd521.TrueObject {
		if form, err = srd521.ShapeFormRecord(r.Shape.Ones[0].Form); err != nil || srd521.ShapeReason(srd521.TruePolymorphSpell, form, 0) != "" {
			// The records have changed since.
			story.Ruling, story.Shapes = nil, nil
			return ask, nil
		}
	}
	refused := plan.Form
	switch thing := r.Shape.Thing; plan.Choice {
	case srd521.TrueAnimate:
		plan.Targets = []CohortTarget{{ID: pc.ID, Kind: "objects", Name: "the " + thing.Name, Distance: thing.Feet}}
		plan.Form = form.Describe()
		return "", nil
	case srd521.TrueObject:
		for _, t := range able {
			if srd521.SizeRank(t.Shape.size()) < srd521.SizeRank(thing.Size) {
				refused = append(refused, fmt.Sprintf("%s is smaller than the %s.", t.Name, thing.Name))
				continue
			}
			plan.Targets = append(plan.Targets, t)
		}
		plan.Form = refused
	default:
		for _, t := range able {
			if reason := srd521.TrueShapeReason(form, t.Name, t.Shape.Limit); reason != "" {
				refused = append(refused, reason)
				continue
			}
			plan.Targets = append(plan.Targets, t)
		}
		plan.Form = append(form.Describe(), refused...)
	}
	if len(plan.Targets) == 0 {
		return strings.Join(refused, " "), nil
	}
	return "", nil
}
