package srd521

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Polymorph (SRD 5.2.1 PDF p. 153; adapted, see Attribution). A Wisdom saving
// throw keeps a creature in its own shape. On a failure a Beast's stat block
// replaces its game statistics; it keeps its alignment, personality, creature
// type, Hit Points and Hit Point Dice, and gains the Beast's Hit Points as
// Temporary Hit Points. The spell ends early once it has none left.
//
// Shapechange and Animal Shapes (shape_spells.go) turn creatures the same way and
// leave them more of their own. True Polymorph (true_polymorph.go) also turns creatures
// into objects and objects into creatures.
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
	// Mind is its Intelligence, Wisdom and Charisma scores, which Polymorph replaces
	// and Animal Shapes doesn't.
	Mind [3]int `json:"mind,omitzero"`
}

// mentalAbilities are the abilities of KeptStatistics.Mind.
var mentalAbilities = [3]string{"intelligence", "wisdom", "charisma"}

// withMind is the stat block with these Intelligence, Wisdom and Charisma scores, or
// its own for none. Its saves, its skills and its Passive Perception follow them.
func withMind(m Monster, mind [3]int) Monster {
	if mind == [3]int{} {
		return m
	}
	m.Abilities, m.Skills = maps.Clone(m.Abilities), maps.Clone(m.Skills)
	for i, name := range mentalAbilities {
		a := m.Abilities[abilityKey(name)]
		shift := abilityModifier(mind[i]) - a.Modifier
		m.Abilities[abilityKey(name)] = MonsterAbility{Score: mind[i], Modifier: a.Modifier + shift, Save: a.Save + shift}
		for skill := range m.Skills {
			if skillAbilities[skill] == name {
				m.Skills[skill] += shift
			}
		}
		if name == "wisdom" {
			m.Senses.PassivePerception += shift
		}
	}
	return m
}

// Polymorphed is a live Polymorph or another shape spell on a creature.
type Polymorphed struct {
	// Spell is the spell that gave the shape; none is Polymorph.
	Spell string `json:"spell,omitempty"`
	// Cast is the caster's Concentration, or the cast of a spell without it. Caster
	// is its caster.
	Cast     string `json:"cast"`
	Caster   string `json:"caster"`
	Form     string `json:"form"`
	Revision string `json:"revision"`
	Until    int    `json:"until"`
	// Level is the slot level of a shape spell, or 0 for a Polymorph.
	Level int `json:"level,omitempty"`
	// TempHP is what is left of the Beast's Hit Points on a creature that has no
	// character sheet; a character's are its own Temporary Hit Points.
	TempHP int `json:"temp_hp,omitempty"`
	// Unbound marks a Polymorph from a glyph, which nobody concentrates on.
	Unbound bool `json:"unbound,omitempty"`
	// Mind says that the creature keeps its own Intelligence, Wisdom and Charisma, as with
	// a Cloak of the Bat.
	Mind bool `json:"mind,omitempty"`
	// Object is what True Polymorph turned the creature into, which then has no Form, or
	// the object that it made the creature of.
	Object *ShapedObject `json:"object,omitempty"`
}

// SpellID is the spell that gave the shape.
func (p *Polymorphed) SpellID() string { return cmp.Or(p.Spell, PolymorphSpell) }

// Label is that spell's name.
func (p *Polymorphed) Label() string { return shapeLabel(p.SpellID()) }

// Source is that spell's source.
func (p *Polymorphed) Source() string {
	if p.WildShaped() {
		return wildShapeSource
	}
	return prefix + "spells/" + p.SpellID()
}

// Breaks reports a shape that ends once its Temporary Hit Points are gone.
func (p *Polymorphed) Breaks() bool { return p.SpellID() == PolymorphSpell }

// Shapechanged reports Shapechange: the caster goes on casting its spells, and its
// gear stays in use.
func (p *Polymorphed) Shapechanged() bool { return p != nil && p.Spell == ShapechangeSpell }

func shapeLabel(spell string) string {
	switch spell {
	case ShapechangeSpell:
		return "Shapechange"
	case AnimalShapesSpell:
		return "Animal Shapes"
	case TruePolymorphSpell:
		return "True Polymorph"
	case FeatureWildShape:
		return "Wild Shape"
	}
	return "Polymorph"
}

// ShapeFormRecord is the shape with this slug: a Beast's form, or another stat block
// for a spell that isn't limited to Beasts.
func ShapeFormRecord(slug string) (CreatureForm, error) {
	if f, err := BeastFormRecord(slug); err == nil {
		return f, nil
	}
	return CreatureFormRecord(slug)
}

// Shape is the creature it has become, or an error once its record has changed.
func (p *Polymorphed) Shape() (CreatureForm, error) {
	if p == nil {
		return CreatureForm{}, fmt.Errorf("no Polymorph is live")
	}
	f, err := ShapeFormRecord(p.Form)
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
	kept := KeptStatistics{Type: own.Type, HP: own.HP}
	switch p.Spell {
	case AnimalShapesSpell:
		for i, name := range mentalAbilities {
			kept.Mind[i] = own.Abilities[abilityKey(name)].Score
		}
	case TruePolymorphSpell:
		kept.Type = f.Monster.Type
	}
	return &FoeStatBlock{Slug: f.Slug, Version: f.Revision, Kept: kept}, nil
}

// PolymorphShape is the creature a spell has turned a character into, or nil.
func PolymorphShape(b *Build) *CreatureForm {
	if b == nil {
		return nil
	}
	return b.Polymorph.creature()
}

// ShapeForm is the creature whose shape a character has at campaign second now, through a
// spell or Wild Shape, or nil.
func ShapeForm(b *Build, now int) *CreatureForm { return WornShape(b, now).creature() }

func (p *Polymorphed) creature() *CreatureForm {
	if p == nil {
		return nil
	}
	f, err := p.Shape()
	if err != nil {
		return nil
	}
	return &f
}

// Shifted reports a character in a shape that isn't its own at campaign second
// now, through Wild Shape or a spell such as Polymorph: its species' traits wait, and
// it can't change what it wears.
func Shifted(b *Build, now int) bool {
	return WornShape(b, now) != nil
}

// GearAway reports a character whose gear has merged into its shape at campaign second
// now. Shapechange leaves it in use.
func GearAway(b *Build, now int) bool {
	return Shifted(b, now) && !b.Polymorph.Shapechanged()
}

// PolymorphLimit is the highest Challenge Rating a character of level can be
// turned into: its level.
func PolymorphLimit(level int) string { return fmt.Sprint(max(level, 0)) }

// applyPolymorph replaces the sheet's game statistics by the shape's. Hit Points,
// Hit Point Dice, Temporary Hit Points and what a spell or a condition does to the
// creature stay. Its resources and its Concentration stay listed, because they come
// back with its own shape. Animal Shapes also leaves its Intelligence, Wisdom and
// Charisma, and Shapechange those, its proficiencies, its spells and its gear.
func applyPolymorph(sheet *CharacterSheet, stats []byte) error {
	b := readBuild(stats)
	if b == nil || b.Polymorph == nil {
		return nil
	}
	p := b.Polymorph
	f, err := p.Shape()
	if err != nil {
		return err
	}
	m := f.Monster
	source := strings.TrimPrefix(m.ID, prefix)
	setAsideWornItems(sheet)
	setAsideArmor(sheet)
	setAsideSpecies(sheet)
	sheet.Resistances = slices.DeleteFunc(sheet.Resistances, ResistanceSource.classFeature)
	if p.Spell == ShapechangeSpell || p.Spell == AnimalShapesSpell || p.Mind {
		var mind [3]int
		for i, name := range mentalAbilities {
			mind[i] = sheet.Abilities[name].Score
		}
		m = withMind(m, mind)
	}
	if p.Shapechanged() {
		applyBeastStatistics(sheet, m, source, p.Label())
	} else {
		applyShapeStatistics(sheet, m, source)
	}
	sheet.Defenses["initiative"] = derived(term(m.Name+" Initiative", m.Initiative.Modifier, source))
	sheet.species, sheet.Senses = nil, nil
	applyBody(sheet, m, source, "")
	// No class feature, feat or trait of its own is left to use, except the
	// Spellcasting feature under Shapechange.
	own := sheet.Capabilities
	sheet.Capabilities = []Capability{{p.SpellID(), p.capability(f), p.Source(), false}}
	if p.Shapechanged() {
		for _, c := range own {
			if slices.Contains(spellcastingFeatures, c.ID) {
				sheet.Capabilities = append(sheet.Capabilities, c)
			}
		}
	}
	keepSpells(sheet, p.Shapechanged())
	if p.Spell == AnimalShapesSpell {
		sheet.Capabilities = append(sheet.Capabilities, Capability{OwnShape, "Return to your own shape (Bonus Action)", p.Source(), true})
	}
	sheet.Capabilities = append(sheet.Capabilities, f.capabilities()...)
	if p.Shapechanged() {
		if err := applyWornItems(sheet, stats, true); err != nil {
			return err
		}
		applyArmorPenalties(sheet, stats)
	}
	return nil
}

// applyBody gives the sheet a shape's Armor Class, Speeds, size, senses and Resistances.
// note ends the names of the values that it replaces.
func applyBody(sheet *CharacterSheet, m Monster, source, note string) {
	sheet.Defenses["armor-class"] = derived(term(m.Name+" Armor Class"+note, m.AC, source))
	speed := derived(term(m.Name+" Speed"+note, m.Speeds["walk"], source))
	sheet.Speed = &speed
	sheet.ClimbSpeed, sheet.SwimSpeed, sheet.FlySpeed = m.Speeds["climb"], m.Speeds["swim"], m.Speeds["fly"]
	sheet.Size = m.Sizes[0]
	for _, name := range []string{"darkvision", BlindsightSense, TremorsenseSense, TruesightSense} {
		if feet := m.Senses.Special[name]; feet > 0 {
			sheet.Senses = append(sheet.Senses, SheetSense{ID: name, Label: strings.ToUpper(name[:1]) + name[1:], Feet: feet, Source: m.ID})
		}
	}
	for _, t := range m.Resistances {
		sheet.Resistances = append(sheet.Resistances, ResistanceSource{ID: "polymorph:" + t, DamageType: t, Name: m.Name + " Resistance", Origin: m.ID, Ends: "never"})
	}
}

// capabilities are what a character can do in this shape and what the shape has besides.
func (f CreatureForm) capabilities() []Capability {
	m, out := f.Monster, []Capability{}
	for _, a := range f.Actions() {
		out = append(out, Capability{FormAttackPrefix + a.ID, m.Name + ": " + a.Name, m.ID, true})
	}
	if f.NimbleEscape() {
		out = append(out, Capability{FormAttackPrefix + FormNimbleEscape, m.Name + ": Nimble Escape", m.ID, true})
	}
	for _, t := range m.Traits {
		out = append(out, Capability{"beast-form:" + strings.TrimPrefix(t.Key, "trait/"), t.Text, m.ID, false})
	}
	if left := f.unplayedShape(); len(left) > 0 {
		out = append(out, Capability{"beast-form:retained", "Edda does not play this form's " + strings.Join(left, ", ") + ".", m.ID, false})
	}
	return out
}

// applyShapeStatistics replaces the sheet's abilities, saves, skills, Proficiency Bonus
// and Passive Perception by the shape's.
func applyShapeStatistics(sheet *CharacterSheet, m Monster, source string) {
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
}

// spellcastingFeatures are the Spellcasting features of the classes, which
// Shapechange leaves its caster.
var spellcastingFeatures = []string{FeatureBardSpellcasting, FeatureClericSpellcasting, FeatureDruidSpellcasting, FeaturePaladinSpellcasting, FeatureRangerSpellcasting, FeatureSorcererSpellcasting, FeatureWizardSpellcasting}

// keepSpells leaves the sheet the spells the character can cast in its shape: none, or
// for Shapechange those of its Spellcasting feature. A cast that another feature gives
// goes with the feature.
func keepSpells(sheet *CharacterSheet, some bool) {
	if sheet.Spellcasting == nil {
		return
	}
	casting := *sheet.Spellcasting
	spells := casting.Spells
	casting.Spells = []Spell{}
	if some {
		for _, s := range spells {
			s.Choices = slices.DeleteFunc(slices.Clone(s.Choices), func(c SpellChoice) bool { return FreeCast(c.ID) })
			casting.Spells = append(casting.Spells, s)
		}
	}
	sheet.Spellcasting = &casting
}

// capability says on the sheet what the character is and how that ends.
func (p *Polymorphed) capability(f CreatureForm) string {
	text := fmt.Sprintf("%s: you are %s (Challenge Rating %s) until ", p.Label(), f.WithArticle(), f.Monster.CR)
	switch p.SpellID() {
	case ShapechangeSpell:
		return text + "the spell ends. You keep your spells, your gear and your Intelligence, Wisdom and Charisma"
	case AnimalShapesSpell:
		return text + "the spell ends or you end it on yourself. You keep your Intelligence, Wisdom and Charisma"
	case TruePolymorphSpell:
		return text + "the spell ends. You keep your Hit Points and your personality. You can't speak or cast spells, and your gear is part of the shape"
	}
	if p.Mind {
		return text + "the spell ends or your Temporary Hit Points are gone. You keep your Intelligence, Wisdom and Charisma"
	}
	return text + "the spell ends or your Temporary Hit Points are gone"
}

// unplayedShape names what Edda leaves out of the form a character has.
func (f CreatureForm) unplayedShape() []string {
	if f.Monster.Type == "beast" {
		return f.Retained()
	}
	out := f.Unplayed()
	if f.NimbleEscape() {
		out = slices.DeleteFunc(out, func(name string) bool { return name == "Nimble Escape" })
	}
	// Only a foe casts what its stat block's Spellcasting has.
	for i := range out {
		out[i] = strings.TrimSuffix(out[i], missilesLeft)
	}
	for _, t := range f.Monster.Traits {
		if key := strings.TrimPrefix(t.Key, "trait/"); key == "magic-resistance" || key == "sunlight-sensitivity" {
			out = append(out, t.Name)
		}
	}
	return out
}

// ShapeVulnerability doubles the damage of each type that a creature in this shape has
// Vulnerability to, after any Resistance has halved it.
func ShapeVulnerability(p *Polymorphed, damage int, resisted *ResistanceReceipt, parts []DamagePart) (int, *ResistanceReceipt) {
	f, err := p.Shape()
	if err != nil {
		return damage, resisted
	}
	return Vulnerability(f.Monster.Vulnerabilities, f.Monster.Name, f.Monster.ID, damage, resisted, parts)
}

// Vulnerability doubles the damage of each of kinds, which source gives under a name,
// after any Resistance has halved it.
func Vulnerability(kinds []string, name, source string, damage int, resisted *ResistanceReceipt, parts []DamagePart) (int, *ResistanceReceipt) {
	for _, kind := range kinds {
		amount := 0
		for _, p := range parts {
			if p.Type == kind {
				amount += p.Amount
			}
		}
		if amount == 0 {
			continue
		}
		if resisted == nil {
			resisted = &ResistanceReceipt{RulesVersion: "srd-5.2.1", Before: damage, Applied: []ResistedDamage{}}
		}
		if at := slices.IndexFunc(resisted.Applied, func(d ResistedDamage) bool { return d.DamageType == kind }); at >= 0 {
			amount = resisted.Applied[at].After
		}
		damage += amount
		resisted.After = damage
		resisted.Reason = strings.TrimSpace(resisted.Reason + fmt.Sprintf(" Vulnerability to %s damage (%s) doubles %d to %d.", titleWord(kind), name, amount, 2*amount))
		resisted.SourceIDs = append(slices.Clone(resisted.SourceIDs), source)
	}
	return damage, resisted
}

const (
	// OwnShape is the capability of a character that can end Animal Shapes on itself.
	OwnShape = "own-shape"
	// EndAnimalShape does so: a Bonus Action.
	EndAnimalShape = "end-animal-shape"
)

// classFeature reports a Resistance that a class feature gives for good, which a
// Beast doesn't have.
func (r ResistanceSource) classFeature() bool {
	return slices.ContainsFunc([]string{"natures-ward-", "draconic-elemental-affinity", "fiendish-resilience-"}, func(id string) bool { return strings.HasPrefix(r.ID, id) })
}

// FormAttackPrefix marks the capabilities that are actions of a Beast's shape, and
// the entries of the intent that takes one.
const FormAttackPrefix = "form-attack:"

// FormPrimalPrefix begins the option for a Druid's Primal Strike in a form attack's entry.
// The damage type follows it.
const FormPrimalPrefix = "primal-"

// ParseFormAttack reads a form action's entry: the action's ID, optionally with
// "+primal-<type>" for Primal Strike's damage type and with "+knock-out".
func ParseFormAttack(entry string) (action, primal string, knockOut, ok bool) {
	parts := strings.Split(entry, "+")
	for _, option := range parts[1:] {
		if option == KnockOutOption && !knockOut {
			knockOut = true
			continue
		}
		kind, found := strings.CutPrefix(option, FormPrimalPrefix)
		if !found || primal != "" || !slices.Contains(PrimalStrikeTypes, kind) {
			return "", "", false, false
		}
		primal = kind
	}
	return parts[0], primal, knockOut, parts[0] != ""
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
	return shapeLimitReason(f, name, limit)
}

// shapeLimitReason names why a creature with this Challenge Rating or level can't become
// f, or "".
func shapeLimitReason(f CreatureForm, name, limit string) string {
	most, ok := challengeEighths(limit)
	if rating, _ := challengeEighths(f.Monster.CR); !ok || rating > most {
		return fmt.Sprintf("%s can't become %s, which has Challenge Rating %s: %s is the highest for it.", name, f.WithArticle(), f.Monster.CR, limit)
	}
	return ""
}
