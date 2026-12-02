package srd521

import (
	"fmt"
	"slices"
	"strings"
	"sync"
)

// The shared player weapon attack (SRD 5.2.1 PDF pp. 14-15 Attack Rolls,
// 89-91 Weapons and Weapon Properties; adapted, see Attribution). Any weapon
// of the pinned Weapons table resolves through it: its damage dice and type,
// Finesse, Heavy, Reach, Range and Versatile (one hand). The attack uses
// Strength, Dexterity for a Ranged weapon, or the higher of the two with
// Finesse, and adds the Proficiency Bonus when the attacker's class training
// covers the weapon. Loading weapons are not played: one shot per action
// would need its own budget.

// Weapon is one row of the pinned Weapons table.
type Weapon struct {
	// ID is the weapon's srd521_id, such as "longsword".
	ID string
	// Name is its printed name; SourceID its Weapons table entry.
	Name, SourceID string
	ItemWeapon
}

// Has reports a weapon property, such as "finesse".
func (w Weapon) Has(property string) bool { return slices.Contains(w.Properties, property) }

// Ranged reports a Ranged weapon. A Thrown melee weapon is still a melee
// weapon.
func (w Weapon) Ranged() bool { return w.AttackKind == "ranged" }

// ReachFeet is a melee weapon's reach: 10 feet with Reach, else 5.
func (w Weapon) ReachFeet() int {
	if w.Has("reach") {
		return 10
	}
	return 5
}

// TwoHanded reports a weapon that needs two hands to attack with.
func (w Weapon) TwoHanded() bool { return w.Has("two-handed") }

var (
	weaponsOnce  sync.Once
	weaponsTable map[string]Weapon
	weaponsErr   error
)

// LookupWeapon returns the pinned Weapons table row of an srd521_id. The
// table is the reviewed source batches #247-#249.
func LookupWeapon(id string) (Weapon, bool) {
	weaponsOnce.Do(func() {
		weaponsTable = map[string]Weapon{}
		add := func(families []ItemSourceFamily[ItemWeapon]) {
			for _, f := range families {
				if len(f.Variants) != 1 || f.Variants[0].Details == nil || len(f.Presentations) == 0 {
					continue
				}
				id := strings.TrimPrefix(f.ID, prefix+"items/")
				weaponsTable[id] = Weapon{ID: id, Name: f.Name, SourceID: f.Presentations[0].ID, ItemWeapon: *f.Variants[0].Details}
			}
		}
		b247, err := LoadItems247()
		if err != nil {
			weaponsErr = err
			return
		}
		b248, err := LoadItems248()
		if err != nil {
			weaponsErr = err
			return
		}
		b249, err := LoadItems249()
		if err != nil {
			weaponsErr = err
			return
		}
		add(weaponFamilies(b247.Families, func(d *ItemDetails247) *ItemWeapon { return d.Weapon }))
		add(weaponFamilies(b248.Families, func(d *ItemDetails248) *ItemWeapon { return d.Weapon }))
		add(weaponFamilies(b249.Families, func(d *ItemDetails249) *ItemWeapon { return d.Weapon }))
	})
	if weaponsErr != nil {
		return Weapon{}, false
	}
	w, ok := weaponsTable[id]
	return w, ok
}

// weaponFamilies keeps each family's weapon details.
func weaponFamilies[D any](families []ItemSourceFamily[D], weapon func(*D) *ItemWeapon) []ItemSourceFamily[ItemWeapon] {
	out := make([]ItemSourceFamily[ItemWeapon], 0, len(families))
	for _, f := range families {
		g := ItemSourceFamily[ItemWeapon]{ID: f.ID, Name: f.Name, Presentations: f.Presentations}
		for _, v := range f.Variants {
			if v.Details == nil || weapon(v.Details) == nil {
				continue
			}
			g.Variants = append(g.Variants, ItemSourceVariant[ItemWeapon]{ID: v.ID, Name: v.Name, Details: weapon(v.Details)})
		}
		out = append(out, g)
	}
	return out
}

// WeaponAttackerClass is the class whose weapon training covers the sheet's
// attacks: the class of an isolated class feature, Barbarian or spell cohort
// fixture, or the Fighter for the original Fighter fixture. It is "" when the
// sheet's training is unknown, such as a creation choice or Bard fixture, or a
// class without a training row here.
func WeaponAttackerClass(sheet *CharacterSheet) string {
	if sheet == nil || sheet.RulesVersion != "srd-5.2.1" {
		return ""
	}
	class := ""
	switch {
	case IsClassFeatureFixture(sheet) || IsBarbarianFixture(sheet) || IsSpellCohortFixture(sheet) || IsFeatSelectionFixture(sheet):
		class, _, _ = strings.Cut(sheet.Scope, "-")
	case sheet.Spellcasting == nil && !IsClassFixture(sheet):
		class = "fighter"
	}
	if _, ok := classTraitTable[class]; !ok {
		return ""
	}
	return class
}

// WeaponProficient reports whether class's first-class training covers w.
func WeaponProficient(class string, w ItemWeapon) bool {
	for _, training := range classTraitTable[class].weapons {
		switch training {
		case "simple", "martial":
			if w.ProficiencyCategory == training {
				return true
			}
		case "martial-light":
			if w.ProficiencyCategory == "martial" && slices.Contains(w.Properties, "light") {
				return true
			}
		case "martial-finesse-or-light":
			if RogueWeaponProficient(w) {
				return true
			}
		}
	}
	return false
}

// WeaponAbility is the ability an attack with w uses: Dexterity for a Ranged
// weapon, Strength for a melee one, and the higher of the two with Finesse (a
// tie uses Dexterity).
func WeaponAbility(sheet *CharacterSheet, w Weapon) string {
	switch {
	case w.Has("finesse"):
		return finesseAbility(sheet)
	case w.Ranged():
		return "dexterity"
	}
	return "strength"
}

var abilityLabels = map[string]string{"strength": "Strength", "dexterity": "Dexterity", "constitution": "Constitution", "intelligence": "Intelligence", "wisdom": "Wisdom", "charisma": "Charisma"}

// WeaponModifier is the attack modifier of w: its ability modifier, plus the
// Proficiency Bonus when the class's training covers it.
func WeaponModifier(sheet *CharacterSheet, w Weapon) (Value, error) {
	return weaponModifierWith(sheet, w, WeaponAbility(sheet, w))
}

// attackAbility is the ability an attack with w rolls: a live Shillelagh's
// spellcasting ability when the facts name one, else the weapon's own.
func attackAbility(sheet *CharacterSheet, w Weapon, facts IncomingAttack) string {
	if facts.SpellAbility != "" {
		return facts.SpellAbility
	}
	if facts.PactWeapon {
		if ability := PactWeaponAbility(sheet, w); ability != "" {
			return ability
		}
	}
	return WeaponAbility(sheet, w)
}

// weaponModifierWith is WeaponModifier with the attack's ability chosen.
func weaponModifierWith(sheet *CharacterSheet, w Weapon, ability string) (Value, error) {
	return weaponModifierFor(sheet, w, ability, false)
}

// weaponModifierFor is weaponModifierWith for a weapon that may be the bonded
// pact weapon, whose bond gives proficiency with it.
func weaponModifierFor(sheet *CharacterSheet, w Weapon, ability string, pact bool) (Value, error) {
	class := WeaponAttackerClass(sheet)
	if class == "" {
		return Value{}, fmt.Errorf("this character's weapon training is unknown")
	}
	terms := []Term{term(abilityLabels[ability], sheet.Abilities[ability].Modifier.Value, "character/ability-modifiers")}
	if WeaponProficient(class, w.ItemWeapon) {
		terms = append(terms, Term{Label: fmt.Sprintf("%s %s weapon proficiency", featureClassLabels[class], w.ProficiencyCategory), Value: sheet.Proficiency.Value, SourceID: prefix + class + "/core-traits"})
	} else if pact && PactWeaponBonded(sheet, w.ID) {
		terms = append(terms, Term{Label: "Pact of the Blade proficiency", Value: sheet.Proficiency.Value, SourceID: pactOfTheBladeSource})
	}
	// Archery adds to attack rolls with Ranged weapons only (PDF p. 87).
	if w.Ranged() && HasFeat(sheet, "archery") {
		terms = append(terms, Term{Label: "Archery", Value: ArcheryBonus, SourceID: archerySource})
	}
	return derived(terms...), nil
}

// WeaponHandsReason names why the attacker can't attack with w given the
// other things it holds, or "". A Two-Handed weapon needs both hands: no
// Shield and no second weapon.
func WeaponHandsReason(w Weapon, otherWeapons int, shield bool) string {
	if w.TwoHanded() && (otherWeapons > 0 || shield) {
		return fmt.Sprintf("The %s is Two-Handed: put away your Shield and other weapons first.", w.Name)
	}
	return ""
}

// WeaponRange describes where an attack with w can reach a target distance
// feet away. Reason is why it can't, or "". Disadvantage names the range
// facts that give the roll Disadvantage: a Ranged weapon beyond its normal
// range, or with a hostile creature within 5 feet that can see the attacker
// and is not Incapacitated (in this two-actor fixture, the target itself).
type WeaponRange struct {
	Reason       string
	Disadvantage []string
	SourceIDs    []string
}

// Range labels for Disadvantage on a ranged attack roll.
const (
	LongRangeDisadvantage  = "target beyond the weapon's normal range"
	CloseRangeDisadvantage = "ranged attack with a hostile creature within 5 feet"
)

// WeaponRangeAt resolves w's reach or range at distance feet. foeThreatens
// says the creature within 5 feet sees the attacker and is not Incapacitated.
func WeaponRangeAt(w Weapon, distance int, foeThreatens bool) WeaponRange {
	var r WeaponRange
	if !w.Ranged() {
		if reach := w.ReachFeet(); distance > reach {
			r.Reason = fmt.Sprintf("Out of reach: the %s reaches %d feet.", w.Name, reach)
		}
		return r
	}
	switch {
	case distance > w.Range.LongFeet:
		r.Reason = fmt.Sprintf("Out of range: the %s reaches %d feet at long range.", w.Name, w.Range.LongFeet)
		return r
	case distance > w.Range.NormalFeet:
		r.Disadvantage = append(r.Disadvantage, LongRangeDisadvantage)
		r.SourceIDs = append(r.SourceIDs, prefix+"weapons/properties/range")
	}
	if distance <= 5 && foeThreatens {
		r.Disadvantage = append(r.Disadvantage, CloseRangeDisadvantage)
		r.SourceIDs = append(r.SourceIDs, prefix+"combat/ranged-attacks")
	}
	return r
}

// HeavyDisadvantage is the Heavy property's Disadvantage reason, or "": a
// Heavy melee weapon with Strength under 13, or a Heavy Ranged weapon with
// Dexterity under 13.
func HeavyDisadvantage(sheet *CharacterSheet, w Weapon) string {
	ability := "strength"
	if w.Ranged() {
		ability = "dexterity"
	}
	if w.Has("heavy") && sheet.Abilities[ability].Score < 13 {
		return fmt.Sprintf("Heavy weapon with %s under 13", abilityLabels[ability])
	}
	return ""
}

// WeaponPlayableReason names why w can't be attacked with in Edda yet, or "".
func WeaponPlayableReason(w Weapon) string {
	if w.Has("loading") || w.Damage.Dice < 1 {
		return fmt.Sprintf("The %s has the Loading property, which Edda does not play yet.", w.Name)
	}
	return ""
}

// WeaponLabel is the receipt's weapon name: a Versatile weapon says it is
// used in one hand.
func WeaponLabel(w Weapon) string {
	if w.Has("versatile") {
		return w.Name + " (one hand)"
	}
	return w.Name
}

// ResolveWeaponAttack resolves one attack roll with w and its damage: the
// weapon's dice (doubled on a Critical Hit) plus the attack's ability
// modifier and any Magic Weapon bonus. facts must already hold the range and
// Heavy Disadvantage the caller found.
func ResolveWeaponAttack(sheet *CharacterSheet, w Weapon, armorClass int, facts IncomingAttack, dice Dice) (*AttackReceipt, error) {
	if sheet == nil {
		return nil, fmt.Errorf("supported sheet, target and dice required")
	}
	return resolveWeaponAttack(sheet, w, armorClass, facts, dice, sheet.Abilities[attackAbility(sheet, w, facts)].Modifier.Value)
}

// resolveWeaponAttack rolls an attack with w whose damage adds damage before
// any Magic Weapon bonus.
func resolveWeaponAttack(sheet *CharacterSheet, w Weapon, armorClass int, facts IncomingAttack, dice Dice, damage int) (*AttackReceipt, error) {
	if sheet == nil || sheet.RulesVersion != "srd-5.2.1" || armorClass < 1 || dice == nil {
		return nil, fmt.Errorf("supported sheet, target and dice required")
	}
	if reason := WeaponPlayableReason(w); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	modifier, err := weaponModifierFor(sheet, w, attackAbility(sheet, w, facts), facts.PactWeapon)
	if err != nil {
		return nil, err
	}
	if facts.MagicWeapon > 0 {
		bonus := MagicWeaponTerm(facts.MagicWeapon)
		modifier, damage = derived(append(modifier.Derivation, bonus)...), damage+bonus.Value
	}
	r, err := resolveAttackRollN(sheet.RulesVersion, WeaponLabel(w), withExhaustion(sheet, modifier), damage, w.Damage.Dice, w.Damage.Sides, w.Damage.Type, armorClass, facts, dice)
	if err != nil {
		return nil, err
	}
	for i, source := range r.SourceIDs {
		if source == prefix+"weapons/longsword" {
			r.SourceIDs[i] = w.SourceID
		}
	}
	return r, nil
}
