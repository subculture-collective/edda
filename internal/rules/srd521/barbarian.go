package srd521

import (
	"fmt"
	"strings"
)

// Fast Movement (SRD 5.2.1 PDF p. 29; adapted, see Attribution): from
// Barbarian level 5, Speed increases by 10 feet while not wearing Heavy armor.
// The Speed is derived from the saved armor and conditions, so it is never
// stored or granted twice.
//
// A Barbarian lacks Heavy armor training. The source then gives Disadvantage
// on every Strength or Dexterity D20 Test (p. 92); Edda does not apply that
// penalty, so those tests are unavailable while the fixture wears chain mail.

// BarbarianFixtureProfile names the only stored Barbarian Edda projects. It is
// a test entitlement: no creation or import writes it, and it grants no
// Barbarian eligibility, Rage or other class feature. Its level 4 may take the
// one level 5 advancement (advancement.go).
const BarbarianFixtureProfile = "barbarian-fast-movement-isolated-v1"

const (
	fastMovementSource   = prefix + "barbarian/fast-movement"
	fastMovementLevel    = 5
	fastMovementFeet     = 10
	humanSpeedFeet       = 30
	barbarianScopePrefix = "barbarian-"
	barbarianScopeSuffix = "-fast-movement-isolated-fixture"

	// suppliedArmorClassSource marks a value the entitlement states.
	suppliedArmorClassSource = "edda:isolated-fixture/unarmored-armor-class"

	untrainedHeavyArmor = "Wearing Heavy armor without training: Strength and Dexterity tests, including Initiative, need adjudication and are unavailable."
	barbarianDonReason  = "This Barbarian has no Heavy armor training; only removing worn chain mail is supported."
)

// BarbarianFixture is the isolated Barbarian's entitlement. It states the
// unarmored Armor Class, which Edda does not derive: Unarmored Defense is a
// separate, unimplemented feature.
type BarbarianFixture struct {
	Profile             string `json:"profile"`
	Entitled            bool   `json:"isolated_entitlement"`
	UnarmoredArmorClass int    `json:"unarmored_armor_class"`
}

// barbarianClass supports level 4, which has not gained Fast Movement, and 5.
var barbarianClass = classFixture{class: "barbarian", label: "Barbarian", hitDie: 12, perLevel: 7, saves: []string{"strength", "constitution"},
	levels: map[int]classFixtureLevel{4: {2, 2700, 6500}, 5: {3, 6500, 14000}}}

// IsBarbarianFixture reports a sheet projected from the isolated Barbarian.
func IsBarbarianFixture(sheet *CharacterSheet) bool {
	return sheet != nil && strings.HasPrefix(sheet.Scope, barbarianScopePrefix) && strings.HasSuffix(sheet.Scope, barbarianScopeSuffix)
}

// WalkingSpeed is the Speed an encounter gives the character, or 0 when the
// sheet derives none and the encounter's 30-foot default applies.
func (s *CharacterSheet) WalkingSpeed() int {
	if s == nil || s.Speed == nil {
		return 0
	}
	return s.Speed.Value
}

// UntrainedArmorBlocks returns why a D20 Test with ability is unavailable in
// the worn armor, or "".
func (s *CharacterSheet) UntrainedArmorBlocks(ability string) string {
	if s == nil || (ability != "strength" && ability != "dexterity") {
		return ""
	}
	return s.UntrainedArmor
}

func projectBarbarianFixture(sheet *CharacterSheet, b *Build, conditions Conditions, level, hp, maxHP, xp int) (*CharacterSheet, error) {
	f := b.Barbarian
	// Only the level 5 the fixture advanced to may carry a saved advancement.
	rest := *b
	rest.Advancement = nil
	if b.Advancement != nil && (level != barbarianTransition.From+1 || b.Advancement.Level != level) {
		return nil, fmt.Errorf("invalid saved Barbarian advancement")
	}
	// Chain mail needs Strength 13, or it lowers Speed, which is unsupported.
	if b.Class != "barbarian" || f == nil || f.Profile != BarbarianFixtureProfile || !f.Entitled || f.UnarmoredArmorClass < 10 || f.UnarmoredArmorClass > 25 || b.Bard != nil || martialOrCasterFields(&rest) || len(b.Expertise) > 0 || (b.Armor != "none" && (b.Armor != "chain-mail" || b.Abilities["strength"] < 13)) {
		return nil, fmt.Errorf("supported Barbarian projection: the entitled isolated fixture, unarmored or in chain mail, only")
	}
	if err := barbarianClass.project(sheet, b, level, hp, maxHP, xp); err != nil {
		return nil, err
	}
	sheet.Scope = fmt.Sprintf("%s%d%s", barbarianScopePrefix, level, barbarianScopeSuffix)
	heavy := b.Armor == "chain-mail"
	sheet.Defenses["armor-class"] = derived(Term{Label: "Unarmored Armor Class supplied by the isolated fixture (not derived)", Value: f.UnarmoredArmorClass, SourceID: suppliedArmorClassSource})
	if heavy {
		sheet.Defenses["armor-class"] = derived(term("Chain mail", 16, "armor/chain-mail"))
		sheet.UntrainedArmor = untrainedHeavyArmor
	}
	speed := []Term{term("Walking Speed (Human fixture)", humanSpeedFeet, "species/human")}
	if level >= fastMovementLevel {
		label, bonus := "Fast Movement (no Heavy armor)", fastMovementFeet
		if heavy {
			label, bonus = "Fast Movement withheld while wearing Heavy armor", 0
		}
		speed = append(speed, Term{Label: label, Value: bonus, SourceID: fastMovementSource})
		sheet.Capabilities = []Capability{{"fast-movement", "Fast Movement", fastMovementSource, !heavy}}
	}
	// A creature at 0 Hit Points is Unconscious, and Unconscious sets Speed to 0.
	if hp == 0 || conditions.Unconscious {
		speed = append(speed, term("Unconscious: Speed is 0", -derived(speed...).Value, "rules-glossary/unconscious"))
	}
	value := derived(speed...)
	sheet.Speed = &value
	return sheet, nil
}
