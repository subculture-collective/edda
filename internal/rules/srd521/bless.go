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

	blessSource = prefix + "spells/bless"
)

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
}

// CastBless spends one level 1 slot and starts the 60-second Concentration that
// owns every recipient link. It mutates the detached build under the caller's
// transaction and replaces the caster's earlier Concentration. It rolls
// nothing: each d4 is rolled by the roll it changes.
func CastBless(b *Build, sheet *CharacterSheet, cast BlessCast) (*EffectReceipt, error) {
	slot := max(1, cast.SlotLevel)
	paladin := PaladinBlessEligible(b, sheet)
	if (!BlessEligible(b) && !paladin) || sheet == nil || sheet.Spellcasting == nil || sheet.HP.Value <= 0 || cast.Now < 0 || cast.ActionID == "" {
		return nil, fmt.Errorf("Bless is not available to this caster")
	}
	limit := BlessMaxRecipients
	available := b.Casting.Slots
	source := prefix + "cleric/spellcasting"
	if paladin {
		if slot < 1 || slot > 5 || RangerSlots(PaladinLevel(sheet))[slot-1] == 0 {
			return nil, fmt.Errorf("Bless requires a slot of your Paladin class")
		}
		limit, available, source = slot+2, CastSlotsLeft(sheet, slot), prefix+"paladin/spellcasting"
	} else if slot != 1 {
		return nil, fmt.Errorf("the Cleric fixture casts Bless at level 1")
	}
	if !validBlessCount(cast.RecipientIDs, limit) || len(cast.Recipients) != len(cast.RecipientIDs) {
		return nil, fmt.Errorf("Bless takes one to %d distinct recipients", limit)
	}
	c := b.Casting
	if !c.Verbal || !c.Somatic || !cast.HolySymbol || available <= 0 {
		return nil, fmt.Errorf("Bless components or slot unavailable")
	}
	r := &EffectReceipt{RulesVersion: "srd-5.2.1", Kind: SpellCast, Before: c.Concentration, TimeBefore: cast.Now, TimeAfter: cast.Now, SlotsBefore: available, SlotsAfter: available - 1, HPBefore: sheet.HP.Value, HPAfter: sheet.HP.Value, HitDiceBefore: b.HitDice, HitDiceAfter: b.HitDice,
		SourceIDs: []string{blessSource, prefix + "rules-glossary/concentration", source}}
	c.Concentration = &Concentration{ID: cast.ActionID, Spell: BlessSpell, CastSlotLevel: slot, RecipientIDs: slices.Clone(cast.RecipientIDs), StartedAt: cast.Now, ExpiresAt: cast.Now + BlessDurationSeconds}
	if paladin {
		spendFeatureSlot(b.Features, slot)
		c.Concentration.BlessSlot = slot
	} else {
		c.Slots--
	}
	r.After = c.Concentration
	r.Reason = fmt.Sprintf("Bless on %s: each adds 1d4 to attack rolls and saving throws for up to 60 seconds. One level %d slot and Magic action; the Holy Symbol is not consumed.", strings.Join(cast.Recipients, ", "), slot)
	return r, nil
}
