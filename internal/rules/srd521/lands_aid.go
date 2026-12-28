package srd521

import (
	"fmt"
	"strings"

	"github.com/google/uuid"
)

// Land's Aid (SRD 5.2.1 PDF p. 46; adapted, see Attribution): a Circle of the
// Land Druid of level 3 or more may spend a Magic action and one Wild Shape use
// to choose a point within 60 feet. Each creature of its choice in a 10-foot-
// radius Sphere there makes a Constitution saving throw against the Druid's
// spell save DC, taking 2d6 Necrotic damage on a failure and half on a success;
// one creature of its choice in the area regains 2d6 Hit Points. The dice are 3d6
// from level 10 and 4d6 from level 14, for both. Edda keeps no map: the point
// and the Sphere are the creatures the encounter rules within 60 feet, the
// player chooses who is damaged and who is healed among them, and nothing is
// filtered for friends. It is not the Aid spell.
const (
	FeatureLandsAid = "lands-aid"

	LandsAidLevel = 3
	LandsAidFeet  = 60
	// LandsAidHealPrefix starts the entry that names the creature healed:
	// "heal:<creature>", the Druid itself included.
	LandsAidHealPrefix = "heal:"

	landsAidSides = 6
)

// LandsAidSource is the feature's source key.
const LandsAidSource = subclassCatalogue + "feature/druid/circle-of-the-land/lands-aid"

// LandsAidDice is the number of d6 each of the damage and the healing rolls:
// 2, 3 from Druid level 10 and 4 from level 14.
func LandsAidDice(level int) int {
	switch {
	case level >= 14:
		return 4
	case level >= 10:
		return 3
	}
	return 2
}

// LandsAidDC is the Druid's spell save DC: 8 + Wisdom modifier + Proficiency
// Bonus.
func LandsAidDC(sheet *CharacterSheet) int {
	return 8 + sheet.Abilities["wisdom"].Modifier.Value + sheet.Proficiency.Value + SpellDCBonus(sheet)
}

// LandsAidReason names why the sheet can't use Land's Aid, or "": it needs the
// feature and one Wild Shape use. The caller checks the turn and the action.
func LandsAidReason(sheet *CharacterSheet) string {
	current, maximum := resourceUses(sheet, FeatureWildShape)
	switch {
	case !HasFeature(sheet, FeatureLandsAid):
		return "Land's Aid needs a Circle of the Land Druid of level 3."
	case maximum == 0 || current < 1:
		return "Land's Aid expends a Wild Shape use, and none is left."
	}
	return ""
}

// LandsAidHeal reads the creature an entry names for the healing: "" names none.
func LandsAidHeal(entry string) (uuid.UUID, bool, error) {
	if entry == "" {
		return uuid.Nil, false, nil
	}
	id, err := uuid.Parse(strings.TrimPrefix(entry, LandsAidHealPrefix))
	if !strings.HasPrefix(entry, LandsAidHealPrefix) || err != nil || id == uuid.Nil {
		return uuid.Nil, false, fmt.Errorf("Land's Aid takes no entry, or heal:<creature>.")
	}
	return id, true, nil
}

// LandsAidRolls are the one damage roll shared by every damaged creature and
// the one healing roll, in that order, each of LandsAidDice(level) d6. healDice
// is the healed creature's healing source (BeaconDice).
func LandsAidRolls(level int, dice, healDice Dice, heal bool) (damage, healing []int, damageTotal, healingTotal int, err error) {
	if damage, damageTotal, err = RollCohortDice(LandsAidDice(level), landsAidSides, dice); err != nil || !heal {
		return damage, nil, damageTotal, 0, err
	}
	healing, healingTotal, err = RollCohortDice(LandsAidDice(level), landsAidSides, healDice)
	return damage, healing, damageTotal, healingTotal, err
}

// LandsAidDamage is the damage a creature takes: all of the roll on a failed
// save, half rounded down on a success.
func LandsAidDamage(total int, saved bool) int {
	if saved {
		return total / 2
	}
	return total
}

// LandsAidReceipt is the public account of one use. It lists no creature's Hit
// Points.
type LandsAidReceipt struct {
	RulesVersion string `json:"rules_version"`
	Kind         string `json:"kind"`
	DC           int    `json:"dc"`
	UsesBefore   int    `json:"uses_before"`
	UsesAfter    int    `json:"uses_after"`
	// DamageDice and HealingDice are the rolled faces; each creature's damage
	// follows its own save.
	DamageDice  []int           `json:"damage_dice,omitempty"`
	DamageTotal int             `json:"damage_total,omitempty"`
	HealingDice []int           `json:"healing_dice,omitempty"`
	Healing     int             `json:"healing,omitempty"`
	Results     []ChannelResult `json:"results"`
	SourceIDs   []string        `json:"source_ids"`
}

// LandsAidUses are the remaining and maximum Wild Shape uses Land's Aid draws on.
func LandsAidUses(sheet *CharacterSheet) (current, maximum int) {
	return resourceUses(sheet, FeatureWildShape)
}
