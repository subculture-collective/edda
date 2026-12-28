package srd521

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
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
	// Thrown says that the attack roll has the user's Dexterity modifier and Proficiency Bonus.
	Thrown bool
	// Scroll says it is a Spell Scroll's, which waives only Material components.
	Scroll bool
	// Charges is what the casting takes from the item's charges, and Daily says
	// the item casts the spell once until the next dawn.
	Charges int
	Daily   bool
	// AreaFeet is the size of the spell's area where the item changes it.
	AreaFeet int
	// Reach is the spell's range in feet where the item changes it.
	Reach int
	// Choices are the only options the item gives the spell, or empty for all.
	Choices []string
	// Self limits the spell to its user, and Beasts to Beasts.
	Self, Beasts bool
	// Dark says it works only in Dim Light or Darkness, and Mind that whoever changes shape
	// with it keeps their Intelligence, Wisdom and Charisma.
	Dark, Mind bool
	// Dose is the casting time of a potion or an oil that casts the spell as it is used up, or
	// "". Free says that its spell needs no Concentration, and Seconds how long it lasts
	// where the item says so.
	Dose string
	// Time is the casting time where the item changes it, or "".
	Time    string
	Free    bool
	Seconds int
	// CheckDC is the DC of the Intelligence (Arcana) check that decides whether the item casts
	// it, or 0.
	CheckDC int
	// Fails is what a failure of that check does, or "" for an Amulet of the Planes.
	Fails string
	// Note is what the item adds to the spell.
	Note string
	// Stored is the spell that somebody cast into the item, whose spellcasting ability the
	// casting has. It is nil for the item's own.
	Stored *StoredSpell
	// Later marks a follow-up of a live spell the item already cast, which
	// casts nothing again.
	Later bool
	// Wears is the chance in percent that an item worn by its earlier uses fails and is
	// destroyed. Gaze is the DC of the Charisma saving throw that its user makes for control
	// of the item, or 0.
	Wears, Gaze int
	// GP is what the supplies cost, and Scholar says that it takes somebody who can use a
	// Manual of Golems. Harms is the number of d6 of Psychic damage to anybody else.
	GP      int
	Scholar bool
	Harms   int
	// Contingent marks the spell that a Contingency held: its caster cast it
	// earlier, and it takes effect now, even on a caster with 0 Hit Points.
	Contingent bool
	// Wish marks a spell that a Wish duplicates (wish.go). PaidSlot is the caster's own
	// spell slot that pays for it, or 0 when an item does.
	Wish     bool
	PaidSlot int
	// Intervention marks a Wish that a Cleric casts with Divine Intervention
	// (cleric_wish.go).
	Intervention bool
	// Pulled marks a spell that a Wizard tries to pull out of a Hat of Many Spells, with the
	// spell slot PaidSlot, and Pending one that has come out of an item and takes no action.
	Pulled bool
	// Quick says that a Thief's Fast Hands uses the item with a Bonus Action.
	Quick   bool
	Pending *PendingSpell
}

// Own reports the caster's own Wish, which their spell slot or Divine Intervention pays for.
func (c *ItemCasting) Own() bool { return c != nil && (c.PaidSlot > 0 && !c.Pulled || c.Intervention) }

// Paid says what an item that stays gives for the casting: “1 charge of the Cube of Force”.
func (c *ItemCasting) Paid() string {
	if c.Charges == 0 {
		return "the " + c.Label
	}
	return spellItem{}.count(c.Charges) + " of the " + c.Label
}

// ScrollCasting is a Spell Scroll's casting: the printed table's values, or its
// scribe's saved ones.
func ScrollCasting(req ScrollRequest) *ItemCasting {
	return &ItemCasting{Scroll: true, Label: SpellScrollItem, Source: spellScrollSource, Spell: req.Spell, Level: req.Level, SaveDC: req.SaveDC(), Attack: req.AttackBonus()}
}

// FastHands makes the use of the item take the Bonus Action of a Thief's Fast Hands, which is
// for a magic item that takes the Magic action. It says why that can't be, or "".
func (c *ItemCasting) FastHands(sheet *CharacterSheet, spell CohortSpell) string {
	if reason := FastHandsReason(sheet, true); reason != "" {
		return reason
	}
	if c.Own() || c.Pulled || c.Contingent || c.Pending != nil || spell.NoAction || cmp.Or(c.Dose, c.Time, spell.Casting) != CastingAction {
		return FastHandsNeedsAction
	}
	c.Quick = true
	return ""
}

// FastHandsNeedsAction refuses Fast Hands for anything but an item that takes the Magic action.
const FastHandsNeedsAction = "Fast Hands uses a magic item that takes the Magic action."

// Supplied is the spell with only the components the item's casting still needs.
// A scroll waives the Material ones; a spell from any other item needs none. A Wish
// takes its own action and spoken word, whatever it duplicates.
func (c *ItemCasting) Supplied(spell CohortSpell) CohortSpell {
	spell.MaterialText, spell.Costly = "", false
	if c.Wish {
		spell.Casting, spell.Somatic, spell.NoVerbal, spell.Wished = CastingAction, false, false, true
		return spell
	}
	if !c.Scroll && !c.Intervention {
		spell.Somatic, spell.NoVerbal = false, true
	}
	if c.AreaFeet > 0 {
		spell.AreaFeet = c.AreaFeet
	}
	if c.Reach > 0 {
		spell.RangeFeet = c.Reach
	}
	if time := cmp.Or(c.Dose, c.Time); time != "" {
		spell.Casting = time
	}
	if c.Quick {
		spell.Casting = CastingBonusAction
	}
	if c.Free {
		spell.Concentration = 0
	}
	spell.NoAction = spell.NoAction || c.Pending != nil
	return spell
}

// Told is a story spell as the item casts it: for the item's own time, and without
// Concentration where it needs none.
func (c *ItemCasting) Told(spell StorySpell) StorySpell {
	if c == nil || c.Later {
		return spell
	}
	if c.Free {
		spell.Seconds, spell.Concentration = max(spell.Seconds, spell.Concentration), 0
	}
	spell.Seconds = cmp.Or(c.Seconds, spell.Seconds)
	return spell
}

// BindItemCasting binds an item's casting to the detached build and the sheet
// for one entry. With no item it binds the item a live spell was cast from when
// the entry is that spell's follow-up, so its later saves and attacks keep the
// item's values. Call it after BindWizardCasting and before InitiateCastSheet.
func BindItemCasting(b *Build, sheet *CharacterSheet, entry string, item *ItemCasting) {
	b.raise(sheet)
	spell, choice, ok := ParseCohortEntry(entry)
	later := ok && (laterChoice(choice) || storyUseOf(spell.ID, choice) || ToldUse(spell.ID, choice))
	// Whoever cast a spell from an item has its later uses, and can rest off the stress
	// of a wish.
	if item != nil || later || entry == WishSpell+":"+WishRestDay {
		BindItemCaster(b, sheet)
	}
	if b == nil || b.Casting == nil || sheet == nil || sheet.Spellcasting == nil {
		return
	}
	if item == nil && later {
		item = liveItemCasting(b, spell.ID)
	}
	if item != nil && !item.Scroll && !item.Later && !item.Own() {
		// Of several spellcasting abilities the user chooses one for the item: the
		// one with the highest modifier.
		for _, g := range spellGrants(b, CasterClassLevel(sheet)) {
			if m := sheet.Abilities[g.ability].Modifier; m.Value > sheet.Spellcasting.Modifier.Value {
				sheet.Spellcasting.Ability, sheet.Spellcasting.Modifier = g.ability, m
			}
		}
		// An item that states no save DC or attack bonus uses the user's own.
		own := sheet.Proficiency.Value + sheet.Spellcasting.Modifier.Value
		if item.Thrown {
			item.Attack = sheet.Proficiency.Value + sheet.Abilities["dexterity"].Modifier.Value
		}
		item.SaveDC, item.Attack = cmp.Or(item.SaveDC, 8+own+SpellDCBonus(sheet)), cmp.Or(item.Attack, own)
	}
	if item != nil && item.Stored != nil {
		sheet.Spellcasting.Ability = item.Stored.Ability
		sheet.Spellcasting.Modifier = Value{Value: item.Stored.Modifier, Derivation: []Term{{Label: abilityLabels[item.Stored.Ability] + " of whoever cast the spell into the item", Value: item.Stored.Modifier, SourceID: item.Source}}}
	}
	b.Casting.Item, sheet.Spellcasting.Item = item, item
	// Use Magic Device reads any scroll with Intelligence.
	if item != nil && item.Scroll && HasUseMagicDevice(sheet) {
		sheet.Spellcasting.Ability, sheet.Spellcasting.Modifier = "intelligence", sheet.Abilities["intelligence"].Modifier
	}
}

// laterChoice reports a choice that continues a live spell and casts nothing.
func laterChoice(choice string) bool {
	return FollowUp(choice) || choice == CohortRepeat || choice == FlameAttack
}

// ItemEffect is a live spell an item cast that needs no concentration. Its
// later uses keep the item's values, and stay open to a caster who doesn't have
// the spell. A concentration spell keeps them on its Concentration.
type ItemEffect struct {
	Spell  string `json:"spell"`
	Level  int    `json:"level"`
	SaveDC int    `json:"save_dc"`
	Attack int    `json:"attack"`
	// Stored is who first cast it into an item that stored it, or nil.
	Stored *StoredSpell `json:"stored,omitempty"`
	// ExpiresAt is the campaign second the later uses end, or 0 when only the
	// spell itself tells.
	ExpiresAt int `json:"expires_at,omitempty"`
}

// itemEffectSeconds is how long a spell with later uses and no concentration
// lasts when its duration never changes.
var itemEffectSeconds = map[string]int{
	ProduceFlameSpell: 600, SpeakWithPlantsSpell: 600, SpeakDeadSpell: 600, WardingBondSpell: 3600, GlibnessSpell: 3600, MeldStoneSpell: 28800,
	HallucinatoryTerrainSpell: 86400, IllusoryScriptSpell: 864000, MageHandSpell: 60, ContactOtherPlaneSpell: 60, MessageSpell: 60, FreezingSphereSpell: GlobeSeconds,
}

// keepItemEffect saves what the later uses of a spell cast now need: the item's
// values, or nothing when the caster cast it themselves.
func (f *SpellCohortFixture) keepItemEffect(spell CohortSpell, item *ItemCasting, now int) {
	f.ItemEffects = slices.DeleteFunc(slices.Clone(f.ItemEffects), func(e ItemEffect) bool {
		return e.Spell == spell.ID || e.ExpiresAt > 0 && e.ExpiresAt <= now
	})
	if item != nil && !spell.Concentrates(item.Level) && HasLaterUses(spell) {
		e := ItemEffect{Spell: spell.ID, Level: item.Level, SaveDC: item.SaveDC, Attack: item.Attack, Stored: item.Stored}
		if seconds := cmp.Or(item.Seconds, itemEffectSeconds[spell.ID]); seconds > 0 {
			e.ExpiresAt = now + seconds
		}
		f.ItemEffects = append(f.ItemEffects, e)
	}
	if len(f.ItemEffects) == 0 {
		f.ItemEffects = nil
	}
}

// HasLaterUses reports a spell with a choice that continues it once it is live.
func HasLaterUses(spell CohortSpell) bool {
	switch spell.ID {
	case ContactOtherPlaneSpell, SpeakDeadSpell, GlibnessSpell, FindFamiliarSpell, FreezingSphereSpell:
		// Their later choices are listed only while they last.
		return true
	case TeleportCircleSpell:
		// Studying a circle's sigils is not a later use of a cast circle.
		return false
	}
	return slices.ContainsFunc(spell.Choices(), func(c SpellChoice) bool { return laterChoice(c.ID) })
}

// liveItemCasting is the item a live spell was cast from, or nil.
func liveItemCasting(b *Build, spell string) *ItemCasting {
	if b == nil || b.Casting == nil {
		return nil
	}
	if item := b.Casting.Concentration.itemCasting(spell); item != nil {
		return item
	}
	if b.Casting.SpellCohort == nil {
		return nil
	}
	for _, e := range b.Casting.SpellCohort.ItemEffects {
		if e.Spell == spell {
			return laterCasting(spell, e.Level, e.SaveDC, e.Attack, e.Stored)
		}
	}
	return nil
}

func laterCasting(spell string, level, dc, attack int, stored *StoredSpell) *ItemCasting {
	return &ItemCasting{Label: "item it was cast from", Source: prefix + "spells/" + spell, Spell: spell, Level: level, SaveDC: dc, Attack: attack, Stored: stored, Later: true}
}

// ItemCastLives reports a live spell an item cast, whose later uses remain.
func ItemCastLives(b *Build, spell string) bool { return liveItemCasting(b, spell) != nil }

// itemCasting is the item the concentration's spell was cast from, or nil.
func (c *Concentration) itemCasting(spell string) *ItemCasting {
	if c == nil || c.ItemDC == 0 || c.Spell != spell {
		return nil
	}
	return laterCasting(spell, c.CastSlotLevel, c.ItemDC, c.ItemAttack, c.ItemStored)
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
	case choice != "" && !itemCastChoice(spell.ID, choice):
		return spell.Label + " can't be cast that way from an item."
	case choice != "" && len(c.Choices) > 0 && !slices.Contains(c.Choices, choice):
		return "The " + c.Label + " does not give " + spell.Label + " that option."
	case slot != c.Level:
		return "The item casts " + spell.Label + " at its own level."
	}
	return ""
}

// itemCastChoice reports an option an item's casting of the spell offers.
func itemCastChoice(id, choice string) bool {
	if id == LegendLoreSpell {
		_, ok := LegendLoreChoice(choice)
		return ok
	}
	return slices.ContainsFunc(ItemCastChoices(id), func(o SpellChoice) bool { return o.ID == choice })
}

// ItemCastChoices are the options of a spell cast from an item: the printed
// ones. A Ritual, a class feature's free casting and a live spell's follow-ups
// belong to the caster's own casting.
func ItemCastChoices(id string) []SpellChoice {
	spell, ok := itemSpellRecord(id)
	switch {
	case !ok:
		return nil
	case id == LightSpell:
		colors := make([]SpellChoice, len(LightColors))
		for i, color := range LightColors {
			colors[i] = SpellChoice{ID: color, Label: strings.ToUpper(color[:1]) + color[1:] + " light"}
		}
		return colors
	}
	return slices.DeleteFunc(slices.Clone(spell.Choices()), func(c SpellChoice) bool {
		return laterChoice(c.ID) || IsRitualChoice(c.ID) || FreeCast(c.ID)
	})
}

// itemSpellRecord is the record of a spell an item can cast: any the cohort
// path plays, and Bless, which has a path of its own.
func itemSpellRecord(id string) (CohortSpell, bool) {
	if id == BlessSpell {
		return CohortSpell{ID: BlessSpell, Label: "Bless", Level: 1, RangeFeet: BlessRangeFeet, MaxTargets: 3, Casting: CastingAction, Somatic: true, Concentration: BlessDurationSeconds}, true
	}
	return CohortSpellByID(id)
}

// ItemSpell is a spell an owned item casts, as a caster's sheet lists a spell
// they have: its label, options and the level the item casts it at.
func ItemSpell(id string, level int) (Spell, bool) {
	spell, ok := itemSpellRecord(id)
	if !ok || ItemCastGap(id) != "" {
		return Spell{}, false
	}
	s := Spell{Playable: true, ID: id, Label: spell.Label, Components: []string{}, ComponentsAvailable: true, SlotLevels: []int{}, SourceID: SourceID(id), Choices: ItemCastChoices(id), ChoiceRequired: spell.ChoiceRequired() || id == LightSpell}
	if level > 0 {
		s.SlotLevels = []int{level}
	}
	return s, true
}

// AddItemFollowUps lists the later uses of the live spells items cast, which a
// caster who doesn't have the spells prepared could not choose otherwise.
func AddItemFollowUps(sheet *CharacterSheet, b *Build, now int) {
	if b == nil || b.Casting == nil {
		return
	}
	casting := sheet.Spellcasting
	if casting == nil {
		casting = itemSpellcasting()
	}
	if c := b.Casting.Concentration; c != nil && c.itemCasting(c.Spell) != nil {
		addFollowUps(casting, c.Spell)
	}
	if b.Casting.SpellCohort != nil {
		for _, e := range b.Casting.SpellCohort.ItemEffects {
			if e.ExpiresAt == 0 || now < e.ExpiresAt {
				addFollowUps(casting, e.Spell)
			}
		}
	}
	// A character with no spells of its own ends its concentration like a caster.
	if len(casting.Spells) > 0 || b.Casting.Concentration != nil {
		sheet.Spellcasting = casting
	}
}

func addFollowUps(casting *Spellcasting, id string) {
	spell, ok := CohortSpellByID(id)
	if !ok || !HasLaterUses(spell) {
		return
	}
	listFollowUps(casting, spell, slices.DeleteFunc(slices.Clone(spell.Choices()), func(o SpellChoice) bool { return !laterChoice(o.ID) }))
}

// listFollowUps adds later uses to the spell on the sheet, or lists the spell
// with nothing but them.
func listFollowUps(casting *Spellcasting, spell CohortSpell, later []SpellChoice) {
	for i, listed := range casting.Spells {
		if listed.ID != spell.ID {
			continue
		}
		choices := slices.Clone(listed.Choices)
		for _, o := range later {
			if !slices.ContainsFunc(choices, func(old SpellChoice) bool { return old.ID == o.ID }) {
				choices = append(choices, o)
			}
		}
		casting.Spells[i].Choices = choices
		return
	}
	casting.Spells = append(casting.Spells, Spell{GrantedAction: true, Playable: true, ID: spell.ID, Label: spell.Label, Components: []string{}, ComponentsAvailable: true, SlotLevels: []int{}, SourceID: SourceID(spell.ID), Choices: later, ChoiceRequired: true})
}

// DropEmptyFollowUps removes a spell the caster doesn't have once it has no
// later use left to choose.
func DropEmptyFollowUps(sheet *CharacterSheet) {
	if sheet.Spellcasting != nil {
		sheet.Spellcasting.Spells = slices.DeleteFunc(sheet.Spellcasting.Spells, func(s Spell) bool { return s.GrantedAction && len(s.Choices) == 0 })
	}
}

// ItemCastGap says why Edda can't cast the spell from an item, or "".
func ItemCastGap(id string) string {
	if _, played := itemSpellRecord(id); !played {
		return "Edda does not play that spell's effect yet."
	}
	return ""
}

// FailedScrollCast is the receipt of a reading whose check failed: the spell is
// lost and nothing else changes.
func FailedScrollCast(b *Build, sheet *CharacterSheet, entry string, scroll *ScrollReceipt, now int) *CohortCastReceipt {
	r := failedCast(b, sheet, entry, now)
	r.Scroll, r.SourceIDs = scroll, slices.Clone(scroll.SourceIDs)
	lost := "the spell vanishes from it"
	if scroll.Outcome == ScrollDisintegrate {
		lost = "it disintegrates"
	}
	r.Reason = fmt.Sprintf("%s: %s check %d vs DC %d fails. The Spell Scroll has no effect and %s.", r.Label, AbilityLabel(scroll.Check.Ability), scroll.Check.Total, scroll.CheckDC, lost)
	return r
}

// costLine tells the receipt how the item paid for the casting.
func (c *ItemCasting) costLine() string {
	switch {
	case c.Wish && c.Intervention:
		return "; a Wish cast with Divine Intervention duplicates it, no spell slot, no component of its own"
	case c.Intervention:
		return "; cast with Divine Intervention, no spell slot"
	case c.Wish && c.PaidSlot > 0:
		return fmt.Sprintf("; a Wish duplicates it, one level %d slot, no component of its own", c.PaidSlot)
	case c.Wish:
		return "; a Wish duplicates it, no component of its own"
	case c.Contingent:
		return fmt.Sprintf("; your %s held it, cast with a level %d slot", c.Label, c.Level)
	case IsItemPower(c.Spell):
		return "; a power of the " + c.Label
	case c.Pulled:
		return fmt.Sprintf("; pulled out of the %s, one level %d slot, no component", c.Label, c.PaidSlot)
	case !c.Scroll && !c.Later:
		return "; cast from the " + c.Label + ", no spell slot or component"
	}
	return "; cast from a " + c.Label + ", no spell slot or Material component"
}

// failedCast is the receipt of a cast from an item that casts nothing.
func failedCast(b *Build, sheet *CharacterSheet, entry string, now int) *CohortCastReceipt {
	spell, choice, ok := ParseCohortEntry(entry)
	if !ok {
		spell, _ = itemSpellRecord(entry)
	}
	slots := totalCastSlots(sheet)
	r := &CohortCastReceipt{RulesVersion: "srd-5.2.1", Kind: SpellCast, Spell: spell.ID, Label: spell.Label, Choice: choice, SlotsBefore: slots, SlotsAfter: slots, TimeBefore: now, TimeAfter: now, Results: []CohortResult{}}
	if b != nil && b.Casting != nil {
		r.Before, r.After = b.Casting.Concentration, b.Casting.Concentration
	}
	return r
}
