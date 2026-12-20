package srd521

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// WarlockStartingChoices contains only user-selectable first-level options.
type WarlockStartingChoices struct {
	Alignment   string   `json:"alignment"`
	ClassSkills []string `json:"class_skills"`
	Invocation  string   `json:"invocation"`
	Cantrips    []string `json:"cantrips"`
	Prepared    []string `json:"prepared"`
}

type WarlockAdmission struct {
	Origin ClassOrigin `json:"origin"`
	WarlockStartingChoices
}

func newSupportedWarlock() (*SupportedBuild, error) {
	a := warlockStartingAssignment()
	scores, err := a.Scores()
	if err != nil {
		return nil, err
	}
	return &SupportedBuild{Origin: "Human", Class: "Warlock", Background: "Soldier", Abilities: scores, OriginFeat: "Savage Attacker", SpeciesFeat: "Skilled (Athletics, Medicine, Survival)", Tool: "Dice Set"}, nil
}

func warlockStartingAssignment() AbilityRecord {
	return AbilityRecord{Method: "standard", Background: "soldier", Base: map[string]int{"strength": 8, "dexterity": 14, "constitution": 13, "intelligence": 10, "wisdom": 12, "charisma": 15}, Increases: map[string]int{"strength": 1, "dexterity": 1, "constitution": 1}}
}

func (b *SupportedBuild) ConfigureWarlock(c WarlockStartingChoices) error {
	if b.Class != "Warlock" || len(c.ClassSkills) != 2 || len(c.Cantrips) != WarlockCantrips(1) || len(c.Prepared) != WarlockPreparedCount(1) || c.Invocation == "" {
		return fmt.Errorf("choose two Warlock class skills, one invocation, two cantrips and two prepared spells")
	}
	alignment := strings.ToLower(strings.Join(strings.Fields(c.Alignment), "-"))
	if alignment == "true-neutral" {
		alignment = "neutral"
	}
	c.Alignment = AlignmentChoice("alignment-" + alignment)
	if !AlignmentAllowed(c.Alignment, false) {
		return fmt.Errorf("choose an eligible Warlock alignment; Evil requires a separate approved origin")
	}
	a := WarlockAdmission{Origin: ClassOrigin{Class: "warlock", Species: "human", Background: "soldier", SpeciesSkill: "insight", SkilledFeat: []string{"animal-handling", "medicine", "survival"}, ClassSkills: c.ClassSkills}, WarlockStartingChoices: c}
	p, err := PreviewClassOrigin(a.Origin)
	if err != nil {
		return err
	}
	if _, _, err = a.native(b.Abilities); err != nil {
		return err
	}
	b.Warlock = &a
	b.SpeciesFeat = "Skilled (Animal Handling, Medicine, Survival)"
	b.Proficiencies = nil
	for _, skill := range p.Skills {
		b.Proficiencies = append(b.Proficiencies, skill.Skill)
	}
	return nil
}

func (a *WarlockAdmission) native(scores map[string]int) (*FeatureFixture, *CastingBuild, error) {
	if len(a.Cantrips) != 2 || len(a.Prepared) != 2 {
		return nil, nil, fmt.Errorf("invalid number of level-one Warlock spell choices")
	}
	if _, err := WarlockCreationGrants(a.Origin); err != nil {
		return nil, nil, err
	}
	f := &FeatureFixture{Profile: FeatureFixtureProfile, Entitled: true, ArmorClass: 10 + abilityModifier(scores["dexterity"])}
	c := &CastingBuild{Verbal: true, Somatic: true, SpellCohort: &SpellCohortFixture{Profile: WarlockCastProfile, Entitled: true}}
	candidate := &Build{Class: "warlock", Armor: "none", Abilities: scores, HitDice: 1, Features: f, Casting: c}
	for _, group := range []struct {
		verb string
		ids  []string
	}{{"invocation", []string{a.Invocation}}, {"cantrip", a.Cantrips}, {"spell", a.Prepared}} {
		for _, id := range group.ids {
			next, _, err := ApplyWarlockChoice(candidate, 1, group.verb+"/"+id)
			if err != nil {
				return nil, nil, err
			}
			candidate = next
		}
	}
	return candidate.Features, candidate.Casting, nil
}

func (b *SupportedBuild) warlockStartingStats() ([]byte, error) {
	if b.Warlock == nil {
		return nil, fmt.Errorf("explicit Warlock creation choices are required")
	}
	if b.ScorePolicy.Standard || b.ScorePolicy.PointCost || b.ScorePolicy.Random {
		return nil, fmt.Errorf("this starting Warlock uses the listed fixed standard array")
	}
	a := warlockStartingAssignment()
	opts, done, err := CreationLanguages([]LanguageStep{{Language: "Dwarvish"}, {Language: "Elvish"}})
	if err != nil || !done {
		return nil, fmt.Errorf("invalid starting language history")
	}
	origin := &OriginRecord{Version: "5.2.1", Background: "soldier", Alignment: b.Warlock.Alignment, Method: a.Method, Adjustment: a.Increases, History: []LanguageStep{{Language: "Dwarvish"}, {Language: "Elvish"}}, Languages: opts}
	for _, name := range abilityNames {
		origin.Assigned = append(origin.Assigned, a.Base[name])
	}
	mechanics := Build{Class: "warlock", Abilities: b.Abilities, Skills: b.Proficiencies, Armor: "none", HitDice: 1, CreationChoices: &CreationChoiceFixture{Origin: origin, WarlockAdmission: b.Warlock, Entitled: true, Profile: CreationChoiceFixtureProfile}}
	return json.Marshal(map[string]any{"srd521": mechanics, "srd521_creation": map[string]any{"origin": "Human", "background": "Soldier", "pending_class": "warlock", "ability_scores": startingScores{Method: a.Method, Base: a.Base, Increases: a.Increases, Source: a.adjustmentSource()}}})
}

func (f *CreationChoiceFixture) validWarlockAdmission(b *Build, level int) bool {
	if f.WarlockAdmission == nil || f.WarlockAdmission.Origin.Class != "warlock" || !f.validAdmissionOrigin(b, level, f.WarlockAdmission.Origin) {
		return false
	}
	a := f.WarlockAdmission
	_, _, err := a.native(b.Abilities)
	return err == nil
}

func (f *CreationChoiceFixture) WarlockFeatureFixture(b *Build, level int) (*FeatureFixture, *CastingBuild, error) {
	if !f.validWarlockAdmission(b, level) || !f.admissionOriginComplete(b.Abilities) {
		return nil, nil, fmt.Errorf("a complete authorized Warlock admission is required")
	}
	return f.WarlockAdmission.native(b.Abilities)
}

func (b *SupportedBuild) WarlockStartingHP() int {
	return 8 + abilityModifier(b.Abilities["constitution"])
}

const WarlockScholarsPackSource = "srd-5.2.1:content/items/scholars-pack/variant/standard"

func WarlockExpandedStartingEquipment(pack EquipmentPackage) EquipmentPackage {
	if pack.ID != EquipmentPackageA {
		return pack
	}
	manifest := PackFor(EquipmentIdentityForSlug("scholars-pack"))
	if manifest == nil {
		return EquipmentPackage{}
	}
	pack.Items = slices.DeleteFunc(slices.Clone(pack.Items), func(i EquipmentGrant) bool { return i.ID == "scholars-pack" })
	for _, part := range manifest.Contents {
		pack.Items = append(pack.Items, grant(part.Item, part.Name, "misc", part.Quantity))
	}
	return pack
}

func WarlockAdmissionSummary(a *WarlockAdmission) string {
	return "Warlock class skills: " + strings.Join(a.Origin.ClassSkills, ", ") + "; invocation: " + a.Invocation + "; cantrips: " + strings.Join(a.Cantrips, ", ") + "; prepared spells: " + strings.Join(a.Prepared, ", ")
}
