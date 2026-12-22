package srd521

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// The small creature stat blocks (SRD 5.2.1 PDF pp. 300, 316, 345-364; adapted,
// see Attribution): the 24 Challenge Rating 0 Beasts Find Familiar offers
// (#1648-#1671), the Imp (#1672, #1673, #1675) and the Pseudodragon (#1676,
// #1677). Each record is pinned to its printed numbers in smallCreatureSpecs
// and refused when anything differs, so a drifted record fails closed before
// any roll. A record's other mechanics stay retained data here: the Octopus's
// Ink Cloud runs nowhere, and the Imp's Invisibility and the Pseudodragon's
// Sting run only for a roster foe (creature_actions.go).

//go:embed testdata/monsters_154.json testdata/monsters_156.json testdata/monsters_157.json testdata/monsters_158.json testdata/monsters_159.json testdata/monsters_161.json testdata/monsters_163.json testdata/monsters_164.json testdata/monsters_165.json testdata/monsters_166.json testdata/monsters_168.json testdata/monsters_169.json testdata/monsters_170.json testdata/monsters_171.json testdata/monsters_172.json testdata/monsters_173.json testdata/monsters_175.json testdata/monsters_176.json
var smallCreatureData embed.FS

// creatureAttack is one printed attack. dice is "1" for a fixed 1 damage or
// "NdS", "NdS+M" and "NdS-M". extra is a second damage part printed after it
// ("effect/poison-damage 1d6"), and charge the Goat's alternative damage.
type creatureAttack struct {
	id, name string
	bonus    int
	dice     string
	dtype    string
	extra    string
}

// creatureSpec is one record's printed statistics. Strings use the compact
// forms parsed by the helpers below.
type creatureSpec struct {
	slug, file                 string
	typ, size, align, cr       string
	ac, initiative, passive    int
	hp, speeds, scores, saves  string
	skills, senses, senseNote  string
	languages                  []string
	resist, immune, condImmune []string
	tags, gear                 []string
	traits                     []string
	attacks                    []creatureAttack
	// other lists the non-attack actions in source order after the attacks,
	// and reactions the reactions the profile retains without running.
	other, reactions []string
	multiattack      bool
	deferred         []string
}

const beastsPage = "srd-5.2.1:content/animals/"

// smallCreatureSpecs are the pinned records in tracker order.
var smallCreatureSpecs = []creatureSpec{
	{slug: "baboon", file: "154", typ: "beast", size: "small", cr: "0", ac: 12, initiative: 2, passive: 11, hp: "1d6", speeds: "walk 30 climb 30", scores: "8 14 11 4 12 6",
		traits: []string{"trait/pack-tactics"}, attacks: []creatureAttack{{"bite", "Bite", 1, "1d4-1", "piercing", ""}}},
	{slug: "badger", file: "154", typ: "beast", size: "tiny", cr: "0", ac: 11, initiative: 0, passive: 13, hp: "1d4+3", speeds: "walk 20 burrow 5", scores: "10 11 16 2 12 5", skills: "perception 3", senses: "darkvision 30",
		resist: []string{"poison"}, attacks: []creatureAttack{{"bite", "Bite", 2, "1", "piercing", ""}}},
	{slug: "bat", file: "154", typ: "beast", size: "tiny", cr: "0", ac: 12, initiative: 2, passive: 11, hp: "1d4-1", speeds: "walk 5 fly 30", scores: "2 15 8 2 12 4", senses: "blindsight 60",
		attacks: []creatureAttack{{"bite", "Bite", 4, "1", "piercing", ""}}},
	{slug: "cat", file: "156", typ: "beast", size: "tiny", cr: "0", ac: 12, initiative: 2, passive: 13, hp: "1d4", speeds: "walk 40 climb 40", scores: "3 15 10 3 12 7", saves: "dex 4", skills: "perception 3 stealth 4", senses: "darkvision 60",
		traits: []string{"trait/jumper"}, attacks: []creatureAttack{{"scratch", "Scratch", 4, "1", "slashing", ""}}},
	{slug: "crab", file: "157", typ: "beast", size: "tiny", cr: "0", ac: 11, initiative: 0, passive: 9, hp: "1d4+1", speeds: "walk 20 swim 20", scores: "6 11 12 1 8 2", skills: "stealth 2", senses: "blindsight 30",
		traits: []string{"trait/amphibious"}, attacks: []creatureAttack{{"claw", "Claw", 2, "1", "bludgeoning", ""}}},
	{slug: "deer", file: "157", typ: "beast", size: "medium", cr: "0", ac: 13, initiative: 3, passive: 14, hp: "1d8", speeds: "walk 50", scores: "11 16 11 2 14 5", skills: "perception 4", senses: "darkvision 60",
		traits: []string{"trait/agile"}, attacks: []creatureAttack{{"ram", "Ram", 2, "1d4", "bludgeoning", ""}}},
	{slug: "eagle", file: "158", typ: "beast", size: "small", cr: "0", ac: 12, initiative: 2, passive: 16, hp: "1d6+1", speeds: "walk 10 fly 60", scores: "6 15 12 2 14 7", skills: "perception 6",
		attacks: []creatureAttack{{"talons", "Talons", 4, "1d4+2", "slashing", ""}}},
	{slug: "frog", file: "159", typ: "beast", size: "tiny", cr: "0", ac: 11, initiative: 1, passive: 11, hp: "1d4-1", speeds: "walk 20 swim 20", scores: "1 13 8 1 8 3", skills: "perception 1 stealth 3", senses: "darkvision 30",
		traits: []string{"trait/amphibious", "trait/standing-leap"}, attacks: []creatureAttack{{"bite", "Bite", 3, "1", "piercing", ""}}},
	{slug: "giant-fire-beetle", file: "161", typ: "beast", size: "small", cr: "0", ac: 13, initiative: 0, passive: 8, hp: "1d6+1", speeds: "walk 30 climb 30", scores: "8 10 12 1 7 3", senses: "blindsight 30",
		resist: []string{"fire"}, traits: []string{"trait/illumination"}, attacks: []creatureAttack{{"bite", "Bite", 1, "1", "fire", ""}}},
	{slug: "goat", file: "163", typ: "beast", size: "medium", cr: "0", ac: 10, initiative: 0, passive: 12, hp: "1d8", speeds: "walk 40 climb 30", scores: "11 10 11 2 10 5", saves: "str 2", skills: "perception 2", senses: "darkvision 60",
		attacks: []creatureAttack{{"ram", "Ram", 2, "1", "bludgeoning", "effect/charge-bludgeoning-damage 1d4"}}},
	{slug: "hawk", file: "164", typ: "beast", size: "tiny", cr: "0", ac: 13, initiative: 3, passive: 16, hp: "1d4-1", speeds: "walk 10 fly 60", scores: "5 16 8 2 14 6", skills: "perception 6",
		attacks: []creatureAttack{{"talons", "Talons", 5, "1", "slashing", ""}}},
	{slug: "hyena", file: "165", typ: "beast", size: "medium", cr: "0", ac: 11, initiative: 1, passive: 13, hp: "1d8+1", speeds: "walk 50", scores: "11 13 12 2 12 5", skills: "perception 3", senses: "darkvision 60",
		traits: []string{"trait/pack-tactics"}, attacks: []creatureAttack{{"bite", "Bite", 2, "1d6", "piercing", ""}}},
	{slug: "jackal", file: "166", typ: "beast", size: "small", cr: "0", ac: 12, initiative: 2, passive: 15, hp: "1d6", speeds: "walk 40", scores: "8 15 11 3 12 6", skills: "perception 5 stealth 4", senses: "darkvision 90",
		attacks: []creatureAttack{{"bite", "Bite", 1, "1d4-1", "piercing", ""}}},
	{slug: "lizard", file: "166", typ: "beast", size: "tiny", cr: "0", ac: 10, initiative: 0, passive: 9, hp: "1d4", speeds: "walk 20 climb 20", scores: "2 11 10 1 8 3", senses: "darkvision 30",
		traits: []string{"trait/spider-climb"}, attacks: []creatureAttack{{"bite", "Bite", 2, "1", "piercing", ""}}},
	{slug: "octopus", file: "168", typ: "beast", size: "small", cr: "0", ac: 12, initiative: 2, passive: 12, hp: "1d6", speeds: "walk 5 swim 30", scores: "4 15 11 3 10 4", skills: "perception 2 stealth 6", senses: "darkvision 30",
		traits: []string{"trait/compression", "trait/water-breathing"}, attacks: []creatureAttack{{"tentacles", "Tentacles", 4, "1", "bludgeoning", ""}},
		reactions: []string{"ink-cloud"}, deferred: []string{"action/reaction", "limit/per-day", "reaction/trigger", "effect/ink-cloud", "effect/move-swim-speed", "effect/heavily-obscured"}},
	{slug: "owl", file: "169", typ: "beast", size: "tiny", cr: "0", ac: 11, initiative: 1, passive: 15, hp: "1d4-1", speeds: "walk 5 fly 60", scores: "3 13 8 2 12 7", skills: "perception 5 stealth 5", senses: "darkvision 120",
		traits: []string{"trait/flyby"}, attacks: []creatureAttack{{"talons", "Talons", 3, "1", "slashing", ""}}},
	{slug: "piranha", file: "169", typ: "beast", size: "tiny", cr: "0", ac: 13, initiative: 3, passive: 8, hp: "1d4-1", speeds: "walk 5 swim 40", scores: "2 16 9 1 7 2", senses: "darkvision 60",
		traits: []string{"trait/water-breathing"}, attacks: []creatureAttack{{"bite", "Bite", 5, "1", "piercing", ""}}},
	{slug: "rat", file: "170", typ: "beast", size: "tiny", cr: "0", ac: 10, initiative: 0, passive: 12, hp: "1d4-1", speeds: "walk 20 climb 20", scores: "2 11 9 2 10 4", skills: "perception 2", senses: "darkvision 30",
		traits: []string{"trait/agile"}, attacks: []creatureAttack{{"bite", "Bite", 2, "1", "piercing", ""}}},
	{slug: "raven", file: "170", typ: "beast", size: "tiny", cr: "0", ac: 12, initiative: 2, passive: 13, hp: "1d4", speeds: "walk 10 fly 50", scores: "2 14 10 5 13 6", skills: "perception 3",
		traits: []string{"trait/mimicry"}, attacks: []creatureAttack{{"beak", "Beak", 4, "1", "piercing", ""}}},
	{slug: "scorpion", file: "171", typ: "beast", size: "tiny", cr: "0", ac: 11, initiative: 0, passive: 9, hp: "1d4-1", speeds: "walk 10", scores: "2 11 8 1 8 2", senses: "blindsight 10",
		attacks: []creatureAttack{{"sting", "Sting", 2, "1", "piercing", "effect/poison-damage 1d6"}}},
	{slug: "seahorse", file: "172", typ: "beast", size: "tiny", cr: "0", ac: 12, initiative: 1, passive: 12, hp: "1d4-1", speeds: "walk 5 swim 20", scores: "1 12 8 1 10 2", skills: "perception 2 stealth 5",
		traits: []string{"trait/water-breathing"}, other: []string{"bubble-dash"}},
	{slug: "spider", file: "173", typ: "beast", size: "tiny", cr: "0", ac: 12, initiative: 2, passive: 10, hp: "1d4-1", speeds: "walk 20 climb 20", scores: "2 14 8 1 10 2", skills: "stealth 4", senses: "darkvision 30",
		traits: []string{"trait/spider-climb", "trait/web-walker"}, attacks: []creatureAttack{{"bite", "Bite", 4, "1", "piercing", "effect/poison-damage 1d4"}}},
	{slug: "vulture", file: "175", typ: "beast", size: "medium", cr: "0", ac: 10, initiative: 0, passive: 13, hp: "1d8+1", speeds: "walk 10 fly 50", scores: "7 10 13 2 12 4", skills: "perception 3",
		traits: []string{"trait/pack-tactics"}, attacks: []creatureAttack{{"beak", "Beak", 2, "1d4", "piercing", ""}}},
	{slug: "weasel", file: "176", typ: "beast", size: "tiny", cr: "0", ac: 13, initiative: 3, passive: 13, hp: "1d4-1", speeds: "walk 30 climb 30", scores: "3 16 8 2 12 3", skills: "acrobatics 5 perception 3 stealth 5", senses: "darkvision 60",
		attacks: []creatureAttack{{"bite", "Bite", 5, "1", "piercing", ""}}},
	{slug: "imp", file: "165", typ: "fiend", size: "tiny", align: "Lawful Evil", cr: "1", ac: 13, initiative: 3, passive: 11, hp: "6d4+6", speeds: "walk 20 fly 40", scores: "6 17 13 11 12 14",
		skills: "deception 4 insight 3 stealth 5", senses: "darkvision 120", senseNote: "unimpeded by magical Darkness", languages: []string{"Common", "Infernal"}, tags: []string{"Devil"},
		resist: []string{"cold"}, immune: []string{"fire", "poison"}, condImmune: []string{"poisoned"}, traits: []string{"trait/magic-resistance"},
		attacks: []creatureAttack{{"sting", "Sting", 5, "1d6+3", "piercing", "effect/poison-damage 2d6"}}, other: []string{"invisibility", "shape-shift"},
		deferred: []string{"action/spellcasting", "spell/invisibility", "spellcasting/no-components", "spellcasting/charisma-ability"}},
	{slug: "pseudodragon", file: "170", typ: "dragon", size: "tiny", align: "Neutral Good", cr: "1/4", ac: 14, initiative: 2, passive: 15, hp: "3d4+3", speeds: "walk 15 fly 60", scores: "6 15 13 10 12 10",
		skills: "perception 5 stealth 4", senses: "blindsight 10 darkvision 60", languages: []string{"Understands Common and Draconic but can’t speak"},
		traits: []string{"trait/magic-resistance"}, multiattack: true, attacks: []creatureAttack{{"bite", "Bite", 4, "1d4+2", "piercing", ""}}, other: []string{"sting"},
		deferred: []string{"action/saving-throw", "save/con", "target/creature", "condition/poisoned", "effect/failure-by-five-or-more", "condition/unconscious", "effect/unconscious-ends-early"}},
	{slug: SphinxForm, file: "173", typ: "celestial", size: "tiny", align: "Lawful Good", cr: "1", ac: 13, initiative: 3, passive: 11, hp: "7d4+7", speeds: "walk 20 fly 40", scores: "6 17 13 15 12 11",
		skills: "arcana 4 religion 4 stealth 5", senses: "darkvision 60", languages: []string{"Celestial", "Common"}, resist: []string{"necrotic", "psychic", "radiant"}, traits: []string{"trait/magic-resistance"},
		attacks: []creatureAttack{{"rend", "Rend", 5, "1d4+3", "slashing", "effect/radiant-damage 2d6"}}, reactions: []string{"burst-of-ingenuity"}},
	{slug: VenomousSnakeForm, file: "175", typ: "beast", size: "tiny", cr: "1/8", ac: 12, initiative: 2, passive: 10, hp: "2d4", speeds: "walk 30 swim 30", scores: "2 15 11 1 10 3", senses: "blindsight 10",
		attacks: []creatureAttack{{"bite", "Bite", 4, "1d4+2", "piercing", "effect/poison-damage 1d6"}}},
}

// smallCreatureImplemented are the mechanic keys the records' profiles
// resolve. A record's required keys must be listed here or in its own
// deferred list.
var smallCreatureImplemented = []string{"action/melee-attack", "action/multiattack", "action/reaction", "action/special", "attack/advantage", "attack/advantage-against-target-missing-hit-points", "attack/advantage-with-nearby-ally",
	"check/wis-insight", "damage/fixed", "defense/condition-immunity", "defense/damage-immunity", "defense/damage-resistance", "effect/add-to-roll", "effect/bludgeoning-damage", "effect/breathe-air-and-water",
	"effect/breathe-only-underwater", "effect/charge-bludgeoning-damage", "effect/climb-without-check", "effect/equipment-not-transformed", "effect/fire-damage", "effect/ignore-web-restrictions",
	"effect/jump-distance-limits", "effect/jump-without-running-start", "effect/know-web-contacts", "effect/mimic-sounds", "effect/no-opportunity-attack-flying-out", "effect/no-opportunity-attack-leaving-reach",
	"effect/no-opportunity-attack-moving-out", "effect/no-opportunity-attacks", "effect/piercing-damage", "effect/poison-damage", "effect/radiant-damage", "effect/shape-shift", "effect/shapechange-form-limits", "effect/shed-light",
	"effect/slashing-damage", "limit/per-day", "monster/skills", "monster/stat-block", "movement/burrow", "movement/climb", "movement/fly", "movement/jump-uses-dexterity", "movement/squeeze", "movement/swim",
	"movement/swim-speed-move", "reaction/trigger", "requirement/ally-not-incapacitated", "requirement/ally-within-5-feet", "requirement/charge-distance", "requirement/underwater", "save/advantage-against-magic",
	"sense/blindsight", "sense/darkvision", "sense/darkvision-unimpeded-by-magical-darkness", "trait/agile", "trait/amphibious", "trait/compression", "trait/flyby", "trait/illumination", "trait/jumper",
	"trait/magic-resistance", "trait/mimicry", "trait/pack-tactics", "trait/spider-climb", "trait/standing-leap", "trait/water-breathing", "trait/web-walker"}

// Creature is a validated pinned record and its content revision.
type Creature struct {
	Slug    string
	Record  Monster
	Version string
}

var (
	creatureMu    sync.Mutex
	creatureCache = map[string]Creature{}
)

// SmallCreatureSlugs lists the pinned records in tracker order.
func SmallCreatureSlugs() []string {
	out := make([]string, len(smallCreatureSpecs))
	for i, s := range smallCreatureSpecs {
		out[i] = s.slug
	}
	return out
}

// SmallCreature returns the validated pinned record for slug. A record that
// differs from the printed stat block, lacks a mechanic key the profile runs
// or has one it does not is refused.
func SmallCreature(slug string) (Creature, error) {
	creatureMu.Lock()
	defer creatureMu.Unlock()
	if c, ok := creatureCache[slug]; ok {
		return c, nil
	}
	i := slices.IndexFunc(smallCreatureSpecs, func(s creatureSpec) bool { return s.slug == slug })
	if i < 0 {
		return Creature{}, fmt.Errorf("unsupported creature %q", slug)
	}
	spec := smallCreatureSpecs[i]
	data, err := smallCreatureData.ReadFile("testdata/monsters_" + spec.file + ".json")
	if err != nil {
		return Creature{}, err
	}
	catalogue, err := DecodeMonsters(bytes.NewReader(data))
	if err != nil {
		return Creature{}, err
	}
	for _, m := range catalogue.Monsters {
		if m.ID != spec.id() {
			continue
		}
		if err := spec.matches(m); err != nil {
			return Creature{}, err
		}
		encoded, err := json.Marshal(m)
		if err != nil {
			return Creature{}, err
		}
		c := Creature{Slug: slug, Record: m, Version: fmt.Sprintf("creature-%s-v1:%x", slug, sha256.Sum256(encoded))}
		creatureCache[slug] = c
		return c, nil
	}
	return Creature{}, fmt.Errorf("missing %s record", spec.id())
}

func (s creatureSpec) id() string {
	if s.typ == "beast" {
		return beastsPage + s.slug
	}
	return "srd-5.2.1:content/monsters/" + s.slug
}

// kv parses "walk 30 climb 30" into a map.
func kv(s string) map[string]int {
	out := map[string]int{}
	f := strings.Fields(s)
	for i := 0; i+1 < len(f); i += 2 {
		n, _ := strconv.Atoi(f[i+1])
		out[f[i]] = n
	}
	return out
}

// parseCreatureDice reads "1" (a fixed 1), "NdS", "NdS+M" or "NdS-M" as the
// record keeps it: the average, dice, sides and modifier.
func parseCreatureDice(s string) MonsterHP {
	count, rest, ok := strings.Cut(s, "d")
	if !ok {
		n, _ := strconv.Atoi(s)
		return MonsterHP{Average: n}
	}
	mod := 0
	if i := strings.IndexAny(rest, "+-"); i >= 0 {
		mod, _ = strconv.Atoi(rest[i:])
		rest = rest[:i]
	}
	n, _ := strconv.Atoi(count)
	sides, _ := strconv.Atoi(rest)
	return MonsterHP{Average: n*(sides+1)/2 + mod, Dice: n, Sides: sides, Modifier: mod}
}

// matches refuses a record that differs from the printed block.
func (s creatureSpec) matches(m Monster) error {
	bad := func(what string) error { return fmt.Errorf("%s %s is not the pinned stat block", m.Name, what) }
	size, align := s.size, s.align
	if align == "" {
		align = "Unaligned"
	}
	pb := 2
	switch {
	case m.ID != s.id() || m.Type != s.typ || !slices.Equal(m.Sizes, []string{size}) || m.Alignment != align:
		return bad("identity, type, size or alignment")
	case m.CR != s.cr || m.ProficiencyBonus != pb:
		return bad("Challenge Rating or Proficiency Bonus")
	case m.AC != s.ac || m.Initiative != (MonsterInitiative{s.initiative, 10 + s.initiative}):
		return bad("Armor Class or Initiative")
	case m.HP != parseCreatureDice(s.hp):
		return bad("Hit Points")
	case !maps.Equal(m.Speeds, kv(s.speeds)):
		return bad("speeds")
	case m.Senses.PassivePerception != s.passive || !maps.Equal(m.Senses.Special, kv(s.senses)) || (len(m.Senses.Notes) > 0) != (s.senseNote != ""):
		return bad("senses")
	case !maps.Equal(m.Skills, kv(s.skills)) && !(len(m.Skills) == 0 && s.skills == ""):
		return bad("skills")
	case !slices.Equal(m.Languages, orEmpty(s.languages)) || !slices.Equal(m.Gear, orEmpty(s.gear)) || !slices.Equal(m.Tags, s.tags) && (len(m.Tags) != 0 || len(s.tags) != 0):
		return bad("languages, gear or tags")
	case !slices.Equal(m.Resistances, s.resist) && !(len(m.Resistances) == 0 && len(s.resist) == 0), !slices.Equal(m.Immunities, s.immune) && !(len(m.Immunities) == 0 && len(s.immune) == 0),
		!slices.Equal(m.ConditionImmunities, s.condImmune) && !(len(m.ConditionImmunities) == 0 && len(s.condImmune) == 0), len(m.Vulnerabilities) != 0:
		return bad("defenses")
	case len(m.BonusActions) != 0 || m.Legendary != nil || m.Hover || m.Telepathy != 0:
		return bad("extra actions or senses")
	}
	if s.senseNote != "" && m.Senses.Notes["darkvision"] != s.senseNote {
		return bad("senses")
	}
	saves := kv(s.saves)
	for i, name := range formAbilityOrder {
		score := kv("x " + strings.Fields(s.scores)[i])["x"]
		mod := (score - 10) >> 1
		save, ok := saves[name]
		if !ok {
			save = mod
		}
		if m.Abilities[name] != (MonsterAbility{score, mod, save}) {
			return bad("ability " + name)
		}
	}
	if len(m.Traits) != len(s.traits) {
		return bad("traits")
	}
	for i, key := range s.traits {
		if m.Traits[i].Key != key {
			return bad("trait " + m.Traits[i].Key)
		}
	}
	ids := []string{}
	if s.multiattack {
		ids = append(ids, "multiattack")
	}
	for _, a := range s.attacks {
		ids = append(ids, a.id)
	}
	ids = append(ids, s.other...)
	got := []string{}
	for _, a := range m.Actions {
		got = append(got, a.ID)
	}
	if !slices.Equal(ids, got) || len(m.Reactions) != len(s.reactions) {
		return bad("actions")
	}
	for i, id := range s.reactions {
		if m.Reactions[i].ID != id {
			return bad("reactions")
		}
	}
	for _, want := range s.attacks {
		if err := want.matches(m); err != nil {
			return err
		}
	}
	implemented := map[string]bool{}
	for _, key := range slices.Concat(smallCreatureImplemented, s.deferred) {
		implemented[key] = true
	}
	if !m.availableWith(implemented) {
		return bad("mechanics")
	}
	return nil
}

func orEmpty(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func (want creatureAttack) matches(m Monster) error {
	bad := func(what string) error {
		return fmt.Errorf("%s %s %s is not the pinned attack", m.Name, want.name, what)
	}
	for _, a := range m.Actions {
		if a.ID != want.id {
			continue
		}
		at := a.Attack
		if a.Name != want.name || a.Key != "action/melee-attack" || at == nil {
			return bad("action")
		}
		if at.Kind != "melee" || at.Bonus != want.bonus || at.Reach != 5 || at.Range != 0 || at.LongRange != 0 || at.Damage != parseCreatureDice(want.dice) || at.DamageType != want.dtype {
			return bad("roll or damage")
		}
		if want.extra == "" {
			return nil
		}
		key, dice, _ := strings.Cut(want.extra, " ")
		for _, e := range a.Effects {
			if e.Key == key && e.Dice != nil && *e.Dice == parseCreatureDice(dice) {
				return nil
			}
		}
		return bad("extra damage")
	}
	return bad("is missing")
}

// CreatureAttackContext is what one attack roll's trusted caller knows.
// Zero values assert nothing: no ally for Pack Tactics, no Hit Points for the
// Piranha and no charge for the Goat.
type CreatureAttackContext struct {
	ArmorClass int
	Target     IncomingAttack
	// Ally is a creature on the attacker's side ruled near the target.
	Ally *PackAlly
	// TargetHP and TargetMaxHP are the target's Hit Points, both set or both 0.
	TargetHP, TargetMaxHP int
	// ChargedFeet is how far a Goat moved straight toward the target
	// immediately before the hit.
	ChargedFeet int
}

// PackAlly is the ruled fact Pack Tactics reads.
type PackAlly struct {
	DistanceFeet  int
	Incapacitated bool
}

// The Goat's Ram deals more after a straight 20-foot charge.
const GoatChargeFeet = 20

// Advantage labels.
const (
	PackTacticsAdvantage = "Pack Tactics: an ally within 5 feet of the target that isn't Incapacitated"
	PiranhaBiteAdvantage = "Bite: the target doesn't have all its Hit Points"
)

func (c Creature) attack(id string) (MonsterAction, error) {
	for _, a := range c.Record.Actions {
		if a.ID == id && a.Attack != nil {
			return a, nil
		}
	}
	return MonsterAction{}, fmt.Errorf("unsupported %s action %q", c.Record.Name, id)
}

// ResolveCreatureAttack rolls one attack of a pinned creature at an actual
// target Armor Class. The second result is the separate damage part some
// attacks add (a Scorpion's poison); it is not in the receipt's Damage.
func ResolveCreatureAttack(slug, version, actionID string, ctx CreatureAttackContext, dice Dice) (*AttackReceipt, *ExtraDamage, error) {
	c, err := SmallCreature(slug)
	if err != nil {
		return nil, nil, err
	}
	if c.Version != version {
		return nil, nil, fmt.Errorf("unsupported %s revision", c.Record.Name)
	}
	a, err := c.attack(actionID)
	if err != nil {
		return nil, nil, err
	}
	if ctx.ArmorClass < 1 || dice == nil || (ctx.TargetHP != 0 && (ctx.TargetMaxHP < 1 || ctx.TargetHP > ctx.TargetMaxHP)) {
		return nil, nil, fmt.Errorf("a creature attack needs an actual target")
	}
	at := a.Attack
	target := ctx.Target
	target.Advantage = slices.Clone(target.Advantage)
	if c.packTactics(ctx.Ally) {
		target.Advantage = append(target.Advantage, PackTacticsAdvantage)
	}
	if slices.ContainsFunc(a.Effects, func(e MonsterMechanic) bool { return e.Key == "attack/advantage-against-target-missing-hit-points" }) && ctx.TargetMaxHP > 0 && ctx.TargetHP < ctx.TargetMaxHP {
		target.Advantage = append(target.Advantage, PiranhaBiteAdvantage)
	}
	count, sides, modifier := at.Damage.Dice, at.Damage.Sides, at.Damage.Modifier
	if count == 0 {
		modifier = at.Damage.Average
	}
	if charge := c.chargeDice(a); charge != nil && ctx.ChargedFeet >= GoatChargeFeet {
		count, sides, modifier = charge.Dice, charge.Sides, charge.Modifier
	}
	r, err := resolveAttackRollN("srd-5.2.1", a.Name, derived(term(c.Record.Name+" "+a.Name+" attack", at.Bonus, "monsters/"+slug)), modifier, count, sides, at.DamageType, ctx.ArmorClass, target, dice)
	if err != nil {
		return nil, nil, err
	}
	r.SourceIDs = targetSources(r, c.Record.ID)
	if r.Outcome == "miss" {
		return r, nil, nil
	}
	var extra *ExtraDamage
	for _, e := range a.Effects {
		if (e.Key != "effect/poison-damage" && e.Key != "effect/radiant-damage") || e.Dice == nil {
			continue
		}
		n := e.Dice.Dice
		if r.Outcome == "critical-hit" {
			n *= 2
		}
		extra = &ExtraDamage{Dice: []int{}, DamageType: strings.TrimSuffix(strings.TrimPrefix(e.Key, "effect/"), "-damage")}
		for i := 0; i < n; i++ {
			v := dice.Intn(e.Dice.Sides)
			if v < 0 || v >= e.Dice.Sides {
				return nil, nil, fmt.Errorf("invalid damage die")
			}
			extra.Dice = append(extra.Dice, v+1)
			extra.Damage += v + 1
		}
	}
	return r, extra, nil
}

// chargeDice are the Goat's charge damage dice, or nil.
func (c Creature) chargeDice(a MonsterAction) *MonsterHP {
	for _, e := range a.Effects {
		if e.Key == "effect/charge-bludgeoning-damage" {
			return e.Dice
		}
	}
	return nil
}

// ResolveCreatureMultiattack makes every attack of a Multiattack in its
// printed order. Only the Pseudodragon has one: two Bites, never the Sting.
func ResolveCreatureMultiattack(slug, version string, ctx CreatureAttackContext, dice Dice) ([]*AttackReceipt, error) {
	c, err := SmallCreature(slug)
	if err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(c.Record.Actions, func(a MonsterAction) bool { return a.ID == "multiattack" }) || slug != "pseudodragon" {
		return nil, fmt.Errorf("%s has no Multiattack", c.Record.Name)
	}
	out := []*AttackReceipt{}
	for range 2 {
		r, _, err := ResolveCreatureAttack(slug, version, "bite", ctx, dice)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}
