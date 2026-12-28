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
// covers the weapon. The attack's choices (+two-hands, +throw) derive the
// weapon the roll uses, see AttackWeapon. Loading and Ammunition weapons
// spend one piece of ammunition per shot (see AmmunitionIDs).

// Weapon is one row of the pinned Weapons table.
type Weapon struct {
	// ID is the weapon's srd521_id, such as "longsword".
	ID string
	// Name is its printed name; SourceID its Weapons table entry.
	Name, SourceID string
	ItemWeapon
	// BothHands says a Versatile weapon is held in two hands for this attack,
	// and Thrown that this attack throws it. Both come from AttackWeapon, never
	// from the table.
	BothHands, Thrown bool
	mountedGrip       bool
	chosenAbility     string
	trueStrike        bool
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

// ForRider applies the printed exception to this attack only (p. 91).
// Keep the pinned table and the other weapon properties unchanged.
func (w Weapon) ForRider(mounted bool) Weapon {
	w.mountedGrip = mounted && w.ID == "lance" && w.TwoHandedException == "unless-mounted"
	return w
}

// TwoHanded reports a weapon that needs two hands to attack with: a Two-Handed
// weapon, or a Versatile one gripped in both.
func (w Weapon) TwoHanded() bool { return (w.Has("two-handed") && !w.mountedGrip) || w.BothHands }

var (
	weaponsOnce  sync.Once
	weaponsTable map[string]Weapon
	weaponsErr   error
)

// Torch is a burning Torch's slug: "you can attack with the Torch, using it as
// a Simple Melee weapon. On a hit, the target takes 1 Fire damage" (p. 100). It
// is no row of the Weapons table, so nobody masters or conjures one.
const Torch = "torch"

var litTorch = Weapon{ID: Torch, Name: "Torch", SourceID: "srd-5.2.1:content/items/torch/variant/standard", ItemWeapon: ItemWeapon{
	ProficiencyCategory: "simple", AttackKind: "melee", Damage: ItemWeaponDamage{Flat: 1, Type: "fire"}, Properties: []string{}, Ammunition: "none", TwoHandedException: "none",
}}

// abilityDamage is the ability modifier a weapon hit adds to its damage: none
// for a Torch, which deals exactly 1 Fire damage.
func abilityDamage(sheet *CharacterSheet, w Weapon, facts IncomingAttack) int {
	if w.ID == Torch {
		return 0
	}
	return sheet.Abilities[attackAbility(sheet, w, facts)].Modifier.Value
}

// LookupWeapon returns the pinned Weapons table row of an srd521_id. The
// table is the reviewed source batches #247-#250.
func LookupWeapon(id string) (Weapon, bool) {
	if id == Torch {
		return litTorch, true
	}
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
		b250, err := LoadItems250()
		if err != nil {
			weaponsErr = err
			return
		}
		add(weaponFamilies(b247.Families, func(d *ItemDetails247) *ItemWeapon { return d.Weapon }))
		add(weaponFamilies(b248.Families, func(d *ItemDetails248) *ItemWeapon { return d.Weapon }))
		add(weaponFamilies(b249.Families, func(d *ItemDetails249) *ItemWeapon { return d.Weapon }))
		add(weaponFamilies(b250.Families, func(d *ItemDetails250) *ItemWeapon { return d.Weapon }))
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

const wizardTraining = "wizard-first-class-training"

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
	case ChampionCriticalMinimum(sheet) < 20:
		class = "fighter"
	case IsClassFeatureFixture(sheet) || IsBarbarianFixture(sheet) || IsSpellCohortFixture(sheet) || IsFeatSelectionFixture(sheet):
		class = scopeClass(sheet)
	case sheet.Spellcasting == nil && !IsClassFixture(sheet):
		class = "fighter"
	}
	// Older caster fixtures carry individual features without first-class training.
	training := ""
	switch class {
	case "bard":
		training = bardTraining
	case "sorcerer":
		training = sorcererTraining
	case "wizard":
		training = wizardTraining
	}
	if training != "" && !slices.ContainsFunc(sheet.Capabilities, func(c Capability) bool { return c.ID == training }) {
		return ""
	}
	if _, ok := classTraitTable[class]; !ok {
		return ""
	}
	return class
}

// WeaponProficient reports whether class's first-class training covers w.
func WeaponProficient(class string, w ItemWeapon) bool {
	return weaponTrained(classTraitTable[class].weapons, w)
}

func weaponTrained(trained []string, w ItemWeapon) bool {
	for _, training := range trained {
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
	if w.trueStrike && sheet != nil && sheet.Spellcasting != nil {
		return sheet.Spellcasting.Ability
	}
	if w.chosenAbility != "" {
		return w.chosenAbility
	}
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
	if w.chosenAbility != "" {
		return w.chosenAbility
	}
	if facts.PactWeapon {
		if ability := PactWeaponAbility(sheet, w); ability != "" {
			return ability
		}
	}
	return WeaponAbility(sheet, w)
}

func weaponTraining(class string, w Weapon, sheet *CharacterSheet) Term {
	return Term{Label: fmt.Sprintf("%s %s weapon proficiency", featureClassLabels[class], w.ProficiencyCategory), Value: sheet.Proficiency.Value, SourceID: prefix + class + "/core-traits"}
}

// bowTraining is the proficiency a worn item gives with a Longbow or a Shortbow.
func bowTraining(sheet *CharacterSheet, w Weapon) Term {
	bow := sheet.BowItem(w)
	return Term{Label: bow.Label + " proficiency", Value: sheet.Proficiency.Value, SourceID: bow.SourceID}
}

// pactTraining is the proficiency that Pact of the Blade gives with its weapon.
func pactTraining(sheet *CharacterSheet) Term {
	return Term{Label: "Pact of the Blade proficiency", Value: sheet.Proficiency.Value, SourceID: pactOfTheBladeSource}
}

// weaponModifierWith is WeaponModifier with the attack's ability chosen.
func weaponModifierWith(sheet *CharacterSheet, w Weapon, ability string) (Value, error) {
	return weaponModifierFor(sheet, w, ability, false)
}

// weaponModifierFor is weaponModifierWith for a weapon that may be the bonded
// pact weapon, whose bond gives proficiency with it.
func weaponModifierFor(sheet *CharacterSheet, w Weapon, ability string, pact bool) (Value, error) {
	class := WeaponAttackerClass(sheet)
	if w.trueStrike {
		if !TrueStrikeTraining(sheet, w, pact) || ability != sheet.Spellcasting.Ability {
			return Value{}, fmt.Errorf("True Strike needs trained weapon use and your spellcasting ability")
		}
		class = sheet.weaponClass(scopeClass(sheet), w.ItemWeapon)
		training := weaponTraining(class, w, sheet)
		if class == "" {
			training = pactTraining(sheet)
			if sheet.BowItem(w).Value > 0 {
				training = bowTraining(sheet, w)
			}
		}
		return derived(term(abilityLabels[ability], sheet.Abilities[ability].Modifier.Value, "character/ability-modifiers"), training), nil
	}
	if class == "" {
		return Value{}, fmt.Errorf("this character's weapon training is unknown")
	}
	terms := []Term{term(abilityLabels[ability], sheet.Abilities[ability].Modifier.Value, "character/ability-modifiers")}
	if class = sheet.weaponClass(class, w.ItemWeapon); class != "" {
		terms = append(terms, weaponTraining(class, w, sheet))
	} else if pact && PactWeaponBonded(sheet, w.ID) {
		terms = append(terms, pactTraining(sheet))
	} else if sheet.BowItem(w).Value > 0 {
		terms = append(terms, bowTraining(sheet, w))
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
	if w.mountedGrip && (otherWeapons > 1 || (otherWeapons > 0 && shield)) {
		return "A mounted Lance still needs one free hand."
	}
	if w.TwoHanded() && (otherWeapons > 0 || shield) {
		return fmt.Sprintf("The %s is Two-Handed: put away what your other hand holds first.", w.Name)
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
// A thrown weapon makes a ranged attack at its Thrown range.
func WeaponRangeAt(w Weapon, distance int, foeThreatens bool) WeaponRange {
	var r WeaponRange
	if !w.Ranged() && !w.Thrown {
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
// A weapon needs dice or the flat damage the table prints for the Blowgun.
func WeaponPlayableReason(w Weapon) string {
	if w.Damage.Dice < 1 && w.Damage.Flat < 1 {
		return fmt.Sprintf("The %s deals no damage Edda can roll yet.", w.Name)
	}
	return ""
}

// WeaponLabel is the receipt's weapon name: a Versatile weapon says how many
// hands hold it, and a thrown weapon that it is thrown.
func WeaponLabel(w Weapon) string {
	switch {
	case w.Thrown:
		return w.Name + " (thrown)"
	case w.BothHands:
		return w.Name + " (two hands)"
	case w.Has("versatile"):
		return w.Name + " (one hand)"
	}
	return w.Name
}

// WeaponBaseLabel is a receipt's weapon name without WeaponLabel's suffix.
func WeaponBaseLabel(label string) string {
	for _, suffix := range []string{" (one hand)", " (two hands)", " (thrown)"} {
		if strings.HasSuffix(label, suffix) {
			return strings.TrimSuffix(label, suffix)
		}
	}
	return label
}

// AttackWeapon is the weapon an attack rolls once its choices are made:
// +two-hands grips a Versatile weapon in both hands, which rolls its two-handed
// die (PDF p. 91), and +throw throws a Thrown weapon at its Thrown range. A
// choice the weapon can't make leaves it unchanged; WeaponChoiceReason says why.
func AttackWeapon(w Weapon, o WeaponOptions) Weapon {
	if o.TrueStrike != "" {
		w.trueStrike = true
		if o.TrueStrike == "radiant" {
			w.Damage.Type = "radiant"
		}
	}
	if o.Finesse != "" && WeaponChoiceReason(w, o) == "" {
		w.chosenAbility = o.Finesse
	}
	if o.TwoHands && WeaponChoiceReason(w, o) == "" {
		w.Damage.Dice, w.Damage.Sides, w.BothHands = w.VersatileDamage.Dice, w.VersatileDamage.Sides, true
	}
	if o.Throw && WeaponChoiceReason(w, o) == "" {
		w.Thrown = true
	}
	return w
}

// WeaponChoiceReason names why w can't be gripped or thrown as o asks, or "".
func WeaponChoiceReason(w Weapon, o WeaponOptions) string {
	switch {
	case o.Finesse != "" && !w.Has("finesse"):
		return fmt.Sprintf("The %s doesn't have the Finesse property, so you can't choose its ability.", w.Name)
	case o.TwoHands && o.Throw:
		return "Choose to throw the weapon or to grip it in two hands, not both."
	case o.TwoHands && (!w.Has("versatile") || w.VersatileDamage.Dice < 1):
		return fmt.Sprintf("The %s is not Versatile.", w.Name)
	case o.Throw && !w.Has("thrown"):
		return fmt.Sprintf("The %s doesn't have the Thrown property.", w.Name)
	}
	return ""
}

// AmmunitionIDs are the srd521_ids of the item rows that hold w's ammunition,
// or nil for a weapon that needs none. The Sling's bullets and the firearms'
// bullets are different items.
func AmmunitionIDs(w Weapon) []string {
	if !w.Has("ammunition") {
		return nil
	}
	switch w.Ammunition {
	case "arrow":
		return []string{"arrows"}
	case "bolt":
		return []string{"bolts"}
	case "needle":
		return []string{"needles"}
	case "bullet":
		if w.ID == "sling" {
			return []string{"bullets-sling"}
		}
		return []string{"bullets-firearm"}
	}
	return nil
}

// LoadingShotReason names why a Loading weapon can't fire another shot of the
// Attack action already taken: it fires one piece of ammunition per action,
// whatever the number of attacks, and attacksLeft counts the attacks that
// action still allows.
func LoadingShotReason(w Weapon, firedThisAction bool, attacksLeft int) string {
	if w.Has("loading") && firedThisAction && attacksLeft > 0 {
		return fmt.Sprintf("The %s has the Loading property: it fires only one shot per action, whatever the number of attacks.", w.Name)
	}
	return ""
}

// ResolveWeaponAttack resolves one attack roll with w and its damage: the
// weapon's dice (doubled on a Critical Hit) plus the attack's ability
// modifier and any Magic Weapon bonus. facts must already hold the range and
// Heavy Disadvantage the caller found.
func ResolveWeaponAttack(sheet *CharacterSheet, w Weapon, armorClass int, facts IncomingAttack, dice Dice) (*AttackReceipt, error) {
	if sheet == nil {
		return nil, fmt.Errorf("supported sheet, target and dice required")
	}
	return resolveWeaponAttack(sheet, w, armorClass, facts, dice, abilityDamage(sheet, w, facts))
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
	armor := sheet.HinderWeaponAttack(&facts, w)
	if facts.MagicWeapon > 0 {
		bonus := MagicWeaponTerm(facts.MagicWeapon, facts.MagicItem)
		modifier, damage = derived(append(modifier.Derivation, bonus)...), damage+bonus.Value
	}
	if bonus := facts.Shot.Term(); bonus.Value > 0 {
		modifier, damage = derived(append(modifier.Derivation, bonus)...), damage+bonus.Value
	}
	if facts.SacredWeapon > 0 {
		modifier = derived(append(modifier.Derivation, SacredWeaponTerm(facts.SacredWeapon))...)
	}
	facts.championCriticalMinimum, facts.lucky = ChampionCriticalMinimum(sheet), HasLuck(sheet)
	// The Blowgun's printed damage is a flat 1, with no dice to double.
	damage += w.Damage.Flat
	bow := sheet.BowItem(w)
	damage += bow.Value
	r, err := resolveAttackRollN(sheet.RulesVersion, WeaponLabel(w), withExhaustion(sheet, modifier), damage, w.Damage.Dice, w.Damage.Sides, w.Damage.Type, armorClass, facts, dice)
	if err != nil {
		return nil, err
	}
	if facts.Shot != nil {
		shot := *facts.Shot
		r.Shot, r.SourceIDs = &shot, append(r.SourceIDs, shot.Source())
	}
	if w.Damage.Dice == 0 {
		r.SourceIDs = slices.DeleteFunc(r.SourceIDs, func(id string) bool { return id == prefix+"rules-glossary/unarmed-strike" })
		r.SourceIDs = append(r.SourceIDs, w.SourceID, prefix+"damage/critical-hits")
	}
	for i, source := range r.SourceIDs {
		if source == prefix+"weapons/longsword" {
			r.SourceIDs[i] = w.SourceID
		}
	}
	if r.SourceIDs = append(r.SourceIDs, armor...); bow.Value > 0 {
		r.SourceIDs = append(r.SourceIDs, bow.SourceID)
	}
	return r, nil
}
