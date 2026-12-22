package srd521

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// The isolated creation choice fixtures: an explicitly entitled level 1
// character that takes its class starting equipment once, or level 3 character
// that chooses its subclass once (SRD 5.2.1 PDF pp. 28-43, 57, 64 and 77;
// adapted, see Attribution). No creation or advancement path writes them. They
// grant no class eligibility and no feature effect.

const (
	// ChooseStartingEquipment takes package "a" or "b", or the Fighter's "a",
	// "b" or "c" (the entry ID).
	ChooseStartingEquipment = "starting-equipment"
	// ChooseSubclass takes the subclass the entry ID names.
	ChooseSubclass = "choose-subclass"
	// ChooseBlessedStrikes takes the Cleric's one level 7 option, Divine Strike
	// or Potent Spellcasting; ChooseElementalFury the Druid's, Potent
	// Spellcasting or Primal Strike.
	ChooseBlessedStrikes = "choose-blessed-strikes"
	ChooseElementalFury  = "choose-elemental-fury"

	// CreationChoiceFixtureProfile names the only stored builds that have them.
	CreationChoiceFixtureProfile = "creation-choices-isolated-v1"

	creationChoiceScopeSuffix = "-creation-choices-isolated-fixture"
	startingEquipmentLevel    = 1
	subclassLevel             = 3
	powerChoiceLevel          = 7
	improvedFuryLevel         = 15
	subclassCatalogue         = "srd-5.2.1:character/"
)

// IsCreationChoice identifies the one-time creation choices and the feat
// selection, which share their preview, confirmation and receipt.
func IsCreationChoice(kind string) bool {
	return kind == ChooseOrigin || kind == ChooseStartingEquipment || kind == ChooseSubclass || kind == ChooseBlessedStrikes || kind == ChooseElementalFury || kind == SelectFeat || kind == ChooseWarlock || kind == ChooseCleric || kind == ChooseBard || kind == ChooseDruid || kind == ChooseSorcerer || kind == ChooseRangerDeft || kind == ChoosePaladinStyle || kind == ChoosePaladinSpells || kind == ChooseRangerStyle || kind == ChooseRanger
}

// powerChoice is the one option a class takes at level 7. Only the chosen
// option is ever active: nothing grants the other, at level 15 or from an
// older-book subclass feature of the same name.
type powerChoice struct {
	kind, feature, label string
	options              []powerOption
}

type powerOption struct{ id, name string }

var powerChoices = map[string]powerChoice{
	"cleric": {ChooseBlessedStrikes, "blessed-strikes", "Blessed Strikes", []powerOption{{"divine-strike", "Divine Strike"}, {"potent-spellcasting", "Potent Spellcasting"}}},
	"druid":  {ChooseElementalFury, "elemental-fury", "Elemental Fury", []powerOption{{"potent-spellcasting", "Potent Spellcasting"}, {"primal-strike", "Primal Strike"}}},
}

// option returns the named option's display name.
func (p powerChoice) option(id string) (string, bool) {
	for _, o := range p.options {
		if o.id == id {
			return o.name, true
		}
	}
	return "", false
}

// chosen is the option a fixture saved for its class, or "".
func (f *CreationChoiceFixture) chosen(class string) string {
	switch class {
	case "cleric":
		return f.BlessedStrikes
	case "druid":
		return f.ElementalFury
	}
	return ""
}

// CreationChoiceFixture is the isolated entitlement and the choice saved on it.
type CreationChoiceFixture struct {
	Origin *OriginRecord `json:"origin,omitempty"`
	// BarbarianAdmission is the class-specific half of the isolated Barbarian
	// level-one admission. Origin retains score and language history until it
	// is complete. Confirming equipment is the only transition to a playable
	// class-feature fixture.
	BarbarianAdmission *BarbarianAdmission `json:"barbarian_admission,omitempty"`
	// FighterAdmission is the class-specific half of the isolated Fighter
	// level-one admission. It remains fixture-only until starting equipment is
	// confirmed and the feature fixture is saved.
	FighterAdmission *FighterAdmission `json:"fighter_admission,omitempty"`
	// BardAdmission is the isolated level-one Bard row. Its skills and
	// instrument proficiencies are class choices, not background effects.
	BardAdmission *BardAdmission `json:"bard_admission,omitempty"`
	// SorcererAdmission is the isolated level-one Sorcerer row. Its spells are
	// class choices, checked before the starting-equipment confirmation makes
	// the caster fixture playable.
	SorcererAdmission *SorcererAdmission `json:"sorcerer_admission,omitempty"`
	// WizardAdmission is the isolated level-one Wizard row. Its spellbook is
	// checked before starting-equipment confirmation makes the caster fixture
	// playable.
	WizardAdmission  *WizardAdmission  `json:"wizard_admission,omitempty"`
	DruidAdmission   *DruidAdmission   `json:"druid_admission,omitempty"`
	WarlockAdmission *WarlockAdmission `json:"warlock_admission,omitempty"`
	RangerAdmission  *RangerAdmission  `json:"ranger_admission,omitempty"`
	// Trusted fixture state only. Both package options checkpoint the same
	// pre-existing facts. Neither equipment nor client input supplies grants.
	PendingGrants    []CreationGrant `json:"pending_grants,omitempty"`
	Grants           []CreationGrant `json:"grants,omitempty"`
	Profile          string          `json:"profile"`
	Entitled         bool            `json:"isolated_entitlement"`
	EquipmentPackage string          `json:"equipment_package,omitempty"`
	// Tool is the chosen item package instrument or tool.
	Tool       string `json:"tool,omitempty"`
	Subclass   string `json:"subclass,omitempty"`
	DraconicHP bool   `json:"draconic_hp,omitempty"`
	// BlessedStrikes and ElementalFury are the one option a Cleric or Druid
	// chose at level 7. A fixture saves only the class's own.
	BlessedStrikes string `json:"blessed_strikes,omitempty"`
	ElementalFury  string `json:"elemental_fury,omitempty"`
}

// BarbarianAdmission holds the choices that must already be lawful before an
// isolated level-one Barbarian can take starting equipment. It grants no
// ordinary character-creation access.
type BarbarianAdmission struct {
	Origin    BarbarianOrigin `json:"origin"`
	Masteries []string        `json:"masteries"`
}

// FighterAdmission holds the verified origin, Fighting Style, and Weapon
// Mastery choices for the one supported Human Soldier Fighter fixture.
type FighterAdmission struct {
	Origin    ClassOrigin `json:"origin"`
	Style     string      `json:"style"`
	Masteries []string    `json:"masteries"`
}

// BardAdmission holds the complete Bard row before equipment confirmation.
// Instrument is deliberately separate from Instruments: starting equipment
// need not be one of the three musical instrument proficiencies.
type BardAdmission struct {
	Origin      ClassOrigin `json:"origin"`
	Instruments []string    `json:"instruments"`
	Instrument  string      `json:"instrument"`
	Spells      []string    `json:"spells"`
}

// SorcererAdmission holds the complete first-class Sorcerer row before
// equipment confirmation.
type SorcererAdmission struct {
	Origin ClassOrigin `json:"origin"`
	Spells []string    `json:"spells"`
}

// WizardAdmission holds the complete first-class Wizard row before equipment
// confirmation. Prepared spells are a distinct selection from the initial
// six-spell book.
type WizardAdmission struct {
	Origin   ClassOrigin `json:"origin"`
	Cantrips []string    `json:"cantrips"`
	Book     []string    `json:"book"`
	Prepared []string    `json:"prepared"`
}

func (f *CreationChoiceFixture) validBardAdmission(b *Build, level int) bool {
	if f == nil || f.BardAdmission == nil || f.BarbarianAdmission != nil || f.FighterAdmission != nil {
		return false
	}
	a := f.BardAdmission
	if a.Origin.Class != "bard" || !f.validAdmissionOrigin(b, level, a.Origin) || !correctMasteryKinds(a.Instruments, bardInstruments, 3) || a.Instrument != f.Tool || (a.Instrument != "" && !slices.Contains(bardInstruments, a.Instrument)) {
		return false
	}
	cantrips, leveled := 0, 0
	for i, id := range a.Spells {
		spell, ok := BardListSpell(id)
		_, executable := CohortSpellByID(id)
		if !ok || !executable || slices.Contains(a.Spells[:i], id) {
			return false
		}
		switch spell.Level {
		case 0:
			cantrips++
		case 1:
			leveled++
		default:
			return false
		}
	}
	return cantrips == BardCantrips(1) && leveled == BardPreparedCount(1)
}

func (f *CreationChoiceFixture) validSorcererAdmission(b *Build, level int) bool {
	if f == nil || f.SorcererAdmission == nil || f.BarbarianAdmission != nil || f.FighterAdmission != nil || f.BardAdmission != nil {
		return false
	}
	a := f.SorcererAdmission
	if a.Origin.Class != "sorcerer" || !f.validAdmissionOrigin(b, level, a.Origin) {
		return false
	}
	cantrips, leveled := 0, 0
	for i, id := range a.Spells {
		spell, listed := SorcererListSpell(id)
		_, executable := CohortSpellByID(id)
		if !listed || !executable || slices.Contains(a.Spells[:i], id) {
			return false
		}
		switch spell.Level {
		case 0:
			cantrips++
		case 1:
			leveled++
		default:
			return false
		}
	}
	return cantrips == sorcererCantrips(1) && leveled == SorcererPreparedCount(1)
}

func (f *CreationChoiceFixture) validWizardAdmission(b *Build, level int) bool {
	if f == nil || f.WizardAdmission == nil || f.BarbarianAdmission != nil || f.FighterAdmission != nil || f.BardAdmission != nil || f.SorcererAdmission != nil {
		return false
	}
	a := f.WizardAdmission
	if a.Origin.Class != "wizard" || !f.validAdmissionOrigin(b, level, a.Origin) {
		return false
	}
	book, err := InitialSpellbook(a.Cantrips, a.Book)
	if err != nil || len(a.Prepared) != WizardPreparedCount(1) {
		return false
	}
	book.Prepared = slices.Clone(a.Prepared)
	return validateWizardSpellbook(1, "", book) == nil
}

func (f *CreationChoiceFixture) validAdmissionOrigin(b *Build, level int, origin ClassOrigin) bool {
	if f.Origin == nil || b == nil || b.Class != origin.Class || level != 1 ||
		b.Armor != "none" || b.Shield || b.Features != nil || b.Barbarian != nil || b.Monk != nil ||
		b.Multiclass != nil || b.FeatSelection != nil || b.Advancement != nil || b.HitDice != 1 ||
		len(b.Expertise) != 0 || len(f.PendingGrants) != 0 || len(f.Grants) != 0 ||
		origin.Background != f.Origin.Background || f.EquipmentPackage != "" {
		return false
	}
	p, err := PreviewClassOrigin(origin)
	if err != nil {
		return false
	}
	actual, expected := slices.Clone(b.Skills), make([]string, 0, len(p.Skills))
	for _, skill := range p.Skills {
		expected = append(expected, skill.Skill)
	}
	slices.Sort(actual)
	slices.Sort(expected)
	return slices.Equal(actual, expected)
}

func (f *CreationChoiceFixture) validFighterAdmission(b *Build, level int) bool {
	if f == nil || f.FighterAdmission == nil || f.BarbarianAdmission != nil {
		return false
	}
	a := f.FighterAdmission
	choices := FighterChoices{Style: a.Style, Masteries: a.Masteries}
	return a.Origin.Class == "fighter" && a.Origin.Species == "human" && a.Origin.Background == "soldier" &&
		f.validAdmissionOrigin(b, level, a.Origin) && ValidateFighterChoices(&choices, level, "") == nil &&
		correctMasteryKinds(choices.Masteries, FighterMasteryWeapons(), 3)
}

func (f *CreationChoiceFixture) validBarbarianAdmission(b *Build, level int) bool {
	if f == nil || f.BarbarianAdmission == nil || f.FighterAdmission != nil {
		return false
	}
	a := f.BarbarianAdmission
	return a.Origin.Class == "barbarian" && f.validAdmissionOrigin(b, level, a.Origin) &&
		ValidateBarbarianMastery(level, a.Masteries) == nil
}

func (f *CreationChoiceFixture) admissionOriginComplete(abilities map[string]int) bool {
	if f == nil || (f.BarbarianAdmission == nil && f.FighterAdmission == nil && f.BardAdmission == nil && f.SorcererAdmission == nil && f.WizardAdmission == nil && f.DruidAdmission == nil && f.WarlockAdmission == nil && f.RangerAdmission == nil) || f.Origin == nil {
		return false
	}
	if choices, err := f.Origin.options(); err != nil || len(choices) != 0 {
		return false
	}
	scores, err := f.Origin.FinalScores()
	return err == nil && maps.Equal(scores, abilities)
}

// BardFeatureFixture returns Bard's initial resource entitlement. The
// confirmation path persists its spell cohort beside this feature fixture.
func (f *CreationChoiceFixture) BardFeatureFixture(b *Build, level int) (*FeatureFixture, *CastingBuild, error) {
	if !f.validBardAdmission(b, level) || !f.admissionOriginComplete(b.Abilities) {
		return nil, nil, fmt.Errorf("a complete authorized Bard admission is required")
	}
	return &FeatureFixture{Profile: FeatureFixtureProfile, Entitled: true, ArmorClass: 10 + abilityModifier(b.Abilities["dexterity"]), BardInstruments: slices.Clone(f.BardAdmission.Instruments)}, &CastingBuild{Verbal: true, Somatic: true, Focus: true, SpellCohort: &SpellCohortFixture{Profile: BardCastProfile, Entitled: true, Spells: slices.Clone(f.BardAdmission.Spells)}}, nil
}

// SorcererFeatureFixture returns Sorcerer's initial resource and casting
// entitlements. Confirmation persists its chosen cohort spells beside the
// feature fixture.
func (f *CreationChoiceFixture) SorcererFeatureFixture(b *Build, level int) (*FeatureFixture, *CastingBuild, error) {
	if !f.validSorcererAdmission(b, level) || !f.admissionOriginComplete(b.Abilities) {
		return nil, nil, fmt.Errorf("a complete authorized Sorcerer admission is required")
	}
	return &FeatureFixture{Profile: FeatureFixtureProfile, Entitled: true, SorcererTraining: true, ArmorClass: 10 + abilityModifier(b.Abilities["dexterity"])}, &CastingBuild{Verbal: true, Somatic: true, Focus: true, SpellCohort: &SpellCohortFixture{Profile: ArcaneCastProfile, Entitled: true, Spells: slices.Clone(f.SorcererAdmission.Spells)}}, nil
}

// WizardFeatureFixture returns Wizard's initial resource and casting
// entitlements. Confirmation persists its chosen spellbook beside the feature
// fixture.
func (f *CreationChoiceFixture) WizardFeatureFixture(b *Build, level int) (*FeatureFixture, *CastingBuild, error) {
	if !f.validWizardAdmission(b, level) || !f.admissionOriginComplete(b.Abilities) {
		return nil, nil, fmt.Errorf("a complete authorized Wizard admission is required")
	}
	a := f.WizardAdmission
	book, _ := InitialSpellbook(a.Cantrips, a.Book)
	book.Prepared = slices.Clone(a.Prepared)
	return &FeatureFixture{Profile: FeatureFixtureProfile, Entitled: true, WizardTraining: true, ArmorClass: 10 + abilityModifier(b.Abilities["dexterity"]), Spellbook: book}, &CastingBuild{Verbal: true, Somatic: true, SpellCohort: &SpellCohortFixture{Profile: ArcaneCastProfile, Entitled: true}}, nil
}

// BarbarianFeatureFixture returns the only saved form of a completed isolated
// Barbarian admission. The equipment confirmation owns this conversion, after
// it has revalidated the complete origin and mastery choices.
func (f *CreationChoiceFixture) BarbarianFeatureFixture(b *Build, level int) (*FeatureFixture, error) {
	if !f.validBarbarianAdmission(b, level) || !f.admissionOriginComplete(b.Abilities) {
		return nil, fmt.Errorf("a complete authorized Barbarian origin and mastery selection are required")
	}
	return &FeatureFixture{
		Profile:  FeatureFixtureProfile,
		Entitled: true,
		BarbarianChoices: &BarbarianChoices{
			Masteries: slices.Clone(f.BarbarianAdmission.Masteries),
		},
	}, nil
}

// FighterFeatureFixture returns the only saved form of a completed isolated
// Fighter admission. Starting equipment confirmation owns this conversion.
func (f *CreationChoiceFixture) FighterFeatureFixture(b *Build, level int) (*FeatureFixture, error) {
	if !f.validFighterAdmission(b, level) || !f.admissionOriginComplete(b.Abilities) {
		return nil, fmt.Errorf("a complete authorized Fighter origin, Fighting Style, and mastery selection are required")
	}
	a := f.FighterAdmission
	return &FeatureFixture{
		Profile:  FeatureFixtureProfile,
		Entitled: true,
		FighterChoices: &FighterChoices{
			Style:     a.Style,
			Masteries: slices.Clone(a.Masteries),
		},
	}, nil
}

// CreationChoice is one open option a sheet offers.
type CreationChoice struct {
	Kind    string `json:"kind"`
	EntryID string `json:"entry_id"`
	Label   string `json:"label"`
	// Tool is the instrument or tool in the Bard or Monk starting package.
	Tool string `json:"tool,omitempty"`
}

// SubclassFeature is a feature a subclass grants from a class level.
type SubclassFeature struct {
	ID, Name string
	Level    int
}

// Subclass is the one subclass the pinned source gives a class.
type Subclass struct {
	ID, Class, Name string
	Features        []SubclassFeature
	// record suffixes the catalogue's subclass record, where it has one.
	record string
}

// subclasses holds each feature gated only by class level. The Circle of the
// Land's four land spell lists depend on a later land choice, not on a level.
var subclasses = []Subclass{
	{"champion", "fighter", "Champion", []SubclassFeature{{"improved-critical", "Improved Critical", 3}, {"remarkable-athlete", "Remarkable Athlete", 3}, {"additional-fighting-style", "Additional Fighting Style", 7}, {"heroic-warrior", "Heroic Warrior", 10}, {"superior-critical", "Superior Critical", 15}, {"survivor", "Survivor", 18}}, ""},
	{"berserker", "barbarian", "Path of the Berserker", []SubclassFeature{{"frenzy", "Frenzy", 3}, {"mindless-rage", "Mindless Rage", 6}, {"retaliation", "Retaliation", 10}, {"intimidating-presence", "Intimidating Presence", 14}}, ""},
	{"college-of-lore", "bard", "College of Lore", []SubclassFeature{{"bonus-proficiencies", "Bonus Proficiencies", 3}, {"cutting-words", "Cutting Words", 3}, {"magical-discoveries", "Magical Discoveries", 6}, {"peerless-skill", "Peerless Skill", 14}}, ""},
	{"life-domain", "cleric", "Life Domain", []SubclassFeature{{"disciple-of-life", "Disciple of Life", 3}, {"life-domain-spells", "Life Domain Spells", 3}, {"preserve-life", "Preserve Life", 3}, {"blessed-healer", "Blessed Healer", 6}, {"supreme-healing", "Supreme Healing", 17}}, ""},
	{OathOfDevotion, "paladin", "Oath of Devotion", []SubclassFeature{{"oath-of-devotion-spells", "Oath of Devotion Spells", 3}, {"sacred-weapon", "Sacred Weapon", 3}, {"aura-of-devotion", "Aura of Devotion", 7}, {"smite-of-protection", "Smite of Protection", 15}, {"holy-nimbus", "Holy Nimbus", 20}}, "/identity"},
	{"circle-of-the-land", "druid", "Circle of the Land", []SubclassFeature{{"circle-of-the-land-spells", "Circle of the Land Spells", 3}, {"lands-aid", "Land's Aid", 3}, {"natural-recovery", "Natural Recovery", 6}, {"natures-ward", "Nature's Ward", 10}, {"natures-sanctuary", "Nature's Sanctuary", 14}}, ""},
	{DraconicSorcery, "sorcerer", "Draconic Sorcery", []SubclassFeature{{"draconic-resilience", "Draconic Resilience", 3}, {"draconic-spells", "Draconic Spells", 3}, {"elemental-affinity", "Elemental Affinity", 6}, {"dragon-wings", "Dragon Wings", 14}, {"dragon-companion", "Dragon Companion", 18}}, "/identity"},
	{Evoker, "wizard", "Evoker", []SubclassFeature{{"evocation-savant", "Evocation Savant", 3}, {"potent-cantrip", "Potent Cantrip", 3}, {"sculpt-spells", "Sculpt Spells", 6}, {"empowered-evocation", "Empowered Evocation", 10}, {"overchannel", "Overchannel", 14}}, "/identity"},
	{Hunter, "ranger", "Hunter", []SubclassFeature{{"hunters-lore", "Hunter’s Lore", 3}, {"hunters-prey", "Hunter’s Prey", 3}, {"defensive-tactics", "Defensive Tactics", 7}, {"superior-hunters-prey", "Superior Hunter’s Prey", 11}, {"superior-hunters-defense", "Superior Hunter’s Defense", 15}}, "/identity"},
	{Thief, "rogue", "Thief", []SubclassFeature{{"fast-hands", "Fast Hands", FastHandsLevel}, {"second-story-work", "Second-Story Work", SecondStoryWorkLevel}, {"supreme-sneak", "Supreme Sneak", SupremeSneakLevel}, {"use-magic-device", "Use Magic Device", UseMagicDeviceLevel}, {"thiefs-reflexes", "Thief’s Reflexes", ThiefsReflexesLevel}}, "/identity"},
	fiendPatron,
	{"warrior-of-the-open-hand", "monk", "Warrior of the Open Hand", []SubclassFeature{{"open-hand-technique", "Open Hand Technique", 3}, {"wholeness-of-body", "Wholeness of Body", 6}, {"fleet-step", "Fleet Step", 11}, {"quivering-palm", "Quivering Palm", 17}}, "/identity"},
}

func classSubclass(class string) (Subclass, bool) {
	for _, s := range subclasses {
		if s.Class == class {
			return s, true
		}
	}
	return Subclass{}, false
}

// FeaturesAt returns the features a character has at its level in the class
// itself, never its total character level.
func (s Subclass) FeaturesAt(classLevel int) []SubclassFeature {
	return slices.DeleteFunc(slices.Clone(s.Features), func(f SubclassFeature) bool { return f.Level > classLevel })
}

// SourceID is the subclass's catalogue record.
func (s Subclass) SourceID() string {
	return subclassCatalogue + "subclass/" + s.Class + "/" + s.ID + s.record
}

// FeatureSourceID is a feature's catalogue record.
func (s Subclass) FeatureSourceID(feature string) string {
	return subclassCatalogue + "feature/" + s.Class + "/" + s.ID + "/" + feature
}

// creationChoiceClass is what an isolated class sheet derives.
type creationChoiceClass struct {
	label            string
	hitDie, perLevel int
	saves            []string
}

var creationChoiceClasses = map[string]creationChoiceClass{
	"barbarian": {"Barbarian", 12, 7, []string{"strength", "constitution"}},
	"bard":      {"Bard", 8, 5, []string{"dexterity", "charisma"}},
	"cleric":    {"Cleric", 8, 5, []string{"wisdom", "charisma"}},
	"druid":     {"Druid", 8, 5, []string{"intelligence", "wisdom"}},
	"fighter":   {"Fighter", 10, 6, []string{"strength", "constitution"}},
	"monk":      {"Monk", 8, 5, []string{"strength", "dexterity"}},
	"paladin":   {"Paladin", 10, 6, []string{"wisdom", "charisma"}},
	"ranger":    {"Ranger", 10, 6, []string{"strength", "dexterity"}},
	"rogue":     {"Rogue", 8, 5, []string{"dexterity", "intelligence"}},
	"sorcerer":  {"Sorcerer", 6, 4, []string{"constitution", "charisma"}},
	"warlock":   {"Warlock", 8, 5, []string{"wisdom", "charisma"}},
	"wizard":    {"Wizard", 6, 4, []string{"intelligence", "wisdom"}},
}

// creationChoiceKind is the choice a class has at a level, or "". The Cleric
// takes its starting equipment in the supported Human Cleric creation instead.
func creationChoiceKind(class string, level int) string {
	if _, ok := classStartingEquipment[class]; ok && level == startingEquipmentLevel && class != "cleric" {
		return ChooseStartingEquipment
	}
	if _, ok := classSubclass(class); ok && level == subclassLevel {
		return ChooseSubclass
	}
	if p, ok := powerChoices[class]; ok && level == powerChoiceLevel {
		return p.kind
	}
	return ""
}

// IsCreationChoiceFixture reports a sheet projected from these fixtures.
func IsCreationChoiceFixture(sheet *CharacterSheet) bool {
	return sheet != nil && strings.HasSuffix(sheet.Scope, creationChoiceScopeSuffix)
}

// projectCreationChoiceFixture derives the isolated sheet. Every field another
// fixture owns must be empty, and the saved choice must fit class and level.
func projectCreationChoiceFixture(sheet *CharacterSheet, b *Build, level, hp, maxHP, xp int) (*CharacterSheet, error) {
	f := b.CreationChoices
	class, known := creationChoiceClasses[b.Class]
	kind := creationChoiceKind(b.Class, level)
	power, hasPower := powerChoices[b.Class]
	// Higher-level Champion fixtures represent a choice already made at
	// Fighter 3. They cannot select a subclass or gain public admission.
	if b.Class == "fighter" && level > subclassLevel && level <= 20 && f != nil && f.Subclass == "champion" {
		kind = ChooseSubclass
	}
	// A Druid at level 15 holds only the level 7 choice, already made.
	improved := b.Class == "druid" && level == improvedFuryLevel && f != nil && f.ElementalFury != ""
	if improved {
		kind = power.kind
	}
	unsupported := fmt.Errorf("supported creation choice projection: the entitled isolated level 1 starting equipment, level 3 subclass or level 7 Blessed Strikes or Elemental Fury fixture only")
	if !known || kind == "" || f.Profile != CreationChoiceFixtureProfile || !f.Entitled || b.Bard != nil || b.Barbarian != nil || martialOrCasterFields(b) || b.Armor != "none" || len(b.Expertise) > 0 {
		return nil, unsupported
	}
	if f.BarbarianAdmission != nil && !f.validBarbarianAdmission(b, level) {
		return nil, unsupported
	}
	if f.FighterAdmission != nil && !f.validFighterAdmission(b, level) {
		return nil, unsupported
	}
	if f.BardAdmission != nil && !f.validBardAdmission(b, level) {
		return nil, unsupported
	}
	if f.SorcererAdmission != nil && !f.validSorcererAdmission(b, level) {
		return nil, unsupported
	}
	if f.WizardAdmission != nil && !f.validWizardAdmission(b, level) {
		return nil, unsupported
	}
	if f.DruidAdmission != nil && !f.validDruidAdmission(b, level) {
		return nil, unsupported
	}
	if f.WarlockAdmission != nil && !f.validWarlockAdmission(b, level) {
		return nil, unsupported
	}
	if f.RangerAdmission != nil && !f.validRangerAdmission(b, level) {
		return nil, unsupported
	}
	if (b.Class == "bard" && f.BardAdmission == nil) || (b.Class == "sorcerer" && f.Origin != nil && f.SorcererAdmission == nil) || (b.Class == "wizard" && f.Origin != nil && f.WizardAdmission == nil) {
		if level == startingEquipmentLevel && kind == ChooseStartingEquipment {
			return nil, unsupported
		}
	}
	subclass, hasSubclass := classSubclass(b.Class)
	if f.Tool != "" && !validStartingTool(b.Class, f.Tool) {
		return nil, unsupported
	}
	if f.EquipmentPackage != "" {
		// Only package A holds the Monk's tool; the proficiency stays either way.
		tool := ""
		if f.EquipmentPackage == EquipmentPackageA {
			tool = f.Tool
		}
		if _, ok := StartingEquipmentFor(b.Class, f.EquipmentPackage, tool); !ok || kind != ChooseStartingEquipment {
			return nil, unsupported
		}
	}
	if f.Subclass != "" && (level < subclassLevel || !hasSubclass || f.Subclass != subclass.ID) {
		return nil, unsupported
	}
	// Each class saves only its own power choice, and only a listed option.
	if (f.BlessedStrikes != "" && b.Class != "cleric") || (f.ElementalFury != "" && b.Class != "druid") {
		return nil, unsupported
	}
	if chosen := f.chosen(b.Class); chosen != "" {
		if _, ok := power.option(chosen); !ok || !hasPower || kind != power.kind {
			return nil, unsupported
		}
	}
	table := classFixtureLevel{2 + (level-1)/4, experienceByLevel[level-1], experienceByLevel[min(level, 19)]}
	shared := classFixture{class: b.Class, label: class.label, hitDie: class.hitDie, perLevel: class.perLevel, saves: class.saves, levels: map[int]classFixtureLevel{level: table}}
	projected := *b
	if !f.projectGrants(&projected, level) {
		return nil, unsupported
	}
	if err := shared.project(sheet, &projected, level, hp, maxHP, xp); err != nil {
		return nil, err
	}
	if (f.BarbarianAdmission != nil || f.FighterAdmission != nil || f.BardAdmission != nil || f.SorcererAdmission != nil || f.WizardAdmission != nil || f.DruidAdmission != nil || f.WarlockAdmission != nil || f.RangerAdmission != nil) && (xp != 0 || hp != sheet.MaxHP.Value) {
		return nil, unsupported
	}
	// Armor Class is not derived: some of these classes replace the unarmored
	// formula, and a starting package equips nothing.
	sheet.Scope = fmt.Sprintf("%s-%d%s", b.Class, level, creationChoiceScopeSuffix)
	if f.Origin != nil && ((f.BarbarianAdmission == nil && f.FighterAdmission == nil && f.BardAdmission == nil && f.SorcererAdmission == nil && f.WizardAdmission == nil && f.DruidAdmission == nil && f.WarlockAdmission == nil && f.RangerAdmission == nil) || !f.admissionOriginComplete(b.Abilities)) {
		if level != 1 || (b.Class != "barbarian" && f.FighterAdmission == nil && f.BardAdmission == nil && f.SorcererAdmission == nil && f.WizardAdmission == nil && f.DruidAdmission == nil && f.WarlockAdmission == nil && f.RangerAdmission == nil) || f.EquipmentPackage != "" || len(f.PendingGrants) != 0 || len(f.Grants) != 0 {
			return nil, unsupported
		}
		if len(f.Origin.Adjustment) > 0 {
			scores, err := f.Origin.FinalScores()
			if err != nil || !maps.Equal(scores, b.Abilities) {
				return nil, unsupported
			}
		}
		options, err := f.Origin.options()
		if err != nil {
			return nil, unsupported
		}
		sheet.CreationChoices = options
		return sheet, nil
	}
	switch {
	case kind == ChooseStartingEquipment && f.EquipmentPackage == "":
		for _, id := range StartingEquipmentIDs(b.Class) {
			tool := ""
			if id == EquipmentPackageA {
				tool = f.Tool
			}
			// Without a required tool or instrument selection only the gold package is offered.
			if pack, ok := StartingEquipmentFor(b.Class, id, tool); ok {
				label := fmt.Sprintf("Package %s: %s", strings.ToUpper(id), pack.Summary())
				if b.Class == "bard" && f.BardAdmission != nil {
					a := f.BardAdmission
					label += ". Bard class skills: " + strings.Join(a.Origin.ClassSkills, ", ") + "; musical instruments: " + strings.Join(a.Instruments, ", ") + "; spells: " + strings.Join(a.Spells, ", ")
				}
				if b.Class == "sorcerer" && f.SorcererAdmission != nil {
					label += ". Sorcerer class skills: " + strings.Join(f.SorcererAdmission.Origin.ClassSkills, ", ") + "; spells: " + strings.Join(f.SorcererAdmission.Spells, ", ")
				}
				if b.Class == "wizard" && f.WizardAdmission != nil {
					a := f.WizardAdmission
					label += fmt.Sprintf(". Wizard class skills: %s; %d cantrips; a six-spell initial book with %d prepared spells", strings.Join(a.Origin.ClassSkills, ", "), len(a.Cantrips), len(a.Prepared))
				}
				if b.Class == "warlock" && f.WarlockAdmission != nil {
					label = fmt.Sprintf("Package %s: %s. %s", strings.ToUpper(id), WarlockExpandedStartingEquipment(pack).Summary(), WarlockAdmissionSummary(f.WarlockAdmission))
				}
				if b.Class == "druid" && f.DruidAdmission != nil {
					a := f.DruidAdmission
					label += fmt.Sprintf(". Druid class skills: %s; Primal Order: %s; spells: %s", strings.Join(a.Origin.ClassSkills, ", "), a.Origin.Order, strings.Join(a.Spells, ", "))
				}
				if b.Class == "ranger" && f.RangerAdmission != nil {
					label += ". " + RangerAdmissionSummary(f.RangerAdmission)
				}
				sheet.CreationChoices = append(sheet.CreationChoices, CreationChoice{kind, id, label, tool})
			}
		}
	case kind == ChooseSubclass && f.Subclass == "":
		sheet.CreationChoices = []CreationChoice{{kind, subclass.ID, subclass.Name, ""}}
	case hasPower && kind == power.kind && f.chosen(b.Class) == "":
		for _, o := range power.options {
			sheet.CreationChoices = append(sheet.CreationChoices, CreationChoice{kind, o.id, power.label + ": " + o.name, ""})
		}
	}
	if chosen := f.chosen(b.Class); chosen != "" {
		name, _ := power.option(chosen)
		sheet.Capabilities = append(sheet.Capabilities, Capability{power.feature, power.label + ": " + name, subclassCatalogue + "feature/" + b.Class + "/" + power.feature, false})
		if improved {
			sheet.Capabilities = append(sheet.Capabilities, Capability{"improved-" + power.feature, "Improved " + power.label + ": " + name + " only", subclassCatalogue + "feature/" + b.Class + "/improved-" + power.feature, false})
		}
	}
	if f.Subclass != "" {
		projectSubclassFeatures(sheet, subclass, level)
	}
	return sheet, nil
}

func projectSubclassFeatures(sheet *CharacterSheet, subclass Subclass, level int) {
	sheet.Capabilities = append(sheet.Capabilities, Capability{subclass.ID, subclass.Name, subclass.SourceID(), false})
	for _, feature := range subclass.FeaturesAt(level) {
		sheet.Capabilities = append(sheet.Capabilities, Capability{feature.ID, feature.Name, subclass.FeatureSourceID(feature.ID), subclass.ID == "champion" && (feature.ID == RemarkableAthlete || feature.ID == ImprovedCritical || feature.ID == SuperiorCritical || feature.ID == HeroicWarrior)})
		if subclass.ID == "champion" && feature.ID == "survivor" {
			sheet.Capabilities = append(sheet.Capabilities, Capability{HeroicRally, "Heroic Rally", heroicRallySource, true})
			sheet.Capabilities = append(sheet.Capabilities, Capability{DefyDeath, "Defy Death", DefyDeathSource, true})
		}
	}
}

// CreationChoiceReceipt is the player-safe record of one confirmed choice.
type CreationChoiceReceipt struct {
	RulesVersion string `json:"rules_version"`
	Kind         string `json:"kind"`
	Class        string `json:"class"`
	ClassLevel   int    `json:"class_level"`
	Choice       string `json:"choice"`
	Name         string `json:"name"`
	// Items and GoldPieces are what a starting equipment package adds.
	Items      []EquipmentGrant `json:"items,omitempty"`
	GoldPieces int              `json:"gold_pieces,omitempty"`
	// GrantIDs are the catalogue features a subclass gives at this class level.
	GrantIDs  []string `json:"grant_ids,omitempty"`
	SourceIDs []string `json:"source_ids"`
	Reason    string   `json:"reason"`
	// Feat is a feat selection's grant, feat and ability score change.
	Feat *FeatSelection `json:"feat,omitempty"`
	// Warlock is a Warlock choice's added and removed source grants.
	Warlock *WarlockChoice `json:"warlock,omitempty"`
	// Cleric is a Cleric choice's added and removed spells.
	Cleric *ClericChoice `json:"cleric,omitempty"`
	// Bard is a Bard choice's added and removed spells.
	Bard *BardChoice `json:"bard,omitempty"`
	// Druid is a Druid choice's added and removed spells.
	Druid *DruidChoice `json:"druid,omitempty"`
	// Paladin is a Paladin choice's added and removed spells.
	Paladin *PaladinSpellChoice `json:"paladin,omitempty"`
	// Sorcerer is a Sorcerer choice's added and removed spells.
	Sorcerer *SorcererChoice `json:"sorcerer,omitempty"`
	// Ranger is a Ranger choice's added and removed spells.
	Ranger *ClericChoice `json:"ranger,omitempty"`
}

// ResolveCreationChoice describes the choice an open sheet option confirms.
// It writes nothing; Apply saves it on a build.
func ResolveCreationChoice(sheet *CharacterSheet, class string, level int, kind, entry string) (*CreationChoiceReceipt, error) {
	i := slices.IndexFunc(sheet.CreationChoices, func(c CreationChoice) bool { return c.Kind == kind && c.EntryID == entry })
	monkSubclass := kind == ChooseSubclass && class == "monk" && entry == OpenHand &&
		level >= subclassLevel && IsMonkFixture(sheet) && sheet.MonkLevel == level
	paladinOath := kind == ChooseSubclass && class == "paladin" && entry == OathOfDevotion && IsClassFeatureFixture(sheet)
	if i < 0 || (!IsCreationChoiceFixture(sheet) && kind != ChooseOrigin && !monkSubclass && !paladinOath) {
		return nil, fmt.Errorf("unavailable creation choice")
	}
	receipt := &CreationChoiceReceipt{RulesVersion: "srd-5.2.1", Kind: kind, Class: class, ClassLevel: level, Choice: entry}
	if kind == ChooseOrigin {
		receipt.Name = "Origin choice"
		receipt.Reason = sheet.CreationChoices[i].Label
		receipt.SourceIDs = []string{languageTableSource}
		if strings.HasPrefix(entry, "background/") || strings.HasPrefix(entry, "human/") {
			if !IsFeatSelectionFixture(sheet) {
				return nil, fmt.Errorf("unavailable background")
			}
			receipt.SourceIDs = nil
		} else if AlignmentChoice(entry) != "" {
			receipt.SourceIDs = nil
		} else if entry != "roll-language" && !strings.HasPrefix(entry, "language-") {
			receipt.SourceIDs = []string{prefix + "character/ability-modifiers"}
		}
		return receipt, nil
	}
	label := creationChoiceClasses[class].label
	if kind == ChooseStartingEquipment {
		pack, ok := StartingEquipmentFor(class, entry, sheet.CreationChoices[i].Tool)
		if !ok {
			return nil, fmt.Errorf("unavailable starting equipment")
		}
		receipt.Name = fmt.Sprintf("%s starting equipment package %s", label, strings.ToUpper(entry))
		receipt.Items, receipt.GoldPieces = pack.Items, pack.Gold
		receipt.SourceIDs = []string{subclassCatalogue + "choice/" + class + "/starting-equipment"}
		receipt.Reason = fmt.Sprintf("%s: %s. Items start unequipped and grant no mastery or item effect.", receipt.Name, pack.Summary())
		return receipt, nil
	}
	if power, ok := powerChoices[class]; ok && kind == power.kind {
		name, ok := power.option(entry)
		if !ok || level != powerChoiceLevel {
			return nil, fmt.Errorf("unavailable %s option", power.label)
		}
		receipt.Name = power.label + ": " + name
		receipt.SourceIDs = []string{subclassCatalogue + "feature/" + class + "/" + power.feature}
		receipt.Reason = fmt.Sprintf("%s chosen at %s level %d. Only this option is active: the other option is not granted, and no older-book subclass version of it stacks with it. Its effect is not playable yet. The choice cannot be changed.", receipt.Name, label, level)
		return receipt, nil
	}
	subclass, ok := classSubclass(class)
	if !ok || subclass.ID != entry {
		return nil, fmt.Errorf("unavailable subclass")
	}
	names := []string{}
	for _, feature := range subclass.FeaturesAt(level) {
		names = append(names, feature.Name)
		receipt.GrantIDs = append(receipt.GrantIDs, subclass.FeatureSourceID(feature.ID))
	}
	receipt.Name = subclass.Name
	receipt.SourceIDs = []string{subclass.SourceID()}
	if subclass.ID == DraconicSorcery {
		receipt.Reason = "Choose Draconic Sorcery at Sorcerer level 3. Draconic Resilience adds 3 maximum HP without healing. The sheet records Draconic Spells separately. This choice is permanent."
		return receipt, nil
	}
	if monkSubclass {
		receipt.Reason = fmt.Sprintf("Warrior of the Open Hand chosen at Monk level %d. The sheet records %s. This choice is permanent.", level, strings.Join(names, ", "))
		return receipt, nil
	}
	receipt.Reason = fmt.Sprintf("%s chosen at %s level %d. The sheet records %s; their effects are not playable yet. The choice cannot be changed.", subclass.Name, label, level, strings.Join(names, ", "))
	return receipt, nil
}

// Apply saves the confirmed choice on the isolated build.
func (r *CreationChoiceReceipt) Apply(f *CreationChoiceFixture) {
	switch r.Kind {
	case ChooseOrigin:
		return // requires trusted dice at confirmation
	case ChooseStartingEquipment:
		if f.EquipmentPackage == "" && len(f.PendingGrants) > 0 {
			f.Grants = slices.Clone(f.PendingGrants)
			f.PendingGrants = nil
		}
		f.EquipmentPackage = r.Choice
	case ChooseBlessedStrikes:
		f.BlessedStrikes = r.Choice
	case ChooseElementalFury:
		f.ElementalFury = r.Choice
	default:
		f.Subclass = r.Choice
		f.DraconicHP = r.Choice == DraconicSorcery
	}
}
