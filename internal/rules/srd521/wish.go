package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// Wish (SRD 5.2.1 PDF p. 175; adapted, see Attribution). It duplicates another spell
// of level 8 or lower, which then needs nothing but the Wish, or it has one of the
// effects below, which put its caster under stress (wish_stress.go).
const (
	WishSpell = "wish"
	WishLevel = 9
	// WishObject creates one nonmagical object, and WishReality asks the storyteller
	// for anything else.
	WishObject  = "object"
	WishReality = "reality"
	// WishHealth heals creatures and ends what Greater Restoration ends.
	WishHealth = "health"
	// WishResistance begins the choice of a damage type: "resistance-fire".
	WishResistance = "resistance-"
	// WishRestDay is a day of light activity, which helps the caster get their
	// Strength back.
	WishRestDay = "rest-day"

	// WishObjectMaxGP and WishObjectMaxFeet bound the object.
	WishObjectMaxGP   = 25000
	WishObjectMaxFeet = 300
	// WishHealthOthers is how many other creatures Instant Health reaches, and
	// WishResistanceTargets how many get the Resistance.
	WishHealthOthers      = 20
	WishResistanceTargets = 10
)

var wishSpells = []CohortSpell{{ID: WishSpell, Label: "Wish", Level: WishLevel, Casting: CastingAction}}

// wishChoices are the uses of Wish that don't duplicate a spell.
func wishChoices(id string) []SpellChoice {
	if id != WishSpell {
		return nil
	}
	out := []SpellChoice{
		{ID: WishObject, Label: "Object Creation: one nonmagical object worth up to 25,000 GP"},
		{ID: WishHealth, Label: "Instant Health: heal yourself and up to 20 creatures you see completely"},
	}
	for _, damageType := range monsterDamageTypes {
		out = append(out, SpellChoice{ID: WishResistance + damageType, Label: "Resistance to " + damageLabel(damageType) + " damage for up to 10 creatures you see, for good"})
	}
	return append(out, SpellChoice{ID: WishImmunity, Label: "Spell Immunity: up to 10 creatures you see are immune to one spell or other magical effect for 8 hours"},
		SpellChoice{ID: WishLearning, Label: "Sudden Learning: replace one of your feats with another one that you are eligible for"},
		SpellChoice{ID: WishRedo, Label: "Roll Redo: a foe's hit on your side, or a saving throw that your side failed, in the last round of this fight is rolled again"},
		SpellChoice{ID: WishRedoOther, Label: "Roll Redo: any other roll of the last round is made again, and the storyteller says what it was"},
		SpellChoice{ID: WishReality, Label: "Reshape Reality: wish for something else, and the storyteller decides what comes of it"})
}

// WishedResistance is the damage type that a use of Wish grants Resistance to.
func WishedResistance(choice string) (string, bool) {
	damageType, ok := strings.CutPrefix(choice, WishResistance)
	return damageType, ok && slices.Contains(monsterDamageTypes, damageType)
}

// wishAsks are the uses of Wish that ask the storyteller first.
func wishAsks(choice string) (StorySpell, bool) {
	spell, ok := CohortSpellByID(WishSpell)
	switch choice {
	case WishObject:
		return StorySpell{CohortSpell: spell, Asks: "The object you wish for",
			Check:  "Is it one object that isn't a magic item, worth 25,000 GP or less and no longer than 300 feet in any dimension, and does the caster see free ground for it?",
			Tells:  "Where it stands and what it looks like",
			Effect: "One nonmagical object worth up to 25,000 GP and no longer than 300 feet in any dimension appears on the ground, in a space nobody is in that the caster sees."}, ok
	case WishRedoOther:
		return StorySpell{CohortSpell: spell, Asks: "Which roll is made again",
			Check:  "Was it one die roll, or one roll of several dice, that was made within the last round, the caster's last turn included?",
			Tells:  "What is different if the roll turns out the way the caster wants",
			Effect: "One roll that was made within the last round, the caster's last turn included, is made again, a d20 with Advantage or Disadvantage. The better of the two rolls for the caster counts, and what followed from the roll changes with it."}, ok
	case WishReality:
		return StorySpell{CohortSpell: spell, Asks: "Your wish, word for word",
			Check:  "Is it something that none of the other uses of Wish does?",
			Tells:  "What comes of it",
			Effect: "The caster states a wish that no other use of the spell covers, and the storyteller decides what comes of it. The greater the wish, the likelier that something goes wrong: the spell can fail, do only part of it, or have a consequence that comes from how the caster worded it. A wish that would undo the multiverse fails."}, ok
	}
	return StorySpell{}, false
}

// WishOutcomes are what can come of a wish for something else, as the storyteller
// decides it before the caster knows.
func WishOutcomes() []SpellChoice {
	return []SpellChoice{
		{ID: "granted", Label: "It comes true"},
		{ID: "partly", Label: "Only part of it comes true"},
		{ID: "twisted", Label: "It comes true with a consequence the caster didn't foresee"},
		{ID: "fails", Label: "The spell fails"},
	}
}

// hitSpells are cast right after a hit, which a Wish cast with an action can't follow.
var hitSpells = []string{DivineSmiteSpell, SearingSmiteSpell, ShiningSmiteSpell, EnsnaringStrikeSpell}

// WishDuplicates reports a spell that a Wish can duplicate: any other one of level 8 or
// lower. The spells that answer something at once with a Reaction or right after a hit
// have nothing to answer when a Wish casts them, and True Strike is the caster's attack.
func WishDuplicates(id string) bool {
	spell, ok := itemSpellRecord(id)
	return ok && !IsItemPower(id) && spell.Level <= WishDuplicateMaxLevel && spell.Casting != CastingReaction && !slices.Contains(hitSpells, id) && id != TrueStrikeSpell
}

// WishedSpells are the spells that a Wish can duplicate, with their options, by name.
func WishedSpells() []Spell {
	var out []Spell
	for _, contract := range append(cohortSpellContracts(), CohortSpell{ID: BlessSpell}) {
		if !WishDuplicates(contract.ID) {
			continue
		}
		record, _ := itemSpellRecord(contract.ID)
		if spell, ok := ItemSpell(record.ID, record.Level); ok {
			out = append(out, spell)
		}
	}
	slices.SortFunc(out, func(a, b Spell) int { return strings.Compare(a.Label, b.Label) })
	return out
}

// WishCasting is the casting of the spell that a Wish duplicates, at the spell's own
// level. slot is the caster's spell slot that pays for the Wish, or 0 when an item does.
// The caster's own Wish has the caster's save DC and spell attack bonus.
func WishCasting(sheet *CharacterSheet, spell CohortSpell, slot int) *ItemCasting {
	c := &ItemCasting{Label: "Wish", Source: SourceID(WishSpell), Spell: spell.ID, Level: spell.Level, Wish: true, PaidSlot: slot}
	if sheet != nil && sheet.Spellcasting != nil {
		c.SaveDC, c.Attack = SpellSaveDC(sheet), SpellAttackModifier(sheet).Value
	}
	return c
}

// PayWish spends the caster's own slot for a Wish that duplicates Bless or Light, which
// have castings of their own. The other spells pay it in BeginCohortCast.
func PayWish(b *Build, sheet *CharacterSheet, item *ItemCasting) error {
	if item == nil || item.PaidSlot == 0 {
		return nil
	}
	if CastSlotsLeft(sheet, item.PaidSlot) < 1 {
		return fmt.Errorf("slot unavailable")
	}
	spendCastSlot(b, item.PaidSlot)
	return nil
}

// spendCastSlot expends one of the caster's own spell slots, except Pact Magic's.
func spendCastSlot(b *Build, slot int) {
	if isClassCaster(b) {
		spendFeatureSlot(b.Features, slot)
	} else {
		b.Casting.SpellCohort.Slots[slot-1]--
	}
}

// Wished reports a receipt of a spell that a Wish duplicated.
func (r *CohortCastReceipt) Wished() bool { return r != nil && r.Wish }
