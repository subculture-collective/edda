package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// The bounded Bless fixture (SRD 5.2.1 PDF pp. 105, 106, 113 and 179; adapted,
// see Attribution): one explicitly entitled, prepared level-one Cleric casts
// Bless with a level 1 slot on one to three known creatures. Each affected
// attack roll and saving throw adds one recorded d4.
const (
	BlessSpell           = "bless"
	BlessDurationSeconds = 60
	BlessRangeFeet       = 30
	BlessMaxRecipients   = 3
	// HolySymbolID and HolySymbolMinGP name the priced Material component.
	// A Spellcasting Focus ruling cannot replace a priced component.
	HolySymbolID    = "holy-symbol"
	HolySymbolMinGP = 5
	// HolySymbolForms begins the identity of every bought Holy Symbol.
	HolySymbolForms = itemIdentityPrefix + "holy-symbol/variant/"

	// PaladinBlessEntry and ClericBlessEntry name Bless cast from a class
	// record, with the class's own spell slots.
	PaladinBlessEntry = "paladin-bless"
	ClericBlessEntry  = "cleric-bless"

	blessSource = prefix + "spells/bless"
)

// IsBlessEntry reports a spell-cast entry that casts Bless.
func IsBlessEntry(id string) bool { return id == BlessSpell || IsClassBlessEntry(id) }

// IsClassBlessEntry reports Bless cast from a class record.
func IsClassBlessEntry(id string) bool { return id == PaladinBlessEntry || id == ClericBlessEntry }

// ClassBless is the Bless a Paladin or Cleric class record has prepared: its
// entry and the slots its class has at this level.
type ClassBless struct {
	Entry, Class string
	Slots        [9]int
}

// ClassBlessFor returns the prepared Bless of a class record. A catalogue entry
// alone never grants it.
func ClassBlessFor(b *Build, sheet *CharacterSheet) (ClassBless, bool) {
	bless, ok := classBlessFor(b, sheet)
	if ok && b.part != nil {
		// A character with several classes casts with the slots of all of them.
		for level := range bless.Slots {
			_, shared := resourceUses(sheet, fmt.Sprintf("spell-slot-%d", level+1))
			_, pact := resourceUses(sheet, fmt.Sprintf("pact-slot-%d", level+1))
			bless.Slots[level] = shared + pact
		}
	}
	return bless, ok
}

func classBlessFor(b *Build, sheet *CharacterSheet) (ClassBless, bool) {
	switch {
	case isPaladinCaster(b) && PaladinLevel(sheet) > 0 && b.Casting.SpellCohort.Profile == PaladinCastProfile &&
		b.Casting.SpellCohort.Entitled && slices.Contains(b.Casting.SpellCohort.Spells, BlessSpell):
		return ClassBless{PaladinBlessEntry, "Paladin", RangerSlots(PaladinLevel(sheet))}, true
	case isClericCaster(b) && ClericLevel(sheet) > 0 && b.Casting.SpellCohort.Entitled &&
		(slices.Contains(b.Casting.SpellCohort.Spells, BlessSpell) || slices.Contains(clericAlwaysPrepared(b, ClericLevel(sheet)), BlessSpell)):
		return ClassBless{ClericBlessEntry, "Cleric", FullCasterSlots(ClericLevel(sheet))}, true
	}
	return ClassBless{}, false
}

// classBlessSpell is a class record's prepared Bless with every slot level the
// class has.
func classBlessSpell(c *CastingBuild, entry string, slots [9]int) Spell {
	spell := blessSpell(c)
	spell.ID, spell.SlotLevels = entry, []int{}
	for l, n := range slots {
		if n > 0 {
			spell.SlotLevels = append(spell.SlotLevels, l+1)
		}
	}
	return spell
}

// validClassBless reports a saved Concentration on Bless that a class record
// with these slots and prepared spells can hold, or one an item cast.
func validClassBless(c *Concentration, slots [9]int, prepared []string) bool {
	return c.Spell == BlessSpell && c.ID != "" && c.BlessSlot >= 1 && c.BlessSlot <= 9 &&
		(c.ItemDC > 0 || slots[c.BlessSlot-1] > 0 && slices.Contains(prepared, BlessSpell)) && c.StartedAt >= 0 && c.ExpiresAt-c.StartedAt == BlessDurationSeconds &&
		c.RecipientID == "" && c.Choice == "" && !c.Extended && validBlessCount(c.RecipientIDs, c.BlessSlot+2)
}

// BlessRoll is the d4 one Bless cast added to one attack roll or saving throw.
// CastID names the single applied cast: equal casts never stack.
type BlessRoll struct {
	CastID string `json:"cast_id"`
	Die    int    `json:"die"`
}

// rollBless rolls the d4 of the live cast castID, or nothing when it is empty.
func rollBless(castID string, dice Dice) (*BlessRoll, error) {
	if castID == "" {
		return nil, nil
	}
	if dice == nil {
		return nil, fmt.Errorf("dice source required")
	}
	v := dice.Intn(4)
	if v < 0 || v >= 4 {
		return nil, fmt.Errorf("invalid d4")
	}
	return &BlessRoll{CastID: castID, Die: v + 1}, nil
}

// rollBane rolls the d4 a live Bane cast castID subtracts, or nothing when it
// is empty.
func rollBane(castID string, dice Dice) (*BlessRoll, error) {
	return rollBless(castID, dice)
}

// Bonus is what the roll adds to a total; a nil roll adds nothing.
func (r *BlessRoll) Bonus() int {
	if r == nil {
		return 0
	}
	return r.Die
}

// BlessEligible reports a Cleric that may cast the bounded fixture: the
// recorded Bless preparation plus an explicit isolated test entitlement.
// Neither the catalogue nor the recorded choice grants it on its own.
func BlessEligible(b *Build) bool {
	return b != nil && b.Class == "cleric" && b.Casting != nil && b.Casting.IsolatedBless && b.Casting.Choices != nil && slices.Contains(b.Casting.Choices.PreparedSpells, "Bless")
}

func blessSpell(c *CastingBuild) Spell {
	return Spell{ID: BlessSpell, Label: "Bless", Known: true, Prepared: true, Playable: true, Components: []string{"verbal", "somatic", "material (Holy Symbol worth 5+ GP, not consumed)"}, ComponentsAvailable: c.Verbal && c.Somatic, SlotLevels: []int{1}, SourceID: blessSource}
}

// validBlessRecipients requires one to three distinct, non-empty recipients.
func validBlessRecipients(ids []string) bool { return validBlessCount(ids, BlessMaxRecipients) }

func validBlessCount(ids []string, maximum int) bool {
	if len(ids) < 1 || len(ids) > maximum {
		return false
	}
	for i, id := range ids {
		if id == "" || slices.Contains(ids[:i], id) {
			return false
		}
	}
	return true
}

// BlessCast is the trusted input of one cast. Recipients and their names come
// from the server's revalidated targets; HolySymbol is the server's ruling that
// the caster owns the priced Material component.
type BlessCast struct {
	SlotLevel    int
	ActionID     string
	RecipientIDs []string
	Recipients   []string
	HolySymbol   bool
	Now          int
	// Item is the item the spell is cast from, which spends no slot and needs
	// no Holy Symbol.
	Item *ItemCasting
}

// CastBless spends one spell slot and starts the 60-second Concentration that
// owns every recipient link. It mutates the detached build under the caller's
// transaction and replaces the caster's earlier Concentration. It rolls
// nothing: each d4 is rolled by the roll it changes.
func CastBless(b *Build, sheet *CharacterSheet, cast BlessCast) (*EffectReceipt, error) {
	slot := max(1, cast.SlotLevel)
	class, record := ClassBlessFor(b, sheet)
	if (!BlessEligible(b) && !record && cast.Item == nil) || sheet == nil || sheet.Spellcasting == nil || sheet.HP.Value <= 0 || cast.Now < 0 || cast.ActionID == "" {
		return nil, fmt.Errorf("Bless is not available to this caster")
	}
	limit := BlessMaxRecipients
	available := b.Casting.Slots
	source := prefix + "cleric/spellcasting"
	if cast.Item != nil {
		if slot != cast.Item.Level {
			return nil, fmt.Errorf("the item casts Bless at its own level")
		}
		limit, available, source = slot+2, totalCastSlots(sheet), cast.Item.Source
	} else if record {
		if slot > 9 || class.Slots[slot-1] == 0 {
			return nil, fmt.Errorf("casting Bless needs a spell slot of your class")
		}
		limit, available, source = slot+2, CastSlotsLeft(sheet, slot), prefix+strings.ToLower(class.Class)+"/spellcasting"
	} else if slot != 1 {
		return nil, fmt.Errorf("this Cleric casts Bless with a level 1 slot")
	}
	if !validBlessCount(cast.RecipientIDs, limit) || len(cast.Recipients) != len(cast.RecipientIDs) {
		return nil, fmt.Errorf("Bless takes one to %d distinct recipients", limit)
	}
	c := b.Casting
	if !c.Verbal || !c.Somatic || cast.Item == nil && (!cast.HolySymbol || available <= 0) {
		return nil, fmt.Errorf("Bless components or slot unavailable")
	}
	r := &EffectReceipt{RulesVersion: "srd-5.2.1", Kind: SpellCast, Before: c.Concentration, TimeBefore: cast.Now, TimeAfter: cast.Now, SlotsBefore: available, SlotsAfter: available - 1, HPBefore: sheet.HP.Value, HPAfter: sheet.HP.Value, HitDiceBefore: b.HitDice, HitDiceAfter: b.HitDice,
		SourceIDs: []string{blessSource, prefix + "rules-glossary/concentration", source}}
	c.Concentration = &Concentration{ID: cast.ActionID, Spell: BlessSpell, CastSlotLevel: slot, RecipientIDs: slices.Clone(cast.RecipientIDs), StartedAt: cast.Now, ExpiresAt: cast.Now + BlessDurationSeconds}
	switch {
	case cast.Item != nil:
		r.SlotsAfter = available
		c.Concentration.BlessSlot, c.Concentration.ItemDC, c.Concentration.ItemAttack, c.Concentration.ItemStored = slot, cast.Item.SaveDC, cast.Item.Attack, cast.Item.Stored
		r.After = c.Concentration
		r.Reason = fmt.Sprintf("Bless on %s: each adds 1d4 to attack rolls and saving throws for up to 60 seconds. Magic action; no spell slot.", strings.Join(cast.Recipients, ", "))
		return r, nil
	case record:
		spendSlot(b, sheet, slot)
		c.Concentration.BlessSlot = slot
	default:
		c.Slots--
	}
	r.After = c.Concentration
	r.Reason = fmt.Sprintf("Bless on %s: each adds 1d4 to attack rolls and saving throws for up to 60 seconds. One level %d slot and Magic action; the Holy Symbol is not consumed.", strings.Join(cast.Recipients, ", "), slot)
	return r, nil
}
