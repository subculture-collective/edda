package srd521

import (
	"fmt"
	"slices"
)

// The third spell-coverage wave (SRD 5.2.1 PDF pp. 129, 132, 139, 141 and 150;
// adapted, see Attribution): spells whose effect lives in the encounter, on the
// player's own turns and on the foes' attacks against it. They are cohort
// spells: a caster whose printed list names one casts it through the spell
// cohort path, in an active encounter only. Nothing here grants production
// casting.
const (
	MirrorImageSpell        = "mirror-image"
	FireShieldSpell         = "fire-shield"
	ExpeditiousRetreatSpell = "expeditious-retreat"
	HasteSpell              = "haste"

	// MirrorImageCount is how many duplicates one casting makes, and
	// MirrorImageHitFrom is the lowest d6 face that sends a hit to one.
	MirrorImageCount   = 3
	MirrorImageHitFrom = 3
	// MirrorImageSource is the source of the duplicates' receipts.
	MirrorImageSource = prefix + "spells/mirror-image"

	// Fire Shield's choice of shield, and the damage its eruption deals.
	FireShieldWarm  = "warm"
	FireShieldChill = "chill"
	FireShieldDice  = 2
	FireShieldSides = 8
	// FireShieldSource is the source of the shield's Resistance and eruption.
	FireShieldSource = prefix + "spells/fire-shield"

	// HasteArmorBonus is the Armor Class Haste adds. Its Speed doubles and the
	// creature has Advantage on Dexterity saving throws.
	HasteArmorBonus = 2
	// HasteSource is the source of Haste's benefits and of its lethargy.
	HasteSource = prefix + "spells/haste"
	// HasteActionAttack and the rest are what Haste's extra action can be.
	HasteActionAttack = "attack"

	// ExpeditiousRetreatSource is the source of the Dash it grants.
	ExpeditiousRetreatSource = prefix + "spells/expeditious-retreat"
	// ExpeditiousRetreatEntry is the Dash intent's entry for the Bonus Action
	// Dash the spell allows while the caster concentrates.
	ExpeditiousRetreatEntry = "expeditious-retreat"
)

// coverage3Spells are the third wave's spells.
var coverage3Spells = []CohortSpell{
	{ID: MirrorImageSpell, Label: "Mirror Image", Level: 2, Casting: CastingAction, Somatic: true},
	{ID: FireShieldSpell, Label: "Fire Shield", Level: 4, Casting: CastingAction, Somatic: true, MaterialText: "a bit of phosphorus or a firefly"},
	{ID: ExpeditiousRetreatSpell, Label: "Expeditious Retreat", Level: 1, Casting: CastingBonusAction, Concentration: 600, Somatic: true},
	{ID: HasteSpell, Label: "Haste", Level: 3, Casting: CastingAction, Concentration: 60, RangeFeet: 30, Somatic: true, MaterialText: "a shaving of licorice root"},
}

// IsCoverage3Spell reports a spell of this wave.
func IsCoverage3Spell(id string) bool {
	return slices.ContainsFunc(coverage3Spells, func(s CohortSpell) bool { return s.ID == id })
}

func coverage3Choices(id string) []SpellChoice {
	if id == FireShieldSpell {
		return []SpellChoice{
			{ID: FireShieldWarm, Label: "A warm shield: Resistance to Cold damage, and a 2d8 Fire eruption against melee hitters"},
			{ID: FireShieldChill, Label: "A chill shield: Resistance to Fire damage, and a 2d8 Cold eruption against melee hitters"},
		}
	}
	return nil
}

// FireShieldType is the damage type of the eruption a shield deals: Fire for
// the warm shield, Cold for the chill one. A choice that names neither is "".
func FireShieldType(choice string) string {
	switch choice {
	case FireShieldWarm:
		return "fire"
	case FireShieldChill:
		return "cold"
	}
	return ""
}

// FireShieldResistedType is the damage type a shield resists: Cold for the warm
// shield, Fire for the chill one.
func FireShieldResistedType(choice string) string {
	switch choice {
	case FireShieldWarm:
		return "cold"
	case FireShieldChill:
		return "fire"
	}
	return ""
}

// FireShieldResistances is the Resistance the chosen shield gives, from one
// cast.
func FireShieldResistances(castID, choice string) []ResistanceSource {
	damageType := FireShieldResistedType(choice)
	if damageType == "" {
		return nil
	}
	return []ResistanceSource{{ID: FireShieldSpell + "-" + castID + "-" + damageType, DamageType: damageType, Name: "Fire Shield (" + choice + " shield)", Origin: "Fire Shield", Ends: "when the spell ends"}}
}

// FireShieldEruption is what the shield does to one creature that hit its
// wearer with a melee attack roll from within 5 feet.
type FireShieldEruption struct {
	Dice       []int    `json:"dice"`
	Damage     int      `json:"damage"`
	DamageType string   `json:"damage_type"`
	Shield     string   `json:"shield"`
	SourceIDs  []string `json:"source_ids"`
	// Resistance names the attacker's own Resistance that halved it.
	Resistance *ResistanceReceipt `json:"resistance,omitempty"`
}

// RollFireShield rolls the eruption's 2d8 for the chosen shield.
func RollFireShield(choice string, dice Dice) (*FireShieldEruption, error) {
	damageType := FireShieldType(choice)
	if damageType == "" {
		return nil, fmt.Errorf("choose a warm or a chill shield")
	}
	rolls, total, err := RollCohortDice(FireShieldDice, FireShieldSides, dice)
	if err != nil {
		return nil, err
	}
	return &FireShieldEruption{Dice: rolls, Damage: total, DamageType: damageType, Shield: choice, SourceIDs: []string{FireShieldSource}}, nil
}

// MirrorImageReceipt is the account of one hit on a creature with duplicates.
// Remaining is how many it had before the hit and After how many it has now.
// Redirected says one duplicate was hit instead; Bypassed names why the
// attacker was not fooled.
type MirrorImageReceipt struct {
	Dice       []int    `json:"dice,omitempty"`
	Remaining  int      `json:"remaining"`
	After      int      `json:"after"`
	Redirected bool     `json:"redirected"`
	Bypassed   string   `json:"bypassed,omitempty"`
	SourceIDs  []string `json:"source_ids"`
}

// ResolveMirrorImage settles one hit on a creature with images duplicates: a d6
// for each, and if any shows 3 or higher one duplicate is hit instead and
// destroyed. It rolls nothing without a duplicate.
func ResolveMirrorImage(images int, dice Dice) (*MirrorImageReceipt, error) {
	if images < 1 || images > MirrorImageCount {
		return nil, fmt.Errorf("no duplicates remain")
	}
	rolls, _, err := RollCohortDice(images, 6, dice)
	if err != nil {
		return nil, err
	}
	r := &MirrorImageReceipt{Dice: rolls, Remaining: images, After: images, SourceIDs: []string{MirrorImageSource}}
	if slices.ContainsFunc(rolls, func(d int) bool { return d >= MirrorImageHitFrom }) {
		r.Redirected = true
		r.After--
	}
	return r, nil
}

// MirrorImageBypass is the receipt of a hit by an attacker the duplicates don't
// fool: one that is Blinded or has Blindsight or Truesight.
func MirrorImageBypass(images int, reason string) *MirrorImageReceipt {
	return &MirrorImageReceipt{Remaining: images, After: images, Bypassed: reason, SourceIDs: []string{MirrorImageSource}}
}

// Note words the receipt for the turn's narrative; a nil receipt says nothing.
func (r *MirrorImageReceipt) Note() string {
	switch {
	case r == nil:
		return ""
	case r.Bypassed != "":
		return fmt.Sprintf(" Mirror Image: %d duplicates, but %s, so they don't fool it.", r.Remaining, r.Bypassed)
	case r.Redirected:
		return fmt.Sprintf(" Mirror Image: d6 %v, so a duplicate is hit instead and destroyed (%d left).", r.Dice, r.After)
	}
	return fmt.Sprintf(" Mirror Image: d6 %v, so no duplicate takes the hit (%d left).", r.Dice, r.After)
}

// Note words the eruption for the turn's narrative; a nil one says nothing.
func (e *FireShieldEruption) Note() string {
	if e == nil {
		return ""
	}
	return fmt.Sprintf(" Fire Shield (%s): the attacker takes %d %s damage (%v).", e.Shield, e.Damage, e.DamageType, e.Dice) + ResistanceNote(e.Resistance)
}
