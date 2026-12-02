package srd521

import "fmt"

// Pact of the Blade (SRD 5.2.1 PDF p. 74; adapted, see Attribution). A
// Warlock with the invocation conjures a Simple or Martial Melee weapon and
// bonds with it. The conjured weapon is an inventory item marked as the pact
// weapon; the bond gives proficiency with it, makes it a Spellcasting Focus,
// and lets its attack and damage rolls use Charisma in place of Strength or
// Dexterity. The bond ends when the Warlock conjures again, dismisses it, or
// loses the invocation; the conjured weapon then disappears. A magic weapon
// bond, the damage type change and the 5-foot, 1-minute ending are not
// played: Edda tracks neither magic weapons to bond nor positions over time.

const (
	// PactWeaponKey marks the conjured weapon's item record.
	PactWeaponKey = "srd521_pact_weapon"
	// PactBladeEnd is the bond action's entry that dismisses the weapon.
	PactBladeEnd = "end"
)

// PactWeaponOption reports a weapon the pact may conjure: a Simple or Martial
// Melee weapon of the pinned Weapons table that Edda plays.
func PactWeaponOption(id string) bool {
	w, ok := LookupWeapon(id)
	return ok && !w.Ranged() && (w.ProficiencyCategory == "simple" || w.ProficiencyCategory == "martial") && WeaponPlayableReason(w) == ""
}

// PactBladeReceipt is the public account of one bond or dismissal.
type PactBladeReceipt struct {
	RulesVersion string `json:"rules_version"`
	// Weapon is the newly conjured weapon, or "" after a dismissal; Ended the
	// weapon whose bond ended, or "".
	Weapon    string   `json:"weapon,omitempty"`
	Ended     string   `json:"ended,omitempty"`
	SourceIDs []string `json:"source_ids"`
}

// PactBladeReason names why the Warlock can't conjure the weapon or dismiss
// its bond now, or "".
func PactBladeReason(b *Build, entry string) string {
	if !hasInvocation(b, FeaturePactOfTheBlade) {
		return "Pact of the Blade needs the isolated Warlock with that invocation."
	}
	if entry == PactBladeEnd {
		if b.Features.PactWeapon == "" {
			return "You have no pact weapon to dismiss."
		}
		return ""
	}
	if !PactWeaponOption(entry) {
		return fmt.Sprintf("Pact of the Blade conjures a Simple or Martial Melee weapon, not %q.", entry)
	}
	return ""
}

// BondPactWeapon conjures a weapon and bonds with it, ending any earlier
// bond, or dismisses the bond. It changes only b.
func BondPactWeapon(b *Build, entry string) (*PactBladeReceipt, error) {
	if reason := PactBladeReason(b, entry); reason != "" {
		return nil, fmt.Errorf("Pact of the Blade unavailable: %s", reason)
	}
	r := &PactBladeReceipt{RulesVersion: "srd-5.2.1", Ended: b.Features.PactWeapon, SourceIDs: []string{pactOfTheBladeSource}}
	b.Features.PactWeapon = ""
	if entry != PactBladeEnd {
		w, _ := LookupWeapon(entry)
		b.Features.PactWeapon, r.Weapon = entry, entry
		r.SourceIDs = append(r.SourceIDs, w.SourceID)
	}
	return r, nil
}

// PactWeaponBonded reports the sheet's Warlock bonded with this weapon.
func PactWeaponBonded(sheet *CharacterSheet, id string) bool {
	return id != "" && HasFeature(sheet, FeaturePactOfTheBlade+":"+id)
}

// PactWeaponAbility is the ability the bond lets the attack use: Charisma
// when its modifier is higher than the weapon's own ability, or "".
func PactWeaponAbility(sheet *CharacterSheet, w Weapon) string {
	if sheet.Abilities["charisma"].Modifier.Value > sheet.Abilities[WeaponAbility(sheet, w)].Modifier.Value {
		return "charisma"
	}
	return ""
}

// PactWeaponModifier is the attack modifier with the bonded weapon: the
// better of its ability and Charisma, and the Proficiency Bonus the bond
// gives.
func PactWeaponModifier(sheet *CharacterSheet, w Weapon) (Value, error) {
	return weaponModifierFor(sheet, w, attackAbility(sheet, w, IncomingAttack{PactWeapon: true}), true)
}
