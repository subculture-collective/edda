package srd521

import "fmt"

// Cleric features that work through casting (SRD 5.2.1 PDF pp. 36-40;
// adapted, see Attribution), on the isolated class feature Cleric with the
// cast entitlement (cleric_casting.go):
//
//   - Life Domain spells are always prepared from Cleric level 3, outside the
//     prepared count, and are Cleric spells.
//   - Disciple of Life adds 2 plus the slot's level to the Hit Points a spell
//     cast with a slot restores to a creature.
//   - Blessed Healer restores 2 plus the slot's level to the Cleric once a
//     slot spell restores Hit Points to at least one other creature.
//   - Supreme Healing replaces each healing die a spell or Channel Divinity
//     rolls with its largest face.
//   - Potent Spellcasting (Blessed Strikes) adds the Wisdom modifier to a
//     Cleric cantrip's damage.
//   - Divine Intervention casts one Cleric spell of level 1 to 5 with no slot
//     and no Material component, once until a Long Rest.
const (
	DiscipleOfLifeLevel     = 3
	BlessedHealerLevel      = 6
	SupremeHealingLevel     = 17
	DivineInterventionLevel = 10
	// DivineInterventionMaxLevel is the highest spell level Divine
	// Intervention casts.
	DivineInterventionMaxLevel = 5

	// FeatureClericPotent is the capability row of the chosen Blessed Strikes
	// Potent Spellcasting; FeatureDivineIntervention the level 10 row.
	FeatureClericPotent = "cleric-potent-spellcasting"
	// FeatureClericImprovedPotent is the level 14 row: the chosen Potent
	// Spellcasting also gives Temporary Hit Points (#573).
	FeatureClericImprovedPotent = "cleric-improved-potent-spellcasting"
	FeatureDivineIntervention   = "divine-intervention"
	// ResourceDivineIntervention is the one use, back on a Long Rest.
	ResourceDivineIntervention = "divine-intervention"
	DivineOrderProtector       = "protector"
	DivineOrderThaumaturge     = "thaumaturge"
	// CohortIntervention casts an eligible Cleric spell with Divine
	// Intervention.
	CohortIntervention = "intervention"

	discipleOfLifeSource   = subclassCatalogue + "feature/cleric/life-domain/disciple-of-life"
	blessedHealerSource    = subclassCatalogue + "feature/cleric/life-domain/blessed-healer"
	supremeHealingSource   = subclassCatalogue + "feature/cleric/life-domain/supreme-healing"
	lifeDomainSpellsSource = subclassCatalogue + "feature/cleric/life-domain/life-domain-spells"
	divineOrderSource      = prefix + "cleric/divine-order"
	thaumaturgeSource      = prefix + "cleric/divine-order/thaumaturge"
	ClericPotentSource     = prefix + "cleric/blessed-strikes/potent-spellcasting"
	// ImprovedBlessedStrikesLevel is the Cleric level that improves the
	// chosen Blessed Strikes option; ImprovedPotentRangeFeet how far the
	// Temporary Hit Points reach and ImprovedPotentMultiplier how many times
	// the Wisdom modifier they are (PDF p. 38).
	ImprovedBlessedStrikesLevel = 14
	ImprovedPotentRangeFeet     = 60
	ImprovedPotentMultiplier    = 2
	// CohortPotentSelf and CohortPotentAlly are Sacred Flame's choices that
	// also give the Temporary Hit Points to the Cleric or to one of its
	// characters.
	CohortPotentSelf          = "potent-self"
	CohortPotentAlly          = "potent-ally"
	ImprovedPotentSource      = prefix + "cleric/improved-blessed-strikes/potent-spellcasting"
	divineInterventionSource  = prefix + "cleric/divine-intervention"
	divineInterventionNothing = "Divine Intervention needs the isolated Cleric of level 10 or higher."
)

// lifeDomainSpells is the Life Domain's always-prepared schedule: the Cleric
// level and the spells it adds (PDF p. 40).
var lifeDomainSpells = []struct {
	Level  int
	Spells []string
}{
	{3, []string{"aid", "bless", "cure-wounds", "lesser-restoration"}},
	{5, []string{"mass-healing-word", "revivify"}},
	{7, []string{"aura-of-life", "death-ward"}},
	{9, []string{"greater-restoration", "mass-cure-wounds"}},
}

// LifeDomainSpells returns the spells the Life Domain has always prepared at
// a Cleric level, in the schedule's order.
func LifeDomainSpells(level int) []string {
	var out []string
	for _, row := range lifeDomainSpells {
		if row.Level <= level {
			out = append(out, row.Spells...)
		}
	}
	return out
}

// clericAlwaysPrepared is the Life Domain spells a Life Domain Cleric of this
// level has always prepared: outside the prepared count, still Cleric spells.
func clericAlwaysPrepared(b *Build, level int) []string {
	if b == nil || b.Features == nil || b.Features.Subclass != LifeDomain || level < subclassLevel {
		return nil
	}
	return LifeDomainSpells(level)
}

// clericExtraCantrips is the extra Cleric cantrip the build's Divine Order
// gives: one for a Thaumaturge, outside the table's Cantrips column.
func clericExtraCantrips(b *Build) int {
	if b != nil && b.Features != nil && b.Features.DivineOrder == DivineOrderThaumaturge {
		return 1
	}
	return 0
}

// projectDivineOrder lists the chosen Divine Order, and for a Thaumaturge adds
// the Wisdom modifier, at least +1, to its Intelligence (Arcana) and
// Intelligence (Religion) checks. A Protector's weapon and armor training is
// not played: the fixture wears no armor.
func projectDivineOrder(sheet *CharacterSheet, f *FeatureFixture) {
	switch f.DivineOrder {
	case DivineOrderProtector:
		sheet.Capabilities = append(sheet.Capabilities, Capability{DivineOrderProtector, "Protector (Divine Order: its martial weapon and heavy armor training is recorded, not played)", divineOrderSource, false})
	case DivineOrderThaumaturge:
		bonus := max(1, sheet.Abilities["wisdom"].Modifier.Value)
		for _, skill := range []string{"arcana", "religion"} {
			if value, ok := sheet.Skills[skill]; ok {
				sheet.Skills[skill] = derived(append(value.Derivation, Term{Label: "Thaumaturge (Wisdom modifier, at least +1)", Value: bonus, SourceID: thaumaturgeSource})...)
			}
		}
		sheet.Capabilities = append(sheet.Capabilities, Capability{DivineOrderThaumaturge, "Thaumaturge (Divine Order: one extra Cleric cantrip; add your Wisdom modifier, at least +1, to Arcana and Religion checks)", thaumaturgeSource, true})
	}
}

// DiscipleOfLifeBonus is the extra Hit Points a spell cast with a slot of the
// given level restores to each creature it heals, or 0. A cast with no slot
// (a Ritual, Divine Intervention, a feat or a cantrip) gets none.
func DiscipleOfLifeBonus(sheet *CharacterSheet, slot int) int {
	if slot < 1 || !HasFeature(sheet, "disciple-of-life") || sheet.Spellcasting == nil {
		return 0
	}
	return 2 + slot
}

// BlessedHealerBonus is the Hit Points the Cleric regains after a spell cast
// with a slot of the given level restored Hit Points to at least one other
// creature, or 0. It is once for the cast, not for each recipient.
func BlessedHealerBonus(sheet *CharacterSheet, slot, others int) int {
	if slot < 1 || others < 1 || !HasFeature(sheet, "blessed-healer") || sheet.Spellcasting == nil {
		return 0
	}
	return 2 + slot
}

// maximizedDice rolls every die at its largest face.
type maximizedDice struct{}

func (maximizedDice) Intn(n int) int { return n - 1 }

// HealingDice is the dice source for a healing roll: Supreme Healing makes
// every die of a spell's or Channel Divinity's healing roll its largest face.
// It never maximizes damage dice or any other roll.
func HealingDice(sheet *CharacterSheet, dice Dice) Dice {
	if HasFeature(sheet, "supreme-healing") && sheet.Spellcasting != nil {
		return maximizedDice{}
	}
	return dice
}

// divineInterventionEligible reports a spell Divine Intervention can cast: a
// cohort spell on the Cleric list of level 1 to 5 whose casting time is an
// action or a Bonus Action, with no costly or consumed Material component
// (the fixture does not pay those with no slot yet) and no option of its own
// to choose (the entry has room for one choice, and Divine Intervention uses
// it).
func divineInterventionEligible(spell CohortSpell) bool {
	if _, listed := ClericListSpell(spell.ID); !listed || spell.Level < 1 || spell.Level > DivineInterventionMaxLevel {
		return false
	}
	if (spell.Casting != CastingAction && spell.Casting != CastingBonusAction) || spell.ChoiceRequired() {
		return false
	}
	need := spell.ComponentNeed()
	return !need.Costly && !need.Consumed
}

// divineInterventionSpell reports whether a spell is offered as a Divine
// Intervention choice to this Cleric at this level.
func divineInterventionSpell(b *Build, level int, spell CohortSpell) bool {
	return isClericCaster(b) && level >= DivineInterventionLevel && divineInterventionEligible(spell)
}

// DivineInterventionReason names why the caster can't cast spell with Divine
// Intervention at this slot level now, or "". level is the Cleric level.
func DivineInterventionReason(b *Build, level int, spell CohortSpell, slot int) string {
	switch {
	case !isClericCaster(b) || level < DivineInterventionLevel:
		return divineInterventionNothing
	case !divineInterventionEligible(spell):
		return fmt.Sprintf("Divine Intervention casts a Cleric spell of level 1 to %d whose casting time is an action or a Bonus Action, with no costly or consumed Material component; %s isn't one.", DivineInterventionMaxLevel, spell.Label)
	case slot != spell.Level:
		return fmt.Sprintf("Divine Intervention casts %s at level %d only.", spell.Label, spell.Level)
	case b.Features.DivineInterventionSpent > 0:
		return "You have used Divine Intervention since your last Long Rest."
	}
	return ""
}

// CohortComponentsFor is CohortComponents for the chosen casting: Divine
// Intervention needs no Material component, and keeps Verbal and Somatic.
func (c *CastingBuild) CohortComponentsFor(spell CohortSpell, choice string) string {
	if choice == CohortIntervention {
		spell.MaterialText, spell.Costly = "", false
	}
	return c.CohortComponents(spell)
}

// CohortBuildComponentsFor is CohortBuildComponents for the chosen casting.
func CohortBuildComponentsFor(b *Build, spell CohortSpell, choice string) string {
	if choice == CohortIntervention {
		spell.MaterialText, spell.Costly = "", false
	}
	return CohortBuildComponents(b, spell)
}

// CohortCastingLevel uses the exact Paladin own-level gate for this
// isolated Dispel fixture without changing other cohort level owners.
func CohortCastingLevel(sheet *CharacterSheet, spell CohortSpell) int {
	if spell.ID == DispelMagicLow && PaladinLevel(sheet) > 0 {
		return PaladinLevel(sheet)
	}
	return CasterClassLevel(sheet)
}

// CohortEntitledFor is CohortEntitledAt for the chosen casting: Divine
// Intervention casts a Cleric spell the Cleric did not prepare.
func CohortEntitledFor(b *Build, level int, spell CohortSpell, choice string) bool {
	if spell.ID == IllusoryScriptSpell && choice == ScriptDismiss {
		return b != nil && b.Casting != nil && b.Casting.SpellCohort != nil && (b.Class == "bard" || b.Class == "warlock" || b.Class == "wizard")
	}
	if spell.ID == DispelMagicLow {
		if choice != "" || !CohortEntitledAt(b, level, spell.ID) {
			return false
		}
		return level == 5 && isClericCaster(b) && b.Casting.SpellCohort.Profile == ClericCastProfile ||
			level == 13 && isPaladinCaster(b) && b.Casting.SpellCohort.Profile == PaladinCastProfile
	}
	if choice == CohortIntervention {
		_, cohort := CohortSpellByID(spell.ID)
		return cohort && b != nil && b.Casting != nil && b.Casting.SpellCohort != nil && divineInterventionSpell(b, level, spell)
	}
	return CohortEntitledAt(b, level, spell.ID)
}

// clericPotentCantrip reports a cantrip the sheet's Cleric casts as its own: a
// cantrip on the printed Cleric list.
func clericPotentCantrip(id string) bool {
	spell, ok := CohortSpellByID(id)
	if !ok || spell.Level != 0 {
		return false
	}
	_, listed := ClericListSpell(id)
	return listed
}

// ClericPotentBonus is the Wisdom modifier Potent Spellcasting adds to the
// damage of a Cleric cantrip, or 0 when the sheet does not have it or the
// spell is not a Cleric cantrip.
func ClericPotentBonus(sheet *CharacterSheet, spell CohortSpell) int {
	if !HasFeature(sheet, FeatureClericPotent) || sheet.Spellcasting == nil || !clericPotentCantrip(spell.ID) {
		return 0
	}
	return sheet.Spellcasting.Modifier.Value
}

// ImprovedPotentChoices are the options of a Cleric cantrip that also gives
// Temporary Hit Points. Only a Cleric with Improved Blessed Strikes is offered
// them; every other caster's list leaves them out.
func ImprovedPotentChoices(id string) []SpellChoice {
	if id != SacredFlameSpell {
		return nil
	}
	return []SpellChoice{
		{ID: CohortPotentSelf, Label: "Improved Blessed Strikes: also give yourself Temporary Hit Points"},
		{ID: CohortPotentAlly, Label: "Improved Blessed Strikes: also give one of your characters within 60 feet Temporary Hit Points"},
	}
}

// ImprovedPotentTempHP is the Temporary Hit Points Improved Blessed Strikes'
// Potent Spellcasting gives after a Cleric cantrip damaged a creature: twice
// the Wisdom modifier, with no minimum. It is 0 when the sheet lacks the
// feature, the spell is not a Cleric cantrip or the modifier is not positive.
func ImprovedPotentTempHP(sheet *CharacterSheet, spell CohortSpell) int {
	if !HasFeature(sheet, FeatureClericImprovedPotent) || sheet.Spellcasting == nil || !clericPotentCantrip(spell.ID) || spell.ID != SacredFlameSpell {
		return 0
	}
	return max(0, ImprovedPotentMultiplier*sheet.Spellcasting.Modifier.Value)
}

// clericCastingCapabilities adds the casting rows of the Cleric fixture.
func clericCastingCapabilities(level int, add func(int, string, string, string)) {
	add(1, FeatureClericSpellcasting, "Spellcasting (Wisdom; slots, and casts when entitled)", clericSpellcastingSrc)
	add(DivineInterventionLevel, FeatureDivineIntervention, "Divine Intervention (Magic action: cast a Cleric spell of level 1 to 5 with no slot or Material component; once until a Long Rest)", divineInterventionSource)
}

// projectClericPotent lists the chosen Blessed Strikes Potent Spellcasting as
// a capability row.
func projectClericPotent(sheet *CharacterSheet, level int, f *FeatureFixture) {
	if f.BlessedStrikes != "potent-spellcasting" {
		return
	}
	sheet.Capabilities = append(sheet.Capabilities, Capability{FeatureClericPotent, "Potent Spellcasting (Blessed Strikes: add your Wisdom modifier to the damage of a Cleric cantrip)", ClericPotentSource, true})
	if level >= ImprovedBlessedStrikesLevel {
		sheet.Capabilities = append(sheet.Capabilities, Capability{FeatureClericImprovedPotent, "Improved Blessed Strikes (Potent Spellcasting: when a Cleric cantrip damages a creature, give yourself or another character within 60 feet Temporary Hit Points equal to twice your Wisdom modifier)", ImprovedPotentSource, true})
	}
}
