package srd521

import (
	"fmt"
	"slices"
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

	barbarianUnarmoredDefenseSource = prefix + "barbarian/unarmored-defense"
	barbarianExtraAttackSource      = prefix + "barbarian/extra-attack"
	barbarianExtraAttackLevel       = 5

	untrainedHeavyArmor = "Wearing Heavy armor without training: Strength and Dexterity tests, including Initiative, need adjudication and are unavailable."
	barbarianDonReason  = "This Barbarian has no Heavy armor training; only removing worn chain mail is supported."
)

// BarbarianFixture is the isolated Barbarian's entitlement. Unarmored Defense
// derives the Armor Class (BarbarianArmorClass). UnarmoredArmorClass is a
// legacy statement kept so saved builds still read: it is never used, so a
// stale or alternate base cannot replace the derived formula.
type BarbarianFixture struct {
	Profile             string `json:"profile"`
	Entitled            bool   `json:"isolated_entitlement"`
	UnarmoredArmorClass int    `json:"unarmored_armor_class,omitempty"`
}

// BarbarianArmorClass is the Barbarian's Unarmored Defense (SRD 5.2.1 PDF p.
// 29; adapted, see Attribution): base 10 plus the Dexterity and Constitution
// modifiers while wearing no armor, and a Shield may be carried. It is the one
// base formula; any armor worn replaces it and no other base is added.
func BarbarianArmorClass(sheet *CharacterSheet, shield bool) Value {
	terms := []Term{
		{Label: "Unarmored Defense base", Value: 10, SourceID: barbarianUnarmoredDefenseSource},
		term("dexterity", sheet.Abilities["dexterity"].Modifier.Value, "character/ability-modifiers"),
		term("constitution (Unarmored Defense)", sheet.Abilities["constitution"].Modifier.Value, "barbarian/unarmored-defense"),
	}
	if shield {
		terms = append(terms, term("Shield", 2, "armor/shield"))
	}
	return derived(terms...)
}

// barbarianClass supports level 4, which has not gained Fast Movement, and 5.
var barbarianClass = classFixture{class: "barbarian", label: "Barbarian", hitDie: 12, perLevel: 7, saves: []string{"strength", "constitution"},
	levels: map[int]classFixtureLevel{4: {2, 2700, 6500}, 5: {3, 6500, 14000}}}

// BarbarianAttacks is how many attacks the isolated Barbarian's Attack action
// makes (SRD 5.2.1 PDF p. 29; adapted, see Attribution): 2 from level 5 (Extra
// Attack), 1 before it. It counts only the Attack action on the character's
// own turn, never an extra Action, Bonus Action or Reaction attack, and it is
// a total, so another class's Extra Attack never adds to it
// (CharacterSheet.AttacksPerAction takes the largest).
func BarbarianAttacks(s *CharacterSheet) int {
	level := 0
	switch {
	case IsBarbarianFixture(s):
		level = s.barbarianFixtureLevel()
	case IsClassFeatureFixture(s):
		level = fixtureClassLevel(s, "barbarian")
	}
	if level >= barbarianExtraAttackLevel && slices.ContainsFunc(s.Capabilities, func(c Capability) bool { return c.ID == FeatureExtraAttack && c.Playable }) {
		return 2
	}
	return 1
}

func (s *CharacterSheet) barbarianFixtureLevel() int {
	var level int
	if _, err := fmt.Sscanf(s.Scope, barbarianScopePrefix+"%d"+barbarianScopeSuffix, &level); err != nil {
		return 0
	}
	return level
}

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
	rest.Advancement, rest.Shield = nil, false
	if b.Advancement != nil && (level != barbarianTransition.From+1 || b.Advancement.Level != level) {
		return nil, fmt.Errorf("invalid saved Barbarian advancement")
	}
	// Chain mail needs Strength 13, or it lowers Speed, which is unsupported.
	if b.Class != "barbarian" || f == nil || f.Profile != BarbarianFixtureProfile || !f.Entitled || f.UnarmoredArmorClass < 0 || b.Bard != nil || martialOrCasterFields(&rest) || len(b.Expertise) > 0 || (b.Armor != "none" && (b.Armor != "chain-mail" || b.Abilities["strength"] < 13)) {
		return nil, fmt.Errorf("supported Barbarian projection: the entitled isolated fixture, unarmored or in chain mail, only")
	}
	if err := barbarianClass.project(sheet, b, level, hp, maxHP, xp); err != nil {
		return nil, err
	}
	sheet.Scope = fmt.Sprintf("%s%d%s", barbarianScopePrefix, level, barbarianScopeSuffix)
	heavy := b.Armor == "chain-mail"
	sheet.Defenses["armor-class"] = BarbarianArmorClass(sheet, b.Shield)
	if heavy {
		// Armor removes Unarmored Defense; the Shield still adds its bonus.
		terms := []Term{term("Chain mail", 16, "armor/chain-mail")}
		if b.Shield {
			terms = append(terms, term("Shield", 2, "armor/shield"))
		}
		sheet.Defenses["armor-class"] = derived(terms...)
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
	if level >= barbarianExtraAttackLevel {
		sheet.Capabilities = append(sheet.Capabilities, Capability{FeatureExtraAttack, "Extra Attack (two attacks with the Attack action)", barbarianExtraAttackSource, true})
	}
	// A creature at 0 Hit Points is Unconscious, and Unconscious sets Speed to 0.
	if hp == 0 || conditions.Unconscious {
		speed = append(speed, term("Unconscious: Speed is 0", -derived(speed...).Value, "rules-glossary/unconscious"))
	}
	value := derived(speed...)
	sheet.Speed = &value
	return sheet, nil
}
