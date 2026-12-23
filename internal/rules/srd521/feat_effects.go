package srd521

import (
	"fmt"
	"slices"
	"strings"
	"sync"
)

// Feat effects (SRD 5.2.1 PDF pp. 87-88; adapted, see Attribution). Each saved
// feat of the isolated feat selection fixture is replayed on every projection
// and changes the sheet only through the shared systems: skills, Initiative,
// Armor Class and the weapon attack. A feat's effect is never saved, so a
// removed feat removes it and a replay never stacks it.

const (
	alertSource   = prefix + "feats/alert"
	skilledSource = prefix + "feats/skilled"
	archerySource = prefix + "feats/archery"
	defenseSource = prefix + "feats/defense"
	twfSource     = prefix + "feats/two-weapon-fighting"

	// FeatAlert is the Alert feat's ID.
	FeatAlert = "alert"
	// FeatBoonOfTruesight is the Boon of Truesight's ID; it gives Truesight
	// out to BoonTruesightFeet.
	FeatBoonOfTruesight = "boon-of-truesight"
	BoonTruesightFeet   = 60

	// ArcheryBonus is the Ranged weapon attack bonus of the Archery feat.
	ArcheryBonus = 2
	// DefenseBonus is the Armor Class bonus of the Defense feat.
	DefenseBonus = 1
)

// FeatEffectCapability is the sheet capability a saved feat leaves.
func featCapabilityID(id string) string { return "feat-" + id }

// HasFeat recognizes the feats of the feat fixture and of a class record: its
// Fighting Style, a Warlock's lessons and the feats its levels gave. A
// multiclass fixture has only the styles of an admitted Fighter.
func HasFeat(sheet *CharacterSheet, id string) bool {
	if IsFeatSelectionFixture(sheet) {
		return slices.ContainsFunc(sheet.Capabilities, func(c Capability) bool { return c.ID == featCapabilityID(id) })
	}
	if sheet == nil {
		return false
	}
	// Only a class with the Fighting Style feature has a style.
	_, style := fighterStyle(id)
	fighter := fixtureClassLevel(sheet, "fighter") > 0 ||
		IsMulticlassFixture(sheet) && slices.ContainsFunc(sheet.Capabilities, func(c Capability) bool {
			return c.ID == "multiclass-proficiencies-fighter" && c.SourceID == multiclassSource
		})
	if style && !fighter && PaladinLevel(sheet) < 2 && RangerCohortLevel(sheet) < 2 || !style && !IsClassFeatureFixture(sheet) {
		return false
	}
	return slices.ContainsFunc(sheet.Capabilities, func(c Capability) bool {
		return c.ID == featCapabilityID(id) && c.SourceID == featCatalogue+id
	})
}

var (
	armorOnce  sync.Once
	armorTable map[string]ItemArmor
	armorNames map[string]string
)

// lookupArmor returns the pinned Armor table row of an srd521_id; a Shield is
// not Armor.
func lookupArmor(id string) (ItemArmor, bool) {
	armorOnce.Do(func() {
		armorTable, armorNames = map[string]ItemArmor{}, map[string]string{}
		add := func(families []ItemSourceFamily[ItemArmor]) {
			for _, f := range families {
				if len(f.Variants) == 1 && f.Variants[0].Details != nil {
					id := strings.TrimPrefix(f.ID, prefix+"items/")
					armorTable[id], armorNames[id] = *f.Variants[0].Details, f.Name
				}
			}
		}
		if b, err := LoadItems251(); err == nil {
			add(armorFamilies(b.Families, func(d *ItemDetails251) *ItemArmor { return d.Armor }))
		}
		if b, err := LoadItems252(); err == nil {
			add(armorFamilies(b.Families, func(d *ItemDetails252) *ItemArmor { return d.Armor }))
		}
	})
	a, ok := armorTable[id]
	return a, ok && a.ArmorCategory != "shield"
}

func armorFamilies[D any](families []ItemSourceFamily[D], armor func(*D) *ItemArmor) []ItemSourceFamily[ItemArmor] {
	out := make([]ItemSourceFamily[ItemArmor], 0, len(families))
	for _, f := range families {
		g := ItemSourceFamily[ItemArmor]{ID: f.ID, Name: f.Name, Presentations: f.Presentations}
		for _, v := range f.Variants {
			if v.Details != nil && armor(v.Details) != nil {
				g.Variants = append(g.Variants, ItemSourceVariant[ItemArmor]{ID: v.ID, Name: v.Name, Details: armor(v.Details)})
			}
		}
		out = append(out, g)
	}
	return out
}

// featArmorClass derives the fixture's Armor Class: unarmored 10 plus
// Dexterity, or the worn armor's base with the Dexterity its row prints, plus
// a Shield it is trained in, plus Defense while armor is worn. Armor worn
// without training keeps its Armor Class; armor_penalties.go has what it costs.
func featArmorClass(sheet *CharacterSheet, f *FeatSelectionFixture, trained []string, defense bool) (Value, error) {
	dex := sheet.Abilities["dexterity"].Modifier.Value
	if f.Armor == "" {
		terms := []Term{term("Unarmored", 10, "armor/unarmored"), term("dexterity", dex, "character/ability-modifiers")}
		return featShield(f, trained, terms), nil
	}
	armor, ok := lookupArmor(f.Armor)
	if !ok {
		return Value{}, fmt.Errorf("supported feat selection armor: a suit in the Armor table")
	}
	terms := []Term{term(f.Armor, armor.ArmorClass.Base, "armor/"+f.Armor)}
	switch armor.ArmorClass.Dexterity {
	case "full":
		terms = append(terms, term("dexterity", dex, "armor/"+f.Armor))
	case "capped":
		terms = append(terms, term(fmt.Sprintf("dexterity (maximum %d)", armor.ArmorClass.DexterityMaximum), min(armor.ArmorClass.DexterityMaximum, dex), "armor/"+f.Armor))
	}
	if defense {
		terms = append(terms, Term{Label: "Defense", Value: DefenseBonus, SourceID: defenseSource})
	}
	return featShield(f, trained, terms), nil
}

// featShield adds a held Shield's Armor Class, which needs training with it.
func featShield(f *FeatSelectionFixture, trained []string, terms []Term) Value {
	if f.Shield && slices.Contains(trained, "shields") {
		terms = append(terms, term("Shield", 2, "armor/shield"))
	}
	return derived(terms...)
}

// featureArmorClass derives the Armor Class of a class feature record with no
// bound value: the worn armor and Shield with the Defense style, or the class's
// own unarmored formula. Draconic Resilience replaces the result later.
func featureArmorClass(sheet *CharacterSheet, b *Build) (Value, error) {
	dex := term("dexterity", sheet.Abilities["dexterity"].Modifier.Value, "character/ability-modifiers")
	worn := b.Armor
	switch {
	case worn == "none" && b.Class == "barbarian":
		return BarbarianArmorClass(sheet, b.Shield), nil
	case worn == "none" && b.Class == "monk" && !b.Shield:
		return derived(monkUnarmoredDefense(sheet)...), nil
	case worn == "leather-armor" && b.Class == "warlock" && !b.Shield:
		// The Warlock's sheet keeps its earlier labels.
		return derived(term("Leather Armor", 11, "armor/leather-armor"), dex), nil
	case worn == "none":
		worn = ""
	case worn == "":
		return Value{}, fmt.Errorf("invalid class feature fixture armor")
	}
	defense := b.Class == "paladin" && b.Features.PaladinStyle == "defense" ||
		b.Class == "ranger" && b.Casting != nil && b.Casting.SpellCohort != nil && b.Casting.SpellCohort.FightingStyle == "defense"
	return featArmorClass(sheet, &FeatSelectionFixture{Armor: worn, Shield: b.Shield}, ArmorTraining(b), defense)
}

// applyFeatEffects adds every saved feat's effect and the fixture's own Armor
// Class to the sheet.
func applyFeatEffects(sheet *CharacterSheet, b *Build) error {
	f := b.FeatSelection
	if err := applyFeatBenefits(sheet, f.Feats, f.FateSpent); err != nil {
		return err
	}
	defense := slices.ContainsFunc(f.Feats, func(t SelectedFeat) bool { return t.Feat == "defense" })
	ac, err := featArmorClass(sheet, f, classTraitTable[b.Class].armor, defense)
	if err != nil {
		return err
	}
	sheet.Defenses["armor-class"] = ac
	return nil
}

// skilledValue names Skilled as the source of a skill's proficiency. A class
// record's build already holds the skill; the feat fixture's does not.
func skilledValue(skill Value, pb int) Value {
	terms := slices.Clone(skill.Derivation)
	for i, t := range terms {
		switch t.SourceID {
		case prefix + "character/skill-proficiencies":
			terms[i] = Term{Label: "Skilled proficiency", Value: t.Value, SourceID: skilledSource}
			return derived(terms...)
		case prefix + "character/expertise":
			return skill
		}
	}
	return derived(append(terms, Term{Label: "Skilled proficiency", Value: pb, SourceID: skilledSource})...)
}

// applyFeatBenefits adds what each saved feat does to the sheet.
func applyFeatBenefits(sheet *CharacterSheet, feats []SelectedFeat, fateSpent bool) error {
	pb := sheet.Proficiency.Value
	have := func(id string) bool {
		return slices.ContainsFunc(feats, func(t SelectedFeat) bool { return t.Feat == id })
	}
	for _, saved := range feats {
		for _, p := range saved.Proficiencies {
			if !isSkilledSkill(p) {
				continue
			}
			sheet.Skills[p] = skilledValue(sheet.Skills[p], pb)
		}
	}
	sheet.PassivePerception = ProjectPassivePerception(sheet.Skills["perception"])
	if have("alert") {
		initiative := sheet.Defenses["initiative"]
		sheet.Defenses["initiative"] = derived(append(initiative.Derivation, Term{Label: "Alert Initiative Proficiency", Value: pb, SourceID: alertSource})...)
	}
	// Boon of Truesight: Truesight with a range of 60 feet, read by the
	// encounter's sight like True Seeing's (combat/scene_light.go).
	if have(FeatBoonOfTruesight) {
		sheet.Senses = append(sheet.Senses, SheetSense{ID: TruesightSense, Label: "Truesight (Boon of Truesight)", Feet: BoonTruesightFeet, Source: prefix + "feats/boon-of-truesight"})
	}
	if have(FeatBoonOfIrresistibleOffense) {
		sheet.Capabilities = append(sheet.Capabilities, Capability{irresistibleAbilityPrefix + irresistibleAbility(feats), "Boon of Irresistible Offense: Overwhelming Strike adds the " + irresistibleAbility(feats) + " score", irresistibleSource, true})
	}
	// Boon of Fate: one Improve Fate use (boon_fate.go).
	if fateSpent && !have(FeatBoonOfFate) {
		return fmt.Errorf("supported feat selection projection: Improve Fate spent without the Boon of Fate")
	}
	if have(FeatBoonOfFate) {
		current := 1
		if fateSpent {
			current = 0
		}
		sheet.Resources = append(sheet.Resources, Resource{FateResource, "Improve Fate (Boon of Fate)", current, 1, fateSource})
	}
	for i, c := range sheet.Capabilities {
		id, ok := strings.CutPrefix(c.ID, "feat-")
		if !ok {
			continue
		}
		switch id {
		case "alert", "skilled", "magic-initiate", "archery", "defense", "two-weapon-fighting", FeatSavageAttacker, FeatGreatWeaponFighting, FeatGrappler, FeatBoonOfTruesight, FeatBoonOfIrresistibleOffense, FeatBoonOfCombatProwess, FeatBoonOfTheNightSpirit, FeatBoonOfDimensionalTravel, FeatBoonOfSpellRecall, FeatBoonOfFate:
			sheet.Capabilities[i].Playable = true
		}
	}
	return nil
}
