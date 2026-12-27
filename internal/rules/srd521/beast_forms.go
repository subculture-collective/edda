package srd521

import (
	"cmp"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// The Beast forms a spell can give a creature (SRD 5.2.1 "Animals", PDF pp.
// 344-364; adapted, see Attribution): every Beast of the source that is one
// creature. A swarm is many Beasts, so it is no form. Its melee and ranged
// attacks, its Multiattack and what a hit does are played; Retained names the
// rest.

// beastForms are the forms by slug, and beastFormOrder their slugs from the
// lowest Challenge Rating up, then by name.
var beastForms = sync.OnceValues(func() (map[string]CreatureForm, error) {
	forms, err := creatureForms()
	if err != nil {
		return nil, err
	}
	out := map[string]CreatureForm{}
	for slug, f := range forms {
		m := f.Monster
		if m.Type != "beast" || m.SwarmOf != "" {
			continue
		}
		if _, ok := challengeEighths(m.CR); !ok || len(m.Sizes) != 1 {
			return nil, fmt.Errorf("unsupported %s record", m.Name)
		}
		data, err := json.Marshal(m)
		if err != nil {
			return nil, err
		}
		f.Revision = fmt.Sprintf("%s-form-v1:%x", slug, sha256.Sum256(data))
		out[slug] = f
	}
	return out, nil
})

// BeastFormRecord is the form with this slug.
func BeastFormRecord(slug string) (CreatureForm, error) {
	forms, err := beastForms()
	if err != nil {
		return CreatureForm{}, err
	}
	f, ok := forms[slug]
	if !ok {
		return CreatureForm{}, fmt.Errorf("Edda has no Beast called %q.", slug)
	}
	return f, nil
}

// BeastFormsUpTo lists the forms of Challenge Rating limit or lower, the highest
// first and then by name.
func BeastFormsUpTo(limit string) ([]CreatureForm, error) {
	forms, err := beastForms()
	if err != nil {
		return nil, err
	}
	most, ok := challengeEighths(limit)
	if !ok {
		return nil, fmt.Errorf("invalid Challenge Rating %q", limit)
	}
	out := slices.Collect(maps.Values(forms))
	rating := func(f CreatureForm) int { n, _ := challengeEighths(f.Monster.CR); return n }
	out = slices.DeleteFunc(out, func(f CreatureForm) bool { return rating(f) > most })
	slices.SortFunc(out, func(a, b CreatureForm) int {
		return cmp.Or(cmp.Compare(rating(b), rating(a)), strings.Compare(a.Monster.Name, b.Monster.Name))
	})
	return out, nil
}

// challengeEighths is a Challenge Rating in eighths, so that 1/8 and 24 compare.
func challengeEighths(cr string) (int, bool) {
	whole, part, fraction := strings.Cut(cr, "/")
	n, err := strconv.Atoi(whole)
	if err != nil || n < 0 {
		return 0, false
	}
	if !fraction {
		return n * 8, true
	}
	d, err := strconv.Atoi(part)
	if err != nil || n != 1 || d != 2 && d != 4 && d != 8 {
		return 0, false
	}
	return 8 / d, true
}

// FormAction is one way a Beast form takes the Attack action: the attacks it
// makes, in order.
type FormAction struct {
	ID, Name string
	Attacks  []string
}

const formMultiattack = "multiattack"

// FormConstrict is the snakes' squeeze: a Strength saving throw instead of an attack
// roll.
const FormConstrict = "constrict"

// plays reports an action Edda plays: an attack roll, or a Beast's Constrict. The Ape's
// Rock waits for a Recharge roll, which nothing here makes.
func (f CreatureForm) plays(a MonsterAction) bool {
	return a.Attack != nil && a.Uses == nil || a.ID == FormConstrict && f.Monster.Type == "beast"
}

// Actions are the ways the form takes the Attack action: its Multiattack, and
// every attack that is not part of it.
func (f CreatureForm) Actions() []FormAction {
	out := []FormAction{}
	for i, way := range f.routines {
		action := FormAction{ID: formMultiattack, Name: "Multiattack", Attacks: slices.Clone(way)}
		if len(f.routines) > 1 {
			var names []string
			for _, id := range way {
				if name := beastAction(f.Monster, id).Name; !slices.Contains(names, name) {
					names = append(names, name)
				}
			}
			action.ID, action.Name = fmt.Sprintf("%s-%d", formMultiattack, i+1), "Multiattack with "+strings.Join(names, " and ")
		}
		out = append(out, action)
	}
	for _, a := range f.Monster.Actions {
		if f.plays(a) && !slices.ContainsFunc(f.routines, func(way []string) bool { return slices.Contains(way, a.ID) }) {
			out = append(out, FormAction{ID: a.ID, Name: a.Name, Attacks: []string{a.ID}})
		}
	}
	return out
}

// Action is the form's action named id.
func (f CreatureForm) Action(id string) (FormAction, error) {
	for _, a := range f.Actions() {
		if a.ID == id {
			return a, nil
		}
	}
	return FormAction{}, fmt.Errorf("%s has no %q action.", f.Monster.Name, id)
}

// Part is the stat block's entry for one attack of an action.
func (f CreatureForm) Part(id string) (MonsterAction, error) {
	if a := beastAction(f.Monster, id); f.plays(a) {
		return a, nil
	}
	return MonsterAction{}, fmt.Errorf("%s has no %q attack.", f.Monster.Name, id)
}

// Reach is how far one attack of an action reaches in feet, at normal range for a ranged
// one, 0 when the form has none of that name.
func (f CreatureForm) Reach(id string) int {
	if id == FormConstrict {
		s, _ := f.Squeeze()
		return s.Reach
	}
	a, err := f.Part(id)
	if err != nil {
		return 0
	}
	return max(a.Attack.Reach, a.Attack.Range)
}

// ways are what a foe in this form can do with its Attack action, the most likely damage first.
// It makes attack rolls only.
func (f CreatureForm) ways() [][]string {
	var out [][]string
	for _, a := range f.Actions() {
		way := slices.DeleteFunc(a.Attacks, func(id string) bool { return id == FormConstrict })
		if len(way) > 0 {
			out = append(out, way)
		}
	}
	damage := func(way []string) int {
		total := 0
		for _, id := range way {
			w := beastAction(f.Monster, id).Attack
			hit := w.Damage.Average
			for _, part := range f.hits[id].Plus {
				hit += part.Dice.Average
			}
			total += hit * (6 + w.Bonus) // out of 20 rolls against AC 15
		}
		return total
	}
	slices.SortStableFunc(out, func(a, b []string) int { return cmp.Compare(damage(b), damage(a)) })
	return out
}

// attackIDs are the form's attack rolls in the order a foe in this form tries them.
func (f CreatureForm) attackIDs() []string {
	out := []string{}
	for _, way := range f.ways() {
		for _, id := range way {
			if !slices.Contains(out, id) {
				out = append(out, id)
			}
		}
	}
	return out
}

// sequence is what a foe in this form does with its Attack action when it picks attack
// id: the strongest Multiattack that has it, or that attack alone.
func (f CreatureForm) sequence(id string) []string {
	for _, way := range f.ways() {
		if slices.Contains(way, id) {
			return way
		}
	}
	return []string{id}
}

// foeReach is how close a foe in this form comes to its target: near enough for every
// attack of the strongest thing it does.
func (f CreatureForm) foeReach() int {
	ways := f.ways()
	if len(ways) == 0 {
		return 5 // it has nothing to do there
	}
	reach := f.Reach(ways[0][0])
	for _, id := range ways[0][1:] {
		reach = min(reach, f.Reach(id))
	}
	return reach
}

// SparesHeld reports an attack that can't target the creature the form's bite holds.
func (f CreatureForm) SparesHeld(id string) bool {
	return id == "tail" && strings.Contains(beastAction(f.Monster, "bite").Text, "be targeted by")
}

// Retained names the actions the form's stat block has and Edda does not play.
func (f CreatureForm) Retained() []string {
	var out []string
	for _, a := range slices.Concat(f.Monster.Actions, f.Monster.BonusActions, f.Monster.Reactions) {
		if !f.plays(a) && a.ID != formMultiattack && a.ID != FormNimbleEscape {
			out = append(out, a.Name)
		}
	}
	return out
}

// FormNimbleEscape is a big cat's Bonus Action: Disengage or Hide.
const FormNimbleEscape = "nimble-escape"

// NimbleEscape reports a form with that Bonus Action.
func (f CreatureForm) NimbleEscape() bool {
	return slices.ContainsFunc(f.Monster.BonusActions, func(a MonsterAction) bool { return a.ID == FormNimbleEscape })
}

func (f CreatureForm) trait(key string) bool {
	return slices.ContainsFunc(f.Monster.Traits, func(t MonsterMechanic) bool { return t.Key == "trait/"+key })
}

// Elusive reports a form whose movement provokes no Opportunity Attack: Agile, or
// Flyby while it flies.
func (f CreatureForm) Elusive(flying bool) bool {
	return f.trait("agile") || flying && f.trait("flyby")
}

// Squeeze is a snake's Constrict: a Strength saving throw against DC, or the damage
// and a hold with escape DC Escape.
type Squeeze struct {
	DC, Reach, Escape int
	// Size is the largest creature it holds.
	Size   string
	Damage MonsterHP
}

var (
	squeezeSize   = regexp.MustCompile(`(Tiny|Small|Medium|Large|Huge|Gargantuan) or smaller`)
	squeezeEscape = regexp.MustCompile(`escape DC (\d+)`)
)

// Squeeze reads the form's Constrict.
func (f CreatureForm) Squeeze() (Squeeze, error) {
	a, err := f.Part(FormConstrict)
	if err != nil {
		return Squeeze{}, err
	}
	var s Squeeze
	if a.Save != nil && a.Target != nil {
		s.DC, s.Reach = a.Save.DC, a.Target.Range
	}
	for _, e := range a.Effects {
		if e.Key == "effect/bludgeoning-damage" && e.Dice != nil {
			s.Damage = *e.Dice
		}
	}
	if m := squeezeEscape.FindStringSubmatch(a.Text); m != nil {
		s.Escape, _ = strconv.Atoi(m[1])
	}
	if m := squeezeSize.FindStringSubmatch(a.Text); m != nil {
		s.Size = strings.ToLower(m[1])
	}
	if s.DC == 0 || s.Reach == 0 || s.Escape == 0 || s.Size == "" || s.Damage.Dice == 0 {
		return Squeeze{}, fmt.Errorf("%s has an unreadable Constrict.", f.Monster.Name)
	}
	return s, nil
}

// Holds reports a creature of this size that the squeeze reaches.
func (s Squeeze) Holds(size string) bool { return FormRider{Size: s.Size}.fits(size) }

// Roll rolls the damage of a failed save.
func (s Squeeze) Roll(dice Dice) ([]int, int, error) {
	rolled, total := []int{}, s.Damage.Modifier
	for range s.Damage.Dice {
		v := dice.Intn(s.Damage.Sides)
		if v < 0 || v >= s.Damage.Sides {
			return nil, 0, fmt.Errorf("invalid damage die")
		}
		rolled = append(rolled, v+1)
		total += v + 1
	}
	return rolled, max(0, total), nil
}

// FormActionReceipt is the public account of one action of a character in a Beast's
// shape.
type FormActionReceipt struct {
	RulesVersion string           `json:"rules_version"`
	Kind         string           `json:"kind"`
	Form         string           `json:"form"`
	Action       string           `json:"action"`
	Target       string           `json:"target"`
	TargetID     string           `json:"target_id"`
	Attacks      []*AttackReceipt `json:"attacks"`
	Squeeze      *SqueezeReceipt  `json:"squeeze,omitempty"`
	Effect       string           `json:"effect"`
	SourceIDs    []string         `json:"source_ids"`
}

// SqueezeReceipt is a Constrict's saving throw and what a failure did.
type SqueezeReceipt struct {
	DC         int                `json:"dc"`
	Success    bool               `json:"success"`
	Dice       []int              `json:"dice,omitempty"`
	Damage     int                `json:"damage"`
	Resistance *ResistanceReceipt `json:"resistance,omitempty"`
}

// WithArticle is the Beast's name in a sentence: "a Wolf", "an Owl".
func (f CreatureForm) WithArticle() string { return withArticle(f.Monster.Name) }

func withArticle(name string) string {
	if strings.ContainsAny(name[:1], "AEIOU") {
		return "an " + name
	}
	return "a " + name
}

// Describe is the form in a few lines, for whoever chooses it: its numbers, and what
// each of its actions does.
func (f CreatureForm) Describe() []string {
	m := f.Monster
	speeds := []string{fmt.Sprintf("%d feet", m.Speeds["walk"])}
	for _, kind := range []string{"burrow", "climb", "fly", "swim"} {
		if feet := m.Speeds[kind]; feet > 0 {
			speeds = append(speeds, fmt.Sprintf("%s %d feet", kind, feet))
		}
	}
	size := m.Sizes[0]
	lines := []string{fmt.Sprintf("%s: %s, Challenge Rating %s, Armor Class %d, %d Hit Points, Speed %s.", m.Name, strings.ToUpper(size[:1])+size[1:], m.CR, m.AC, m.HP.Average, strings.Join(speeds, ", "))}
	seen := []string{}
	for _, a := range f.Actions() {
		for _, id := range a.Attacks {
			if !slices.Contains(seen, id) {
				seen = append(seen, id)
				lines = append(lines, f.FormAttackText(id))
			}
		}
	}
	return lines
}

// FormAttackText says what one attack of the form does, for a preview.
func (f CreatureForm) FormAttackText(id string) string {
	a, err := f.Part(id)
	if err != nil {
		return ""
	}
	return a.Text
}
