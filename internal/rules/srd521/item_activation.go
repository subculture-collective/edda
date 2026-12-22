package srd521

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// Item activation: the confirmed actions that use, attune to and end
// attunement to a magic item record (docs/item-activation.md). The item's
// state lives on its own items row, in properties beside srd521_id: a missing
// key is the item's printed starting state, so items saved before this action
// load unchanged.
const (
	ItemUse      = "item-use"
	ItemAttune   = "item-attune"
	ItemUnattune = "item-unattune"
	// ItemUseBonus is the encounter spend of an item use that takes the Bonus
	// Action: Fast Hands, or the Ring of Jumping.
	ItemUseBonus = "item-use-bonus"

	// FastHandsEntry is the item-use option that takes the Bonus Action with
	// the Thief's Fast Hands: "<item id>:fast-hands".
	FastHandsEntry = "fast-hands"

	// Item row property keys.
	ItemAttunedKey   = "srd521_attuned"
	ItemChargesKey   = "srd521_charges"
	ItemRechargedKey = "srd521_recharged"
	ItemCursedKey    = "srd521_cursed"
	ItemScrollKey    = "srd521_scroll"

	// dawnSecond is the second of the day when dawn breaks: 06:00.
	dawnSecond = 6 * 3600
	// rechargeHistory is how many applied recharge events an item keeps.
	rechargeHistory = 8
)

// IsItemActivation identifies the three item actions.
func IsItemActivation(kind string) bool {
	return kind == ItemUse || kind == ItemAttune || kind == ItemUnattune
}

// ParseItemEntry splits an item action's entry into the item record and the
// Fast Hands option. Only item-use takes the option.
func ParseItemEntry(entry string) (item string, fastHands, ok bool) {
	item, option, found := strings.Cut(entry, ":")
	if item == "" || (found && option != FastHandsEntry) {
		return "", false, false
	}
	return item, found, true
}

// ScrollFacts are a Spell Scroll's spell and its level.
type ScrollFacts struct {
	Spell string `json:"spell"`
	Level int    `json:"level"`
}

// ItemRecord is one item row read for an action: its facts and the scroll it
// holds, if any.
type ItemRecord struct {
	ItemFacts
	Cursed bool
	Scroll *ScrollFacts
	// Scribe is what a scribed scroll saved of its scribe. A found scroll has
	// none.
	Scribe *ScribeValues
}

// DecodeItemRecord reads the item's facts from its properties. owned says the
// row belongs to the actor in the actor's campaign; equipped is the row's
// equipped flag, which is how a ring or cloak is worn and a wand held. A
// Wand of Magic Detection with no saved charges has its full 3. It reports
// false for properties it cannot read.
func DecodeItemRecord(instance string, properties []byte, owned, equipped bool) (ItemRecord, bool) {
	var p struct {
		ID        string   `json:"srd521_id"`
		Attuned   bool     `json:"srd521_attuned"`
		Charges   *int     `json:"srd521_charges"`
		Recharged []string `json:"srd521_recharged"`
		Cursed    bool     `json:"srd521_cursed"`
		Scroll    *struct {
			Spell string `json:"spell"`
			Level *int   `json:"level"`
		} `json:"srd521_scroll"`
		Scribe json.RawMessage `json:"srd521_scroll_scribe"`
	}
	if json.Unmarshal(properties, &p) != nil {
		return ItemRecord{}, false
	}
	r := ItemRecord{ItemFacts: ItemFacts{Instance: instance, ID: p.ID, Owned: owned, Attuned: p.Attuned, Charges: p.Charges, Recharged: p.Recharged}, Cursed: p.Cursed}
	if p.Scroll != nil && p.Scroll.Level != nil {
		r.Scroll = &ScrollFacts{Spell: p.Scroll.Spell, Level: *p.Scroll.Level}
	}
	if len(p.Scribe) > 0 {
		// Saved values that don't fit their scroll leave it unreadable: it is
		// never read as a found one with the printed table.
		if r.Scribe = decodeScribe(p.Scribe, r.Scroll); r.Scribe == nil {
			r.Scroll = nil
		}
	}
	// Equipped alone cannot tell whether an object is held or worn. Only
	// assign the position required by an existing item activation or benefit.
	if equipped && owned {
		switch p.ID {
		case MissileWandID, WandOfMagicDetectionID:
			r.Held = true
		case CloakOfProtectionID, GauntletsOfOgrePowerID, RingOfJumpingID, RingOfProtectionID:
			r.Worn = true
		}
	}
	if p.ID == MissileWandID && r.Charges == nil {
		var fields map[string]json.RawMessage
		if json.Unmarshal(properties, &fields) != nil || fields[ItemChargesKey] != nil {
			return ItemRecord{}, false
		}
		full := MissileWandMax
		r.Charges = &full
	}
	if p.ID == WandOfMagicDetectionID && r.Charges == nil {
		full := WandMaxCharges
		r.Charges = &full
	}
	return r, true
}

// Attunable says Edda knows the attunement protocol for the item.
func Attunable(id string) bool { return slices.Contains(attunableItems, id) }

// UnattuneReason names why a Short Rest can't end the attunement now, or "".
func UnattuneReason(item ItemRecord) string {
	switch {
	case !item.Owned || item.Instance == "":
		return "That is not your item."
	case !item.Attuned:
		return "You are not attuned to that item."
	case !AttunementEnds(AttunementEvent{Kind: AttunementShortRest, Cursed: item.Cursed}):
		return "A cursed item's attunement can't be ended by a Short Rest."
	}
	return ""
}

// DawnEvents are the dawns from after second before through second after, as
// server event identities "dawn:<day>". Dawn is 06:00 of each campaign day.
func DawnEvents(before, after int) []string {
	var events []string
	if before < 0 || after <= before {
		return events
	}
	// The first dawn strictly after before.
	day := (before-dawnSecond)/86400 + 1
	if before < dawnSecond {
		day = 0
	}
	for t := day*86400 + dawnSecond; t <= after; t += 86400 {
		events = append(events, fmt.Sprintf("dawn:%d", t/86400+1))
	}
	return events
}

// RecordRecharge adds an applied event to the item's history, keeping the
// most recent ones.
func RecordRecharge(applied []string, event string) []string {
	out := append(slices.Clone(applied), event)
	if len(out) > rechargeHistory {
		out = out[len(out)-rechargeHistory:]
	}
	return out
}

// SpellOnClassList says the spell is on the class's printed list.
func SpellOnClassList(class, spell string) bool {
	has := func(n int, id func(int) string) bool {
		for i := range n {
			if id(i) == spell {
				return true
			}
		}
		return false
	}
	switch class {
	case "bard":
		l := BardSpellList()
		return has(len(l), func(i int) string { return l[i].ID })
	case "cleric":
		l := ClericSpellList()
		return has(len(l), func(i int) string { return l[i].ID })
	case "druid":
		l := DruidSpellList()
		return has(len(l), func(i int) string { return l[i].ID })
	case "paladin":
		l := PaladinSpellList()
		return has(len(l), func(i int) string { return l[i].ID })
	case "ranger":
		l := RangerSpellList()
		return has(len(l), func(i int) string { return l[i].ID })
	case "warlock":
		l := WarlockSpellList()
		return has(len(l), func(i int) string { return l[i].ID })
	case "wizard":
		_, ok := WizardListSpell(spell)
		return ok
	case "sorcerer":
		_, ok := SorcererListSpell(spell)
		return ok
	}
	return false
}

// NormalCastMax is the highest spell level the sheet can normally cast: the
// highest slot level of its playable spells, or 0.
func NormalCastMax(sheet *CharacterSheet) int {
	highest := 0
	if sheet == nil || sheet.Spellcasting == nil {
		return 0
	}
	for _, s := range sheet.Spellcasting.Spells {
		if s.Playable {
			for _, l := range s.SlotLevels {
				highest = max(highest, l)
			}
		}
	}
	return highest
}

type TinderboxFireReceipt struct {
	TargetID string `json:"target_id"`
	Target   string `json:"target"`
	Fuel     string `json:"fuel"`
	Seconds  int    `json:"seconds"`
	Ignited  bool   `json:"ignited"`
}

// FlameReceipt is one Sacred Flame cast from a scroll. It holds no saving
// throw modifier or Hit Points of the creature.
type FlameReceipt struct {
	TargetID    string `json:"target_id"`
	Target      string `json:"target"`
	CasterLevel int    `json:"caster_level"`
	Saved       bool   `json:"saved"`
	Dice        []int  `json:"dice,omitempty"`
	Damage      int    `json:"damage"`
	Outcome     string `json:"outcome"`
}

// ItemReceipt is one confirmed item action.
type ItemReceipt struct {
	TinderboxFire  *TinderboxFireReceipt `json:"tinderbox_fire,omitempty"`
	HeldSummons    *HeldSummonsReceipt   `json:"held_summons,omitempty"`
	OilSquare      *OilSquareReceipt     `json:"oil_square,omitempty"`
	Lamp           *LampReceipt          `json:"lamp,omitempty"`
	GreaterPotion  *GreaterPotionReceipt `json:"greater_potion,omitempty"`
	Goodberry      *GoodberryReceipt     `json:"goodberry,omitempty"`
	Utilize        *CheckReceipt         `json:"utilize,omitempty"`
	Task           string                `json:"task,omitempty"`
	Unpacked       *EquipmentPack        `json:"unpacked,omitempty"`
	RulesVersion   string                `json:"rules_version"`
	Kind           string                `json:"kind"`
	ItemID         string                `json:"item_id"`
	Item           string                `json:"item"`
	RationStack    *UnpackedRationStack  `json:"ration_stack,omitempty"`
	WaterskinStack *UnpackedRationStack  `json:"waterskin_stack,omitempty"`
	// Action is the action the use took: utilize, magic, bonus or short-rest.
	Action     string `json:"action"`
	FastHands  bool   `json:"fast_hands,omitempty"`
	TimeBefore int    `json:"time_before"`
	TimeAfter  int    `json:"time_after"`
	// AttunedBefore and AttunedAfter count the actor's attuned items.
	AttunedBefore int                  `json:"attuned_before"`
	AttunedAfter  int                  `json:"attuned_after"`
	Whistle       *SignalWhistleResult `json:"whistle,omitempty"`
	Wand          *WandCast            `json:"wand,omitempty"`
	Scroll        *ScrollReceipt       `json:"scroll,omitempty"`
	// MagicSensed says whether a Detect Magic from the item senses magic.
	MagicSensed *bool         `json:"magic_sensed,omitempty"`
	Aid         *AidGrant     `json:"aid,omitempty"`
	Light       *LightReceipt `json:"light,omitempty"`
	Jump        *RangerEffect `json:"jump,omitempty"`
	// Flame is what a Sacred Flame scroll did to its creature.
	Flame *FlameReceipt `json:"flame,omitempty"`
	// Recharges are the wand charges dawn gave back while the hour passed.
	Recharges []ItemRecharge `json:"recharges,omitempty"`
	Reason    string         `json:"reason"`
	SourceIDs []string       `json:"source_ids"`
}

// ItemRecharge is one wand's recharge at one dawn.
type ItemRecharge struct {
	ItemID string `json:"item_id"`
	WandRecharge
}

// ItemLabel is the item's name.
func ItemLabel(id string) string {
	switch id {
	case SignalWhistleID:
		return "Signal Whistle"
	case WandOfMagicDetectionID:
		return "Wand of Magic Detection"
	case RingOfJumpingID:
		return "Ring of Jumping"
	case SpellScrollID:
		return "Spell Scroll"
	}
	if label := itemLabel(id); label != "" {
		return label
	}
	return "Item"
}
