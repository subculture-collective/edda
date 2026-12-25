package srd521

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// FormRider is what an attack of a creature's stat block does beyond the damage of its
// attack roll.
type FormRider struct {
	// Plus is more damage of its own types.
	Plus []FoeDamageSpec
	// Size is the largest creature that Prone, Grapple and Follow reach.
	Size  string
	Prone bool
	// Grapple is the escape DC, 0 for an attack that takes no hold. Restrained
	// says the hold also restrains.
	Grapple    int
	Restrained bool
	// Charge is the straight run in feet that Prone, Extra, Follow and an Instead that
	// isn't Bloodied need right before the hit, or 0. Extra is then more damage of the
	// attack's type, and Follow one more attack on the target.
	Charge int
	Extra  MonsterHP
	Follow string
	// Instead is the attack's damage against a Bloodied target or on a charge, Waned
	// while the attacker itself is Bloodied, and Gripped against a creature it holds.
	// Edge is added when the attack roll had Advantage.
	Instead, Waned, Gripped, Edge MonsterHP
	Bloodied                      bool
	// Conditions last until the start or the end of the next turn of the attacker or,
	// with OnTarget, of the target.
	Conditions        []string
	AtStart, OnTarget bool
	// Exposed gives the next attack roll against the target Advantage until the start of
	// the attacker's next turn. Drain lowers its Hit Point maximum by the damage taken.
	Exposed, Drain bool
	// The attack roll has Advantage: Hurt against a target missing Hit Points, Pack
	// against one beside an ally of the attacker, Fury while the attacker is Bloodied,
	// Grip against a creature it holds, and Opening in the first round of a fight.
	Hurt, Pack, Fury, Grip, Opening bool
	// Rest is what the text says besides, which Edda doesn't play.
	Rest string
}

// hitClause is one thing a hit's text can say, and what it means.
type hitClause struct {
	text *regexp.Regexp
	read func(r *FormRider, m []string)
}

const runUp = `moved (\d+)\+ feet straight toward (?:the target|it) immediately before the hit`

// hitClauses are read in this order, each as often as the text has it.
var hitClauses = []hitClause{
	{regexp.MustCompile(`^` + printedAmount), func(*FormRider, []string) {}},
	{regexp.MustCompile(`(?:, |—)or ` + printedAmount + ` if the swarm is Bloodied—?`), func(r *FormRider, m []string) { r.Waned = printedDice(m[1], m[2]) }},
	{regexp.MustCompile(`, or ` + printedAmount + ` if the target is Bloodied`), func(r *FormRider, m []string) { r.Instead, r.Bloodied = printedDice(m[1], m[2]), true }},
	{regexp.MustCompile(`, or ` + printedAmount + ` if the [a-z]+ ` + runUp), func(r *FormRider, m []string) {
		r.Instead, r.Charge = printedDice(m[1], m[2]), atoi(m[4])
	}},
	{regexp.MustCompile(`—or ` + printedAmount + ` if the target is Grappled by the [a-z]+—`), func(r *FormRider, m []string) { r.Gripped = printedDice(m[1], m[2]) }},
	{regexp.MustCompile(`, or ` + printedAmount + ` if the [a-z]+ had Advantage on the attack roll`), func(r *FormRider, m []string) { r.Edge = printedDice(m[1], m[2]) }},
	{regexp.MustCompile(`, plus ` + printedAmount + ` if the attack roll had Advantage`), func(r *FormRider, m []string) { r.Edge = printedDice(m[1], m[2]) }},
	{regexp.MustCompile(`,? ?plus ` + printedAmount), func(r *FormRider, m []string) {
		r.Plus = append(r.Plus, FoeDamageSpec{Type: strings.ToLower(m[3]), Dice: printedDice(m[1], m[2])})
	}},
	{regexp.MustCompile(`If (?:the )?target is (?:an? )?([A-Z][a-z]+) or smaller(?: creature)?(?: and the [a-z ]+ ` + runUp + `)?, `), func(r *FormRider, m []string) {
		r.Size, r.Charge = strings.ToLower(m[1]), max(r.Charge, atoi(m[2]))
	}},
	{regexp.MustCompile(`the target takes an extra ` + printedAmount + ` and `), func(r *FormRider, m []string) { r.Extra = printedDice(m[1], m[2]) }},
	{regexp.MustCompile(`(?:the target |it )?has the Prone condition`), func(r *FormRider, _ []string) { r.Prone = true }},
	{regexp.MustCompile(`(?:, and )?(?:[Tt]he target |it )has the Grappled condition \(escape DC (\d+)\)(?: from [a-z ’]+)?`), func(r *FormRider, m []string) { r.Grapple = atoi(m[1]) }},
	{regexp.MustCompile(`, and it has the Restrained condition until the grapple ends|(?:While Grappled|Until the grapple ends), the target has the Restrained condition(?: and can’t be targeted by the [a-z]+’s Tail)?`), func(r *FormRider, _ []string) { r.Restrained = true }},
	{regexp.MustCompile(`, and the [a-z]+ can make one ([A-Z][a-z]+) attack against it`), func(r *FormRider, m []string) { r.Follow = strings.ToLower(m[1]) }},
	{regexp.MustCompile(`, and the target has the ([A-Z][a-z]+)(?: and ([A-Z][a-z]+))? conditions? until the (start|end) of (its|the [a-z ]+’s) next turn`), func(r *FormRider, m []string) {
		for _, c := range m[1:3] {
			if c != "" {
				r.Conditions = append(r.Conditions, strings.ToLower(c))
			}
		}
		r.AtStart, r.OnTarget = m[3] == "start", m[4] == "its"
	}},
	{regexp.MustCompile(`, and the next attack roll made against the target before the start of the [a-z]+’s next turn has Advantage`), func(r *FormRider, _ []string) { r.Exposed = true }},
	{regexp.MustCompile(`If the target is a creature, its Hit Point maximum decreases by an amount equal to the damage taken`), func(r *FormRider, _ []string) { r.Drain = true }},
	// What a hit does to an object, and a weapon that comes back.
	{regexp.MustCompile(`If the target is a flammable object that isn’t being worn or carried, it starts burning|Being underwater doesn’t grant Resistance to this Fire damage|Hit or Miss: The .*`), func(*FormRider, []string) {}},
}

// rollAdvantages are the printed reasons an attack roll has Advantage.
var rollAdvantages = []struct {
	text string
	read func(r *FormRider)
}{
	{"with Advantage if the target doesn’t have all its Hit Points", func(r *FormRider) { r.Hurt = true }},
	{"with Advantage if the target is Grappled by the", func(r *FormRider) { r.Grip = true }},
	{"with Advantage during the first round of each combat", func(r *FormRider) { r.Opening = true }},
}

func atoi(s string) int { n, _ := strconv.Atoi(s); return n }

// readHit reads what a hit with an attack does from its text.
func readHit(a MonsterAction) (FormRider, error) {
	var r FormRider
	roll, text, found := strings.Cut(a.Text, "Hit: ")
	if !found || !hitDamage.MatchString(text) {
		return r, fmt.Errorf("%s has no readable hit", a.Name)
	}
	for _, c := range rollAdvantages {
		if strings.Contains(roll, c.text) {
			c.read(&r)
		}
	}
	for _, c := range hitClauses {
		for {
			at := c.text.FindStringSubmatchIndex(text)
			if at == nil {
				break
			}
			m := make([]string, len(at)/2)
			for i := range m {
				if at[2*i] >= 0 {
					m[i] = text[at[2*i]:at[2*i+1]]
				}
			}
			c.read(&r, m)
			text = text[:at[0]] + text[at[1]:]
		}
	}
	if base := a.Attack.Damage; r.Edge.Modifier != 0 { // the whole damage is printed again
		r.Edge = MonsterHP{Average: r.Edge.Average - base.Average, Dice: r.Edge.Dice - base.Dice, Sides: r.Edge.Sides}
	}
	r.Rest = strings.TrimLeft(text, " .,—")
	return r, nil
}

// Rider is what the attack named id does beyond its damage.
func (f CreatureForm) Rider(id string) FormRider { return f.hits[id] }

// StruckCreature is what an attacker's stat block asks about its target.
type StruckCreature struct {
	// Size is the target's size, "" while nobody has said it.
	Size string
	// Hurt says it is missing Hit Points, Bloodied that half or fewer are left, and
	// Held that the attacker has a grip on it.
	Hurt, Bloodied, Held bool
	// Run is how many feet the attacker moved straight toward it right before.
	Run int
	// Beset says an ally of the attacker who isn't Incapacitated is within 5 feet of it,
	// Waned that the attacker is Bloodied, and Opening that this is the first round of the
	// fight.
	Beset, Waned, Opening bool
	// Guarded says no attack roll has Advantage against it.
	Guarded bool
}

// FormHit is what a hit with an attack of a creature's stat block put on its target, for
// the engine to record.
type FormHit struct {
	Prone      bool     `json:"prone,omitempty"`
	Grapple    int      `json:"grapple,omitempty"`
	Restrained bool     `json:"restrained,omitempty"`
	Conditions []string `json:"conditions,omitempty"`
	AtStart    bool     `json:"at_start,omitempty"`
	OnTarget   bool     `json:"on_target,omitempty"`
	Exposed    bool     `json:"exposed,omitempty"`
	Drain      bool     `json:"drain,omitempty"`
	// Charge says a straight run carried the hit, ChargeDice what it added, EdgeDice what
	// the roll's Advantage did, and Follow the attack that the hit lets the creature make
	// at once.
	Charge     bool   `json:"charge,omitempty"`
	ChargeDice []int  `json:"charge_dice,omitempty"`
	EdgeDice   []int  `json:"edge_dice,omitempty"`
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
	switch {
	case r.Instead != (MonsterHP{}) && (r.Bloodied && s.Bloodied || !r.Bloodied && r.charged(s)):
		w.Damage = r.Instead
	case r.Waned != (MonsterHP{}) && s.Waned:
		w.Damage = r.Waned
	case r.Gripped != (MonsterHP{}) && s.Held:
		w.Damage = r.Gripped
	}
	if s.Guarded {
		return w, target
	}
	for _, a := range []struct {
		has  bool
		name string
	}{{r.Hurt && s.Hurt, HurtTargetAdvantage}, {r.Pack && s.Beset, FormPackTactics}, {r.Fury && s.Waned, BloodiedFury},
		{r.Grip && s.Held, HeldTargetAdvantage}, {r.Opening && s.Opening, FirstRoundAdvantage}} {
		if a.has {
			target.Advantage = append(slices.Clone(target.Advantage), a.name)
		}
	}
	return w, target
}

// What gives a creature's attack roll Advantage by its stat block.
const (
	HurtTargetAdvantage = "the target is missing Hit Points"
	FormPackTactics     = "Pack Tactics"
	BloodiedFury        = "Bloodied Fury"
	HeldTargetAdvantage = "it holds the target"
	FirstRoundAdvantage = "the first round of the fight"
)

// land rolls what a hit adds and says what it puts on the target. The size limit and
// the run hold for a hold, a fall and what a charge does.
func (r FormRider) land(receipt *AttackReceipt, s StruckCreature, dice Dice) error {
	if receipt.Outcome == "miss" {
		return nil
	}
	more := func(d MonsterHP) ([]int, error) {
		count := d.Dice
		if receipt.Outcome == "critical-hit" {
			count *= 2
		}
		rolled, total, err := RollCohortDice(count, d.Sides, dice)
		receipt.Damage += total + d.Modifier
		return rolled, err
	}
	h := FormHit{Conditions: slices.Clone(r.Conditions), AtStart: r.AtStart, OnTarget: r.OnTarget, Exposed: r.Exposed, Drain: r.Drain}
	var err error
	if r.Edge.Dice > 0 && len(receipt.Advantage) > 0 && len(receipt.Disadvantage) == 0 {
		if h.EdgeDice, err = more(r.Edge); err != nil {
			return err
		}
	}
	if (r.Charge == 0 || r.charged(s)) && r.fits(s.Size) {
		h.Prone, h.Grapple, h.Restrained, h.Charge, h.Follow = r.Prone, r.Grapple, r.Grapple > 0 && r.Restrained, r.Charge > 0, r.Follow
		if r.Extra.Dice > 0 {
			if h.ChargeDice, err = more(r.Extra); err != nil {
				return err
			}
		}
	}
	if h.Prone || h.Grapple > 0 || h.Charge || h.Exposed || h.Drain || len(h.Conditions)+len(h.EdgeDice) > 0 {
		receipt.FormHit = &h
	}
	return nil
}
