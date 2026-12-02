package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// Boon of Irresistible Offense (SRD 5.2.1 PDF p. 88; adapted, see
// Attribution). The ability score increase is the feat's (feats.go). The
// boon adds two effects to the isolated feat selection fixture:
//
//   - Overcome Defenses: the character's own Bludgeoning, Piercing and
//     Slashing damage ignores Resistance. Immunity is not Resistance, so it
//     is never touched, and neither is Resistance to any other type. The
//     engine reads this from the sheet for every damage event of the
//     character's own action (engine.damageCreature).
//   - Overwhelming Strike: when the d20 of an attack roll is a 20 (a
//     modified total of 20 is not), the player may add damage equal to the
//     ability score the feat increased, not its modifier, of the attack's
//     damage type. The option is `+overwhelming` on the weapon attack entry;
//     the Unarmed Strike and spell attack rolls don't offer it yet.
const (
	// FeatBoonOfIrresistibleOffense is the boon's ID.
	FeatBoonOfIrresistibleOffense = "boon-of-irresistible-offense"

	irresistibleSource = prefix + "feats/boon-of-irresistible-offense"
	// irresistibleAbilityPrefix names the capability that records the
	// ability the boon increased.
	irresistibleAbilityPrefix = "boon-of-irresistible-offense-ability-"
)

// irresistibleAbility is the ability a saved Boon of Irresistible Offense
// increased.
func irresistibleAbility(f *FeatSelectionFixture) string {
	for _, saved := range f.Feats {
		if saved.Feat != FeatBoonOfIrresistibleOffense {
			continue
		}
		for ability := range saved.Increases {
			return ability
		}
	}
	return ""
}

// OverwhelmingAbility is the ability whose score Overwhelming Strike adds, or
// "" for a sheet without the boon.
func OverwhelmingAbility(sheet *CharacterSheet) string {
	if !HasFeat(sheet, FeatBoonOfIrresistibleOffense) {
		return ""
	}
	for _, c := range sheet.Capabilities {
		if ability, ok := strings.CutPrefix(c.ID, irresistibleAbilityPrefix); ok {
			return ability
		}
	}
	return ""
}

// IgnoresPhysicalResistance reports a sheet whose own Bludgeoning, Piercing
// and Slashing damage ignores Resistance.
func IgnoresPhysicalResistance(sheet *CharacterSheet) bool {
	return OverwhelmingAbility(sheet) != ""
}

// IsPhysicalDamage reports Bludgeoning, Piercing or Slashing damage.
func IsPhysicalDamage(damageType string) bool {
	return slices.Contains([]string{"bludgeoning", "piercing", "slashing"}, damageType)
}

// OverwhelmingReason names why an attack gets no Overwhelming Strike, or "".
func OverwhelmingReason(sheet *CharacterSheet, r *AttackReceipt) string {
	switch {
	case OverwhelmingAbility(sheet) == "":
		return "Overwhelming Strike needs the Boon of Irresistible Offense."
	case r == nil || r.Die != 20:
		return "Overwhelming Strike needs a 20 on the d20 of the attack roll."
	}
	return ""
}

// ApplyOverwhelming adds Overwhelming Strike as a separate damage part: the
// ability score, not the modifier, of the attack's damage type. It rolls
// nothing and is not doubled by a Critical Hit.
func ApplyOverwhelming(sheet *CharacterSheet, r *AttackReceipt) error {
	if reason := OverwhelmingReason(sheet, r); reason != "" {
		return fmt.Errorf("%s", reason)
	}
	r.Overwhelming = &ExtraDamage{Dice: []int{}, Damage: sheet.Abilities[OverwhelmingAbility(sheet)].Score, DamageType: r.DamageType}
	r.SourceIDs = append(r.SourceIDs, irresistibleSource)
	return nil
}
