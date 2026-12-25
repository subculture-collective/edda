package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// Polymorph (SRD 5.2.1 PDF p. 153; adapted, see Attribution). A Wisdom saving
// throw keeps a creature in its own shape. On a failure a Beast's stat block
// replaces its game statistics; it keeps its alignment, personality, creature
// type, Hit Points and Hit Point Dice, and gains the Beast's Hit Points as
// Temporary Hit Points. The spell ends early once it has none left.
//
// The marker is saved on the creature: in a character's build, or under
// PolymorphKey in another creature's properties. It is there as long as the
// spell lasts, and db.SettlePolymorphs takes it away with the caster's
// Concentration.
const (
	PolymorphSpell  = "polymorph"
	PolymorphKey    = "srd521_polymorph"
	PolymorphSource = prefix + "spells/polymorph"
	// PolymorphRange is how far away, in feet, a creature can be turned.
	PolymorphRange = 60
)

// polymorphSpells is Polymorph's contract: level 4, a Magic action, 60 feet,
// Concentration up to 1 hour.
var polymorphSpells = []CohortSpell{
	{ID: PolymorphSpell, Label: "Polymorph", Level: 4, Casting: CastingAction, Concentration: 3600, RangeFeet: PolymorphRange, Somatic: true, MaterialText: "a caterpillar cocoon"},
}

// KeptStatistics are the statistics a creature keeps in a Beast's shape.
type KeptStatistics struct {
	Type string    `json:"type"`
	HP   MonsterHP `json:"hp"`
}

// Polymorphed is a live Polymorph on a creature.
type Polymorphed struct {
	// Cast is the caster's Concentration, Caster its caster.
	Cast     string `json:"cast"`
	Caster   string `json:"caster"`
	Form     string `json:"form"`
	Revision string `json:"revision"`
	Until    int    `json:"until"`
	// TempHP is what is left of the Beast's Hit Points on a creature that has no
	// character sheet; a character's are its own Temporary Hit Points.
	TempHP int `json:"temp_hp,omitempty"`
}

// Shape is the Beast the creature is, or an error once its record has changed.
func (p *Polymorphed) Shape() (CreatureForm, error) {
	if p == nil {
		return CreatureForm{}, fmt.Errorf("no Polymorph is live")
	}
	f, err := BeastFormRecord(p.Form)
	if err != nil {
		return CreatureForm{}, err
	}
	if f.Revision != p.Revision {
		return CreatureForm{}, fmt.Errorf("The %s record changed since the spell was cast.", f.Monster.Name)
	}
	return f, nil
}

// Block is the stat block another creature has in the Beast's shape: the Beast's,
// with what the creature keeps from its own.
func (p *Polymorphed) Block(own Monster) (*FoeStatBlock, error) {
	f, err := p.Shape()
	if err != nil {
		return nil, err
	}
	return &FoeStatBlock{Slug: f.Slug, Version: f.Revision, Kept: KeptStatistics{Type: own.Type, HP: own.HP}}, nil
}

// PolymorphShape is the Beast a character has been turned into, or nil.
func PolymorphShape(b *Build) *CreatureForm {
	if b == nil || b.Polymorph == nil {
		return nil
	}
	f, err := b.Polymorph.Shape()
	if err != nil {
		return nil
	}
	return &f
}

// Shifted reports a character in a shape that isn't its own at campaign second
// now, through Wild Shape or Polymorph: its gear has merged into the shape and its
// species' traits wait.
func Shifted(b *Build, now int) bool {
	return b != nil && b.Polymorph != nil || ActiveWildShape(b, now) != nil
}

// PolymorphLimit is the highest Challenge Rating a character of level can be
// turned into: its level.
func PolymorphLimit(level int) string { return fmt.Sprint(max(level, 0)) }

// applyPolymorph replaces the sheet's game statistics by the Beast's. Hit Points,
// Hit Point Dice, Temporary Hit Points and what a spell or a condition does to the
// creature stay. Its resources and its Concentration stay listed, because they come
// back with its own shape; a Beast casts no spells, so none is offered.
func applyPolymorph(sheet *CharacterSheet, b *Build) error {
	if b == nil || b.Polymorph == nil {
		return nil
	}
	f, err := b.Polymorph.Shape()
	if err != nil {
		return err
	}
	m := f.Monster
	source := strings.TrimPrefix(m.ID, prefix)
	setAsideWornItems(sheet)
	setAsideArmor(sheet)
	setAsideSpecies(sheet)
	sheet.Resistances = slices.DeleteFunc(sheet.Resistances, ResistanceSource.classFeature)
	for _, t := range m.Resistances {
		sheet.Resistances = append(sheet.Resistances, ResistanceSource{ID: "polymorph:" + t, DamageType: t, Name: m.Name + " Resistance", Origin: m.ID, Ends: "never"})
	}
	for _, name := range abilityNames {
		a := m.Abilities[abilityKey(name)]
		modifier := derived(term(m.Name+" "+name+" modifier", a.Modifier, source))
		sheet.Abilities[name] = Ability{Score: a.Score, Modifier: modifier}
		sheet.Saves[name] = derived(term(m.Name+" "+name+" saving throw", a.Save, source))
	}
	for skill, ability := range skillAbilities {
		value := m.Abilities[abilityKey(ability)].Modifier
		if printed, ok := m.Skills[skill]; ok {
			value = printed
		}
		sheet.Skills[skill] = derived(term(m.Name+" "+skill, value, source))
	}
	sheet.Proficiency = derived(term(m.Name+" proficiency", m.ProficiencyBonus, source))
	sheet.PassivePerception.Value = derived(term(m.Name+" Passive Perception", m.Senses.PassivePerception, source))
	sheet.Defenses["armor-class"] = derived(term(m.Name+" Armor Class", m.AC, source))
	sheet.Defenses["initiative"] = derived(term(m.Name+" Initiative", m.Initiative.Modifier, source))
	speed := derived(term(m.Name+" Speed", m.Speeds["walk"], source))
	sheet.Speed = &speed
	sheet.ClimbSpeed, sheet.SwimSpeed, sheet.FlySpeed = m.Speeds["climb"], m.Speeds["swim"], m.Speeds["fly"]
	sheet.Size, sheet.species = m.Sizes[0], nil
	sheet.Senses = nil
	for _, name := range []string{"darkvision", "blindsight"} {
		if feet := m.Senses.Special[name]; feet > 0 {
			sheet.Senses = append(sheet.Senses, SheetSense{ID: name, Label: strings.ToUpper(name[:1]) + name[1:], Feet: feet, Source: m.ID})
		}
	}
	if sheet.Spellcasting != nil {
		casting := *sheet.Spellcasting
		casting.Spells = []Spell{}
		sheet.Spellcasting = &casting
	}
	// No class feature, feat or trait of its own is left to use.
	sheet.Capabilities = []Capability{{"polymorph", fmt.Sprintf("Polymorph: you are %s (Challenge Rating %s) until the spell ends or your Temporary Hit Points are gone", f.WithArticle(), m.CR), PolymorphSource, false}}
	for _, a := range f.Actions() {
		sheet.Capabilities = append(sheet.Capabilities, Capability{FormAttackPrefix + a.ID, m.Name + ": " + a.Name, m.ID, true})
	}
	if f.NimbleEscape() {
		sheet.Capabilities = append(sheet.Capabilities, Capability{FormAttackPrefix + FormNimbleEscape, m.Name + ": Nimble Escape", m.ID, true})
	}
	for _, t := range m.Traits {
		sheet.Capabilities = append(sheet.Capabilities, Capability{"beast-form:" + strings.TrimPrefix(t.Key, "trait/"), t.Text, m.ID, false})
	}
	if left := f.Retained(); len(left) > 0 {
		sheet.Capabilities = append(sheet.Capabilities, Capability{"beast-form:retained", "Edda does not play this form's " + strings.Join(left, ", ") + ".", m.ID, false})
	}
	return nil
}

// classFeature reports a Resistance that a class feature gives for good, which a
// Beast doesn't have.
func (r ResistanceSource) classFeature() bool {
	return slices.ContainsFunc([]string{"natures-ward-", "draconic-elemental-affinity", "fiendish-resilience-"}, func(id string) bool { return strings.HasPrefix(r.ID, id) })
}

// FormAttackPrefix marks the capabilities that are actions of a Beast's shape, and
// the entries of the intent that takes one.
const FormAttackPrefix = "form-attack:"

// ParseFormAttack reads a form action's entry: the action's ID, optionally with
// "+knock-out".
func ParseFormAttack(entry string) (action string, knockOut, ok bool) {
	action, option, found := strings.Cut(entry, "+")
	return action, found, action != "" && (!found || option == KnockOutOption)
}

// polymorphChoices are the shapes a cast can give, the strongest first. The
// target's Challenge Rating or level limits them (PolymorphReason).
func polymorphChoices(id string) []SpellChoice {
	if id != PolymorphSpell {
		return nil
	}
	forms, err := BeastFormsUpTo("30")
	if err != nil {
		return nil
	}
	out := make([]SpellChoice, 0, len(forms))
	for _, f := range forms {
		out = append(out, SpellChoice{ID: f.Slug, Label: fmt.Sprintf("%s (CR %s, %d Hit Points)", f.Monster.Name, f.Monster.CR, f.Monster.HP.Average)})
	}
	return out
}

// PolymorphReason names why the creature called name, with this Challenge Rating or
// level, can't become form, or "".
func PolymorphReason(form, name, limit string) string {
	f, err := BeastFormRecord(form)
	if err != nil {
		return err.Error()
	}
	most, ok := challengeEighths(limit)
	if rating, _ := challengeEighths(f.Monster.CR); !ok || rating > most {
		return fmt.Sprintf("%s can't become %s, which has Challenge Rating %s: %s is the highest for it.", name, f.WithArticle(), f.Monster.CR, limit)
	}
	return ""
}
