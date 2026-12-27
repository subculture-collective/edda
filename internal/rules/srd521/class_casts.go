package srd521

import (
	"fmt"
	"slices"
)

// Casting with levels in more than one class (SRD 5.2.1 PDF pp. 25-26). Each
// spell belongs to the class that prepares it and uses that class's ability.
// The Spellcasting slots are shared, and Pact Magic slots cast every class's
// spells too.

// BindClassCasting points a request's record and sheet at the class that casts
// entry, for the preview and the confirmation of one cast. A single-class
// character's stay as they are. Whole gives the character's record back.
func BindClassCasting(b *Build, sheet *CharacterSheet, entry string) {
	if b == nil || sheet == nil {
		return
	}
	if b.Multiclass != nil {
		bindWizardCasting(b, sheet)
		return
	}
	if !b.Multi() {
		return
	}
	class := b.castingClass(sheet, entry)
	if class == "" {
		return
	}
	whole := *b
	part, _ := whole.Part(class, CharacterLevel(sheet))
	*b, *sheet = *part, *sheet.As(class)
}

// BindClass points a request's record and sheet at one class of a character
// with several, for a feature that two classes have, each with its own uses.
func BindClass(b *Build, sheet *CharacterSheet, class string) {
	if sheet == nil || !sheet.hasClass(class) {
		return
	}
	if b.Multi() {
		if part, _ := b.Part(class, CharacterLevel(sheet)); part != nil {
			whole := *b
			part.part.whole = &whole
			*b = *part
		}
	}
	*sheet = *sheet.As(class)
}

// BindChannel is BindClass for the class whose Channel Divinity an entry uses.
func BindChannel(b *Build, sheet *CharacterSheet, entry string) {
	BindClass(b, sheet, ChannelEntryClass(entry))
}

// ResourceID is what the character's own sheet calls a resource of the class
// that s shows.
func (s *CharacterSheet) ResourceID(id string) string {
	if s.whole == nil {
		return id
	}
	for _, c := range s.whole.Classes {
		if own := classResourceID(c.Class, id); fixtureClassLevel(s, c.Class) > 0 && slices.ContainsFunc(s.whole.Resources, func(r Resource) bool { return r.ID == own }) {
			return own
		}
	}
	return id
}

// Caster is the sheet of the class whose spell this is, for what a running spell
// does later: its save DC and its caster's spellcasting ability. It is s itself
// for a character with one class.
func (s *CharacterSheet) Caster(spell string) *CharacterSheet {
	if s == nil {
		return nil
	}
	best, modifier := s, 0
	for _, c := range s.Classes {
		if c.casting == nil || !slices.ContainsFunc(c.casting.Spells, func(held Spell) bool { return held.ID == spell }) {
			continue
		}
		if own := s.As(c.Class); best == s || own.Spellcasting.Modifier.Value > modifier {
			best, modifier = own, own.Spellcasting.Modifier.Value
		}
	}
	return best
}

// Whole is the character's record that b is a class's part of, with what
// changed in the part. A record that isn't a part is itself.
func (b *Build) Whole() (*Build, error) {
	if b == nil || b.part == nil {
		return b, nil
	}
	whole := *b.part.whole
	whole.Classes = slices.Clone(whole.Classes)
	if whole.Features != nil {
		record := whole.Features.clone()
		whole.Features = &record
	}
	return &whole, whole.Merge(b)
}

// sorcererRecord is the record that holds a Sorcerer's Metamagic, Sorcery Points
// and Elemental Affinity: the whole character's while b casts another class's
// spell, which they change too.
func (b *Build) sorcererRecord() *Build {
	if b != nil && b.part != nil && b.Class != "sorcerer" && b.part.whole.Is("sorcerer") {
		return b.part.whole
	}
	return b
}

// castingClass is the class whose spell a cast is, for a character with
// several: one that can cast it that way, with the best modifier.
func (b *Build) castingClass(sheet *CharacterSheet, entry string) string {
	switch entry {
	case PaladinBlessEntry:
		return "paladin"
	case ClericBlessEntry:
		return "cleric"
	}
	spell, choice, ok := ParseCohortEntry(entry)
	if !ok {
		return ""
	}
	if owner := choiceClass(choice); owner != "" && b.Is(owner) {
		return owner
	}
	best, rank := "", [2]int{-1, 0}
	for _, s := range b.Classes {
		own := sheet.As(s.Class)
		if own.Spellcasting == nil {
			continue
		}
		part, level := b.Part(s.Class, CharacterLevel(sheet))
		access := 0
		switch {
		case CohortEntitledAt(part, level, spell.ID):
			access = 3
			for slot := range 10 {
				if CohortAccessReasonAt(part, level, spell, choice, slot) == "" {
					access = 4
				}
			}
		case CohortEntitledFor(part, level, spell, choice):
			// Any class gives the later uses of a live spell.
			access = 2
		case SpellOnClassList(s.Class, spell.ID):
			// A scroll is read by a class whose list has its spell.
			access = 1
		}
		casting := *own.Spellcasting
		own.Spellcasting = &casting
		InitiateCastSheet(own, part, entry)
		if found := [2]int{access, own.Spellcasting.Modifier.Value}; slices.Compare(found[:], rank[:]) > 0 || best == "" {
			best, rank = s.Class, found
		}
	}
	return best
}

// choiceClass is the class that alone gives a way of casting, or "".
func choiceClass(choice string) string {
	switch {
	case choice == CohortMastery || choice == CohortSignature:
		return "wizard"
	case choice == CohortNatural || WildCompanionCast(choice):
		return "druid"
	case choice == CohortIntervention || choice == CohortPotentSelf || choice == CohortPotentAlly:
		return "cleric"
	case choice == CohortPaladinSmite || FaithfulSteedChoice(choice):
		return "paladin"
	case choice == CohortFavoredEnemy:
		return "ranger"
	case ChainCast(choice) || slices.Contains([]string{CohortDistantRealms, CohortMistyVisions, CohortMaskOfManyFaces, CohortOtherworldlyLeap, CohortAscendantStep,
		CohortWhispersGrave, CohortShadows, CohortVigor, CohortOneShadows, CohortDepths, CohortArcanum, ContactPatronChoice}, choice):
		return "warlock"
	}
	return ""
}

// anyClass reports whether ok holds for one of the character's classes.
func (b *Build) anyClass(level int, ok func(part *Build, level int) bool) bool {
	return slices.ContainsFunc(b.Classes, func(s ClassShare) bool { return ok(b.Part(s.Class, level)) })
}

// Slots of a character with several classes: pact-slot-N are the Pact Magic
// slots, and spell-slot-N what the Spellcasting classes give together.

func pactSlotsLeft(sheet *CharacterSheet, level int) int {
	left, _ := resourceUses(sheet, fmt.Sprintf("pact-slot-%d", level))
	return left
}

// PactMagicLeft is how many Pact Magic slots the Warlock has left.
func PactMagicLeft(sheet *CharacterSheet) int {
	level := PactSlotLevel(WarlockLevel(sheet))
	if left, maximum := resourceUses(sheet, fmt.Sprintf("pact-slot-%d", level)); maximum > 0 {
		return left
	}
	left, _ := resourceUses(sheet, fmt.Sprintf("spell-slot-%d", level))
	return left
}

// PactSlot reports that a cast with a slot of this level spends Pact Magic's.
func PactSlot(sheet *CharacterSheet, level int) bool {
	return pactSlotsLeft(sheet, level) > 0 || len(sheet.Classes) == 0 && sheet.total == 0 && WarlockLevel(sheet) > 0
}

// SlotResource is the resource that a cast with a slot of this level spends.
// Pact Magic slots go first, because a Short Rest already gives them back.
func SlotResource(sheet *CharacterSheet, level int) string {
	if pactSlotsLeft(sheet, level) > 0 {
		return fmt.Sprintf("pact-slot-%d", level)
	}
	return fmt.Sprintf("spell-slot-%d", level)
}

// spendSlot expends one of the character's slots of a level.
func spendSlot(b *Build, sheet *CharacterSheet, level int) {
	switch {
	case PactSlot(sheet, level):
		b.Features.PactSlotsSpent++
	case b.part != nil || b.Multi() || isClassCaster(b) || b.Casting == nil || b.Casting.SpellCohort == nil:
		spendFeatureSlot(b.Features, level)
	default:
		b.Casting.SpellCohort.Slots[level-1]--
	}
}

// keepSlot takes back what spendSlot expended. sheet is still the one from
// before it.
func keepSlot(b *Build, sheet *CharacterSheet, level int) {
	created, _ := resourceUses(sheet, fmt.Sprintf("created-slot-%d", level))
	switch f := b.Features; {
	case f == nil || b.FeatSelection != nil:
		b.Casting.SpellCohort.Slots[level-1]++
	case PactSlot(sheet, level):
		f.PactSlotsSpent--
	case created > 0:
		for len(f.CreatedSlots) < level {
			f.CreatedSlots = append(f.CreatedSlots, 0)
		}
		f.CreatedSlots[level-1]++
	default:
		f.SlotsSpent[level-1]--
		normalizeSlotsSpent(f)
	}
}
