package srd521

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// SupportedBuild records fixed character-creation choices supported by
// the SRD 5.2.1 rules path. It names every choice that affects the projection.
type SupportedBuild struct {
	ScorePolicy   ScorePolicy `json:"-"`
	Origin        string
	Class         string
	Background    string
	Abilities     map[string]int
	Proficiencies []string
	Equipment     []string
	OriginFeat    string
	SpeciesFeat   string
	Tool          string
	WeaponMastery []string
	Gold          int
	// EquipmentPackage is the Human Cleric's class starting equipment.
	EquipmentPackage string
	// pending is a guided build whose class admission waits for its starting
	// equipment, with the starting scores and size it saves.
	pending *Build
	scores  AbilityRecord
	size    string
}

// ChooseEquipment takes the Human Cleric's class starting equipment package
// "a" or "b"; an empty ID keeps the build's package. Acolyte's items and 8 GP
// stay with either one.
func (b *SupportedBuild) ChooseEquipment(id string) error {
	if id == "" {
		return nil
	}
	pack, ok := StartingEquipmentPackage("cleric", id)
	if b.Class != "Cleric" || !ok {
		return fmt.Errorf("SRD 5.2.1 offers starting equipment package a or b only to the Human Cleric")
	}
	b.EquipmentPackage = pack.ID
	b.Equipment = slices.Clone(acolyteEquipment)
	for _, item := range pack.Items {
		b.Equipment = append(b.Equipment, item.Name)
	}
	b.Gold = acolyteGold + pack.Gold
	return nil
}

// Acolyte's equipment option A (PDF p. 83).
var acolyteEquipment = []string{"Calligrapher's Supplies", "Prayer Book", "Holy Symbol", "Parchment (10)", "Robe"}

const acolyteGold = 8

// NewSupportedMartialBuild validates the catalogue-backed Human Soldier
// Fighter fixture used during initial SRD character creation.
func NewSupportedMartialBuild(origin, class, background string) (*SupportedBuild, error) {
	if strings.ToLower(strings.TrimSpace(origin)) != "human" ||
		strings.ToLower(strings.TrimSpace(class)) != "fighter" ||
		strings.ToLower(strings.TrimSpace(background)) != "soldier" {
		return nil, fmt.Errorf("SRD 5.2.1 currently supports the Human Soldier Fighter build")
	}
	assignment, err := fixedAssignment("fighter")
	if err != nil {
		return nil, err
	}
	scores, err := assignment.Scores()
	if err != nil {
		return nil, err
	}
	return &SupportedBuild{
		Origin: "Human", Class: "Fighter", Background: "Soldier",
		Abilities: scores,
		// Soldier grants Athletics and Intimidation; Fighter adds Perception
		// and Survival; Human's Skillful trait adds Insight. Human's Versatile
		// trait grants Skilled, selecting History, Medicine, and Nature.
		Proficiencies: []string{"athletics", "intimidation", "perception", "survival", "insight", "history", "medicine", "nature"},
		// Fighter package A plus the Soldier's 50 GP option pays for the
		// longsword and shield used by the narrow action fixture.
		Equipment:     []string{"Chain Mail", "Greatsword", "Flail", "Javelin (8)", "Dungeoneer's Pack", "Longsword", "Shield"},
		OriginFeat:    "Savage Attacker",
		SpeciesFeat:   "Skilled (History, Medicine, Nature)",
		Tool:          "Dice Set",
		WeaponMastery: []string{"Longsword", "Greatsword", "Javelin"},
		Gold:          29,
	}, nil
}

// Stats serializes the creation choices in the exact envelope used by Project.
func (b *SupportedBuild) Stats() ([]byte, error) {
	if b == nil {
		return nil, fmt.Errorf("supported build is required")
	}
	if b.Pending() {
		return b.pendingStats()
	}
	record, err := b.startingScores()
	if err != nil {
		return nil, err
	}
	mechanics := Build{Class: "fighter", FightingStyle: "defense", Abilities: b.Abilities, Skills: b.Proficiencies, Armor: "chain-mail", Shield: true, SecondWind: 2, HitDice: 1}
	if b.Class == "Cleric" {
		mechanics = Build{Class: "cleric", Abilities: b.Abilities, Skills: b.Proficiencies, Armor: "none", HitDice: 1, Casting: &CastingBuild{Prepared: true, Slots: 2, Verbal: true, Somatic: true, Choices: b.CastingChoices(), ShieldPrepared: true, Focus: true}}
		if b.EquipmentPackage == EquipmentPackageA {
			// Package A's armor and Shield start worn; the Mace does not, so one
			// hand stays free for spell components.
			mechanics.Armor, mechanics.Shield = "chain-shirt", true
		}
	}
	creation := map[string]any{
		"ability_scores": record,
		"origin":         b.Origin, "background": b.Background, "origin_feat": b.OriginFeat,
		"species_feat": b.SpeciesFeat, "tool": b.Tool, "weapon_mastery": b.WeaponMastery,
		"equipment": b.Equipment, "remaining_gold": b.Gold,
	}
	if b.ScorePolicy.Standard || b.ScorePolicy.PointCost || b.ScorePolicy.Random {
		delete(creation, "ability_scores")
		creation["pending_scores"] = scoreSelection{b.ScorePolicy, OriginRecord{Version: "5.2.1", Background: strings.ToLower(b.Background)}}
	}
	if b.EquipmentPackage != "" {
		creation["equipment_package"] = b.EquipmentPackage
	}
	return json.Marshal(map[string]any{"srd521": mechanics, "srd521_creation": creation})
}

// MartialBuildForConcept validates the guided concept before world generation.
func MartialBuildForConcept(concept, background string) (*SupportedBuild, error) {
	parts := strings.Fields(concept)
	if len(parts) != 2 {
		return nil, fmt.Errorf("SRD 5.2.1 requires the Human Fighter concept and Soldier background")
	}
	return NewSupportedMartialBuild(parts[0], parts[1], background)
}

// SupportedBuildForConcept uses the same fixed catalogue for web and TUI setup.
func SupportedBuildForConcept(concept, background string) (*SupportedBuild, error) {
	if strings.EqualFold(strings.TrimSpace(concept), "human cleric") && strings.EqualFold(strings.TrimSpace(background), "acolyte") {
		assignment, err := fixedAssignment("cleric")
		if err != nil {
			return nil, err
		}
		scores, err := assignment.Scores()
		if err != nil {
			return nil, err
		}
		build := &SupportedBuild{Origin: "Human", Class: "Cleric", Background: "Acolyte",
			Abilities:     scores,
			Proficiencies: []string{"insight", "religion", "medicine", "persuasion", "perception", "athletics", "survival", "nature"},
			OriginFeat:    "Magic Initiate (Cleric; Wisdom)", SpeciesFeat: "Skilled (Athletics, Survival, Nature)", Tool: "Calligrapher's Supplies",
		}
		// Package B is the default for a client that names no choice.
		return build, build.ChooseEquipment(EquipmentPackageB)
	}
	build, err := MartialBuildForConcept(concept, background)
	if err != nil {
		return nil, fmt.Errorf("SRD 5.2.1 supports Human Soldier Fighter or Human Acolyte Cleric")
	}
	return build, nil
}

// SupportedWarlockBuildForChoices reads the Warlock-only choices older clients
// send, for the Human Soldier Warlock they describe.
func SupportedWarlockBuildForChoices(concept, background string, c WarlockStartingChoices) (*SupportedBuild, error) {
	if !strings.EqualFold(strings.TrimSpace(concept), "human warlock") || !strings.EqualFold(strings.TrimSpace(background), "soldier") {
		return nil, fmt.Errorf("Warlock choices require a Human Soldier Warlock")
	}
	return pendingBuild("warlock", "soldier", StartingChoices{Alignment: c.Alignment, ClassSkills: c.ClassSkills, Invocation: c.Invocation, Cantrips: c.Cantrips, Prepared: c.Prepared})
}

// CastingChoices records valid selections without advertising unimplemented actions.
func (b *SupportedBuild) CastingChoices() *CasterChoices {
	if b.Class != "Cleric" {
		return nil
	}
	return &CasterChoices{DivineOrder: "Protector", Cantrips: []string{"Guidance", "Sacred Flame", "Thaumaturgy"}, PreparedSpells: []string{"Bless", "Cure Wounds", "Guiding Bolt", "Shield of Faith"}, FeatCantrips: []string{"Light", "Mending"}, FeatSpell: "Detect Magic", FeatAbility: "wisdom", FeatUses: 1}
}
