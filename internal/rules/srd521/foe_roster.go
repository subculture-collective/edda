package srd521

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// The foe roster (docs/foe-roster.md; SRD 5.2.1 PDF pp. 287-288, 304, 316,
// 325-326 and 341; adapted, see Attribution): the pinned stat blocks an encounter can
// field besides the Bandit and the Wolf and Brown Bear. Each record is checked
// against its printed numbers, so a drifted record fails closed before any
// roll. Every mechanic a record prints is either played here or listed as
// retained and never run.
//
//   - Skeleton (Undead): Shortsword and Shortbow.
//   - Lemure (Fiend): Vile Slime. Hellish Restoration only acts in the Nine
//     Hells, so it is retained.
//   - Priest Acolyte (Humanoid): Radiant Flame, and Divine Aid's Healing Word
//     on itself, which a player's Counterspell can interrupt. Its Mace (two
//     damage types), Spellcasting (Light, Thaumaturgy) and Divine Aid's Bless
//     and Sanctuary are retained.
//   - Zombie (Undead): Slam and Undead Fortitude (zombie.go).
//   - Ghoul (Undead): Bite (a second damage type) and Claw (a Constitution
//     save for Paralyzed). Multiattack is two Bites.
//   - Ghast (Undead): Bite (a second damage type), Claw (a Constitution save
//     for Paralyzed) and Stench.
//   - Wight (Undead): Necrotic Sword and Necrotic Bow, two with Multiattack,
//     one replaceable by Life Drain (wight.go), and Sunlight Sensitivity.
//     Raising a slain Humanoid as a Zombie is retained.
//   - Imp (Fiend): Sting (a second damage type) and Magic Resistance.
//   - Cultist Fanatic (Humanoid): Pact Blade (a second damage type) and
//     Spellcasting's Hold Person on the player, which a Counterspell can
//     interrupt. Light, Thaumaturgy, Command and Spiritual Weapon are
//     retained.
//   - Animated Armor (Construct): Slam, twice with Multiattack.

//go:embed testdata/monsters_166.json
var monsters166JSON []byte

//go:embed testdata/monsters_170.json
var monsters170JSON []byte

//go:embed testdata/monsters_153.json
var monsters153JSON []byte

//go:embed testdata/monsters_160.json
var monsters160JSON []byte

//go:embed testdata/monsters_168.json
var mummyMonstersJSON []byte

//go:embed testdata/monsters_173.json
var spriteMonstersJSON []byte

// Roster slugs.
const (
	FoeSkeleton       = "skeleton"
	FoeLemure         = "lemure"
	FoePriestAcolyte  = "priest-acolyte"
	FoeZombie         = "zombie"
	FoeGhoul          = "ghoul"
	FoeGhast          = "ghast"
	FoeImp            = "imp"
	FoeQuasit         = "quasit"
	FoeVenomousSnake  = VenomousSnakeForm
	FoeCultistFanatic = "cultist-fanatic"
	FoeAnimatedArmor  = "animated-armor"
	FoeMummy          = "mummy"
	FoeSprite         = "sprite"
	FoePseudodragon   = "pseudodragon"
	FoeWight          = "wight"
)

// GhoulSource and GhastSource are the sources of the conditions a Ghoul's and
// a Ghast's traits give.
const (
	GhoulSource = prefix + "monsters/ghoul"
	GhastSource = prefix + "monsters/ghast"
)

// FoeProfile is the npcs.properties.srd521_target profile of a roster foe.
const FoeProfile = "stat-block-v1"

// FoeStatBlock is a roster foe's pinned record: its slug and the content
// revision the ruling was made against. It carries no HP or tactics.
type FoeStatBlock struct {
	Slug    string `json:"slug"`
	Version string `json:"version"`
	Size    string `json:"size,omitempty"`
	// Form is a Quasit's current Shape-Shift form, or "" in its true form.
	Form string `json:"form,omitempty"`
	// Kept is what a creature keeps of its own under the stat block of a Beast it
	// was turned into (polymorph.go), empty for a creature in its own shape.
	Kept KeptStatistics `json:"kept,omitzero"`
	// Copy is the Hit Point maximum of a creature that Simulacrum made (service_spells.go),
	// or 0 for any other.
	Copy int `json:"copy,omitempty"`
	// Training is the skill a Commoner is trained in, or "" (consumed_forms.go).
	Training string `json:"training,omitempty"`
}

// FoeRosterSlugs lists the roster.
func FoeRosterSlugs() []string {
	return []string{FoeSkeleton, FoeLemure, FoePriestAcolyte, FoeZombie, FoeGhoul, FoeGhast, FoeImp, FoeQuasit, FoeVenomousSnake, FoeCultistFanatic, FoeAnimatedArmor, FoeMummy, FoeSprite, FoeWight, FoePseudodragon}
}

// foeImplemented are the mechanic keys each roster profile plays or retains.
var foeImplemented = map[string][]string{
	FoeMummy: {"monster/stat-block", "defense/damage-vulnerability", "defense/damage-immunity", "defense/condition-immunity", "sense/darkvision",
		"action/saving-throw", "save/wis", "target/creature", "condition/frightened", "save/success-immunity",
		"action/multiattack", "multiattack/additional-action", "action/melee-attack", "effect/bludgeoning-damage", "effect/necrotic-damage", "requirement/target-creature",
		"effect/curse", "effect/die-at-zero-hit-points",
		// What the curse does while it lasts, retained.
		"effect/no-hit-point-recovery", "effect/hit-point-maximum-no-reset", "effect/hit-point-maximum-reduction"},
	FoeQuasit: {"monster/stat-block", "monster/skills", "defense/damage-resistance", "defense/damage-immunity", "defense/condition-immunity", "sense/darkvision", "trait/magic-resistance", "save/advantage-against-magic", "action/melee-attack", "effect/slashing-damage", "condition/poisoned",
		"action/special", "action/spellcasting", "spell/invisibility", "spellcasting/no-components", "spellcasting/charisma-ability", "action/saving-throw", "limit/per-day", "save/wis", "target/creature", "condition/frightened", "save/repeat", "save/automatic-success", "effect/shape-shift", "effect/shapechange-form-limits", "effect/equipment-not-transformed"},
	FoeSprite: {"monster/stat-block", "monster/skills", "action/melee-attack", "effect/piercing-damage",
		// The Fly Speed is retained source data.
		"movement/fly", "action/ranged-attack", "damage/fixed", "condition/charmed", "action/saving-throw", "save/cha", "target/creature", "save/automatic-failure", "effect/know-emotions-and-alignment",
		"action/special", "action/spellcasting", "spell/invisibility", "spellcasting/no-components", "spellcasting/charisma-ability"},

	FoeLemure: {"monster/stat-block", "defense/damage-resistance", "defense/damage-immunity", "defense/condition-immunity", "sense/darkvision", "sense/darkvision-unimpeded-by-magical-darkness",
		"action/melee-attack", "effect/poison-damage",
		// Hellish Restoration, retained.
		"trait/hellish-restoration", "effect/revive", "effect/revival-delay", "requirement/not-killed-under-bless", "requirement/remains-not-sprinkled-with-holy-water", "spell/bless"},
	FoePriestAcolyte: {"monster/stat-block", "monster/skills", "action/ranged-attack", "effect/radiant-damage", "action/bonus-action", "action/special", "limit/per-day", "spell/healing-word",
		// The Mace, Spellcasting and Divine Aid's other spells, retained.
		"action/melee-attack", "effect/bludgeoning-damage", "action/spellcasting", "spellcasting/at-will", "spell/light", "spell/thaumaturgy", "spell/bless", "spell/sanctuary"},
	FoeGhoul: {"monster/stat-block", "defense/damage-immunity", "defense/condition-immunity", "sense/darkvision", "action/multiattack", "action/melee-attack",
		"effect/piercing-damage", "effect/necrotic-damage", "effect/slashing-damage", "requirement/target-not-undead-or-elf", "save/con", "condition/paralyzed"},
	FoeGhast: {"monster/stat-block", "defense/damage-resistance", "defense/damage-immunity", "defense/condition-immunity", "sense/darkvision",
		"action/melee-attack", "effect/piercing-damage", "effect/necrotic-damage",
		"trait/stench", "save/con", "area/emanation", "target/creatures-starting-turn-in-area", "condition/poisoned", "save/success-immunity",
		"effect/slashing-damage", "requirement/target-non-undead", "condition/paralyzed"},
	FoeWight: {"monster/stat-block", "monster/skills", "defense/damage-resistance", "defense/damage-immunity", "defense/condition-immunity", "sense/darkvision",
		"trait/sunlight-sensitivity", "requirement/in-sunlight", "check/disadvantage", "attack/disadvantage",
		"action/multiattack", "multiattack/any-combination", "multiattack/replace-attack", "action/melee-attack", "action/ranged-attack",
		"effect/slashing-damage", "effect/piercing-damage", "effect/necrotic-damage",
		"action/saving-throw", "save/con", "target/creature", "effect/hit-point-maximum-reduction",
		// Raising a Humanoid Life Drain slew as a Zombie, retained.
		"effect/rise-as-zombie", "limit/controlled-zombies"},
	FoeAnimatedArmor: {"monster/stat-block", "defense/damage-immunity", "defense/condition-immunity", "sense/blindsight", "action/multiattack", "action/melee-attack", "effect/bludgeoning-damage"},
	FoeCultistFanatic: {"monster/stat-block", "monster/skills", "action/melee-attack", "effect/slashing-damage", "effect/necrotic-damage", "action/spellcasting", "spellcasting/spell-attack-bonus", "spellcasting/at-will", "limit/per-day",
		"spell/hold-person",
		// Light, Thaumaturgy, Command and Spiritual Weapon, retained.
		"spell/light", "spell/thaumaturgy", "spell/command", "action/bonus-action", "action/special", "spell/spiritual-weapon"},
}

// lemureSpec is the Lemure's printed block (PDF p. 304).
var lemureSpec = creatureSpec{slug: FoeLemure, file: "166", typ: "fiend", size: "medium", align: "Lawful Evil", cr: "0", ac: 9, initiative: -3, passive: 10, hp: "2d8", speeds: "walk 20", scores: "10 5 11 1 11 3",
	senses: "darkvision 120", senseNote: "unimpeded by magical Darkness", languages: []string{"Understands Infernal but can’t speak"}, tags: []string{"Devil"},
	resist: []string{"cold"}, immune: []string{"fire", "poison"}, condImmune: []string{"charmed", "frightened", "poisoned"}, traits: []string{"trait/hellish-restoration"},
	attacks: []creatureAttack{{"vile-slime", "Vile Slime", 2, "1d4", "poison", ""}}}

// ghoulSpec and animatedArmorSpec are the printed blocks of PDF p. 288 and
// p. 259.
var ghoulSpec = creatureSpec{slug: FoeGhoul, file: "160", typ: "undead", size: "medium", align: "Chaotic Evil", cr: "1", ac: 12, initiative: 2, passive: 10, hp: "5d8", speeds: "walk 30", scores: "13 15 10 7 10 6",
	senses: "darkvision 60", languages: []string{"Common"}, immune: []string{"poison"}, condImmune: []string{"charmed", "exhaustion", "poisoned"}, multiattack: true,
	attacks: []creatureAttack{{"bite", "Bite", 4, "1d6+2", "piercing", "effect/necrotic-damage 1d6"}, {"claw", "Claw", 4, "1d4+2", "slashing", ""}}}

// ghastSpec is the distinct Ghast source (PDF p. 287). It is not a Ghoul:
// its Wisdom save is proficient, Necrotic is a resistance, and it has no
// Multiattack.
var ghastSpec = creatureSpec{slug: FoeGhast, file: "160", typ: "undead", size: "medium", align: "Chaotic Evil", cr: "2", ac: 13, initiative: 3, passive: 10, hp: "8d8", speeds: "walk 30", scores: "16 17 10 11 10 8", saves: "wis 2",
	senses: "darkvision 60", languages: []string{"Common"}, resist: []string{"necrotic"}, immune: []string{"poison"}, condImmune: []string{"charmed", "exhaustion", "poisoned"}, traits: []string{"trait/stench"},
	attacks: []creatureAttack{{"bite", "Bite", 5, "1d8+3", "piercing", "effect/necrotic-damage 2d8"}, {"claw", "Claw", 5, "2d6+3", "slashing", ""}}}

var animatedArmorSpec = creatureSpec{slug: FoeAnimatedArmor, file: "153", typ: "construct", size: "medium", cr: "1", ac: 18, initiative: 2, passive: 6, hp: "6d8+6", speeds: "walk 25", scores: "14 11 13 1 3 1",
	senses: "blindsight 60", immune: []string{"poison", "psychic"}, condImmune: []string{"charmed", "deafened", "exhaustion", "frightened", "paralyzed", "petrified", "poisoned"}, multiattack: true,
	attacks: []creatureAttack{{"slam", "Slam", 4, "1d6+2", "bludgeoning", ""}}}

// FoeRecord returns the validated pinned record for a roster slug, or any other stat
// block as Edda plays it (creature_forms.go), and its content revision.
func FoeRecord(slug string) (Monster, string, error) {
	var data []byte
	switch slug {
	case FoeSkeleton:
		return SkeletonRecord()
	case FoeMummy:
		data = mummyMonstersJSON
	case FoeLemure:
		data = monsters166JSON
	case FoePriestAcolyte, FoeQuasit:
		data = monsters170JSON
	case FoeZombie:
		return ZombieRecord()
	case FoeVenomousSnake:
		c, err := SmallCreature(VenomousSnakeForm)
		if err != nil {
			return Monster{}, "", err
		}
		// The second part is Poison damage of the hit, not a save or
		// condition rider. Refuse an unrecognized version of the action.
		if len(c.Record.Actions) != 1 || c.Record.Actions[0].Save != nil || len(c.Record.Actions[0].Effects) != 2 || c.Record.Actions[0].Effects[0].Key != "effect/piercing-damage" || c.Record.Actions[0].Effects[1].Key != "effect/poison-damage" {
			return Monster{}, "", fmt.Errorf("unsupported Venomous Snake Bite")
		}
		return c.Record, c.Version, nil
	case FoeImp, FoePseudodragon:
		c, err := SmallCreature(slug)
		return c.Record, c.Version, err
	case FoeGhoul, FoeGhast:
		data = monsters160JSON
	case FoeCultistFanatic:
		data = monsters157JSON
	case FoeAnimatedArmor:
		data = monsters153JSON
	case FoeSprite:
		data = spriteMonstersJSON
	case FoeWight:
		data = monsters177JSON
	default:
		f, err := CreatureFormRecord(slug)
		return f.Monster, f.Revision, err
	}
	c, err := DecodeMonsters(bytes.NewReader(data))
	if err != nil {
		return Monster{}, "", err
	}
	implemented := map[string]bool{}
	for _, key := range foeImplemented[slug] {
		implemented[key] = true
	}
	for _, m := range c.Monsters {
		if m.ID != prefix+"monsters/"+slug {
			continue
		}
		ok := m.availableWith(implemented)
		switch slug {
		case FoeMummy:
			ok = ok && mummyShape(m)
		case FoeLemure:
			// matches checks the keys against the small-creature list; the
			// profile's own list is checked above.
			spec := lemureSpec
			spec.deferred = foeImplemented[FoeLemure]
			ok = ok && spec.matches(m) == nil
		case FoePriestAcolyte:
			ok = ok && priestAcolyteShape(m)
		case FoeQuasit:
			ok = ok && quasitShape(m)
		case FoeGhoul:
			spec := ghoulSpec
			spec.deferred = foeImplemented[FoeGhoul]
			ok = ok && spec.matches(m) == nil && ghoulClaw(m)
		case FoeGhast:
			ok = ok && ghastShape(m)
		case FoeAnimatedArmor:
			spec := animatedArmorSpec
			spec.deferred = foeImplemented[FoeAnimatedArmor]
			ok = ok && spec.matches(m) == nil
		case FoeCultistFanatic:
			ok = ok && cultistFanaticShape(m)
		case FoeSprite:
			ok = ok && spriteShape(m)
		case FoeWight:
			ok = ok && wightShape(m)
		}
		if !ok {
			return Monster{}, "", fmt.Errorf("unsupported %s mechanics", m.Name)
		}
		encoded, err := json.Marshal(m)
		if err != nil {
			return Monster{}, "", err
		}
		return m, fmt.Sprintf("%s-v1:%x", slug, sha256.Sum256(encoded)), nil
	}
	return Monster{}, "", fmt.Errorf("missing %s record", slug)
}

// priestAcolyteShape is the exact block of PDF p. 316: Medium or Small
// Humanoid (Cleric), Neutral, AC 13, HP 11 (2d8 + 2), Speed 30, Initiative +0,
// the six scores, Medicine +4 and Religion +2, Passive Perception 12, Common,
// Chain Shirt, Holy Symbol and Mace, challenge 1/4 with a +2 bonus, the Mace,
// Radiant Flame and Spellcasting actions, and Divine Aid (1/Day).
func priestAcolyteShape(m Monster) bool {
	scores := map[string]int{"str": 14, "dex": 10, "con": 12, "int": 10, "wis": 14, "cha": 11}
	for name, score := range scores {
		a, ok := m.Abilities[name]
		if !ok || a.Score != score || a.Modifier != (score-10)>>1 || a.Save != a.Modifier {
			return false
		}
	}
	if len(m.Actions) != 3 || m.Actions[0].ID != "mace" || m.Actions[1].ID != "radiant-flame" || m.Actions[2].ID != "spellcasting" || len(m.BonusActions) != 1 || m.BonusActions[0].ID != "divine-aid" {
		return false
	}
	flame, aid := m.Actions[1].Attack, m.BonusActions[0]
	return m.Type == "humanoid" && slices.Equal(m.Sizes, []string{"medium", "small"}) && m.Alignment == "Neutral" && m.AC == 13 && m.HP == MonsterHP{Average: 11, Dice: 2, Sides: 8, Modifier: 2} &&
		maps.Equal(m.Speeds, map[string]int{"walk": 30}) && m.Initiative == (MonsterInitiative{0, 10}) && m.Senses.PassivePerception == 12 && len(m.Senses.Special) == 0 &&
		maps.Equal(m.Skills, map[string]int{"medicine": 4, "religion": 2}) && slices.Equal(m.Languages, []string{"Common"}) && slices.Equal(m.Gear, []string{"Chain Shirt", "Holy Symbol", "Mace"}) &&
		m.CR == "1/4" && m.ProficiencyBonus == 2 && slices.Equal(m.Tags, []string{"Cleric"}) && len(m.Traits) == 0 && len(m.Reactions)+len(m.LegendaryActions) == 0 && m.Legendary == nil &&
		len(m.Vulnerabilities)+len(m.Resistances)+len(m.Immunities)+len(m.ConditionImmunities) == 0 &&
		flame != nil && m.Actions[1].Key == "action/ranged-attack" && flame.Kind == "ranged" && flame.Bonus == 4 && flame.Range == 60 && flame.LongRange == 60 &&
		flame.Damage == (MonsterHP{Average: 7, Dice: 2, Sides: 6}) && flame.DamageType == "radiant" &&
		aid.Uses != nil && aid.Uses.PerDay == 1 && strings.Contains(aid.Text, "Healing Word") && m.Actions[2].Spellcasting != nil && m.Actions[2].Spellcasting.Ability == "wis"
}

// Record validates the revision before any roll.
func (p FoeStatBlock) Record() (Monster, error) {
	if p.Kept.Type != "" {
		return p.shapeRecord()
	}
	m, version, err := FoeRecord(p.Slug)
	if err != nil {
		return Monster{}, err
	}
	if p.Version != version || p.Slug == FoeMummy && !slices.Contains(m.Sizes, p.Size) || p.Slug != FoeMummy && p.Size != "" ||
		p.Form != "" && (p.Form == FoeTrueForm || shiftForms[p.Slug][p.Form].walk == 0) {
		return Monster{}, fmt.Errorf("unsupported %s revision", m.Name)
	}
	if p.Training != "" {
		var trained bool
		if m, trained, err = (CommonerTraining{p.Training}).Trained(m); err != nil {
			return Monster{}, err
		}
		if !trained {
			return Monster{}, fmt.Errorf("%s has no Training", m.Name)
		}
	}
	if p.Copy != 0 {
		return p.copyRecord(m)
	}
	return m, nil
}

// shapeRecord is the creature a spell turned this one into, with the creature type and
// Hit Points it keeps.
func (p FoeStatBlock) shapeRecord() (Monster, error) {
	f, err := ShapeFormRecord(p.Slug)
	if err != nil {
		return Monster{}, err
	}
	m := withMind(f.Monster, p.Kept.Mind)
	if p.Version != f.Revision || p.Size != "" || p.Form != "" {
		return Monster{}, fmt.Errorf("unsupported %s revision", m.Name)
	}
	m.Type, m.HP = p.Kept.Type, p.Kept.HP
	return m, nil
}

// Shape is the creature a spell turned this one into, or nil.
func (p *FoeStatBlock) Shape() *CreatureForm {
	if p == nil || p.Kept.Type == "" {
		return nil
	}
	f, err := ShapeFormRecord(p.Slug)
	if err != nil {
		return nil
	}
	return &f
}

// Body is the stat block that says what the creature does in a fight: the Beast a spell
// turned it into, or its own when it isn't on the roster, whose foes have their own rules.
func (p *FoeStatBlock) Body() *CreatureForm {
	if p == nil {
		return nil
	}
	if f := p.Shape(); f != nil || foeAttacks[p.Slug] != nil {
		return f
	}
	f, err := CreatureFormRecord(p.Slug)
	if err != nil {
		return nil
	}
	return &f
}

// foeAttacks are the attacks each roster foe makes, in the order its turn
// tries them.
var foeAttacks = map[string][]string{
	FoeSkeleton:       {SkeletonShortsword, SkeletonShortbow},
	FoeLemure:         {"vile-slime"},
	FoePriestAcolyte:  {"radiant-flame"},
	FoeZombie:         {"slam"},
	FoeGhoul:          {"claw", "bite"},
	FoeGhast:          {"claw", "bite"},
	FoeImp:            {"sting"},
	FoeQuasit:         {QuasitRend},
	FoeVenomousSnake:  {"bite"},
	FoeCultistFanatic: {"pact-blade"},
	FoeAnimatedArmor:  {"slam"},
	FoeSprite:         {SpriteNeedleSword, SpriteEnchantingBow},
	FoePseudodragon:   {"bite"},
	FoeWight:          {WightSword, WightBow},
	FoeMummy:          {MummyRottingFist},
}

// foeMultiattack is how many times a foe makes an attack when it picks it:
// the Ghoul's Multiattack is two Bites, the Animated Armor's two Slams, the
// Wight's two Necrotic Swords or two Necrotic Bows and the Mummy's two Rotting
// Fists, with which it also uses Dreadful Glare.
var foeMultiattack = map[string]map[string]int{
	FoeGhoul:         {"bite": 2},
	FoeAnimatedArmor: {"slam": 2},
	FoeWight:         {WightSword: 2, WightBow: 2},
	FoePseudodragon:  {"bite": 2},
	FoeMummy:         {MummyRottingFist: 2},
}

// AttackCount is how many attacks the foe makes with its Attack action when
// it picks attack id: one, or its Multiattack's count.
func (p FoeStatBlock) AttackCount(id string) int {
	if p.Body() != nil {
		return len(p.ActionSequence(id, false))
	}
	return max(1, foeMultiattack[p.Slug][id])
}

// FoeAttack is one played attack of the foe's record.
func (p FoeStatBlock) FoeAttack(id string) (Monster, MonsterAction, error) {
	m, err := p.Record()
	if err != nil {
		return Monster{}, MonsterAction{}, err
	}
	if slices.Contains(p.Attacks(), id) {
		for _, a := range m.Actions {
			if a.ID == id && a.Attack != nil {
				return m, a, nil
			}
		}
	}
	return Monster{}, MonsterAction{}, fmt.Errorf("unsupported %s action", m.Name)
}

// Attacks lists the foe's played attacks in the order its turn tries them.
func (p FoeStatBlock) Attacks() []string {
	if f := p.Body(); f != nil {
		return f.attackIDs()
	}
	return slices.Clone(foeAttacks[p.Slug])
}

// FoeReach is the farthest a foe's played attacks reach without
// Disadvantage: the longest melee reach or normal range. Its turn approaches
// until the player is within it. A creature that isn't on the roster comes close enough
// for every attack of the strongest thing it does.
func (p FoeStatBlock) FoeReach() (int, error) {
	reach := 0
	if f := p.Body(); f != nil {
		return f.foeReach(), nil
	}
	for _, id := range p.Attacks() {
		_, a, err := p.FoeAttack(id)
		if err != nil {
			return 0, err
		}
		reach = max(reach, a.Attack.Reach, a.Attack.Range)
	}
	return reach, nil
}

// FoeAttackLegal reports an attack the foe makes at distanceFeet without
// Disadvantage: a melee attack within its reach, or a ranged attack beyond 5
// feet and within normal range. A ranged attack within 5 feet of the player
// needs a ruling Edda does not make.
func FoeAttackLegal(a MonsterAction, distanceFeet int) bool {
	w := a.Attack
	if w.Kind == "melee" {
		return distanceFeet <= w.Reach
	}
	reach := w.Range
	// The Enchanting Bow is also played at long range, with Disadvantage.
	if a.ID == SpriteEnchantingBow {
		reach = w.LongRange
	}
	return distanceFeet > 5 && distanceFeet <= reach
}

// ResolveFoeAttack rolls one played attack of a roster foe at a target within
// its reach or normal range: the record's own bonus and damage.
func ResolveFoeAttack(p FoeStatBlock, actionID string, armorClass, distanceFeet int, target IncomingAttack, dice Dice) (*AttackReceipt, error) {
	m, a, err := p.FoeAttack(actionID)
	if err != nil {
		return nil, err
	}
	if armorClass < 1 || dice == nil || distanceFeet < 0 {
		return nil, fmt.Errorf("a foe attack needs an actual target")
	}
	if !FoeAttackLegal(a, distanceFeet) {
		return nil, fmt.Errorf("%s %s can't reach the target", m.Name, a.Name)
	}
	w := a.Attack
	if actionID == SpriteEnchantingBow && distanceFeet > w.Range {
		target.Disadvantage = append(slices.Clone(target.Disadvantage), "Long range")
	}
	var rider FormRider
	if f := p.Body(); f != nil {
		rider = f.Rider(actionID)
		shaped, facts := rider.weapon(*w, target)
		w, target = &shaped, facts
	}
	// Fixed damage, such as the Enchanting Bow's 1, has no dice.
	damage := w.Damage.Modifier
	if w.Damage.Dice == 0 {
		damage = w.Damage.Average
	}
	modifier := derived(term(m.Name+" "+a.Name+" attack", w.Bonus, "monsters/"+p.Slug))
	if target.Shaped != nil {
		modifier = withExhaustion(target.Shaped, modifier)
	}
	r, err := resolveAttackRollN("srd-5.2.1", a.Name, modifier, damage, w.Damage.Dice, w.Damage.Sides, w.DamageType, armorClass, target, dice)
	if err != nil {
		return nil, err
	}
	r.SourceIDs = targetSources(r, m.ID)
	if err := rollFoeExtras(p, actionID, r, dice); err != nil {
		return nil, err
	}
	if err := rider.land(r, target.Struck, dice); err != nil {
		return nil, err
	}
	return r, nil
}

// FoeStrengthAttack reports a played attack that uses Strength.
func FoeStrengthAttack(p FoeStatBlock, actionID string) bool {
	m, a, err := p.FoeAttack(actionID)
	return err == nil && MonsterStrengthAttack(m, a.Attack)
}

// StatBlockDamage is the damage a stat block takes from one instance after
// its own defenses: none with Immunity, doubled with Vulnerability. A
// Resistance is returned as a source for ApplyResistance, which halves once
// however many sources apply.
func StatBlockDamage(m Monster, damageType string, amount int) (int, []ResistanceSource) {
	switch t := strings.ToLower(damageType); {
	case slices.Contains(m.Immunities, t):
		return 0, nil
	case slices.Contains(m.Vulnerabilities, t):
		return amount * 2, nil
	case slices.Contains(m.Resistances, t):
		return amount, []ResistanceSource{{ID: "stat-block:" + t, DamageType: t, Name: m.Name + " Resistance", Origin: m.ID, Ends: "never"}}
	}
	return amount, nil
}

// FoeHealingWord is the Priest Acolyte's Divine Aid: Healing Word on itself,
// once a day, as a Bonus Action. It is cast only while the Acolyte is missing
// Hit Points. The spell's Verbal component is what a Counterspell sees.
const FoeHealingWord = "divine-aid-healing-word"

// DivineAidKey records on a creature when it spent that use.
const DivineAidKey = "srd521_divine_aid"

// FoeCastsHealingWord reports a roster foe that casts Healing Word on itself
// this turn: a Priest Acolyte below its Hit Point maximum with Divine Aid
// unspent.
func FoeCastsHealingWord(p FoeStatBlock, hp, maxHP int, spent bool) bool {
	return p.Slug == FoePriestAcolyte && !spent && hp > 0 && hp < maxHP
}

// FoeSpellReceipt is the public account of a foe's spell: whether a
// Counterspell interrupted it, the foe's Constitution save against it and,
// when it resolved, the healing.
type FoeSpellReceipt struct {
	RulesVersion string `json:"rules_version"`
	Kind         string `json:"kind"`
	Caster       string `json:"caster"`
	CasterID     string `json:"caster_id"`
	Spell        string `json:"spell"`
	// Countered says the spell dissipated with no effect.
	Countered bool `json:"countered"`
	// Stone is the Ioun Stone that canceled it, if one did.
	Stone string `json:"stone,omitempty"`
	// Save is the caster's Constitution save against a Counterspell.
	Save *FoeSaveRoll `json:"save,omitempty"`
	// Target and TargetID are also Magic Missile's. Darts is how many it makes, and
	// Shielded what kept them from harming the target. Otherwise Dice are their d4s,
	// and Damage and what follows is what the target took.
	Darts      int                `json:"darts,omitempty"`
	Shielded   string             `json:"shielded,omitempty"`
	Damage     int                `json:"damage,omitempty"`
	DamageType string             `json:"damage_type,omitempty"`
	Resistance *ResistanceReceipt `json:"resistance,omitempty"`
	ZeroHP     *ZeroHPReceipt     `json:"zero_hp,omitempty"`
	Effects    []*EffectReceipt   `json:"effects,omitempty"`
	// Target, TargetID and TargetSave are Hold Person's victim and its Wisdom
	// save against the foe's spell save DC, rolled when the spell resolved. Held
	// says the save failed and the target is Paralyzed.
	Target     string    `json:"target,omitempty"`
	TargetID   string    `json:"target_id,omitempty"`
	TargetSave *SaveRoll `json:"target_save,omitempty"`
	Held       bool      `json:"held,omitempty"`
	// Immune says the target can't have the condition; AdvantageFrom names what
	// gave its save Advantage.
	Immune        bool     `json:"immune,omitempty"`
	AdvantageFrom []string `json:"advantage_from,omitempty"`
	// Dice, Modifier and Healing are Healing Word's roll when it resolved.
	Dice      []int    `json:"dice,omitempty"`
	Modifier  int      `json:"modifier,omitempty"`
	Healing   int      `json:"healing,omitempty"`
	HPBefore  int      `json:"hp_before,omitempty"`
	HPAfter   int      `json:"hp_after,omitempty"`
	SourceIDs []string `json:"source_ids"`
}

// FoeSaveRoll is a foe's saving throw against the player's DC.
type FoeSaveRoll struct {
	Ability  string `json:"ability"`
	Die      int    `json:"die"`
	Modifier int    `json:"modifier"`
	Total    int    `json:"total"`
	DC       int    `json:"dc"`
	Success  bool   `json:"success"`
	// Lower is the other d20 of a roll with Advantage, which From names.
	Lower int    `json:"lower,omitempty"`
	From  string `json:"advantage_from,omitempty"`
	// Fate is what a character's Improve Fate added to the total.
	Fate int `json:"fate,omitempty"`
}

// note words the caster's save against a Counterspell, or is "" without one.
func (s *FoeSaveRoll) note() string {
	if s == nil {
		return ""
	}
	word, from := "succeeds", ""
	if !s.Success {
		word = "fails"
	}
	if s.From != "" {
		from = fmt.Sprintf("; the other d20 was %d, %s", s.Lower, s.From)
	}
	return fmt.Sprintf(" Counterspell: its Constitution saving throw %s (d20 %d %+d%s = %d against DC %d%s).", word, s.Die, s.Modifier, fateTerm(s.Fate), s.Total, s.DC, from)
}

// ResolveFoeHealingWord settles the Priest Acolyte's Healing Word after the
// player's decision. With dc 0 the player did not counter it. Otherwise the
// Acolyte makes a Constitution saving throw: on a failure the spell
// dissipates with no effect and its Bonus Action is wasted; Divine Aid's use
// is spent either way, since Counterspell spares only a spell slot. A
// resolved spell heals 2d4 plus its Wisdom modifier, up to its maximum.
func ResolveFoeHealingWord(p FoeStatBlock, name, id string, hp, maxHP, dc int, dice Dice) (*FoeSpellReceipt, error) {
	m, err := p.Record()
	if err != nil {
		return nil, err
	}
	if p.Slug != FoePriestAcolyte || dice == nil || hp < 1 || maxHP < hp || dc < 0 || dc > 30 {
		return nil, fmt.Errorf("unsupported foe spell")
	}
	r := &FoeSpellReceipt{RulesVersion: "srd-5.2.1", Kind: FoeHealingWord, Caster: name, CasterID: id, Spell: HealingWordSpell, HPBefore: hp, HPAfter: hp,
		SourceIDs: []string{m.ID, SourceID(HealingWordSpell)}}
	if err := r.counter(m, dc, dice); err != nil || r.Countered {
		return r, err
	}
	return r, r.heal(m, maxHP, dice)
}

// heal rolls Healing Word's 2d4 plus the caster's Wisdom modifier.
func (r *FoeSpellReceipt) heal(m Monster, maxHP int, dice Dice) error {
	r.Modifier = m.Abilities["wis"].Modifier
	total := r.Modifier
	for range 2 {
		v := dice.Intn(4)
		if v < 0 || v > 3 {
			return fmt.Errorf("invalid healing die")
		}
		r.Dice = append(r.Dice, v+1)
		total += v + 1
	}
	r.HPAfter = min(maxHP, r.HPBefore+total)
	r.Healing = r.HPAfter - r.HPBefore
	return nil
}

// ResolveDivineAid is the Healing Word that a companion Priest Acolyte casts on a creature
// that needs it, which may have 0 Hit Points.
func ResolveDivineAid(p FoeStatBlock, name, id, target, targetID string, hp, maxHP int, dice Dice) (*FoeSpellReceipt, error) {
	m, err := p.Record()
	if err != nil {
		return nil, err
	}
	if p.Slug != FoePriestAcolyte || dice == nil || hp < 0 || maxHP < hp || maxHP < 1 {
		return nil, fmt.Errorf("unsupported companion spell")
	}
	r := &FoeSpellReceipt{RulesVersion: "srd-5.2.1", Kind: FoeHealingWord, Caster: name, CasterID: id, Spell: HealingWordSpell, Target: target, TargetID: targetID, HPBefore: hp, HPAfter: hp,
		SourceIDs: []string{m.ID, SourceID(HealingWordSpell)}}
	return r, r.heal(m, maxHP, dice)
}

// counter rolls the caster's Constitution saving throw against a Counterspell
// with save DC dc (0 for none). A failure dissipates the spell.
func (r *FoeSpellReceipt) counter(m Monster, dc int, dice Dice) error {
	if dc == 0 {
		return nil
	}
	die, lower, from := dice.Intn(20)+1, 0, ""
	if MagicResistant(m) {
		other := dice.Intn(20) + 1
		die, lower, from = max(die, other), min(die, other), MagicResistanceAdvantage
	}
	if die < 1 || die > 20 || lower < 0 {
		return fmt.Errorf("invalid saving throw die")
	}
	mod := m.Abilities["con"].Save
	save := &FoeSaveRoll{Ability: "constitution", Die: die, Modifier: mod, Total: die + mod, DC: dc, Lower: lower, From: from}
	var err error
	if save.Fate, err = fateSaved(save.Ability, save.Total, dc, SavedBy(dice, r.CasterID, r.Caster)); err != nil {
		return err
	}
	save.Total += save.Fate
	save.Success = save.Total >= dc
	r.Save = save
	r.SourceIDs = append(r.SourceIDs, counterspellSource)
	r.Countered = !save.Success
	return nil
}

// ResolveFoeHoldPerson settles the Cultist Fanatic's Hold Person against a
// Counterspell with save DC dc (0 for none). It rolls only the caster's own
// Constitution save: the target's Wisdom save against the foe's DC is the
// engine's, which reads the target's sheet. Hold Person's use is spent either
// way, since Counterspell spares only a spell slot.
func ResolveFoeHoldPerson(p FoeStatBlock, name, id string, dc int, dice Dice) (*FoeSpellReceipt, error) {
	m, err := p.Record()
	if err != nil {
		return nil, err
	}
	if p.Slug != FoeCultistFanatic || dice == nil || dc < 0 || dc > 30 {
		return nil, fmt.Errorf("unsupported foe spell")
	}
	r := &FoeSpellReceipt{RulesVersion: "srd-5.2.1", Kind: FoeHoldPersonKind, Caster: name, CasterID: id, Spell: HoldPersonSpell, SourceIDs: []string{m.ID, SourceID(HoldPersonSpell)}}
	return r, r.counter(m, dc, dice)
}

// Note words the spell for the turn's narrative.
func (r *FoeSpellReceipt) Note() string {
	if r == nil {
		return ""
	}
	if r.Stone != "" {
		spell, wasted := "Healing Word on itself", "Bonus Action"
		switch r.Kind {
		case FoeHoldPersonKind:
			spell, wasted = "Hold Person on "+r.Target, "Action"
		case FoeMissiles:
			spell, wasted = "Magic Missile at "+r.Target, "Action"
		}
		return fmt.Sprintf(" %s casts %s. The %s cancels it: it has no effect, and its %s is wasted.", r.Caster, spell, r.Stone, wasted)
	}
	switch r.Kind {
	case FoeHoldPersonKind:
		return r.holdNote()
	case FoeMissiles:
		return r.missileNote()
	}
	note := " " + r.Caster + " casts Healing Word on itself (Bonus Action)." + r.Save.note()
	if r.Countered {
		return note + " The spell dissipates with no effect; its Bonus Action is wasted."
	}
	return note + fmt.Sprintf(" It regains %d Hit Points.", r.Healing)
}

// holdNote words the Cultist Fanatic's Hold Person.
func (r *FoeSpellReceipt) holdNote() string {
	note := " " + r.Caster + " casts Hold Person on " + r.Target + " (Action)." + r.Save.note()
	if r.Countered {
		return note + " The spell dissipates with no effect; its Action is wasted."
	}
	switch save := r.TargetSave; {
	case r.Immune:
		return note + " " + r.Target + " can't be Paralyzed."
	case save != nil && save.Auto:
		note += fmt.Sprintf(" %s fails the Wisdom saving throw without a roll.", r.Target)
	case save != nil:
		word := "succeeds on"
		if !save.Success {
			word = "fails"
		}
		note += fmt.Sprintf(" %s %s the Wisdom saving throw (d20 %d = %d against DC %d).", r.Target, word, save.Die, save.Total, save.DC)
	}
	if r.Held {
		return note + " " + r.Target + " has the Paralyzed condition and saves again at the end of each of its turns."
	}
	return note + " The spell has no effect."
}
