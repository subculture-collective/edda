package srd521

import (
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
//     modified total of 20 is not), the attack deals extra damage equal to the
//     ability score the feat increased, not its modifier, of the attack's
//     damage type. The rule lets the player choose; Edda always adds it, to
//     weapon attacks, Unarmed Strikes and spell attacks alike.
const (
	// FeatBoonOfIrresistibleOffense is the boon's ID.
	FeatBoonOfIrresistibleOffense = "boon-of-irresistible-offense"

	// IrresistibleSource is the boon's text.
	IrresistibleSource = prefix + "feats/boon-of-irresistible-offense"
	// irresistibleAbilityPrefix names the capability that records the
	// ability the boon increased.
	irresistibleAbilityPrefix = "boon-of-irresistible-offense-ability-"
)

// irresistibleAbility is the ability a saved Boon of Irresistible Offense
// increased.
func irresistibleAbility(feats []SelectedFeat) string {
	for _, saved := range feats {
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

// ApplyOverwhelming adds Overwhelming Strike to a hit with a 20 on the d20, for a
// character with the boon, as a separate damage part: the ability score, not
// the modifier, of the attack's damage type. It rolls nothing and is not
// doubled by a Critical Hit. It returns nil when nothing is added.
func ApplyOverwhelming(sheet *CharacterSheet, r *AttackReceipt) *ExtraDamage {
	if r == nil || r.Die != 20 || r.Outcome == "miss" || OverwhelmingAbility(sheet) == "" {
		return nil
	}
	r.Overwhelming = &ExtraDamage{Dice: []int{}, Damage: sheet.Abilities[OverwhelmingAbility(sheet)].Score, DamageType: r.DamageType}
	r.SourceIDs = append(r.SourceIDs, IrresistibleSource)
	return r.Overwhelming
}
