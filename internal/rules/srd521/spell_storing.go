package srd521

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// An Ioun Stone of Reserve and a Ring of Spell Storing (SRD 5.2.1 PDF pp. 227-228 and 236;
// adapted, see Attribution) hold spells that somebody casts into them. A spell keeps the
// slot level, save DC, spell attack bonus and spellcasting ability of whoever cast it, and
// is otherwise the wearer's. It takes as many levels of room as its slot, and casting it
// from the item frees them.

const (
	RingOfSpellStoringID = "ring-of-spell-storing"
	// ReserveStoneID names the one Ioun Stone that casts spells by its family and variant.
	ReserveStoneID = IounStoneID + "/reserve"
	// ItemStoredKey lists the spells such an item holds.
	ItemStoredKey = "srd521_stored"
	// IntoItemReason is why a spell that takes a Reaction isn't stored during a fight.
	IntoItemReason = "You cast this spell as a Reaction to something that happens. Store it outside a fight, where somebody can give you the occasion."
)

func init() {
	spellItems[RingOfSpellStoringID] = spellItem{place: placeWorn, stores: 5}
	spellItems[ReserveStoneID] = spellItem{place: placeWorn, stores: 4}
}

// StoredSpell is one spell in such an item, with the values of whoever cast it.
type StoredSpell struct {
	Spell    string `json:"spell"`
	Level    int    `json:"level"`
	SaveDC   int    `json:"save_dc"`
	Attack   int    `json:"attack"`
	Ability  string `json:"ability"`
	Modifier int    `json:"modifier"`
}

// Name is the spell with its level: “Fireball (level 4)”.
func (s StoredSpell) Name() string {
	spell, _ := itemSpellRecord(s.Spell)
	return fmt.Sprintf("%s (level %d)", spell.Label, s.Level)
}

// valid reports a spell that an item with room for most levels can hold.
func (s StoredSpell) valid(most int) bool {
	spell, ok := itemSpellRecord(s.Spell)
	return ok && spell.Level > 0 && !IsItemPower(s.Spell) && s.Level >= spell.Level && s.Level <= most && s.SaveDC > 0 && abilityLabels[s.Ability] != ""
}

// SpellStoreSize is how many levels of spells the item can hold, or 0 for one that stores
// none.
func SpellStoreSize(id string) int { return spellItems[id].stores }

// SpellStoreLabel names such an item, and SpellStoreSource is its rule source.
func SpellStoreLabel(id string) string  { return itemLabel(id) }
func SpellStoreSource(id string) string { return itemSource(id) }

// decodeStored reads the spells an item holds. It reports false for a record that the item
// can't have.
func decodeStored(id string, raw json.RawMessage) ([]StoredSpell, bool) {
	most := SpellStoreSize(id)
	if most == 0 || len(raw) == 0 {
		return nil, len(raw) == 0
	}
	var stored []StoredSpell
	if json.Unmarshal(raw, &stored) != nil || storedLevels(stored) > most || slices.ContainsFunc(stored, func(s StoredSpell) bool { return !s.valid(most) }) {
		return nil, false
	}
	return stored, true
}

// storedLevels is the room that the spells take.
func storedLevels(stored []StoredSpell) int {
	total := 0
	for _, s := range stored {
		total += s.Level
	}
	return total
}

// Room is how many more levels of spells the item can hold.
func (i ItemFacts) Room() int { return SpellStoreSize(i.ID) - storedLevels(i.Stored) }

// StoresSpells reports an item that somebody can cast spells into.
func (m MagicItem) StoresSpells() bool { return SpellStoreSize(m.castID()) > 0 }

// Found is what the item holds with these spells of somebody else in it as well.
func (m MagicItem) Found(names []string) ([]StoredSpell, error) {
	return FoundSpells(m.castID(), m.Stored, names)
}

// Stores is how many levels of spells the item can hold, its room for more, and the spells
// it holds. All are zero for an item that stores none.
func (m MagicItem) Stores() (levels, room int, spells []string) {
	if levels = SpellStoreSize(m.castID()); levels == 0 {
		return 0, 0, nil
	}
	spells = make([]string, len(m.Stored))
	for i, s := range m.Stored {
		spells[i] = s.Name()
	}
	return levels, levels - storedLevels(m.Stored), spells
}

// casts are the spells that the item casts: its own, or the ones it holds.
func (i ItemFacts) casts() []itemSpell {
	if p := i.pending(); p != nil {
		return append([]itemSpell{*p}, spellItems[i.ID].spells...)
	}
	if SpellStoreSize(i.ID) == 0 {
		return spellItems[i.ID].spells
	}
	out := make([]itemSpell, len(i.Stored))
	for n := range i.Stored {
		s := &i.Stored[n]
		out[n] = itemSpell{id: s.Spell, at: s.Level, dc: s.SaveDC, attack: s.Attack, stored: s}
	}
	return out
}

// StoreReason says why the caster can't cast the spell with a slot of that level into the
// item, or "".
func StoreReason(item ItemFacts, spell CohortSpell, slot int) string {
	name, most := itemLabel(item.ID), SpellStoreSize(item.ID)
	switch {
	case !item.Owned || most == 0:
		return "That item stores no spells."
	case spell.Level == 0:
		return "The " + name + " holds no cantrip, only a spell of level 1 or higher."
	case ItemCastGap(spell.ID) != "":
		return ItemCastGap(spell.ID)
	case slot > most || spell.Level > most:
		return fmt.Sprintf("The %s holds only spells cast at level %d or lower.", name, most)
	case item.Room() == 0:
		return "The " + name + " is full. Casting a spell from it makes room."
	case slot > item.Room():
		return fmt.Sprintf("The %s has room for %s more, so a spell cast at level %d would be lost.", name, levelsText(item.Room()), slot)
	}
	return ""
}

// StorableSpell is the spell of the caster's own that an entry names, for casting it into
// such an item. It returns why that can't be done, or "".
func StorableSpell(entry string) (CohortSpell, string) {
	if len(MetamagicPicks(entry)) > 0 {
		return CohortSpell{}, "Metamagic can't change a spell that you cast into an item."
	}
	id, option, _ := strings.Cut(entry, ":")
	if IsClassBlessEntry(entry) {
		id = BlessSpell
	}
	spell, ok := itemSpellRecord(id)
	switch {
	case !ok || IsItemPower(id):
		return CohortSpell{}, "Choose one of your spells."
	case spell.Level == 0:
		return CohortSpell{}, "Such an item holds no cantrip, only a spell of level 1 or higher."
	case option != "":
		return CohortSpell{}, "Name only the spell: you cast it into the item with a spell slot, and whoever casts it from there chooses its option."
	}
	return spell, ""
}

// storeOption is an option that lets a spell which needs one through the checks of its
// caster. Whoever casts it from the item chooses for themselves.
func storeOption(spell CohortSpell) string {
	if choices := ItemCastChoices(spell.ID); spell.ChoiceRequired() && len(choices) > 0 {
		return choices[0].ID
	}
	return ""
}

// StoreAccess says why the caster can't cast the spell of that entry with a slot of that
// level now, or "".
func StoreAccess(b *Build, sheet *CharacterSheet, entry string, slot int) string {
	spell, reason := StorableSpell(entry)
	if reason != "" {
		return reason
	}
	if b == nil || b.Casting == nil || b.Casting.SpellCohort == nil || sheet == nil || sheet.Spellcasting == nil || !IsSpellCohortFixture(sheet) {
		return spell.Label + " is not available to this caster."
	}
	level, option := CasterClassLevel(sheet), storeOption(spell)
	if spell.ID == BlessSpell {
		if class, ok := ClassBlessFor(b, sheet); !ok || class.Entry != entry {
			return "Bless is not available to this caster."
		}
	} else if !CohortEntitledFor(b, level, spell, option) {
		return spell.Label + " is not available to this caster."
	}
	switch {
	case slot < spell.Level || slot > 9:
		return fmt.Sprintf("Choose a spell slot of level %d or higher.", spell.Level)
	case CastSlotsLeft(sheet, slot) < 1:
		return fmt.Sprintf("No level %d spell slot remains.", slot)
	case spell.ID == BlessSpell:
		return ""
	}
	return CohortAccessReasonAt(b, level, spell, option, slot)
}

// BeginStoring casts the spell of that entry into an item: it takes its slot, its casting
// time and the caster's Concentration as any other casting, and has no effect.
func BeginStoring(b *Build, sheet *CharacterSheet, entry string, slot int, now int) (*CohortCastReceipt, error) {
	spell, reason := StorableSpell(entry)
	if reason == "" {
		reason = StoreAccess(b, sheet, entry, slot)
	}
	if reason == "" {
		reason = CohortBuildComponentsFor(b, spell, "")
	}
	if reason != "" || sheet.HP.Value <= 0 {
		return nil, fmt.Errorf("the spell can't be cast: %s", reason)
	}
	timing, err := spell.CastTiming("", slot)
	if err != nil {
		return nil, err
	}
	c := b.Casting
	r := &CohortCastReceipt{RulesVersion: "srd-5.2.1", Kind: SpellCast, Spell: spell.ID, Label: spell.Label, SlotLevel: slot, SlotsBefore: totalCastSlots(sheet), TimeBefore: now, TimeAfter: now, Before: c.Concentration, Results: []CohortResult{}, SourceIDs: []string{SourceID(spell.ID)}}
	if timing.MagicActionTurns > 0 {
		r.TimeAfter += timing.Seconds
	}
	spendSlot(b, sheet, slot)
	r.SlotsAfter = r.SlotsBefore - 1
	if r.TimeAfter != now || spell.Concentrates(slot) || c.Concentration != nil && c.Concentration.ExpiresAt <= r.TimeAfter {
		c.Concentration, c.SpellCohort.Locate, c.SpellCohort.Area = nil, nil, nil
	}
	r.After = c.Concentration
	r.Reason = fmt.Sprintf("%s (level %d slot), cast into an item.", spell.Label, slot)
	return r, nil
}

// levelsText words a number of spell levels.
func levelsText(n int) string {
	if n == 1 {
		return "1 level"
	}
	return fmt.Sprintf("%d levels", n)
}

// Store is what the item holds after its caster cast the spell into it.
func Store(item ItemFacts, spell CohortSpell, slot int, sheet *CharacterSheet) ([]StoredSpell, error) {
	if reason := StoreReason(item, spell, slot); reason != "" || sheet == nil || sheet.Spellcasting == nil {
		return nil, fmt.Errorf("the item can't hold that spell: %s", reason)
	}
	casting := sheet.Spellcasting
	added := StoredSpell{Spell: spell.ID, Level: slot, SaveDC: SpellSaveDC(sheet), Attack: SpellAttackModifier(sheet).Value, Ability: casting.Ability, Modifier: casting.Modifier.Value}
	if !added.valid(SpellStoreSize(item.ID)) {
		return nil, fmt.Errorf("the item can't hold that spell")
	}
	return append(slices.Clone(item.Stored), added), nil
}

// FoundSpells are the spells that somebody else cast into such an item, by name, each with
// its level where that is higher than the spell's own: “Fireball (level 4)”. Nobody knows
// their caster's values, so they have those of a Spell Scroll of the same level.
func FoundSpells(id string, already []StoredSpell, names []string) ([]StoredSpell, error) {
	item := ItemFacts{ID: id, Owned: true, Stored: slices.Clone(already)}
	for _, name := range names {
		plain, level := name, 0
		if before, after, ok := strings.Cut(name, "("); ok {
			plain = before
			if _, err := fmt.Sscanf(strings.ToLower(after), "level %d)", &level); err != nil {
				return nil, fmt.Errorf("name the spell with its level, such as Fireball (level 4), not %q", name)
			}
		}
		key := EquipmentNameKey(strings.TrimSpace(plain))
		i := slices.IndexFunc(listedSpells(), func(s ClassSpell) bool { return EquipmentNameKey(s.Name) == key })
		if i < 0 {
			return nil, fmt.Errorf("%q isn't an SRD spell", strings.TrimSpace(plain))
		}
		spell, ok := itemSpellRecord(listedSpells()[i].ID)
		if !ok {
			return nil, fmt.Errorf("Edda doesn't play %s yet", listedSpells()[i].Name)
		}
		level = cmp.Or(level, spell.Level)
		if level < spell.Level {
			return nil, fmt.Errorf("%s is a level %d spell", spell.Label, spell.Level)
		}
		if reason := StoreReason(item, spell, level); reason != "" {
			return nil, fmt.Errorf("%s", strings.TrimSuffix(reason, "."))
		}
		scroll := ScrollRequest{Level: level}
		found := StoredSpell{Spell: spell.ID, Level: level, SaveDC: scroll.SaveDC(), Attack: scroll.AttackBonus(), Ability: "charisma", Modifier: (level+1)/2 + 2}
		switch {
		case SpellOnClassList("wizard", spell.ID):
			found.Ability = "intelligence"
		case SpellOnClassList("cleric", spell.ID), SpellOnClassList("druid", spell.ID):
			found.Ability = "wisdom"
		}
		item.Stored = append(item.Stored, found)
	}
	return item.Stored, nil
}

// holdsText says what the item holds now: “it holds Fireball (level 4), with room for 1
// level more”.
func holdsText(id string, stored []StoredSpell) string {
	room := SpellStoreSize(id) - storedLevels(stored)
	if len(stored) == 0 {
		return "it holds no spell now"
	}
	names := make([]string, len(stored))
	for i, s := range stored {
		names[i] = s.Name()
	}
	text := "it holds " + strings.Join(names, ", ")
	if room == 0 {
		return text + " and is full"
	}
	return text + ", with room for " + levelsText(room) + " more"
}

// StoredText says what the item holds now, for whoever put a spell into it.
func StoredText(id string, stored []StoredSpell) string {
	return "the " + itemLabel(id) + strings.TrimPrefix(holdsText(id, stored), "it")
}

// storing is what an item that stores spells gives.
func (i spellItem) storing() string {
	return fmt.Sprintf("it stores up to %d levels of spells: anybody who touches it can cast a spell of level 1 to %d into it, which takes as many levels as its slot and has no other effect; you can cast a spell it holds, with the save DC, attack bonus and spellcasting ability of whoever cast it, and that frees its room; you must be attuned to it", i.stores, i.stores)
}
