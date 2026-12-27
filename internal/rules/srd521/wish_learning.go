package srd521

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Sudden Learning (SRD 5.2.1 PDF p. 175; adapted, see Attribution): a Wish replaces one of
// its caster's feats with another one that the caster is eligible for. The new feat is
// saved with the grant of the old one and the level of the caster (SelectedFeat.Wished),
// so what the grant itself asks of a feat no longer holds for it. A feat that another feat
// or an Expertise needs can't go.
//
// The Origin feat of a lesson that a Warlock learned stays, because the invocation names it.
const (
	WishLearning = "learning"

	// The grants of the feats that a class record doesn't save with a grant of its own: the
	// Human's Versatile, the Fighting Style feature, and the Champion's additional style.
	versatileGrant       = "versatile"
	fightingStyleGrant   = "fighting-style"
	additionalStyleGrant = "additional-fighting-style"
)

// FeatSwap is what a Wish for Sudden Learning names: the grant of the feat that goes, and
// the feat that comes.
type FeatSwap struct {
	Old string       `json:"old"`
	New SelectedFeat `json:"new"`
}

// Is reports the same swap.
func (s FeatSwap) Is(other FeatSwap) bool {
	a, errA := json.Marshal(s)
	b, errB := json.Marshal(other)
	return errA == nil && errB == nil && string(a) == string(b)
}

// HeldFeat is a feat of a character, with why it has to stay, or "".
type HeldFeat struct {
	SelectedFeat
	// Label names the feat with its choices, and From says where it comes from.
	Label, From string
	Stays       string
}

// LearnedFeat is a character after Sudden Learning.
type LearnedFeat struct {
	Stats     []byte
	HP, MaxHP int
	// Text says what goes and what comes.
	Text string
}

// title names a feat with its choices.
func (t SelectedFeat) title() string {
	f, _ := featByID(t.Feat)
	switch {
	case len(t.Increases) > 0:
		return f.name + ": " + increaseLabel(FormatIncreases(t.Increases))
	case savedDetail(t) != "":
		return f.name + ": " + savedDetail(t)
	}
	return f.name
}

// heldStyles are the Fighting Style feats that the class's own feature gives now, without
// those a Wish replaced.
func heldStyles(b *Build, level int) []SelectedFeat {
	if b.Multi() {
		var out []SelectedFeat
		for _, s := range b.Classes {
			part, classLevel := b.Part(s.Class, level)
			out = append(out, heldStyles(part, classLevel)...)
		}
		return out
	}
	var styles []string
	switch {
	case b.Features == nil:
	case b.Class == "fighter":
		styles = FighterStyles(b.Features.FighterChoices, level, b.subclassOf("fighter"))
	case b.Class == "paladin":
		styles = []string{b.Features.PaladinStyle}
	case b.Class == "ranger" && b.Casting != nil && b.Casting.SpellCohort != nil:
		styles = []string{b.Casting.SpellCohort.FightingStyle}
	}
	var out []SelectedFeat
	for i, id := range styles {
		grant := fightingStyleGrant
		if i > 0 {
			grant = additionalStyleGrant
		}
		if _, ok := fighterStyle(id); ok && !wishedAway(b, grant) {
			out = append(out, SelectedFeat{Grant: grant, Feat: id})
		}
	}
	return out
}

// hasStyle reports a Fighting Style feat of a class record, from the class's feature or
// from a Wish.
func hasStyle(b *Build, level int, id string) bool {
	return slices.ContainsFunc(slices.Concat(heldStyles(b, level), savedFeats(b)), func(t SelectedFeat) bool { return t.Feat == id })
}

// wishedAway reports a grant whose feat a Wish replaced.
func wishedAway(b *Build, grant string) bool {
	return slices.ContainsFunc(savedFeats(b), func(t SelectedFeat) bool { return t.Wished > 0 && t.Grant == grant })
}

// wishedStyleReason says why a Fighter who gains a level can't choose these styles because
// of a Wish, or "".
func wishedStyleReason(b *Build, c *FighterChoices) string {
	if c.Replacement != "" && wishedAway(b, fightingStyleGrant) {
		return "A Wish replaced your Fighting Style feat, so there is none to change. Keep it as it is."
	}
	for _, id := range []string{c.Replacement, c.AdditionalStyle} {
		if f, ok := fighterStyle(id); ok && slices.ContainsFunc(savedFeats(b), func(t SelectedFeat) bool { return t.Feat == id }) {
			return "You already have " + f.name + ", which can be taken only once."
		}
	}
	return ""
}

// wishedGrants are the grants of the feats a Wish gave in place of one that no background
// or class level grants.
func wishedGrants(b *Build) []FeatGrant {
	var out []FeatGrant
	for _, t := range savedFeats(b) {
		if t.Wished > 0 {
			if grant, ok := extraGrant(b.Class, t.Grant); ok {
				out = append(out, grant)
			}
		}
	}
	return out
}

func extraGrant(class, id string) (FeatGrant, bool) {
	switch label := featClasses(class).label; id {
	case versatileGrant:
		return FeatGrant{ID: id, Label: "Human Versatile Origin feat", SourceID: subclassCatalogue + "species/human/versatile"}, true
	case fightingStyleGrant:
		return FeatGrant{ID: id, Label: label + " Fighting Style", SourceID: subclassCatalogue + "feature/" + class + "/fighting-style"}, true
	case additionalStyleGrant:
		return FeatGrant{ID: id, Label: "Champion Additional Fighting Style", SourceID: subclassCatalogue + "feature/" + class + "/fighting-style"}, true
	}
	return FeatGrant{}, false
}

// versatileFeat is the Skilled feat of a Human's Versatile trait, which the build saves
// only as skills.
func versatileFeat(stats []byte, b *Build) (SelectedFeat, bool) {
	r := recordSpecies(stats)
	if r == nil || r.ID != speciesHuman || wishedAway(b, versatileGrant) {
		return SelectedFeat{}, false
	}
	skills, known := speciesSkills(stats, b.Class, *r)
	if !known || len(skills) < 2 {
		return SelectedFeat{}, false
	}
	return SelectedFeat{Grant: versatileGrant, Feat: skilledFeat, Proficiencies: skills[1:]}, true
}

// learner is a character whose feats a Wish can replace.
type learner struct {
	stats      []byte
	build      *Build
	level      int
	background string
}

func newLearner(stats []byte, level int) (*learner, error) {
	b := readBuild(stats)
	if classFeats(b) == nil {
		return nil, errors.New("Edda has no record of this character's feats.")
	}
	return &learner{stats: stats, build: b, level: level, background: recordBackground(stats, b.Class)}, nil
}

// grant is the grant of a feat the character holds.
func (l *learner) grant(id string) FeatGrant {
	grants := classRecordGrants(l.build, l.level, l.background)
	if i := slices.IndexFunc(grants, func(g FeatGrant) bool { return g.ID == id }); i >= 0 {
		return grants[i]
	}
	grant, _ := extraGrant(l.build.Class, id)
	return grant
}

// held are the feats that a Wish can reach, in the order they were gained.
func (l *learner) held() ([]SelectedFeat, error) {
	state, err := classFeatState(l.build, l.level, classRecordGrants(l.build, l.level, l.background))
	if err != nil {
		return nil, err
	}
	out := slices.DeleteFunc(state.taken, func(t SelectedFeat) bool { return t.Grant == "" })
	if versatile, ok := versatileFeat(l.stats, l.build); ok {
		out = append([]SelectedFeat{versatile}, out...)
	}
	return out, nil
}

// without is the build without one of its feats and all that it gave, and what the next
// feat is judged by. It fails when something else needs the feat.
func (l *learner) without(old SelectedFeat) (*Build, featState, error) {
	f, _ := featByID(old.Feat)
	if old.Grant == lessonsGrant {
		return nil, featState{}, errors.New("Lessons of the First Ones gives this feat. Replace the invocation instead.")
	}
	for _, p := range old.Proficiencies {
		if slices.Contains(l.build.Expertise, p) {
			return nil, featState{}, fmt.Errorf("Your Expertise in %s needs %s.", proficiencyName(p), f.name)
		}
	}
	b := *l.build
	if b.Features != nil {
		features := *b.Features
		b.Features = &features
	}
	if b.Monk != nil {
		monk := *b.Monk
		b.Monk = &monk
	}
	record := classFeats(&b)
	saved := slices.ContainsFunc(record.Feats, func(t SelectedFeat) bool { return t.Grant == old.Grant })
	record.Feats = slices.DeleteFunc(slices.Clone(record.Feats), func(t SelectedFeat) bool { return t.Grant == old.Grant })
	if old.Feat == FeatBoonOfFate {
		record.FateSpent = false
	}
	b.Abilities = maps.Clone(b.Abilities)
	for ability, n := range old.Increases {
		b.Abilities[ability] -= n
	}
	if saved || old.Grant == versatileGrant {
		b.Skills = slices.DeleteFunc(slices.Clone(b.Skills), func(skill string) bool { return slices.Contains(old.Proficiencies, skill) })
	}
	state, err := classFeatState(&b, l.level, classRecordGrants(&b, l.level, l.background))
	if err != nil {
		if cause := errors.Unwrap(err); cause != nil {
			err = cause
		}
		return nil, featState{}, fmt.Errorf("Another feat needs %s: %s", f.name, err)
	}
	state.taken = slices.DeleteFunc(state.taken, func(t SelectedFeat) bool { return t.Grant == old.Grant })
	return &b, state, nil
}

// HeldFeats are the feats of a character that a Wish can reach.
func HeldFeats(stats []byte, level int) ([]HeldFeat, error) {
	l, err := newLearner(stats, level)
	if err != nil {
		return nil, err
	}
	held, err := l.held()
	if err != nil {
		return nil, err
	}
	var out []HeldFeat
	for _, t := range held {
		h := HeldFeat{SelectedFeat: t, Label: t.title(), From: l.grant(t.Grant).Label}
		if _, _, err := l.without(t); err != nil {
			h.Stays = err.Error()
		}
		out = append(out, h)
	}
	return out, nil
}

// LearnableFeat is a feat that a Wish can give, with what the player chooses for it.
type LearnableFeat struct {
	ID, Name string
	// Raises are the ability score increases it can give (ParseIncreases).
	Raises []CreationOption
	// Skills are the skills and tools of Skilled, and Lists the spells of Magic Initiate.
	Skills []CreationOption
	Lists  []InitiateOptions
}

// LearnableFeats are the feats that a Wish can give in place of at least one that the
// character has.
func LearnableFeats(stats []byte, level int) ([]LearnableFeat, error) {
	l, err := newLearner(stats, level)
	if err != nil {
		return nil, err
	}
	held, err := l.held()
	if err != nil {
		return nil, err
	}
	var out []LearnableFeat
	for _, f := range feats {
		learn := LearnableFeat{ID: f.id, Name: f.name}
		raises, open, lists := map[string]bool{}, map[string]bool{}, map[string]bool{}
		fits := false
		for _, old := range held {
			b, state, err := l.without(old)
			if err != nil || old.Feat == f.id || state.eligible(FeatGrant{wished: true}, f) != "" ||
				f.multi == magicInitiateFeat && state.magicInitiateLists() >= len(magicInitiateLists) {
				continue
			}
			for _, increase := range state.increaseOptions(f) {
				raises[increase], fits = true, true
			}
			switch f.multi {
			case skilledFeat:
				for _, id := range slices.Concat(humanSkillOrder, skilledTools) {
					open[id] = open[id] || !state.proficient[id]
				}
			case magicInitiateFeat:
				for _, list := range magicInitiateLists {
					lists[list] = lists[list] || initiateSelection(b, list) == nil
				}
			}
		}
		if !fits {
			continue
		}
		// With no score taken into account, the options come in their usual order.
		for _, increase := range (featState{}).increaseOptions(f) {
			if increase != "" && raises[increase] {
				learn.Raises = append(learn.Raises, CreationOption{ID: increase, Name: increaseLabel(increase)})
			}
		}
		for _, id := range slices.Concat(humanSkillOrder, skilledTools) {
			if open[id] {
				learn.Skills = append(learn.Skills, CreationOption{ID: id, Name: proficiencyName(id)})
			}
		}
		for _, list := range magicInitiateLists {
			if lists[list] {
				learn.Lists = append(learn.Lists, initiateOffer(l.build, level, list))
			}
		}
		out = append(out, learn)
	}
	return out, nil
}

// LearnFeat works out what Sudden Learning does to a character at campaign second now, or
// says why it can't. It writes nothing.
func LearnFeat(stats []byte, level, hp, maxHP, xp, now int, swap FeatSwap) (*LearnedFeat, error) {
	l, err := newLearner(stats, level)
	if err != nil {
		return nil, err
	}
	var whole map[string]json.RawMessage
	var saved map[string]json.RawMessage
	if err := errors.Join(json.Unmarshal(stats, &whole), json.Unmarshal(whole["srd521"], &saved)); err != nil {
		return nil, errors.New("Edda can't read this character.")
	}
	switch {
	case whole[AstralFormKey] != nil:
		return nil, errors.New("This is your astral form. That waits until you are back in your own body.")
	case l.build.host() != nil:
		return nil, errors.New("Your soul is in another body. That waits until you are back in your own.")
	case Shifted(l.build, now):
		return nil, errors.New("You are in another shape. That waits until you have your own again.")
	}
	held, err := l.held()
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(held, func(t SelectedFeat) bool { return t.Grant == swap.Old })
	if i < 0 {
		return nil, errors.New("You don't have the feat that goes any more.")
	}
	old, next := held[i], swap.New
	f, known := featByID(next.Feat)
	if !known || next.Feat == old.Feat {
		return nil, errors.New("Choose another feat than the one that goes.")
	}
	b, state, err := l.without(old)
	if err != nil {
		return nil, err
	}
	next.Grant, next.Wished = old.Grant, level
	if _, _, err := state.choose([]FeatGrant{l.grant(old.Grant)}, next); err != nil {
		return nil, playerSentence(err)
	}
	if next.Spells != nil {
		for _, id := range append(slices.Clone(next.Spells.Cantrips), next.Spells.Spell) {
			if reason := initiateUncastable(b, level, id); reason != "" {
				return nil, errors.New(reason)
			}
		}
	}
	before, err := Project(stats, level, hp, maxHP, xp)
	if err != nil {
		return nil, errors.New("Edda can't read this character.")
	}
	for ability, n := range next.Increases {
		if studied := before.studied[ability]; studied > 0 && state.scores[ability]+studied+n > f.cap {
			return nil, fmt.Errorf("The magic book you studied has your %s at %d already, and %s raises a score to %d at most.", abilityLabels[ability], state.scores[ability]+studied, f.name, f.cap)
		}
	}
	if err := SaveClassFeat(b, next); err != nil {
		return nil, playerSentence(err)
	}
	limitSpent(b, level)
	if was, is := l.build.Abilities["constitution"], b.Abilities["constitution"]; abilityModifier(was) != abilityModifier(is) {
		weakened, err := DecodeAbilityReductions(stats)
		if err != nil {
			return nil, err
		}
		if slices.ContainsFunc(weakened, func(r AbilityReduction) bool { return r.HPMaximum > 0 }) {
			return nil, errors.New("Something lowers your Constitution. Get it back first: your feats can't change it before that.")
		}
	}
	gave, err := featHitPoints(l.build, level, l.build.Abilities["constitution"])
	if err != nil {
		return nil, err
	}
	gives, err := featHitPoints(b, level, b.Abilities["constitution"])
	if err != nil {
		return nil, err
	}
	changes := map[string]any{"abilities": b.Abilities, "skills": b.Skills}
	if b.Monk != nil {
		changes["monk"] = b.Monk
	}
	if b.Features != nil {
		changes["features"] = b.Features
	}
	if b.Casting != nil {
		changes["casting"] = b.Casting
	}
	for key, value := range changes {
		if saved[key], err = json.Marshal(value); err != nil {
			return nil, err
		}
	}
	if whole["srd521"], err = json.Marshal(saved); err != nil {
		return nil, err
	}
	out := &LearnedFeat{MaxHP: max(1, maxHP+gives-gave)}
	out.HP = min(hp, out.MaxHP)
	if out.Stats, err = json.Marshal(whole); err != nil {
		return nil, err
	}
	// What a magic item adds to the maximum goes by the Constitution that is left.
	items, moved, err := SettleItemMaximum(out.Stats, level, out.HP, out.MaxHP, xp, now)
	if err != nil {
		return nil, fmt.Errorf("the character with its new feat: %w", err)
	}
	if moved != nil {
		if whole[ItemHitPointsKey], err = json.Marshal(items); err != nil {
			return nil, err
		}
		if items == 0 {
			delete(whole, ItemHitPointsKey)
		}
		if out.Stats, err = json.Marshal(whole); err != nil {
			return nil, err
		}
		out.HP, out.MaxHP = min(hp, moved.MaxHPAfter), moved.MaxHPAfter
	}
	after, err := Project(out.Stats, level, out.HP, out.MaxHP, xp)
	if err != nil {
		return nil, fmt.Errorf("the character with its new feat: %w", err)
	}
	out.Text = learnedText(old, next, before, after)
	return out, nil
}

// limitSpent takes the expended uses down to what the class has with these ability scores.
func limitSpent(b *Build, level int) {
	if b.Multi() {
		// Ability scores change no number of spell slots.
		slots := b.Features.SlotsSpent
		for _, s := range slices.Clone(b.Classes) {
			part, own := b.Part(s.Class, level)
			if part.Features != nil {
				part.Features.SlotsSpent = nil
			}
			limitSpent(part, own)
			_ = b.Merge(part)
		}
		b.Features.SlotsSpent = slots
		return
	}
	if b.Features != nil {
		b.Features.SlotsSpent = slices.Clone(b.Features.SlotsSpent)
		for _, r := range classResources(b.Class, level, abilityModifier(b.Abilities["charisma"]), abilityModifier(b.Abilities["wisdom"]), b.Features) {
			*r.spent = min(*r.spent, r.maximum)
		}
		normalizeSlotsSpent(b.Features)
	}
	if b.Monk != nil {
		b.Monk.WholenessSpent = min(b.Monk.WholenessSpent, WholenessUses(abilityModifier(monkAbilities(b.Abilities, level)["wisdom"])))
	}
}

// playerSentence is an error of a choice as a sentence for the player.
func playerSentence(err error) error {
	text := err.Error()
	return errors.New(strings.ToUpper(text[:1]) + strings.TrimSuffix(text[1:], ".") + ".")
}

// learnedText says which feat goes, which comes, and what that changes on the sheet.
func learnedText(old, next SelectedFeat, before, after *CharacterSheet) string {
	f, _ := featByID(next.Feat)
	text := "You lose " + old.title() + " with all that it gave you, and have " + next.title() + " instead."
	if f.effect != "" {
		text += " " + f.effect
	}
	var moved []string
	for _, ability := range abilityNames {
		if was, is := before.Abilities[ability].Score, after.Abilities[ability].Score; was != is {
			moved = append(moved, fmt.Sprintf("%s %d to %d", abilityLabels[ability], was, is))
		}
	}
	if was, is := before.MaxHP.Value, after.MaxHP.Value; was != is {
		moved = append(moved, fmt.Sprintf("Hit Point maximum %d to %d", was, is))
	}
	if len(moved) > 0 {
		text += " " + strings.Join(moved, ", ") + "."
	}
	return text
}
