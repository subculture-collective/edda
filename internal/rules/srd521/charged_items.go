package srd521

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Charged magic items (SRD 5.2.1 PDF pp. 205-206 and 250-251; adapted, see
// Attribution): held items that cast spells from their own charges. The item
// sets the spell's level and usually its save DC, spends no spell slot and
// needs no component at all. Whoever is attuned to it knows its charges.
const (
	WandOfBindingID        = "wand-of-binding"
	WandOfFearID           = "wand-of-fear"
	WandOfFireballsID      = "wand-of-fireballs"
	WandOfLightningBoltsID = "wand-of-lightning-bolts"
	WandOfParalysisID      = "wand-of-paralysis"
	WandOfWebID            = "wand-of-web"

	// SpellsFromItemsSource is the rule for a spell cast from an item.
	SpellsFromItemsSource = prefix + "magic-items/spells-cast-from-items"

	// wandFearFeet is the length of the Wand of Fear's Cone. The spell's own is
	// 30 feet.
	wandFearFeet = 60

	// lastChargeDie is rolled when the last charge is spent. On a 1 the item is
	// destroyed.
	lastChargeDie = 20
)

// recharge is what an item regains each dawn, up to its maximum.
type recharge struct{ max, die, plus int }

// chargedItem is one item that casts from its charges while it is held.
type chargedItem struct {
	recharge
	// caster says only a spellcaster can attune to it.
	caster bool
	// ends is what a 1 after the last charge does to it.
	ends   string
	spells []chargedSpell
}

// chargedSpell is one spell a charged item casts, or a power of its own.
type chargedSpell struct {
	id string
	// cost is the charges it takes. most is the charges it can take: each one
	// above cost raises the spell's level by one. 0 allows no more than cost.
	cost, most int
	// dc is the item's save DC.
	dc int
	// feet is the size of the spell's area where the item changes it.
	feet int
	// choices are the only options the item gives the spell, or empty for all.
	choices []string
}

var (
	wandCharges = recharge{max: 7, die: 6, plus: 1}
	// chargedItems are the items Edda plays, by catalogue family.
	chargedItems = map[string]chargedItem{
		WandOfBindingID:        {recharge: wandCharges, ends: "crumbles into ashes", spells: []chargedSpell{{id: HoldMonsterSpell, cost: 5, dc: 17}, {id: HoldPersonSpell, cost: 2, dc: 17}}},
		WandOfFearID:           {recharge: wandCharges, ends: "crumbles into ashes", spells: []chargedSpell{{id: CommandSpell, cost: 1, dc: 15, choices: []string{CommandFlee, CommandGrovel}}, {id: FearSpell, cost: 3, dc: 15, feet: wandFearFeet}}},
		WandOfFireballsID:      {recharge: wandCharges, caster: true, ends: "crumbles into ashes", spells: []chargedSpell{{id: FireballSpell, cost: 1, most: 3, dc: 15}}},
		WandOfLightningBoltsID: {recharge: wandCharges, caster: true, ends: "crumbles into ashes", spells: []chargedSpell{{id: LightningBoltSpell, cost: 1, most: 3, dc: 15}}},
		WandOfParalysisID:      {recharge: wandCharges, caster: true, ends: "crumbles into ashes", spells: []chargedSpell{{id: WandOfParalysisID, cost: 1, dc: 15}}},
		WandOfWebID:            {recharge: wandCharges, caster: true, ends: "crumbles into ashes", spells: []chargedSpell{{id: WebSpell, cost: 1, dc: 13}}},
	}
)

// itemPowers are powers of items that play like a spell and are none: nothing
// is cast, and no class has them.
var itemPowers = map[string]CohortSpell{
	WandOfParalysisID: {ID: WandOfParalysisID, Label: "Paralyzing Ray", Casting: CastingAction, RangeFeet: 60, NoVerbal: true},
}

func init() {
	afflictions[WandOfParalysisID] = Affliction{Source: SourceID(WandOfParalysisID), Ability: "constitution", Seconds: 60, Repeat: true}
}

// IsItemPower reports an item's own power, which casts no spell.
func IsItemPower(id string) bool { _, ok := itemPowers[id]; return ok }

// IsChargedItem reports an item that casts from its charges.
func IsChargedItem(id string) bool { _, ok := chargedItems[id]; return ok }

// rechargeOf is what the item regains at dawn: a charged item, or the Wand of
// Magic Missiles, whose charges nobody is attuned to know.
func rechargeOf(id string) (recharge, bool) {
	if id == MissileWandID {
		return wandCharges, true
	}
	item, ok := chargedItems[id]
	return item.recharge, ok
}

// ChargedItems are the ids of the items that cast from their charges.
func ChargedItems() []string { return slices.Sorted(maps.Keys(chargedItems)) }

// RechargingItems are the ids of the items that regain charges the same way.
func RechargingItems() []string {
	return append(ChargedItems(), MissileWandID)
}

// MaxCharges is how many charges the item holds, or 0 for an item with none.
func MaxCharges(id string) int {
	r, _ := rechargeOf(id)
	return r.max
}

// KnownCharges is what an item has left and what it holds, for whoever is
// attuned to it. Nobody else knows: most is then 0.
func KnownCharges(properties []byte) (charges *int, most int) {
	item, ok := ReadMagicItem(properties)
	if !ok || !item.Attuned || !IsChargedItem(item.Family) {
		return nil, 0
	}
	record, ok := DecodeItemRecord("", properties, true, false)
	if !ok {
		return nil, 0
	}
	return record.Charges, MaxCharges(item.Family)
}

// Recharge applies the recharge events the item hasn't had. It rolls nothing
// for a full item and still records the event.
func Recharge(item *ItemFacts, events []WandRechargeEvent, dice Dice) ([]ItemRecharge, error) {
	r, ok := rechargeOf(item.ID)
	if !ok || item.Charges == nil || *item.Charges < 0 || *item.Charges > r.max {
		return nil, nil
	}
	var out []ItemRecharge
	charges := *item.Charges
	for _, event := range events {
		if slices.Contains(item.Recharged, event.ID) {
			continue
		}
		before, die := charges, 0
		if before < r.max {
			roll := dice.Intn(r.die)
			if roll < 0 || roll >= r.die {
				return nil, fmt.Errorf("invalid item recharge die")
			}
			die = roll + 1
			charges = min(r.max, before+die+r.plus)
		}
		item.Recharged = RecordRecharge(item.Recharged, event.ID)
		out = append(out, ItemRecharge{ItemID: item.Instance, WandRecharge: WandRecharge{EventID: event.ID, Die: die, Before: before, After: charges, SourceIDs: []string{itemSource(item.ID)}}})
	}
	item.Charges = &charges
	return out, nil
}

// itemSource is the item's SRD identity in receipts.
func itemSource(id string) string {
	if id == MissileWandID {
		return MissileWandSource
	}
	return prefix + "magic-items/" + id
}

// level is the lowest level the item casts the spell at: the spell's own.
func (s chargedSpell) level() int {
	spell, _ := CohortSpellByID(s.id)
	return spell.Level
}

// levels are the spell levels the item can cast it at with this many charges.
func (s chargedSpell) levels(charges int) []int {
	var out []int
	for spent := s.cost; spent <= max(s.cost, s.most) && spent <= charges; spent++ {
		out = append(out, s.level()+spent-s.cost)
	}
	return out
}

// chargedReason says why nothing can be cast from the item now, or "".
func chargedReason(item ItemFacts) string {
	name := itemLabel(item.ID)
	switch {
	case !item.Owned || !IsChargedItem(item.ID):
		return "Edda casts no spell from that item."
	case !item.Attuned:
		return "You must be attuned to the " + name + "."
	case !item.Held:
		return "You must hold the " + name + "."
	case item.Charges == nil || *item.Charges < 0 || *item.Charges > MaxCharges(item.ID):
		return "The charges of the " + name + " are not known."
	}
	return ""
}

// ChargedCasting is the item's casting of the spell at the level, or at its
// lowest for level 0. reason says why it can't cast it now.
func ChargedCasting(item ItemFacts, spell CohortSpell, level int) (casting *ItemCasting, reason string) {
	if reason := chargedReason(item); reason != "" {
		return nil, reason
	}
	name, known := itemLabel(item.ID), chargedItems[item.ID].spells
	i := slices.IndexFunc(known, func(s chargedSpell) bool { return s.id == spell.ID })
	if i < 0 {
		return nil, "The " + name + " does not cast " + spell.Label + "."
	}
	s := known[i]
	if level == 0 {
		level = s.level()
	}
	cost := s.cost + level - s.level()
	switch {
	case cost < s.cost || cost > max(s.cost, s.most):
		return nil, "The " + name + " does not cast " + spell.Label + " at that level."
	case cost > *item.Charges:
		return nil, fmt.Sprintf("The %s has %s left, and this takes %d.", name, chargeCount(*item.Charges), cost)
	}
	return &ItemCasting{Label: name, Source: itemSource(item.ID), Spell: spell.ID, Level: level, SaveDC: s.dc, Charges: cost, AreaFeet: s.feet, Choices: s.choices}, ""
}

// ChargedSpells are the spells the item can cast now, as a caster's sheet lists
// a spell they have.
func ChargedSpells(item ItemFacts) []Spell {
	if chargedReason(item) != "" {
		return nil
	}
	var out []Spell
	for _, s := range chargedItems[item.ID].spells {
		levels := s.levels(*item.Charges)
		spell, ok := ItemSpell(s.id, s.level())
		if !ok || len(levels) == 0 {
			continue
		}
		if s.level() > 0 {
			spell.SlotLevels = levels
		}
		spell.GrantedAction = IsItemPower(s.id)
		if len(s.choices) > 0 {
			spell.Choices = slices.DeleteFunc(spell.Choices, func(c SpellChoice) bool { return !slices.Contains(s.choices, c.ID) })
		}
		out = append(out, spell)
	}
	return out
}

// ChargeNote says what casting the spell from the item costs and rolls.
func (c *ItemCasting) ChargeNote(item ItemFacts, spell CohortSpell) string {
	note := fmt.Sprintf("Cast %s from the %s at level %d", spell.Label, c.Label, c.Level)
	if IsItemPower(spell.ID) {
		note = fmt.Sprintf("Use the %s's %s, which casts no spell", c.Label, spell.Label)
	}
	if area, ok := spell.Area(); ok && c.AreaFeet > 0 {
		note += fmt.Sprintf(", in a %d-foot %s", c.AreaFeet, titleWord(area.Shape))
	}
	note += fmt.Sprintf(". It takes %s of the %d left, no spell slot and no component; save DC %d.", chargeCount(c.Charges), *item.Charges, c.SaveDC)
	if c.Charges == *item.Charges {
		note += " That is the last of them: 1d20 is rolled, and on a 1 the " + c.Label + " " + chargedItems[item.ID].ends + "."
	}
	return note
}

// chargeCount words a number of charges.
func chargeCount(n int) string {
	if n == 1 {
		return "1 charge"
	}
	return fmt.Sprintf("%d charges", n)
}

// gives says what the item casts, for a preview and for whoever gives it.
func (c chargedItem) gives() string {
	var casts []string
	for _, s := range c.spells {
		spell, _ := CohortSpellByID(s.id)
		text := spell.Label
		switch {
		case len(s.choices) > 0:
			var labels []string
			for _, choice := range spell.Choices() {
				if slices.Contains(s.choices, choice.ID) {
					label, _, _ := strings.Cut(choice.Label, ":")
					labels = append(labels, label)
				}
			}
			text += " (" + strings.Join(labels, " or ") + " only)"
		case s.feet > 0:
			text += fmt.Sprintf(" in a %d-foot Cone", s.feet)
		}
		text += " for " + chargeCount(s.cost)
		if s.most > s.cost {
			text += fmt.Sprintf(" at level %d, one level higher for each extra charge up to %d in all", spell.Level, s.most)
		}
		casts = append(casts, text)
	}
	verb := "casts"
	if IsItemPower(c.spells[0].id) {
		verb = "makes"
	}
	return fmt.Sprintf("while you hold it, %s %s (save DC %d), with no spell slot or component; it holds %d charges and regains 1d%d + %d each dawn, and spending the last one risks destroying it; you must be attuned to it", verb, strings.Join(casts, " or "), c.spells[0].dc, c.max, c.die, c.plus)
}

// CanAttuneTo says why a character can't attune to the item, or "": some
// items need a spellcaster, which is someone with a spell of their own.
func CanAttuneTo(sheet *CharacterSheet, id string) string {
	if chargedItems[id].caster && !castsOwnSpells(sheet) {
		return "Only a spellcaster can attune to the " + itemLabel(id) + "."
	}
	return ""
}

// castsOwnSpells reports a character who can cast a spell with its own traits
// or features. A live spell an item cast doesn't count.
func castsOwnSpells(sheet *CharacterSheet) bool {
	return sheet != nil && sheet.Spellcasting != nil && slices.ContainsFunc(sheet.Spellcasting.Spells, func(s Spell) bool { return !s.GrantedAction })
}

// ChargeUse is what a casting took from a charged item.
type ChargeUse struct {
	ItemID string      `json:"item_id"`
	Item   string      `json:"item"`
	Charge ChargeSpend `json:"charge"`
	Before int         `json:"charges_before"`
	After  int         `json:"charges_after"`
	// LastRoll is the d20 of the last charge, or 0 when charges remain.
	LastRoll int `json:"last_roll,omitempty"`
	// Ends is what became of the item when that roll was a 1, or "".
	Ends string `json:"ends,omitempty"`
}

// Destroyed reports an item its last charge destroyed.
func (u ChargeUse) Destroyed() bool { return u.LastRoll == 1 }

// SpendItemCharges takes the casting's charges from the item. A Thief's Use
// Magic Device can keep them; when the last one is spent, 1d20 decides whether
// the item is destroyed.
func SpendItemCharges(sheet *CharacterSheet, item ItemFacts, casting *ItemCasting, dice Dice) (*ChargeUse, error) {
	if reason := chargedReason(item); reason != "" || casting == nil || casting.Charges < 1 || casting.Charges > *item.Charges || dice == nil {
		return nil, fmt.Errorf("the item can't cast that now")
	}
	spend, err := SpendCharges(sheet, casting.Charges, dice)
	if err != nil {
		return nil, err
	}
	use := &ChargeUse{ItemID: item.Instance, Item: casting.Label, Charge: spend, Before: *item.Charges, After: *item.Charges - spend.Spent}
	if spend.Spent > 0 && use.After == 0 {
		roll := dice.Intn(lastChargeDie)
		if roll < 0 || roll >= lastChargeDie {
			return nil, fmt.Errorf("invalid last-charge roll")
		}
		use.LastRoll = roll + 1
		if use.Destroyed() {
			use.Ends = chargedItems[item.ID].ends
		}
	}
	return use, nil
}

// Line says how the item paid, for the receipt's reason.
func (u *ChargeUse) Line() string {
	line := fmt.Sprintf(" The %s spends %s and has %d left.", u.Item, chargeCount(u.Charge.Spent), u.After)
	if u.Charge.Conserved {
		line = fmt.Sprintf(" Use Magic Device: a %d on the d6 spends no charge from the %s; it has %d left.", u.Charge.Roll, u.Item, u.After)
	}
	if u.LastRoll > 0 {
		line += fmt.Sprintf(" It spent its last charge: 1d20 shows %d", u.LastRoll)
		if u.Destroyed() {
			return line + ", and the " + u.Item + " " + u.Ends + "."
		}
		line += ", so it survives."
	}
	return line
}
