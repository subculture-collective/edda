package srd521

import (
	"fmt"
	"slices"
)

// Casting a spell from an item (SRD 5.2.1 PDF pp. 204-205 and 244; adapted, see
// Attribution). The item sets the spell's level, save DC and attack bonus. It
// spends no spell slot and needs no Material component. Everything else is the
// caster's: healing and damage still add the caster's own spellcasting modifier.

// SpellScrollItem names a Spell Scroll in receipts and previews.
const SpellScrollItem = "Spell Scroll"

// ItemCasting is one spell an item casts: the values it was made with, bound to
// the caster's build and sheet for a single preview or confirmation. It is
// never saved with the character.
type ItemCasting struct {
	// Label is the item as a player reads it, and Source its SRD identity.
	Label  string
	Source string
	Spell  string
	// Level is the level the spell is cast at, 0 for a cantrip.
	Level  int
	SaveDC int
	Attack int
	// CasterLevel is the level a cantrip's dice are read at, 0 for the
	// caster's own.
	CasterLevel int
	// Later marks a follow-up of a live spell the item already cast, which
	// casts nothing again.
	Later bool
}

// ScrollCasting is a Spell Scroll's casting: the printed table's values, or its
// scribe's saved ones.
func ScrollCasting(req ScrollRequest) *ItemCasting {
	c := &ItemCasting{Label: SpellScrollItem, Source: spellScrollSource, Spell: req.Spell, Level: req.Level, SaveDC: req.SaveDC(), Attack: req.AttackBonus()}
	if req.Scribe != nil {
		c.CasterLevel = req.Scribe.Level
	}
	return c
}

// BindItemCasting binds an item's casting to the detached build and the sheet
// for one entry. With no item it binds the item a live spell was cast from when
// the entry is that spell's follow-up, so its later saves and attacks keep the
// item's values. Call it after BindWizardCasting and before InitiateCastSheet.
func BindItemCasting(b *Build, sheet *CharacterSheet, entry string, item *ItemCasting) {
	if b == nil || b.Casting == nil || sheet == nil || sheet.Spellcasting == nil {
		return
	}
	if item == nil {
		spell, choice, ok := ParseCohortEntry(entry)
		if ok && laterChoice(choice) {
			item = b.Casting.Concentration.itemCasting(spell.ID)
		}
	}
	b.Casting.Item, sheet.Spellcasting.Item = item, item
	// Use Magic Device reads any scroll with Intelligence.
	if item != nil && !item.Later && HasUseMagicDevice(sheet) {
		sheet.Spellcasting.Ability, sheet.Spellcasting.Modifier = "intelligence", sheet.Abilities["intelligence"].Modifier
	}
}

// laterChoice reports a choice that continues a live spell and casts nothing.
func laterChoice(choice string) bool { return FollowUp(choice) || choice == CohortRepeat }

// itemCasting is the item the concentration's spell was cast from, or nil.
func (c *Concentration) itemCasting(spell string) *ItemCasting {
	if c == nil || c.ItemDC == 0 || c.Spell != spell {
		return nil
	}
	return &ItemCasting{Label: "item it was cast from", Source: prefix + "spells/" + spell, Spell: spell, Level: c.CastSlotLevel, SaveDC: c.ItemDC, Attack: c.ItemAttack, Later: true}
}

// LaterDC is the save DC an effect the item cast keeps for its later saves, or
// 0 for the caster's own spell.
func (c *ItemCasting) LaterDC() int {
	if c == nil {
		return 0
	}
	return c.SaveDC
}

// SaveDCFor is the save DC of a live spell's later saves: the item's it was
// cast from, or the caster's own.
func (c *Concentration) SaveDCFor(spell string, own int) int {
	if item := c.itemCasting(spell); item != nil {
		return item.SaveDC
	}
	return own
}

// itemCastingOf is the item bound to the build for this spell, or nil.
func itemCastingOf(b *Build, spell string) *ItemCasting {
	if b == nil || b.Casting == nil || b.Casting.Item == nil || b.Casting.Item.Spell != spell {
		return nil
	}
	return b.Casting.Item
}

// slot is the slot level the entry names: the item's level, or none for a
// live spell's follow-up.
func (c *ItemCasting) slot() int {
	if c.Later {
		return 0
	}
	return c.Level
}

// accessReason names why the item can't cast the spell this way, or "".
func (c *ItemCasting) accessReason(spell CohortSpell, choice string, slot int) string {
	switch {
	case c.Later && slot != 0:
		return "Using a live spell again spends no spell slot."
	case c.Later:
		return ""
	case laterChoice(choice) || !slices.ContainsFunc(ItemCastChoices(spell.ID), func(o SpellChoice) bool { return o.ID == choice }) && choice != "":
		return spell.Label + " can't be cast that way from an item."
	case slot != c.Level:
		return "The item casts " + spell.Label + " at its own level."
	}
	return ""
}

// ItemCastChoices are the options of a spell cast from an item: the printed
// ones. A Ritual, a class feature's free casting and a live spell's follow-ups
// belong to the caster's own casting.
func ItemCastChoices(id string) []SpellChoice {
	spell, ok := CohortSpellByID(id)
	if !ok {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(spell.Choices()), func(c SpellChoice) bool {
		return laterChoice(c.ID) || IsRitualChoice(c.ID) || FreeCast(c.ID)
	})
}

// ItemSpell is a spell an owned item casts, as a caster's sheet lists a spell
// they have: its label, options and the level the item casts it at.
func ItemSpell(id string, level int) (Spell, bool) {
	spell, ok := CohortSpellByID(id)
	if !ok || ItemCastGap(id) != "" {
		return Spell{}, false
	}
	s := Spell{Playable: true, ID: id, Label: spell.Label, Components: []string{}, ComponentsAvailable: true, SlotLevels: []int{}, SourceID: SourceID(id), Choices: ItemCastChoices(id), ChoiceRequired: spell.ChoiceRequired()}
	if level > 0 {
		s.SlotLevels = []int{level}
	}
	return s, true
}

// AddItemFollowUps lists the later uses of the live spell an item cast, which a
// caster who doesn't have the spell prepared could not choose otherwise.
func AddItemFollowUps(sheet *CharacterSheet) {
	c := sheet.Concentration
	if c == nil || sheet.Spellcasting == nil || c.itemCasting(c.Spell) == nil {
		return
	}
	spell, _ := CohortSpellByID(c.Spell)
	later := slices.DeleteFunc(slices.Clone(spell.Choices()), func(o SpellChoice) bool { return !laterChoice(o.ID) })
	if len(later) == 0 {
		return
	}
	for i, listed := range sheet.Spellcasting.Spells {
		if listed.ID != c.Spell {
			continue
		}
		choices := slices.Clone(listed.Choices)
		for _, o := range later {
			if !slices.ContainsFunc(choices, func(old SpellChoice) bool { return old.ID == o.ID }) {
				choices = append(choices, o)
			}
		}
		sheet.Spellcasting.Spells[i].Choices = choices
		return
	}
	sheet.Spellcasting.Spells = append(sheet.Spellcasting.Spells, Spell{GrantedAction: true, Playable: true, ID: spell.ID, Label: spell.Label, Components: []string{}, ComponentsAvailable: true, SlotLevels: []int{}, SourceID: SourceID(spell.ID), Choices: later, ChoiceRequired: true})
}

// itemWindowSpells answer a hit, a fall or a spell in a window that offers
// prepared spells only.
var itemWindowSpells = []string{FeatherFallSpell, HellishRebukeSpell, ShieldSpell, CounterspellSpell}

// itemRuledSpells have a GM ruling or a route of their own that reads the
// caster's preparation, or later actions no concentration holds, which would
// lose the item's values.
var itemRuledSpells = []string{
	TrueStrikeSpell, MagicAuraSpell, IllusoryScriptSpell, MagicMouthSpell, MajorImageSpell, MinorIllusionSpell, SilentImageSpell, MisleadSpell,
	AlterSelfSpell, ArcaneEyeSpell, ArcaneSwordSpell, ProgrammedIllusionSpell, ScryingSpell, SeemingSpell, ClairvoyanceSpell, CommuneNatureSpell,
	ContactOtherPlaneSpell, DetectThoughtsSpell, DisguiseSelfSpell, HallucinatoryTerrainSpell, IdentifySpell, InstantSummonsSpell, LegendLoreSpell,
	TeleportCircleSpell, PrivateSanctumSpell, SpeakDeadSpell, SummonDragonSpell, DimensionDoorSpell, ConjureAnimalsSpell, ProduceFlameSpell,
	FindSteedSpell, WardingBondSpell, SpeakWithPlantsSpell, MeldStoneSpell, AnimalMessengerSpell, GeasSpell, MessageSpell, SendingSpell,
	MageHandSpell, FindFamiliarSpell, GlibnessSpell, LightSpell, BlessSpell,
}

// ItemCastGap says why Edda can't cast the spell from an item, or "".
func ItemCastGap(id string) string {
	_, played := CohortSpellByID(id)
	switch {
	case slices.Contains(itemWindowSpells, id):
		return "Edda casts that spell in its reaction window, and only for a caster who has it prepared."
	case slices.Contains(itemRuledSpells, id):
		return "Edda does not cast that spell from an item yet; a caster who has it prepared can."
	case !played:
		return "Edda does not play that spell's effect yet."
	}
	return ""
}

// FailedScrollCast is the receipt of a reading whose check failed: the spell is
// lost and nothing else changes.
func FailedScrollCast(b *Build, sheet *CharacterSheet, entry string, scroll *ScrollReceipt, now int) *CohortCastReceipt {
	spell, choice, _ := ParseCohortEntry(entry)
	slots := totalCastSlots(sheet)
	r := &CohortCastReceipt{RulesVersion: "srd-5.2.1", Kind: SpellCast, Spell: spell.ID, Label: spell.Label, Choice: choice, SlotsBefore: slots, SlotsAfter: slots, TimeBefore: now, TimeAfter: now, Scroll: scroll, Results: []CohortResult{}, SourceIDs: slices.Clone(scroll.SourceIDs)}
	if b != nil && b.Casting != nil {
		r.Before, r.After = b.Casting.Concentration, b.Casting.Concentration
	}
	lost := "the spell vanishes from it"
	if scroll.Outcome == ScrollDisintegrate {
		lost = "it disintegrates"
	}
	r.Reason = fmt.Sprintf("%s: %s check %d vs DC %d fails. The Spell Scroll has no effect and %s.", spell.Label, AbilityLabel(scroll.Check.Ability), scroll.Check.Total, scroll.CheckDC, lost)
	return r
}

// costLine tells the receipt how the item paid for the casting.
func (c *ItemCasting) costLine() string {
	return "; cast from a " + c.Label + ", no spell slot or Material component"
}
