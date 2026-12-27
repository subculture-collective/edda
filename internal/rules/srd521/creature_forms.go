package srd521

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
)

// Every stat block of the source as a creature that can fight (docs/foe-roster.md).
// Its attack rolls, its Multiattack and what a hit does are read from the printed
// text. Unplayed names whatever else the stat block says.

// CreatureForm is a stat block as Edda plays it, with its content revision.
type CreatureForm struct {
	Slug, Revision string
	Monster        Monster
	// routines are the ways it takes its Multiattack, and hits what each of its
	// attacks does.
	routines [][]string
	hits     map[string]FormRider
}

// creatureForms are the forms by slug.
var creatureForms = sync.OnceValues(func() (map[string]CreatureForm, error) {
	blocks, err := StatBlocks()
	if err != nil {
		return nil, err
	}
	out := map[string]CreatureForm{}
	for _, b := range blocks {
		if out[b.Slug], err = readForm(b); err != nil {
			return nil, err
		}
	}
	return out, nil
})

// CreatureFormRecord is the stat block with this slug, as Edda plays it.
func CreatureFormRecord(slug string) (CreatureForm, error) {
	forms, err := creatureForms()
	if err != nil {
		return CreatureForm{}, err
	}
	f, ok := forms[slug]
	if !ok {
		return CreatureForm{}, errors.New(UnknownStatBlock(slug))
	}
	return f, nil
}

// thrownSuffix marks the ranged half of an attack that is a melee or a ranged one.
const thrownSuffix = "-ranged"

// WeaponOf is the attack whose weapon the attack named id uses: a thrown one is the
// melee one's too.
func WeaponOf(id string) string { return strings.TrimSuffix(id, thrownSuffix) }

func readForm(b StatBlock) (CreatureForm, error) {
	f := CreatureForm{Slug: b.Slug, Revision: b.Version, Monster: b.Monster, hits: map[string]FormRider{}}
	f.Monster.Actions = nil
	for _, a := range b.Monster.Actions {
		if a.Attack != nil || a.Uses != nil {
			f.Monster.Actions = append(f.Monster.Actions, a)
			continue
		}
		melee, ranged := printedAttack(a.Text)
		if a.Attack = melee; ranged == nil {
			f.Monster.Actions = append(f.Monster.Actions, a)
			continue
		}
		thrown := a
		thrown.ID, thrown.Name, thrown.Attack = a.ID+thrownSuffix, a.Name+" (ranged)", ranged
		f.Monster.Actions = append(f.Monster.Actions, a, thrown)
	}
	for _, a := range f.Monster.Actions {
		if a.Attack == nil {
			continue
		}
		hit, err := readHit(a)
		if err != nil {
			return CreatureForm{}, fmt.Errorf("%s: %w", b.Slug, err)
		}
		hit.Pack, hit.Fury = f.trait("pack-tactics"), f.trait("bloodied-fury")
		hit.Hurt = hit.Hurt || f.trait("blood-frenzy")
		f.hits[a.ID] = hit
	}
	f.routines = f.readMultiattack()
	return f, nil
}

var printedRoll = regexp.MustCompile(`(Melee|Melee or Ranged) Attack Roll: \+(\d+)[^,]*, reach (\d+) ft\.?(?: or range (\d+)(?:/(\d+))? ft\.)?`)

// printedAttack reads an attack that its record keeps as text only: one that is a melee
// or a ranged attack, or one whose damage has no dice. It is nil for an attack that
// deals no damage.
func printedAttack(text string) (melee, ranged *MonsterAttack) {
	m := printedRoll.FindStringSubmatch(text)
	_, hit, found := strings.Cut(text, "Hit: ")
	if m == nil || !found {
		return nil, nil
	}
	damage := hitDamage.FindStringSubmatch(hit)
	if damage == nil {
		return nil, nil
	}
	w := MonsterAttack{Kind: "melee", Bonus: atoi(m[2]), Reach: atoi(m[3]), Damage: printedDice(damage[1], damage[2]), DamageType: strings.ToLower(damage[3])}
	if m[1] == "Melee" {
		return &w, nil
	}
	far := w
	far.Kind, far.Reach, far.Range = "ranged", 0, atoi(m[4])
	far.LongRange = max(far.Range, atoi(m[5]))
	return &w, &far
}

const (
	printedAmount = `(\d+)(?: \((\d+d\d+(?: [+−–-] \d+)?)\))? ([A-Z][a-z]+) damage`
	printedCount  = `(one|two|three|four|five|six)`
	printedName   = `[A-Z][a-z]+(?: [A-Z][a-z]+)*`
)

var hitDamage = regexp.MustCompile(`^` + printedAmount)

// printedDice reads "14 (3d6 + 4)", or an amount without dice.
func printedDice(average, dice string) MonsterHP {
	if dice == "" {
		return MonsterHP{Average: atoi(average)}
	}
	d := parseCreatureDice(strings.NewReplacer(" ", "", "−", "-", "–", "-").Replace(dice))
	d.Average = atoi(average)
	return d
}

// printedRoutines are the Multiattacks that name no plain number of attacks. The Hydra
// has five heads. The Tarrasque uses its Claws or its Tail, and the Roper's Tentacles
// deal no damage, so its turn is its two Bites.
var printedRoutines = map[string][][]string{
	"hydra":     {{"bite", "bite", "bite", "bite", "bite"}},
	"roper":     {{"bite", "bite"}},
	"tarrasque": {{"bite", "claw", "claw", "claw"}, {"bite", "tail", "tail", "tail"}},
}

var (
	routineMix     = regexp.MustCompile(printedCount + ` attacks, using ([A-Z][A-Za-z ,]+?) in any combination`)
	routinePart    = regexp.MustCompile(printedCount + ` (` + printedName + `(?: or ` + printedName + `)*) attacks?`)
	routineReplace = regexp.MustCompile(`It can replace (?:one|any) attack with an? (` + printedName + `) attack`)
	routineNames   = regexp.MustCompile(`, or | or | and |, `)
)

// quietTraits do nothing in a fight, or nothing that Edda's fights ask about: what a
// creature breathes, climbs and hears, what it does outside a fight, and how it returns
// after its death.
var quietTraits = []string{
	"abduct", "air-form", "amorphous", "amphibious", "beast-of-burden", "bound", "celestial-restoration", "compression", "confer-fire-resistance",
	"demonic-restoration", "diabolical-restoration", "divine-awareness", "draconic-origin", "earth-glide", "eldritch-restoration", "elemental-restoration", "ephemeral",
	"ethereal-sight", "exalted-restoration", "fiendish-restoration", "hellish-restoration", "hold-breath", "ice-walk", "illumination", "immutable-form", "incubus-form",
	"inscrutable", "iron-scent", "jumper", "limited-amphibiousness", "magic-rope", "mimicry", "probing-telepathy", "running-leap", "sense-magic", "shark-telepathy",
	"shielded-mind", "siege-monster", "soul-bag", "speak-with-beasts-and-plants", "spell-storing", "spider-climb", "spirit-jar", "standing-leap", "succubus-form",
	"telepathic-bond", "training", "treasure-sense", "troll-spawn", "tunneler", "undead-restoration", "vampiric-connection", "water-breathing", "water-form", "web-walker", "wishes",
}

// playedTraits are the ones a fight follows (encounter.SunlightSensitive,
// srd521.MagicResistant, FoeStatBlock.UndeadFortitude, FormRider).
var playedTraits = []string{"blood-frenzy", "bloodied-fury", "magic-resistance", "pack-tactics", "sunlight-sensitivity", "undead-fortitude"}

// Unplayed names what the stat block can do in a fight and Edda leaves out: whatever
// isn't an attack roll, and the part of a hit that isn't read.
func (f CreatureForm) Unplayed() []string {
	var out []string
	for _, a := range f.Monster.Actions {
		if rest := f.hits[a.ID].Rest; rest != "" && !strings.HasSuffix(a.ID, thrownSuffix) {
			out = append(out, "part of "+a.Name)
		} else if (a.Attack == nil || a.Uses != nil) && a.ID != formMultiattack {
			name := a.Name
			if missilesAtWill.MatchString(a.Text) {
				name += missilesLeft
			}
			out = append(out, name)
		}
	}
	for _, a := range slices.Concat(f.Monster.BonusActions, f.Monster.Reactions) {
		if a.ID != InkCloud || !f.Monster.ReleasesInk() {
			out = append(out, a.Name)
		}
	}
	if len(f.Monster.LegendaryActions) > 0 {
		out = append(out, "legendary actions")
	}
	for _, t := range f.Monster.Traits {
		if key := strings.TrimPrefix(t.Key, "trait/"); !slices.Contains(quietTraits, key) && !slices.Contains(playedTraits, key) {
			out = append(out, t.Name)
		}
	}
	return out
}

// UndeadFortitude reports a stat block with that trait.
func (p *FoeStatBlock) UndeadFortitude() bool {
	if p == nil {
		return false
	}
	m, err := p.Record()
	return err == nil && slices.ContainsFunc(m.Traits, func(t MonsterMechanic) bool { return t.Key == "trait/undead-fortitude" })
}

// Pace is the Speed a creature closes in with: its walking Speed, or its Fly Speed when
// it hardly walks.
func (m Monster) Pace() int {
	if walk, fly := m.Speeds["walk"], m.Speeds["fly"]; walk >= 20 || fly < walk {
		return walk
	}
	return m.Speeds["fly"]
}

// readMultiattack reads the ways the creature can take its Multiattack from its text.
// Attacks that it mixes in any combination are one way for each attack. A tail that
// can't reach the creature a bite holds strikes first.
func (f CreatureForm) readMultiattack() [][]string {
	text := beastAction(f.Monster, formMultiattack).Text
	if fixed, ok := printedRoutines[f.Slug]; ok {
		return fixed
	}
	if text == "" {
		return nil
	}
	ids := func(names string) []string {
		var out []string
		for _, name := range routineNames.Split(names, -1) {
			for _, a := range f.Monster.Actions {
				if a.Name == name && a.Attack != nil {
					out = append(out, a.ID)
				}
			}
		}
		return out
	}
	count := func(word string) int { return 1 + slices.Index(countWords, word) }
	var ways [][]string
	_, first, _ := strings.Cut(text, ". ") // after the name
	first, _, _ = strings.Cut(first, ". ")
	for _, part := range strings.Split(first, ", or it makes ") {
		if strings.Contains(part, " if it ") {
			continue
		}
		if m := routineMix.FindStringSubmatch(part); m != nil {
			for _, id := range ids(m[2]) {
				ways = append(ways, slices.Repeat([]string{id}, count(m[1])))
			}
			continue
		}
		way := [][]string{nil}
		for _, m := range routinePart.FindAllStringSubmatch(part, -1) {
			var next [][]string
			for _, id := range ids(m[2]) {
				for _, w := range way {
					next = append(next, append(slices.Clone(w), slices.Repeat([]string{id}, count(m[1]))...))
				}
			}
			way = next
		}
		if f.Monster.Type == "beast" && strings.Contains(part, "uses Constrict") {
			way[0] = append(way[0], FormConstrict)
		}
		ways = append(ways, way...)
	}
	if m := routineReplace.FindStringSubmatch(text); m != nil {
		for _, id := range ids(m[1]) {
			other := slices.Clone(ways[0])
			other[len(other)-1] = id
			ways = append(ways, other)
		}
	}
	for _, way := range slices.Clone(ways) {
		way = slices.Clone(way)
		// Attacks that are all ranged ones too make the same routine from afar.
		for i, id := range way {
			way[i] = id + thrownSuffix
		}
		if !slices.ContainsFunc(way, func(id string) bool { return beastAction(f.Monster, id).Attack == nil }) {
			ways = append(ways, way)
		}
	}
	var out [][]string
	for _, way := range ways {
		slices.SortStableFunc(way, func(a, b string) int {
			switch {
			case f.SparesHeld(a) == f.SparesHeld(b):
				return 0
			case f.SparesHeld(a):
				return -1
			}
			return 1
		})
		if len(way) > 0 && !slices.ContainsFunc(out, func(o []string) bool { return slices.Equal(o, way) }) {
			out = append(out, way)
		}
	}
	return out
}

var countWords = []string{"one", "two", "three", "four", "five", "six"}
