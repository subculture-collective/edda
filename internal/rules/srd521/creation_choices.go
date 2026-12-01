package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// The isolated creation choice fixtures: an explicitly entitled level 1
// character that takes its class starting equipment once, or level 3 character
// that chooses its subclass once (SRD 5.2.1 PDF pp. 28-43, 57, 64 and 77;
// adapted, see Attribution). No creation or advancement path writes them. They
// grant no class eligibility and no feature effect.

const (
	// ChooseStartingEquipment takes package "a" or "b" (the entry ID).
	ChooseStartingEquipment = "starting-equipment"
	// ChooseSubclass takes the subclass the entry ID names.
	ChooseSubclass = "choose-subclass"

	// CreationChoiceFixtureProfile names the only stored builds that have them.
	CreationChoiceFixtureProfile = "creation-choices-isolated-v1"

	creationChoiceScopeSuffix = "-creation-choices-isolated-fixture"
	startingEquipmentLevel    = 1
	subclassLevel             = 3
	subclassCatalogue         = "srd-5.2.1:character/"
)

// IsCreationChoice identifies the two one-time creation choices.
func IsCreationChoice(kind string) bool {
	return kind == ChooseStartingEquipment || kind == ChooseSubclass
}

// CreationChoiceFixture is the isolated entitlement and the choice saved on it.
type CreationChoiceFixture struct {
	Profile          string `json:"profile"`
	Entitled         bool   `json:"isolated_entitlement"`
	EquipmentPackage string `json:"equipment_package,omitempty"`
	Subclass         string `json:"subclass,omitempty"`
}

// CreationChoice is one open option a sheet offers.
type CreationChoice struct {
	Kind    string `json:"kind"`
	EntryID string `json:"entry_id"`
	Label   string `json:"label"`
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
	{"berserker", "barbarian", "Path of the Berserker", []SubclassFeature{{"frenzy", "Frenzy", 3}, {"mindless-rage", "Mindless Rage", 6}, {"retaliation", "Retaliation", 10}, {"intimidating-presence", "Intimidating Presence", 14}}, ""},
	{"college-of-lore", "bard", "College of Lore", []SubclassFeature{{"bonus-proficiencies", "Bonus Proficiencies", 3}, {"cutting-words", "Cutting Words", 3}, {"magical-discoveries", "Magical Discoveries", 6}, {"peerless-skill", "Peerless Skill", 14}}, ""},
	{"life-domain", "cleric", "Life Domain", []SubclassFeature{{"disciple-of-life", "Disciple of Life", 3}, {"life-domain-spells", "Life Domain Spells", 3}, {"preserve-life", "Preserve Life", 3}, {"blessed-healer", "Blessed Healer", 6}, {"supreme-healing", "Supreme Healing", 17}}, ""},
	{"circle-of-the-land", "druid", "Circle of the Land", []SubclassFeature{{"circle-of-the-land-spells", "Circle of the Land Spells", 3}, {"lands-aid", "Land's Aid", 3}, {"natural-recovery", "Natural Recovery", 6}, {"natures-ward", "Nature's Ward", 10}, {"natures-sanctuary", "Nature's Sanctuary", 14}}, ""},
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
	"monk":      {"Monk", 8, 5, []string{"strength", "dexterity"}},
	"ranger":    {"Ranger", 10, 6, []string{"strength", "dexterity"}},
	"sorcerer":  {"Sorcerer", 6, 4, []string{"constitution", "charisma"}},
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
	unsupported := fmt.Errorf("supported creation choice projection: the entitled isolated level 1 starting equipment or level 3 subclass fixture only")
	if !known || kind == "" || f.Profile != CreationChoiceFixtureProfile || !f.Entitled || b.Bard != nil || b.Barbarian != nil || martialOrCasterFields(b) || b.Armor != "none" || len(b.Expertise) > 0 {
		return nil, unsupported
	}
	subclass, hasSubclass := classSubclass(b.Class)
	if f.EquipmentPackage != "" {
		if _, ok := StartingEquipmentPackage(b.Class, f.EquipmentPackage); !ok || kind != ChooseStartingEquipment {
			return nil, unsupported
		}
	}
	if f.Subclass != "" && (kind != ChooseSubclass || !hasSubclass || f.Subclass != subclass.ID) {
		return nil, unsupported
	}
	table := classFixtureLevel{2, 0, 300}
	if level == subclassLevel {
		table = classFixtureLevel{2, 900, 2700}
	}
	shared := classFixture{class: b.Class, label: class.label, hitDie: class.hitDie, perLevel: class.perLevel, saves: class.saves, levels: map[int]classFixtureLevel{level: table}}
	if err := shared.project(sheet, b, level, hp, maxHP, xp); err != nil {
		return nil, err
	}
	// Armor Class is not derived: some of these classes replace the unarmored
	// formula, and a starting package equips nothing.
	sheet.Scope = fmt.Sprintf("%s-%d%s", b.Class, level, creationChoiceScopeSuffix)
	switch {
	case kind == ChooseStartingEquipment && f.EquipmentPackage == "":
		for _, id := range []string{EquipmentPackageA, EquipmentPackageB} {
			pack, _ := StartingEquipmentPackage(b.Class, id)
			sheet.CreationChoices = append(sheet.CreationChoices, CreationChoice{kind, id, fmt.Sprintf("Package %s: %s", strings.ToUpper(id), pack.Summary())})
		}
	case kind == ChooseSubclass && f.Subclass == "":
		sheet.CreationChoices = []CreationChoice{{kind, subclass.ID, subclass.Name}}
	}
	if f.Subclass != "" {
		sheet.Capabilities = append(sheet.Capabilities, Capability{subclass.ID, subclass.Name, subclass.SourceID(), false})
		for _, feature := range subclass.FeaturesAt(level) {
			sheet.Capabilities = append(sheet.Capabilities, Capability{feature.ID, feature.Name, subclass.FeatureSourceID(feature.ID), false})
		}
	}
	return sheet, nil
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
}

// ResolveCreationChoice describes the choice an open sheet option confirms.
// It writes nothing; Apply saves it on a build.
func ResolveCreationChoice(sheet *CharacterSheet, class string, level int, kind, entry string) (*CreationChoiceReceipt, error) {
	if !IsCreationChoiceFixture(sheet) || !slices.ContainsFunc(sheet.CreationChoices, func(c CreationChoice) bool { return c.Kind == kind && c.EntryID == entry }) {
		return nil, fmt.Errorf("unavailable creation choice")
	}
	receipt := &CreationChoiceReceipt{RulesVersion: "srd-5.2.1", Kind: kind, Class: class, ClassLevel: level, Choice: entry}
	label := creationChoiceClasses[class].label
	if kind == ChooseStartingEquipment {
		pack, ok := StartingEquipmentPackage(class, entry)
		if !ok {
			return nil, fmt.Errorf("unavailable starting equipment")
		}
		receipt.Name = fmt.Sprintf("%s starting equipment package %s", label, strings.ToUpper(entry))
		receipt.Items, receipt.GoldPieces = pack.Items, pack.Gold
		receipt.SourceIDs = []string{subclassCatalogue + "choice/" + class + "/starting-equipment"}
		receipt.Reason = fmt.Sprintf("%s: %s. Items start unequipped and grant no mastery or item effect.", receipt.Name, pack.Summary())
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
	receipt.Reason = fmt.Sprintf("%s chosen at %s level %d. The sheet records %s; their effects are not playable yet. The choice cannot be changed.", subclass.Name, label, level, strings.Join(names, ", "))
	return receipt, nil
}

// Apply saves the confirmed choice on the isolated build.
func (r *CreationChoiceReceipt) Apply(f *CreationChoiceFixture) {
	if r.Kind == ChooseStartingEquipment {
		f.EquipmentPackage = r.Choice
		return
	}
	f.Subclass = r.Choice
}
