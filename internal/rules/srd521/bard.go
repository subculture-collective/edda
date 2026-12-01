package srd521

import (
	"fmt"
	"strings"
)

// Jack of All Trades (SRD 5.2.1 PDF pp. 31-32; adapted, see Attribution): from
// Bard level 2, add half the Proficiency Bonus, rounded down, to an ability
// check that uses a skill proficiency the Bard lacks and that does not
// otherwise use the Proficiency Bonus. Edda always adds it. It never reaches a
// saving throw, an attack, Initiative or a check without a skill.

// BardFixtureProfile names the only stored Bard Edda projects. It is a test
// entitlement: no creation, advancement or import writes it, and it grants no
// Bard eligibility, spellcasting or other class feature.
const BardFixtureProfile = "bard-jack-of-all-trades-isolated-v1"

const (
	jackOfAllTradesSource  = prefix + "bard/jack-of-all-trades"
	jackOfAllTradesLevel   = 2
	bardScopePrefix        = "bard-"
	bardScopeSuffix        = "-jack-of-all-trades-isolated-fixture"
	jackOfAllTradesFeature = "jack-of-all-trades"
)

// BardFixture is the isolated Bard's entitlement.
type BardFixture struct {
	Profile  string `json:"profile"`
	Entitled bool   `json:"isolated_entitlement"`
}

// bardClass supports level 1, which has not gained the feature, and levels 2,
// 5, 7 and 9, which have Proficiency Bonus +2, +3, +3 and +4.
var bardClass = classFixture{class: "bard", label: "Bard", hitDie: 8, perLevel: 5, saves: []string{"dexterity", "charisma"},
	levels: map[int]classFixtureLevel{1: {2, 0, 300}, 2: {2, 300, 900}, 5: {3, 6500, 14000}, 7: {3, 23000, 34000}, 9: {4, 48000, 64000}}}

// IsBardFixture reports a sheet projected from the isolated Bard fixture.
func IsBardFixture(sheet *CharacterSheet) bool {
	return sheet != nil && strings.HasPrefix(sheet.Scope, bardScopePrefix) && strings.HasSuffix(sheet.Scope, bardScopeSuffix)
}

func projectBardFixture(sheet *CharacterSheet, b *Build, level, hp, maxHP, xp int) (*CharacterSheet, error) {
	f := b.Bard
	if b.Class != "bard" || f == nil || f.Profile != BardFixtureProfile || !f.Entitled || b.Barbarian != nil || martialOrCasterFields(b) || b.Armor != "none" || (level < jackOfAllTradesLevel && len(b.Expertise) > 0) {
		return nil, fmt.Errorf("supported Bard projection: the entitled isolated unarmored fixture only")
	}
	if err := bardClass.project(sheet, b, level, hp, maxHP, xp); err != nil {
		return nil, err
	}
	sheet.Scope = fmt.Sprintf("%s%d%s", bardScopePrefix, level, bardScopeSuffix)
	sheet.Defenses["armor-class"] = derived(term("Unarmored", 10, "armor/unarmored"), term("dexterity", sheet.Abilities["dexterity"].Modifier.Value, "character/ability-modifiers"))
	if level >= jackOfAllTradesLevel {
		applyJackOfAllTrades(sheet, b)
		sheet.Capabilities = []Capability{{jackOfAllTradesFeature, "Jack of All Trades (skill checks without proficiency)", jackOfAllTradesSource, true}}
	}
	if level >= countercharmLevel {
		// The Reaction has no live trigger in Edda yet, so it is not playable.
		sheet.Capabilities = append(sheet.Capabilities, Capability{FeatureCountercharm, "Countercharm (Reaction; no trigger is playable yet)", countercharmSource, false})
	}
	return sheet, nil
}

// applyJackOfAllTrades adds the bonus to each skill the build is not
// proficient in. A proficient or Expertise skill already uses the Proficiency
// Bonus. Passive Perception follows the Perception modifier.
func applyJackOfAllTrades(sheet *CharacterSheet, b *Build) {
	uses := map[string]bool{}
	for _, skill := range append(append([]string(nil), b.Skills...), b.Expertise...) {
		uses[skill] = true
	}
	bonus := sheet.Proficiency.Value / 2
	for skill, value := range sheet.Skills {
		if !uses[skill] {
			sheet.Skills[skill] = derived(append(value.Derivation, Term{Label: "Jack of All Trades (half Proficiency Bonus, rounded down)", Value: bonus, SourceID: jackOfAllTradesSource})...)
		}
	}
	sheet.PassivePerception = ProjectPassivePerception(sheet.Skills["perception"])
}
