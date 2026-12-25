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

// BeastForm is one Beast's stat block and its content revision.
type BeastForm struct {
	Slug, Revision string
	Monster        Monster
}

// beastForms are the forms by slug, and beastFormOrder their slugs from the
// lowest Challenge Rating up, then by name.
var beastForms = sync.OnceValues(func() (map[string]BeastForm, error) {
	blocks, err := StatBlocks()
	if err != nil {
		return nil, err
	}
	out := map[string]BeastForm{}
	for _, b := range blocks {
		m := b.Monster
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
		out[b.Slug] = BeastForm{Slug: b.Slug, Revision: fmt.Sprintf("%s-form-v1:%x", b.Slug, sha256.Sum256(data)), Monster: m}
	}
	return out, nil
})

// BeastFormRecord is the form with this slug.
func BeastFormRecord(slug string) (BeastForm, error) {
	forms, err := beastForms()
	if err != nil {
		return BeastForm{}, err
	}
	f, ok := forms[slug]
	if !ok {
		return BeastForm{}, fmt.Errorf("Edda has no Beast called %q.", slug)
	}
	return f, nil
}

// BeastFormsUpTo lists the forms of Challenge Rating limit or lower, the highest
// first and then by name.
func BeastFormsUpTo(limit string) ([]BeastForm, error) {
	forms, err := beastForms()
	if err != nil {
		return nil, err
	}
	most, ok := challengeEighths(limit)
	if !ok {
		return nil, fmt.Errorf("invalid Challenge Rating %q", limit)
	}
	out := slices.Collect(maps.Values(forms))
	rating := func(f BeastForm) int { n, _ := challengeEighths(f.Monster.CR); return n }
	out = slices.DeleteFunc(out, func(f BeastForm) bool { return rating(f) > most })
	slices.SortFunc(out, func(a, b BeastForm) int {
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

// beastMultiattack are the attacks each form's Multiattack makes. The Giant
// Constrictor Snake's second part is Constrict, a saving throw. The Giant Crocodile
// and the Tyrannosaurus Rex start with the Tail, because it can't target a creature
// their Bite holds.
var beastMultiattack = map[string][]string{
	"ankylosaurus":            {"tail", "tail"},
	"ape":                     {"fist", "fist"},
	"archelon":                {"bite", "bite"},
	"black-bear":              {"rend", "rend"},
	"brown-bear":              {"bite", "claw"},
	"elephant":                {"gore", "gore"},
	"giant-ape":               {"fist", "fist"},
	"giant-constrictor-snake": {"bite", "constrict"},
	"giant-crocodile":         {"tail", "bite"},
	"giant-scorpion":          {"claw", "claw", "sting"},
	"giant-shark":             {"bite", "bite"},
	"hippopotamus":            {"bite", "bite"},
	"lion":                    {"rend", "rend"},
	"mammoth":                 {"gore", "gore"},
	"polar-bear":              {"rend", "rend"},
	"saber-toothed-tiger":     {"rend", "rend"},
	"triceratops":             {"gore", "gore"},
	"tyrannosaurus-rex":       {"tail", "bite"},
}

const formMultiattack = "multiattack"

// FormConstrict is the snakes' squeeze: a Strength saving throw instead of an attack
// roll.
const FormConstrict = "constrict"

// playedPart reports an action Edda plays in a Beast's shape: an attack roll, or
// Constrict. The Ape's Rock waits for a Recharge roll, which nothing here makes.
func playedPart(a MonsterAction) bool {
	return a.Attack != nil && a.Uses == nil || a.ID == FormConstrict
}

// Actions are the ways the form takes the Attack action: its Multiattack, and
// every attack that is not part of it.
func (f BeastForm) Actions() []FormAction {
	out := []FormAction{}
	multi := beastMultiattack[f.Slug]
	if multi != nil {
		out = append(out, FormAction{ID: formMultiattack, Name: "Multiattack", Attacks: slices.Clone(multi)})
	}
	for _, a := range f.Monster.Actions {
		if playedPart(a) && !slices.Contains(multi, a.ID) {
			out = append(out, FormAction{ID: a.ID, Name: a.Name, Attacks: []string{a.ID}})
		}
	}
	return out
}

// Action is the form's action named id.
func (f BeastForm) Action(id string) (FormAction, error) {
	for _, a := range f.Actions() {
		if a.ID == id {
			return a, nil
		}
	}
	return FormAction{}, fmt.Errorf("%s has no %q action.", f.Monster.Name, id)
}

// Part is the stat block's entry for one attack of an action.
func (f BeastForm) Part(id string) (MonsterAction, error) {
	if a := beastAction(f.Monster, id); playedPart(a) {
		return a, nil
	}
	return MonsterAction{}, fmt.Errorf("%s has no %q attack.", f.Monster.Name, id)
}

// Reach is how far one attack of an action reaches in feet, 0 when the form has none
// of that name.
func (f BeastForm) Reach(id string) int {
	if id == FormConstrict {
		s, _ := f.Squeeze()
		return s.Reach
	}
	a, err := f.Part(id)
	if err != nil {
		return 0
	}
	return a.Attack.Reach
}

// attackIDs are the form's attack rolls in the order a foe in this form tries
// them: the first attack of its Multiattack, then the others as printed.
func (f BeastForm) attackIDs() []string {
	out := []string{}
	for _, a := range f.Actions() {
		for _, id := range a.Attacks {
			if id != FormConstrict && !slices.Contains(out, id) {
				out = append(out, id)
			}
		}
	}
	return out
}

// sequence is what a foe in this form does with its Attack action when it picks
// attack id: the attack rolls of the Multiattack that has it, or that attack alone.
func (f BeastForm) sequence(id string) []string {
	multi := beastMultiattack[f.Slug]
	if !slices.Contains(multi, id) {
		return []string{id}
	}
	return slices.DeleteFunc(slices.Clone(multi), func(id string) bool { return id == FormConstrict })
}

// SparesHeld reports an attack that can't target the creature the form's bite holds.
func (f BeastForm) SparesHeld(id string) bool {
	return id == "tail" && strings.Contains(beastAction(f.Monster, "bite").Text, "be targeted by")
}

// Retained names the actions the form's stat block has and Edda does not play.
func (f BeastForm) Retained() []string {
	var out []string
	for _, a := range slices.Concat(f.Monster.Actions, f.Monster.BonusActions, f.Monster.Reactions) {
		if !playedPart(a) && a.ID != formMultiattack && a.ID != FormNimbleEscape {
			out = append(out, a.Name)
		}
	}
	return out
}

// FormNimbleEscape is a big cat's Bonus Action: Disengage or Hide.
const FormNimbleEscape = "nimble-escape"

// NimbleEscape reports a form with that Bonus Action.
func (f BeastForm) NimbleEscape() bool {
	return slices.ContainsFunc(f.Monster.BonusActions, func(a MonsterAction) bool { return a.ID == FormNimbleEscape })
}

func (f BeastForm) trait(key string) bool {
	return slices.ContainsFunc(f.Monster.Traits, func(t MonsterMechanic) bool { return t.Key == "trait/"+key })
}

// Elusive reports a form whose movement provokes no Opportunity Attack: Agile, or
// Flyby while it flies.
func (f BeastForm) Elusive(flying bool) bool { return f.trait("agile") || flying && f.trait("flyby") }

// FormRider is what a hit with a Beast form's attack does beyond its damage.
type FormRider struct {
	// Size is the largest creature Prone and Grapple reach.
	Size  string
	Prone bool
	// Grapple is the escape DC, 0 for an attack that takes no hold. Restrained
	// says the hold also restrains.
	Grapple    int
	Restrained bool
	// Poisoned lasts until the start of the attacker's next turn.
	Poisoned bool
	// Charge is the straight run in feet that the rider needs right before the hit,
	// or 0. Extra is then more damage of the attack's type, Follow one more attack on
	// the target, and Instead the attack's damage: with Bloodied against a Bloodied
	// target, else on a charge.
	Charge         int
	Extra, Instead MonsterHP
	Follow         string
	Bloodied       bool
	// Hurt gives the attack roll Advantage against a target missing Hit Points,
	// Pack against one beside an ally of the attacker, and Fury while the attacker
	// is Bloodied.
	Hurt, Pack, Fury bool
}

var (
	riderSize   = regexp.MustCompile(`(Tiny|Small|Medium|Large|Huge|Gargantuan) or smaller`)
	riderEscape = regexp.MustCompile(`escape DC (\d+)`)
	riderCharge = regexp.MustCompile(`moved (\d+)\+ feet straight toward`)
	riderFollow = regexp.MustCompile(`can make one ([A-Z][a-z]+) attack against it`)
)

// Rider reads what the attack named id does beyond its damage.
func (f BeastForm) Rider(id string) FormRider {
	a := beastAction(f.Monster, id)
	if a.Attack == nil {
		return FormRider{}
	}
	r := FormRider{Pack: f.trait("pack-tactics"), Fury: f.trait("bloodied-fury")}
	first := true
	for _, e := range a.Effects {
		kind, damage := strings.CutPrefix(e.Key, "effect/")
		kind, ok := strings.CutSuffix(kind, "-damage")
		if damage = damage && ok; damage {
			switch {
			case first:
				first = false
			case e.Dice == nil:
			case kind == a.Attack.DamageType || kind == "extra-"+a.Attack.DamageType:
				r.Extra = *e.Dice
			case kind == "charge-"+a.Attack.DamageType:
				r.Instead = *e.Dice
			case kind == "bloodied-"+a.Attack.DamageType:
				r.Instead, r.Bloodied = *e.Dice, true
			}
			continue
		}
		switch e.Key {
		case "condition/prone", "effect/prone-condition":
			r.Prone = true
		case "condition/grappled":
			if m := riderEscape.FindStringSubmatch(a.Text); m != nil {
				r.Grapple, _ = strconv.Atoi(m[1])
			}
		case "condition/restrained":
			r.Restrained = true
		case "condition/poisoned":
			r.Poisoned = true
		case "attack/advantage-against-target-missing-hit-points":
			r.Hurt = true
		}
	}
	if m := riderSize.FindStringSubmatch(a.Text); m != nil {
		r.Size = strings.ToLower(m[1])
	}
	if m := riderCharge.FindStringSubmatch(a.Text); m != nil {
		r.Charge, _ = strconv.Atoi(m[1])
	}
	if m := riderFollow.FindStringSubmatch(a.Text); m != nil {
		r.Follow = strings.ToLower(m[1])
	}
	return r
}

// StruckCreature is what an attacker's stat block asks about its target.
type StruckCreature struct {
	// Size is the target's size, "" while nobody has said it.
	Size string
	// Hurt says it is missing Hit Points, Bloodied that half or fewer are left.
	Hurt, Bloodied bool
	// Run is how many feet the attacker moved straight toward it right before.
	Run int
	// Beset says an ally of the attacker who isn't Incapacitated is within 5 feet of
	// it, and Fury that the attacker is Bloodied.
	Beset, Fury bool
}

// FormHit is what a hit with a Beast form's attack put on its target, for the
// engine to record.
type FormHit struct {
	Prone      bool `json:"prone,omitempty"`
	Grapple    int  `json:"grapple,omitempty"`
	Restrained bool `json:"restrained,omitempty"`
	Poisoned   bool `json:"poisoned,omitempty"`
	// Charge says a straight run carried the hit, ChargeDice what it added, and Follow
	// the attack that it lets the creature make at once.
	Charge     bool   `json:"charge,omitempty"`
	ChargeDice []int  `json:"charge_dice,omitempty"`
	Follow     string `json:"follow,omitempty"`
	// Effect says what became of it, once the hit is settled.
	Effect string `json:"effect,omitempty"`
}

// Note is what the hit did beyond its damage, for a narrative.
func (h *FormHit) Note() string {
	if h == nil {
		return ""
	}
	return h.Effect
}

// fits reports a creature the rider's size limit reaches. An unstated size is not
// reached.
func (r FormRider) fits(size string) bool {
	at := slices.Index(creatureSizes, size)
	return r.Size == "" || at >= 0 && at <= slices.Index(creatureSizes, r.Size)
}

// charged reports the run that a charge needs.
func (r FormRider) charged(s StruckCreature) bool { return r.Charge > 0 && s.Run >= r.Charge }

// weapon is the attack with the damage its target and the run up to it give, and
// target the facts with what they change on the roll.
func (r FormRider) weapon(w MonsterAttack, target IncomingAttack) (MonsterAttack, IncomingAttack) {
	s := target.Struck
	if r.Instead.Dice > 0 && (r.Bloodied && s.Bloodied || !r.Bloodied && r.charged(s)) {
		w.Damage = r.Instead
	}
	for _, a := range []struct {
		has  bool
		name string
	}{{r.Hurt && s.Hurt, HurtTargetAdvantage}, {r.Pack && s.Beset, FormPackTactics}, {r.Fury && s.Fury, BloodiedFury}} {
		if a.has {
			target.Advantage = append(slices.Clone(target.Advantage), a.name)
		}
	}
	return w, target
}

// What gives a Beast form's attack roll Advantage.
const (
	HurtTargetAdvantage = "the target is missing Hit Points"
	FormPackTactics     = "Pack Tactics"
	BloodiedFury        = "Bloodied Fury"
)

// land rolls what a hit adds and says what it puts on the target. The size limit and
// the run hold for all of it.
func (r FormRider) land(receipt *AttackReceipt, s StruckCreature, dice Dice) error {
	if receipt.Outcome == "miss" || r.Charge > 0 && !r.charged(s) || !r.fits(s.Size) {
		return nil
	}
	h := FormHit{Prone: r.Prone, Grapple: r.Grapple, Restrained: r.Grapple > 0 && r.Restrained, Poisoned: r.Poisoned, Charge: r.Charge > 0, Follow: r.Follow}
	if r.Extra.Dice > 0 {
		count := r.Extra.Dice
		if receipt.Outcome == "critical-hit" {
			count *= 2
		}
		receipt.Damage += r.Extra.Modifier
		for range count {
			v := dice.Intn(r.Extra.Sides)
			if v < 0 || v >= r.Extra.Sides {
				return fmt.Errorf("invalid damage die")
			}
			h.ChargeDice = append(h.ChargeDice, v+1)
			receipt.Damage += v + 1
		}
	}
	if h.Prone || h.Grapple > 0 || h.Poisoned || h.Charge {
		receipt.FormHit = &h
	}
	return nil
}

// Squeeze is a snake's Constrict: a Strength saving throw against DC, or the damage
// and a hold with escape DC Escape.
type Squeeze struct {
	DC, Reach, Escape int
	// Size is the largest creature it holds.
	Size   string
	Damage MonsterHP
}

// Squeeze reads the form's Constrict.
func (f BeastForm) Squeeze() (Squeeze, error) {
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
	if m := riderEscape.FindStringSubmatch(a.Text); m != nil {
		s.Escape, _ = strconv.Atoi(m[1])
	}
	if m := riderSize.FindStringSubmatch(a.Text); m != nil {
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
func (f BeastForm) WithArticle() string {
	if strings.ContainsAny(f.Monster.Name[:1], "AEIOU") {
		return "an " + f.Monster.Name
	}
	return "a " + f.Monster.Name
}

// Describe is the form in a few lines, for whoever chooses it: its numbers, and what
// each of its actions does.
func (f BeastForm) Describe() []string {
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
func (f BeastForm) FormAttackText(id string) string {
	a, err := f.Part(id)
	if err != nil {
		return ""
	}
	return a.Text
}
