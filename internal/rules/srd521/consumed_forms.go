package srd521

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
)

// Consumed creature forms (#1999-#2003). A Wizard spell that turns a creature
// into a Riding Horse or a Commoner, or conjures one, consumes the pinned
// statistics, Hooves, Club and Training below instead of reading the monster
// catalogue freely. Each record is checked against the exact printed values
// (SRD 5.2.1 PDF pp. 275 and 360; adapted, see Attribution) and refused when
// anything differs, such as a Celestial type, a 100-foot Phantom Steed speed,
// a changed Hit Point value or an extra attack. The forms run no spell, grant
// no class feature and promote no other monster.
const (
	RidingHorseForm = "riding-horse"
	CommonerForm    = "commoner"

	RidingHorseID = "srd-5.2.1:content/animals/riding-horse"
	CommonerID    = "srd-5.2.1:content/monsters/commoner"
)

//go:embed testdata/monsters_157.json
var monsters157JSON []byte

//go:embed testdata/monsters_171.json
var monsters171JSON []byte

// formSpec is one form's printed statistics, in stat-block order.
type formSpec struct {
	id, name, typ, alignment, cr string
	sizes, languages, gear       []string
	traits                       []string
	ac, initiative, speed        int
	hp                           MonsterHP
	scores                       [6]int // Str, Dex, Con, Int, Wis, Cha
	passive, proficiency         int
	attack                       formAttackSpec
	data                         []byte
	implemented                  []string
}

type formAttackSpec struct {
	id, name   string
	bonus      int
	damage     MonsterHP
	damageType string
}

var formAbilityOrder = [6]string{"str", "dex", "con", "int", "wis", "cha"}

var consumedForms = map[string]formSpec{
	RidingHorseForm: {
		id: RidingHorseID, name: "Riding Horse", typ: "beast", alignment: "Unaligned", cr: "1/4",
		sizes: []string{"large"}, languages: []string{}, gear: []string{},
		ac: 11, initiative: 1, speed: 60, hp: MonsterHP{Average: 13, Dice: 2, Sides: 10, Modifier: 2},
		scores: [6]int{16, 13, 12, 2, 11, 7}, passive: 10, proficiency: 2,
		attack: formAttackSpec{"hooves", "Hooves", 5, MonsterHP{Average: 7, Dice: 1, Sides: 8, Modifier: 3}, "bludgeoning"},
		data:   monsters171JSON, implemented: []string{"monster/stat-block", "action/melee-attack", "effect/bludgeoning-damage"},
	},
	CommonerForm: {
		id: CommonerID, name: "Commoner", typ: "humanoid", alignment: "Neutral", cr: "0",
		sizes: []string{"medium", "small"}, languages: []string{"Common"}, gear: []string{"Club"},
		traits: []string{"trait/training"},
		ac:     10, initiative: 0, speed: 30, hp: MonsterHP{Average: 4, Dice: 1, Sides: 8},
		scores: [6]int{10, 10, 10, 10, 10, 10}, passive: 10, proficiency: 2,
		attack: formAttackSpec{"club", "Club", 2, MonsterHP{Average: 2, Dice: 1, Sides: 4}, "bludgeoning"},
		data:   monsters157JSON, implemented: []string{"monster/stat-block", "trait/training", "skill/proficiency-of-gm-choice", "check/advantage-with-chosen-skill", "action/melee-attack", "effect/bludgeoning-damage"},
	},
}

// matches refuses any record that differs from the printed form: statistics,
// type, one walking speed, no extra sense, trait, action or defense, and one
// melee attack with the printed bonus, 5-foot reach and damage.
func (f formSpec) matches(m Monster) error {
	bad := func(what string) error {
		return fmt.Errorf("%s %s is not the %s form Edda knows", m.Name, what, f.name)
	}
	switch {
	case m.ID != f.id || m.Name != f.name:
		return bad("identity")
	case m.Type != f.typ:
		return bad("type " + m.Type)
	case m.Alignment != f.alignment || !slices.Equal(m.Sizes, f.sizes):
		return bad("alignment or size")
	case m.AC != f.ac || m.Initiative != (MonsterInitiative{f.initiative, 10 + f.initiative}):
		return bad("Armor Class or Initiative")
	case m.HP != f.hp:
		return bad(fmt.Sprintf("Hit Points %d", m.HP.Average))
	case !maps.Equal(m.Speeds, map[string]int{"walk": f.speed}):
		return bad("speed")
	case m.Senses.PassivePerception != f.passive || len(m.Senses.Special) != 0 || len(m.Senses.Notes) != 0:
		return bad("senses")
	case !slices.Equal(m.Languages, f.languages) || !slices.Equal(m.Gear, f.gear):
		return bad("languages or gear")
	case m.CR != f.cr || m.ProficiencyBonus != f.proficiency:
		return bad("Challenge Rating or Proficiency Bonus")
	case len(m.Skills) != 0 || len(m.Tags) != 0 || len(m.Vulnerabilities)+len(m.Resistances)+len(m.Immunities)+len(m.ConditionImmunities) != 0 || len(m.BonusActions)+len(m.Reactions)+len(m.LegendaryActions) != 0 || m.Legendary != nil || m.Hover:
		return bad("extra proficiency, defense or action")
	case len(m.Traits) != len(f.traits):
		return bad("traits")
	}
	for i, key := range f.traits {
		if m.Traits[i].Key != key {
			return bad("trait " + m.Traits[i].Key)
		}
	}
	for i, ability := range formAbilityOrder {
		got, mod := m.Abilities[ability], (f.scores[i]-10)>>1
		if got != (MonsterAbility{f.scores[i], mod, mod}) {
			return bad("ability " + ability)
		}
	}
	a := f.attack
	if len(m.Actions) != 1 || m.Actions[0].ID != a.id || m.Actions[0].Name != a.name || m.Actions[0].Attack == nil {
		return bad("actions")
	}
	if at := *m.Actions[0].Attack; at.Kind != "melee" || at.Bonus != a.bonus || at.Reach != 5 || at.Range != 0 || at.LongRange != 0 || at.Damage != a.damage || at.DamageType != a.damageType {
		return bad("attack")
	}
	implemented := map[string]bool{}
	for _, key := range f.implemented {
		implemented[key] = true
	}
	if !m.availableWith(implemented) {
		return bad("mechanics")
	}
	return nil
}

// FormRecord returns the validated pinned record and its content revision.
func FormRecord(form string) (Monster, string, error) {
	f, ok := consumedForms[form]
	if !ok {
		return Monster{}, "", fmt.Errorf("unsupported form %q", form)
	}
	c, err := DecodeMonsters(bytes.NewReader(f.data))
	if err != nil {
		return Monster{}, "", err
	}
	for _, m := range c.Monsters {
		if m.ID != f.id {
			continue
		}
		if err := f.matches(m); err != nil {
			return Monster{}, "", err
		}
		data, err := json.Marshal(m)
		if err != nil {
			return Monster{}, "", err
		}
		return m, fmt.Sprintf("%s-v1:%x", form, sha256.Sum256(data)), nil
	}
	return Monster{}, "", fmt.Errorf("missing %s record", f.id)
}

// FormSnapshot is the creature a spell consumes: the pinned revision, one size
// the source lists and the printed average Hit Points, never a roll, a class
// feature or a hidden creature's value.
type FormSnapshot struct {
	Form     string `json:"form"`
	Revision string `json:"revision"`
	Type     string `json:"type"`
	Size     string `json:"size"`
	HP       int    `json:"hp"`
	AC       int    `json:"ac"`
	Speed    int    `json:"speed"`
}

// NewFormSnapshot snapshots a form at the revision the caller pinned. A stale
// revision, an unknown form or a size the source does not list is refused.
func NewFormSnapshot(form, revision, size string) (FormSnapshot, error) {
	m, current, err := FormRecord(form)
	if err != nil {
		return FormSnapshot{}, err
	}
	if revision != current || !slices.Contains(m.Sizes, size) {
		return FormSnapshot{}, fmt.Errorf("unqualified %s snapshot", m.Name)
	}
	return FormSnapshot{form, current, m.Type, size, m.HP.Average, m.AC, m.Speeds["walk"]}, nil
}

// FormProfile pins one form revision and its one attack.
type FormProfile struct {
	Form     string `json:"form"`
	Version  string `json:"version"`
	ActionID string `json:"action_id"`
}

// Record validates the explicit revision and the form's attack before any roll.
func (p FormProfile) Record() (Monster, MonsterAction, error) {
	m, version, err := FormRecord(p.Form)
	if err != nil {
		return Monster{}, MonsterAction{}, err
	}
	if p.Version != version || p.ActionID != m.Actions[0].ID {
		return Monster{}, MonsterAction{}, fmt.Errorf("unsupported %s revision or action", m.Name)
	}
	return m, m.Actions[0], nil
}

// ResolveFormAttack rolls the form's one attack against an actual target
// Armor Class: the printed bonus, 5-foot reach and damage die and modifier.
// Without a target or dice nothing rolls.
func ResolveFormAttack(p FormProfile, armorClass int, target IncomingAttack, dice Dice) (*AttackReceipt, error) {
	m, a, err := p.Record()
	if err != nil {
		return nil, err
	}
	if armorClass < 1 || dice == nil {
		return nil, fmt.Errorf("a %s attack needs an actual target", m.Name)
	}
	r, err := resolveAttackRoll("srd-5.2.1", a.Name, derived(term(m.Name+" "+a.Name+" attack", a.Attack.Bonus, "monsters/"+p.Form)), a.Attack.Damage.Modifier, a.Attack.Damage.Sides, a.Attack.DamageType, armorClass, target, dice)
	if err != nil {
		return nil, err
	}
	r.SourceIDs = targetSources(r, m.ID)
	return r, nil
}

// CommonerTraining is the Commoner's Training: proficiency in the one skill
// the GM chose and Advantage on ability checks that use it.
type CommonerTraining struct {
	Skill string `json:"skill"`
}

// TrainingKey is the property that keeps a Commoner's trained skill.
const TrainingKey = "srd521_training"

// TrainsIn reports a stat block whose Training is the GM's to choose.
func TrainsIn(slug string) bool { return slug == CommonerForm }

// Trained is the Commoner's stat block with the skill it is trained in. Any other
// creature has no Training, so one that a spell turned into something else keeps it
// for later.
func (t CommonerTraining) Trained(m Monster) (Monster, bool, error) {
	if t.Skill == "" || m.Name != consumedForms[CommonerForm].name {
		return m, false, nil
	}
	check, _, err := t.Check(t.Skill)
	if err != nil {
		return Monster{}, false, err
	}
	m.Skills = map[string]int{t.Skill: check.Value}
	return m, true, nil
}

// ResolveCommonerTraining records the GM's one skill. gm is set only from the
// campaign's authoritative GM actor, never from a request body: a player's
// choice, no choice (the GM's decision is never inferred), a second skill or
// an unknown skill is refused.
func ResolveCommonerTraining(skills []string, gm bool) (CommonerTraining, error) {
	if !gm {
		return CommonerTraining{}, fmt.Errorf("Training is chosen by the GM")
	}
	if len(skills) != 1 {
		return CommonerTraining{}, fmt.Errorf("Training names exactly one skill")
	}
	if _, ok := skillAbilities[skills[0]]; !ok {
		return CommonerTraining{}, fmt.Errorf("unknown skill %q", skills[0])
	}
	return CommonerTraining{skills[0]}, nil
}

// Check is the Commoner's modifier for a skill check and whether it has
// Advantage. Only the trained skill adds the Proficiency Bonus and Advantage;
// every other check is the ability modifier alone.
func (t CommonerTraining) Check(skill string) (Value, bool, error) {
	ability, ok := skillAbilities[skill]
	if !ok || t.Skill == "" {
		return Value{}, false, fmt.Errorf("unknown skill %q", skill)
	}
	m, _, err := FormRecord(CommonerForm)
	if err != nil {
		return Value{}, false, err
	}
	terms := []Term{term(ability, m.Abilities[ability[:3]].Modifier, "monsters/commoner")}
	if skill == t.Skill {
		terms = append(terms, term("Training proficiency", m.ProficiencyBonus, "monsters/commoner"))
	}
	return derived(terms...), skill == t.Skill, nil
}
