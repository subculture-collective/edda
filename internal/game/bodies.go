package game

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

const (
	// SceneBodies is whose remains the caster can touch.
	SceneBodies = "bodies"

	remainsKey = "srd521_remains"

	// ClearedRemains removes from a revived creature what rulings said about
	// its remains.
	ClearedRemains = `-'` + remainsKey + `'-'` + srd521.AnimateRemainsKey + `'-'` + spellTargetKey + `'` + ClearedBody

	// ClearedBody removes what rulings said about the body it returns in.
	ClearedBody = `-'` + lostBodyKey + `'-'` + srd521.NewBodyKey + `'`
)

// bodyQuestions is what a spell on remains needs to know about them besides that
// the caster can touch them.
type bodyQuestions struct {
	asked bool
	// kind is what the creature was, bones whether only bones are left, spirit
	// whether its spirit returns willingly and parts whether its body is whole.
	kind, bones, spirit, parts bool
	// death leaves out a creature whose death Edda has no record of.
	death bool
	// body asks what the creature's new body will be, and lost which of the dead
	// elsewhere have no body any more.
	body, lost bool
}

func bodyQuestionsFor(spell string) bodyQuestions {
	switch spell {
	case "":
		return bodyQuestions{asked: true, kind: true, bones: true, spirit: true, parts: true}
	case srd521.GentleReposeSpell:
		return bodyQuestions{asked: true}
	case srd521.RevivifySpell:
		return bodyQuestions{asked: true, death: true}
	case srd521.AnimateDeadSpell, srd521.CreateUndeadSpell:
		return bodyQuestions{asked: true, kind: true, bones: true}
	case srd521.SpeakDeadSpell:
		return bodyQuestions{asked: true, kind: true, bones: true, death: true}
	case srd521.RaiseDeadSpell:
		return bodyQuestions{asked: true, kind: true, spirit: true, parts: true, death: true}
	case srd521.ResurrectionSpell:
		return bodyQuestions{asked: true, kind: true, spirit: true, death: true}
	case srd521.TrueResurrectionSpell:
		return bodyQuestions{asked: true, kind: true, spirit: true, death: true, lost: true}
	case srd521.ReincarnateSpell:
		return bodyQuestions{asked: true, kind: true, spirit: true, death: true, body: true}
	}
	return bodyQuestions{}
}

// body is what the rulings kept on a dead creature say now.
type body struct {
	Remains  json.RawMessage        `json:"srd521_remains"`
	Animate  *srd521.AnimateRemains `json:"srd521_animate_remains"`
	Returned *srd521.Resurrection   `json:"srd521_resurrection"`
}

// bodies asks whose remains the caster can touch, and what a spell needs to know
// about them. It is nil where no creature the caster knows lies dead.
func (b *sceneBuilder) bodies(ask bodyQuestions) (*SceneForm, error) {
	dead, err := b.partyHere(false)
	if err != nil {
		return nil, err
	}
	creatures, err := b.knownHere(false)
	if err != nil {
		return nil, err
	}
	dead = append(dead, creatures...)
	touch := SceneField{ID: "touch", Label: "Remains close enough to touch (within 5 feet)", Kind: SceneMany}
	bones := SceneField{ID: "bones", Within: touch.ID, Label: "Only bones are left", Kind: SceneMany}
	spirit := SceneField{ID: "spirit", Within: touch.ID, Label: "Its spirit is free and willing to return", Kind: SceneMany}
	broken := SceneField{ID: "broken", Within: touch.ID, Label: "The body lacks a part it needs to live, such as its head", Kind: SceneMany}
	known, was := dead[:0], map[uuid.UUID]body{}
	for _, c := range dead {
		o := c.option()
		if age, ok := srd521.DeadSeconds(c.Raw, b.now); ok {
			o.Detail = "died " + ago(age)
		} else if ask.death {
			continue
		}
		// A creature that turned to dust left nothing to animate or question.
		if ask.bones && !ask.spirit && srd521.LeftNoBody(c.Raw) {
			continue
		}
		var now body
		if json.Unmarshal(c.Raw, &now) != nil {
			continue
		}
		known, was[c.ID] = append(known, c), now
		for _, f := range []*SceneField{&touch, &bones, &spirit, &broken} {
			if f == &bones && c.party {
				continue
			}
			f.Options = append(f.Options, SceneOption{ID: o.ID, Label: o.Label})
		}
		touch.Options[len(touch.Options)-1].Detail = o.Detail
		_, near := recipientSpace(now.Remains, remainsProfile, b.pc.ID, b.pc.CurrentLocationID, touchFeet)
		if c.party {
			feet, ok := b.partySpace(c)
			near = ok && feet <= touchFeet
		}
		if near {
			touch.Value = append(touch.Value, o.ID)
		}
		if now.Animate != nil && now.Animate.Remains == "bones" {
			bones.Value = append(bones.Value, o.ID)
		}
		if r := now.Returned; r != nil && r.SpiritWilling != nil && *r.SpiritWilling {
			spirit.Value = append(spirit.Value, o.ID)
		}
		if r := now.Returned; r != nil && r.VitalParts != nil && !*r.VitalParts {
			broken.Value = append(broken.Value, o.ID)
		}
	}
	var elsewhere []sceneCreature
	if ask.lost {
		if elsewhere, err = b.deadElsewhere(); err != nil {
			return nil, err
		}
		elsewhere = slices.DeleteFunc(elsewhere, func(c sceneCreature) bool {
			_, ok := srd521.DeadSeconds(c.Raw, b.now)
			return !ok
		})
	}
	if len(known)+len(elsewhere) == 0 {
		return nil, nil
	}
	lost := lostBodies(elsewhere, b.pc.ID, b.pc.CurrentLocationID)
	species, picks := newBodyFields(known)
	unsaid := func(c sceneCreature) bool {
		return slices.Contains(touch.Value, c.ID.String()) && srd521.DecodeNewBody(c.Raw) == nil
	}
	form := &SceneForm{Needed: len(touch.Value)+len(lost.Value) == 0 || ask.body && slices.ContainsFunc(known, unsaid), Title: "Whose remains you can touch",
		Help:   "A spell on the dead needs remains you can touch. Edda keeps no map, so say whose lie beside you.",
		Fields: []SceneField{touch}}
	if ask.lost {
		form.Help += " True Resurrection also gives a new body to a creature whose own no longer exists, wherever it died, when you speak its name."
	}
	for f, asked := range map[*SceneField]bool{&bones: ask.bones, &spirit: ask.spirit, &broken: ask.parts} {
		if asked {
			form.Fields = append(form.Fields, *f)
		}
	}
	slices.SortStableFunc(form.Fields[1:], func(x, y SceneField) int { return strings.Compare(x.ID, y.ID) })
	if len(known) == 0 {
		form.Fields = nil
	}
	if len(elsewhere) > 0 {
		form.Fields = append(form.Fields, lost)
	}
	if ask.body {
		form.Help += " Say also which species the new body has. The choices of each species are the player's to make before the d10 falls."
		form.Fields = append(append(form.Fields, species), picks...)
	}
	if ask.kind {
		if err := asksBlocks(form, touch.ID, known); err != nil {
			return nil, err
		}
	}
	if len(elsewhere) > 0 {
		named := form.StatBlocks
		if err := asksBlocks(form, lost.ID, elsewhere); err != nil {
			return nil, err
		}
		form.StatBlocks = named
	}
	form.answer = func(v SceneAnswers) (*SceneRuling, error) {
		out, names := &SceneRuling{}, []string{}
		near := v.ids(touch.ID)
		for _, c := range known {
			if !slices.Contains(near, c.ID) {
				if slices.ContainsFunc([]string{bones.ID, spirit.ID, broken.ID}, func(id string) bool { return slices.Contains(v.ids(id), c.ID) }) {
					return nil, errors.New("Choose remains among those you can touch before you say more about them.")
				}
				if c.party && slices.Contains(touch.Value, c.ID.String()) {
					out.Creatures = append(out.Creatures, SceneCreatureFacts{ID: c.ID, Party: true, Facts: map[string]any{spellTargetKey: nil}})
				} else if len(was[c.ID].Remains) > 0 {
					out.Creatures = append(out.Creatures, SceneCreatureFacts{ID: c.ID, Facts: map[string]any{remainsKey: nil}})
				}
				continue
			}
			facts, kind, err := b.bodyFacts(v, c, was[c.ID], ask)
			if err != nil {
				return nil, err
			}
			if ask.body {
				facts[srd521.NewBodyKey] = newBody(v, c, kind)
			}
			out.Creatures, names = append(out.Creatures, SceneCreatureFacts{ID: c.ID, Party: c.party, Facts: facts}), append(names, c.Name)
		}
		out.Text = "The GM ruled that no remains here are close enough to touch."
		if len(names) > 0 {
			out.Text = "The GM ruled that these remains are close enough to touch: " + strings.Join(names, ", ") + "."
		}
		gone := []string{}
		for _, c := range elsewhere {
			if !slices.Contains(v.ids(lost.ID), c.ID) {
				if hasLostBody(c.Raw, b.pc.ID, b.pc.CurrentLocationID) {
					out.Creatures = append(out.Creatures, SceneCreatureFacts{ID: c.ID, Party: c.party, Facts: map[string]any{lostBodyKey: nil}})
				}
				continue
			}
			facts, err := b.lostBodyFacts(v, c)
			if err != nil {
				return nil, err
			}
			out.Creatures, gone = append(out.Creatures, SceneCreatureFacts{ID: c.ID, Party: c.party, Facts: facts}), append(gone, c.Name)
		}
		if len(gone) > 0 {
			out.Text += " Nothing is left of the body of " + joinNames(gone) + "."
		}
		return out, nil
	}
	return form, nil
}

// bodyFacts are the facts an answered form keeps on one dead creature. What the
// form didn't ask stays as it was. kind is what the creature was.
func (b *sceneBuilder) bodyFacts(v SceneAnswers, c sceneCreature, was body, ask bodyQuestions) (facts map[string]any, kind string, err error) {
	facts, kind, size := map[string]any{}, "humanoid", ""
	chosen := func(field string) bool { return slices.Contains(v.ids(field), c.ID) }
	if c.party {
		facts[spellTargetKey] = b.partyRuling(touchFeet)
	} else {
		facts[remainsKey] = b.besides(remainsProfile)
		if !ask.kind {
			return facts, kind, nil
		}
		block, err := b.statistics(v, c, facts)
		if err != nil {
			return nil, "", err
		}
		kind, size = srd521.CreatureTypeOf(block.Type), commonSize(block.Sizes)
	}
	if ask.bones && !c.party {
		left := "corpse"
		if chosen("bones") {
			left = "bones"
		}
		facts[srd521.AnimateRemainsKey] = srd521.AnimateRemains{Profile: srd521.AnimateRemainsProfile, Remains: left, Type: kind, Size: size}
	}
	if ask.spirit {
		undead, willing, whole := kind == "undead", chosen("spirit"), true
		if ask.parts {
			whole = !chosen("broken")
		} else if was.Returned != nil && was.Returned.VitalParts != nil {
			whole = *was.Returned.VitalParts
		}
		facts[srd521.ResurrectionKey] = srd521.NewResurrection(undead, willing, whole)
	}
	return facts, kind, nil
}

// besides is a fact that puts something within the caster's touch.
func (b *sceneBuilder) besides(profile string) map[string]any {
	return b.fact(profile, map[string]any{"actor_ids": []uuid.UUID{b.pc.ID}, "hidden": false, "distance_feet": touchFeet, "line_of_sight": true, "cover": "none"})
}

// statistics reads what the answered form says a dead creature was, and keeps its Hit
// Points among its facts.
func (b *sceneBuilder) statistics(v SceneAnswers, c sceneCreature, facts map[string]any) (*srd521.Monster, error) {
	_, block, err := statBlockNamed(v.one(blockField(c.ID)))
	if err != nil {
		return nil, err
	}
	target := b.besides(spellTargetProfile)
	target["willing"], target["max_hp"], target["dexterity_save_modifier"] = false, block.monster.HP.Average, block.monster.Abilities["dex"].Save
	facts[spellTargetKey] = target
	return &block.monster, nil
}

// lostBodyFacts are the facts on a dead creature elsewhere of whose body nothing is left.
func (b *sceneBuilder) lostBodyFacts(v SceneAnswers, c sceneCreature) (map[string]any, error) {
	facts, undead := map[string]any{lostBodyKey: b.besides(remainsProfile)}, false
	if !c.party {
		block, err := b.statistics(v, c, facts)
		if err != nil {
			return nil, err
		}
		undead = srd521.CreatureTypeOf(block.Type) == "undead"
	}
	facts[srd521.ResurrectionKey] = srd521.NewResurrection(undead, true, false)
	return facts, nil
}

// commonSize is Medium for a stat block that may be, and otherwise its first size.
func commonSize(sizes []string) string {
	if slices.Contains(sizes, "medium") || len(sizes) == 0 {
		return "medium"
	}
	return sizes[0]
}

// ago is an age in the largest whole unit that fits.
func ago(seconds int) string {
	for _, u := range []struct {
		name string
		size int
	}{{"day", 86400}, {"hour", 3600}, {"minute", 60}} {
		if n := seconds / u.size; n == 1 {
			return "1 " + u.name + " ago"
		} else if n > 1 {
			return fmt.Sprintf("%d %ss ago", n, u.name)
		}
	}
	return "less than a minute ago"
}

// deadAnswers asks what a corpse the caster can question knows. While no corpse
// here can be questioned it asks whose remains lie here first.
func (b *sceneBuilder) deadAnswers() (*SceneForm, error) {
	corpses, err := SpeakDeadTargets(b.ctx, b.db, b.campaign, b.pc, b.now, srd521.SpeakDeadRangeFeet, b.lock)
	if err != nil {
		return nil, err
	}
	if len(corpses) == 0 {
		return b.bodies(bodyQuestionsFor(srd521.SpeakDeadSpell))
	}
	rulings := ReadDeadRulings(b.pc.Stats)
	corpse := SceneField{ID: "corpse", Player: true, Label: "The corpse", Kind: SceneOne}
	var now srd521.DeadRuling
	deaths := map[uuid.UUID]srd521.DeathRecord{}
	for _, t := range corpses {
		deaths[t.ID], _ = srd521.SpeakDeadDeath(t.Raw, b.now)
		corpse.Options = append(corpse.Options, SceneOption{ID: t.ID.String(), Label: t.Name})
		if i := slices.IndexFunc(rulings, func(r srd521.DeadRuling) bool { return r.CorpseID == t.ID && r.DiedAt == deaths[t.ID].DiedAt }); i >= 0 && now.CorpseID == uuid.Nil {
			now = rulings[i]
			corpse.Value = []string{t.ID.String()}
		}
	}
	mouth := SceneField{ID: "mouth", Label: "It still has a mouth", Kind: SceneOne, Options: yesNo()}
	language := SceneField{ID: "language", Player: true, Label: "The language it knew that the questions are asked in", Kind: SceneText, Max: 40, Value: []string{"Common"}}
	if now.Mouth != nil {
		mouth.Value = []string{yesOr(*now.Mouth)}
	}
	if len(now.Languages) > 0 {
		language.Value = []string{now.Languages[0]}
	}
	form := &SceneForm{Needed: now.CorpseID == uuid.Nil, Title: "What the dead answer",
		Help:   "Speak with Dead asks a corpse up to five questions. It knows only what it knew in life, and it may lie to someone it took for an enemy. Write each question and a brief answer of at most 35 words. Leave the answer blank when it doesn't know.",
		Fields: []SceneField{corpse, mouth, language}}
	question := func(i int) string { return fmt.Sprintf("question_%d", i+1) }
	answer := func(i int) string { return fmt.Sprintf("answer_%d", i+1) }
	for i := range srd521.ContactMaxQuestions {
		q := SceneField{ID: question(i), Player: true, Label: fmt.Sprintf("Question %d", i+1), Kind: SceneText, Max: srd521.DivinationAnswerMax, Optional: i > 0}
		a := SceneField{ID: answer(i), about: question(i), Label: fmt.Sprintf("Answer %d", i+1), Kind: SceneText, Max: srd521.DivinationAnswerMax, Optional: true}
		if i < len(now.Questions) {
			q.Value = []string{now.Questions[i].Question}
			if now.Questions[i].Answer != "" {
				a.Value = []string{now.Questions[i].Answer}
			}
		}
		form.Fields = append(form.Fields, q, a)
	}
	form.answer = func(v SceneAnswers) (*SceneRuling, error) {
		id := v.ids(corpse.ID)[0]
		t := corpses[slices.IndexFunc(corpses, func(t CohortTarget) bool { return t.ID == id })]
		has, undead := v.one(mouth.ID) == yes, t.Kind == "remains" && remainsType(t.Raw) == "undead"
		r := srd521.DeadRuling{CorpseID: id, DiedAt: deaths[id].DiedAt, Mouth: &has, UndeadAtDeath: &undead, Languages: []string{v.one(language.ID)}, Questions: []srd521.DeadQuestion{}}
		for i := range srd521.ContactMaxQuestions {
			q := srd521.DeadQuestion{ID: uuid.New(), Language: v.one(language.ID), Question: v.one(question(i)), Knowledge: "life", Answer: v.one(answer(i)), Understood: true}
			if q.Question == "" {
				if q.Answer != "" {
					return nil, fmt.Errorf("Answer %d has no question.", i+1)
				}
				continue
			}
			if q.Answer == "" {
				q.Knowledge = "unknown"
			}
			if n := len(r.Questions); now.CorpseID == id && n < len(now.Questions) {
				// A session that is running asks by these IDs.
				q.ID = now.Questions[n].ID
			}
			r.Questions = append(r.Questions, q)
		}
		if r.Validate() != nil {
			return nil, errors.New("Keep each question within 200 characters and each answer within 35 words.")
		}
		kept := slices.DeleteFunc(slices.Clone(rulings), func(old srd521.DeadRuling) bool { return old.CorpseID == id })
		if len(kept) >= deadRulingLimit {
			kept = kept[1:]
		}
		return &SceneRuling{Facts: map[string]any{srd521.SpeakDeadRulingsKey: append(kept, r)}, Text: "The GM decided what a corpse answers."}, nil
	}
	return form, nil
}

// remainsType is the creature type the rulings give a corpse, or "".
func remainsType(properties []byte) string {
	var stored map[string]json.RawMessage
	if json.Unmarshal(properties, &stored) != nil {
		return ""
	}
	kind, err := srd521.DecodeAnimateRemains(stored[srd521.AnimateRemainsKey])
	if err != nil {
		return ""
	}
	return kind.Type
}
