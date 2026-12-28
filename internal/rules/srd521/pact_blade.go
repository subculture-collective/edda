package srd521

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/google/uuid"
)

// Pact of the Blade (SRD 5.2.1 PDF p. 74; adapted, see Attribution). A
// Warlock with the invocation conjures a Simple or Martial Melee weapon and
// bonds with it, or bonds with a magic weapon it carries. The weapon is an
// inventory item marked as the pact weapon; the bond gives proficiency with it,
// makes it a Spellcasting Focus, and lets its attack and damage rolls use Charisma
// in place of Strength or Dexterity. The bond ends when the Warlock bonds again,
// dismisses it, or loses the invocation; a conjured weapon then disappears, and a
// magic weapon stays. So does the bond when the Warlock dies, and when the weapon
// is more than 5 feet away for 1 minute: Edda has no positions over time, so a
// trusted ruling on the weapon states how far it is and since when (PactAway).

const (
	// PactWeaponKey marks the bonded weapon's item record.
	PactWeaponKey = "srd521_pact_weapon"
	// PactMagicKey also marks a bonded magic weapon, which outlasts the bond.
	PactMagicKey = "srd521_pact_magic"
	// pactTouch begins the bond action's entry for a magic weapon; its item ID follows.
	pactTouch = "magic/"
	// PactBladeEnd is the bond action's entry that dismisses the weapon.
	PactBladeEnd = "end"
)

// PactWeaponOption reports a weapon the pact may conjure: a Simple or Martial
// Melee weapon of the pinned Weapons table that Edda plays.
func PactWeaponOption(id string) bool {
	w, ok := LookupWeapon(id)
	return ok && id != Torch && !w.Ranged() && (w.ProficiencyCategory == "simple" || w.ProficiencyCategory == "martial") && WeaponPlayableReason(w) == ""
}

// PactTouched is the carried item that a bond action's entry names, if it names one.
func PactTouched(entry string) (uuid.UUID, bool) {
	raw, ok := strings.CutPrefix(entry, pactTouch)
	if !ok {
		return uuid.Nil, false
	}
	id, err := uuid.Parse(raw)
	return id, err == nil && id != uuid.Nil && id.String() == raw
}

// PactTouchEntry is the bond action's entry for the magic weapon with this item ID.
func PactTouchEntry(item uuid.UUID) string { return pactTouch + item.String() }

// PactMagicWeapon is the Weapons table row of a magic weapon that the pact may bond.
func PactMagicWeapon(properties []byte) (Weapon, bool) {
	w, ok := HandWeapon(properties)
	_, magic := ReadMagicItem(properties)
	return w, ok && magic
}

// PactMark is what an item record says about a Pact of the Blade.
type PactMark struct {
	Bonded bool `json:"srd521_pact_weapon"`
	Magic  bool `json:"srd521_pact_magic"`
}

// ReadPactMark reads an item record's mark; one that can't be read has none.
func ReadPactMark(properties []byte) PactMark {
	var mark PactMark
	if json.Unmarshal(properties, &mark) != nil {
		return PactMark{}
	}
	return mark
}

// PactBladeReceipt is the public account of one bond or dismissal.
type PactBladeReceipt struct {
	RulesVersion string `json:"rules_version"`
	// Weapon is the newly bonded weapon, or "" after a dismissal; Item is what a
	// magic one is called, and "" for a conjured one.
	Weapon string `json:"weapon,omitempty"`
	Item   string `json:"item,omitempty"`
	// Ended is the weapon whose bond ended, or ""; Kept says that it was a magic
	// weapon, which doesn't disappear.
	Ended     string   `json:"ended,omitempty"`
	Kept      bool     `json:"kept,omitempty"`
	SourceIDs []string `json:"source_ids"`
}

// Narrative tells the bond or the dismissal.
func (r *PactBladeReceipt) Narrative() string {
	name := func(slug string) string {
		w, _ := LookupWeapon(slug)
		return w.Name
	}
	ended := ""
	if r.Ended != "" {
		ended = fmt.Sprintf("The bond with your %s ends and the weapon disappears.", name(r.Ended))
		if r.Kept {
			ended = fmt.Sprintf("The bond with your magic %s ends, and you keep the weapon.", name(r.Ended))
		}
	}
	bond := ""
	switch {
	case r.Item != "":
		bond = fmt.Sprintf("You touch your %s and bond with it.", r.Item)
	case r.Weapon != "":
		bond = fmt.Sprintf("A %s appears in your hand, bonded to you.", name(r.Weapon))
	}
	return "Pact of the Blade: " + strings.TrimSpace(bond+" "+ended)
}

// PactBladeReason names why the Warlock can't bond with the weapon that the entry
// names or dismiss its bond now, or "". It doesn't look at a magic weapon's record.
func PactBladeReason(b *Build, entry string) string {
	if !hasInvocation(b, FeaturePactOfTheBlade) {
		return "Pact of the Blade needs a Warlock with that invocation."
	}
	if entry == PactBladeEnd {
		if b.Features.PactWeapon == "" {
			return "You have no pact weapon to dismiss."
		}
		return ""
	}
	if _, touched := PactTouched(entry); !touched && !PactWeaponOption(entry) {
		return fmt.Sprintf("Pact of the Blade conjures a Simple or Martial Melee weapon, not %q.", entry)
	}
	return ""
}

// BondPactWeapon bonds with the weapon that the entry names, ending any earlier
// bond, or dismisses the bond. touched is the record and the name of the magic
// weapon that the entry names, if it names one. It changes only b.
func BondPactWeapon(b *Build, entry string, touched []byte, name string) (*PactBladeReceipt, error) {
	if reason := PactBladeReason(b, entry); reason != "" {
		return nil, fmt.Errorf("Pact of the Blade unavailable: %s", reason)
	}
	r := &PactBladeReceipt{RulesVersion: "srd-5.2.1", Ended: b.Features.PactWeapon, Kept: b.Features.PactMagic, SourceIDs: []string{pactOfTheBladeSource}}
	var bonded Weapon
	magic := false
	if _, magic = PactTouched(entry); magic {
		var ok bool
		if bonded, ok = PactMagicWeapon(touched); !ok || name == "" {
			return nil, fmt.Errorf("Pact of the Blade unavailable: that isn't a magic weapon")
		}
		r.Item = name
	} else if entry != PactBladeEnd {
		bonded, _ = LookupWeapon(entry)
	}
	b.Features.PactWeapon, b.Features.PactMagic, r.Weapon = bonded.ID, magic, bonded.ID
	if bonded.ID != "" {
		r.SourceIDs = append(r.SourceIDs, bonded.SourceID)
	}
	return r, nil
}

// endPactBond clears the bond from the ledger.
func (f *FeatureFixture) endPactBond() { f.PactWeapon, f.PactMagic = "", false }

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

const (
	// PactAwayKey is the trusted ruling on the pact weapon's item: how far the
	// weapon is from the Warlock, and since which campaign second.
	PactAwayKey     = "srd521_pact_away"
	pactAwayProfile = "pact-away-v1"
	// PactAwayFeet is the distance the bond tolerates, and PactAwaySeconds how
	// long the weapon may be farther away: more than 5 feet for 1 minute ends it.
	PactAwayFeet    = 5
	PactAwaySeconds = 60
)

// PactAway is the ruling that the pact weapon is Feet from the Warlock since
// campaign second Since.
type PactAway struct {
	Profile string `json:"profile"`
	Feet    int    `json:"feet"`
	Since   int    `json:"since"`
}

// DecodePactAway strictly reads the ruling from an item's properties; missing
// is none, and an unreadable ruling is none too, so it never ends a bond.
func DecodePactAway(properties []byte) *PactAway {
	var stored struct {
		Away json.RawMessage `json:"srd521_pact_away"`
	}
	if json.Unmarshal(properties, &stored) != nil || len(stored.Away) == 0 {
		return nil
	}
	d := json.NewDecoder(bytes.NewReader(stored.Away))
	d.DisallowUnknownFields()
	var away PactAway
	if d.Decode(&away) != nil || away.Profile != pactAwayProfile || away.Feet < 0 || away.Since < 0 {
		return nil
	}
	return &away
}

// Lapsed reports a bond the ruling ended at campaign second now: the weapon has
// been more than 5 feet away for at least 60 seconds. 5 feet for any time, or
// 6 feet for 59 seconds, does not end it.
func (a *PactAway) Lapsed(now int) bool {
	return a != nil && a.Feet > PactAwayFeet && now-a.Since >= PactAwaySeconds
}
