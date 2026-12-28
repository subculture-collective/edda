package srd521

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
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
	ItemSpentKey     = "srd521_spent"
	ItemRechargedKey = "srd521_recharged"
	ItemCursedKey    = "srd521_cursed"
	ItemScrollKey    = "srd521_scroll"
	// ItemDawnsKey is the campaign second up to which an item has had its dawns.
	ItemDawnsKey = "srd521_dawns_at"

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
	// Name is what players call the item.
	Name   string
	Cursed bool
	// ReadyAt is the campaign second from which Wings of Flying can be used again,
	// or 0.
	ReadyAt int
	// Left are the seconds Boots of Speed still have, or nil for all of them.
	Left   *int
	Scroll *ScrollFacts
	// Size is which size a Carpet of Flying has, or 0. Strained says that a Ring of X-ray
	// Vision was used since its wearer's last Long Rest.
	Size     int
	Strained bool
	// Sides are the planes that a Cubic Gate's sides are keyed to, or nil.
	Sides []string
	// Scribe is what a scribed scroll saved of its scribe. A found scroll has
	// none.
	Scribe *ScribeValues
}

// DecodeItemRecord reads the item's facts from its properties. owned says the
// row belongs to the actor in the actor's campaign; equipped is the row's
// equipped flag, which is how a ring or cloak is worn and a wand held. An
// item with charges and none saved is full. It reports
// false for properties it cannot read.
func DecodeItemRecord(instance string, properties []byte, owned, equipped bool) (ItemRecord, bool) {
	var p struct {
		ID        string   `json:"srd521_id"`
		Attuned   bool     `json:"srd521_attuned"`
		Charges   *int     `json:"srd521_charges"`
		Recharged []string `json:"srd521_recharged"`
		Spent     []string `json:"srd521_spent"`
		Cursed    bool     `json:"srd521_cursed"`
		ReadyAt   int      `json:"srd521_ready_at"`
		Left      *int     `json:"srd521_seconds_left"`
		Scroll    *struct {
			Spell string `json:"spell"`
			Level *int   `json:"level"`
		} `json:"srd521_scroll"`
		Scribe json.RawMessage `json:"srd521_scroll_scribe"`
		Stored json.RawMessage `json:"srd521_stored"`
		Parts  map[string]int  `json:"srd521_parts"`
		Size   int             `json:"srd521_size"`
		Strain bool            `json:"srd521_used_since_rest"`
		Rules  string          `json:"srd521_control"`
		Waits  *PendingSpell   `json:"srd521_pending"`
	}
	if json.Unmarshal(properties, &p) != nil {
		return ItemRecord{}, false
	}
	// A magic item is known by its own family, also when its record names the
	// armor or weapon it is made from.
	magic, isMagic := ReadMagicItem(properties)
	r := ItemRecord{ItemFacts: ItemFacts{Instance: instance, ID: p.ID, Owned: owned, Attuned: p.Attuned, Charges: p.Charges, Recharged: p.Recharged, Spent: p.Spent}, Name: ItemLabel(p.ID), Cursed: p.Cursed, ReadyAt: p.ReadyAt, Left: p.Left, Size: p.Size, Strained: p.Strain}
	if isMagic && magic.Playable() {
		r.ID, r.Name, r.Sides = magic.castID(), magic.Name, magic.Sides
		if magic.Family == IounStoneID {
			r.Type = magic.Variant
		}
	}
	var held bool
	if r.Stored, held = decodeStored(r.ID, p.Stored); !held {
		return ItemRecord{}, false
	}
	if r.Parts, held = partsOf(r.ID, p.Parts); !held {
		return ItemRecord{}, false
	}
	if p.Attuned {
		r.Control = p.Rules
	}
	if r.Pending = p.Waits; r.pending() == nil {
		r.Pending = nil
	}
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
	// assign the position the item's own rules require.
	if equipped && owned && isMagic {
		_, r.Held = magic.handItem()
		_, r.Worn = magic.worn()
	}
	if full := MaxCharges(r.ID); full > 0 && r.Charges == nil {
		var fields map[string]json.RawMessage
		if json.Unmarshal(properties, &fields) != nil || fields[ItemChargesKey] != nil {
			return ItemRecord{}, false
		}
		r.Charges = &full
	}
	return r, true
}

// Attunable says Edda knows the attunement protocol for the item.
func Attunable(id string) bool { return attunableItems()[id] }

// UnattuneReason names why a Short Rest can't end the attunement now, or "".
func UnattuneReason(item ItemRecord) string {
	switch {
	case !item.Owned || item.Instance == "":
		return "That is not your item."
	case !item.Attuned:
		return "You are not attuned to that item."
	case !AttunementEnds(AttunementEvent{Kind: AttunementShortRest, Cursed: item.Cursed}):
		return "A cursed item's attunement can't be ended by a Short Rest."
	case item.Control == OrbCharms:
		return "The " + item.Name + " has you Charmed, and you can't end your Attunement to it."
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
	on := false
	switch class {
	case "bard":
		_, on = BardListSpell(spell)
	case "cleric":
		_, on = ClericListSpell(spell)
	case "druid":
		_, on = DruidListSpell(spell)
	case "paladin":
		_, on = PaladinListSpell(spell)
	case "ranger":
		_, on = RangerListSpell(spell)
	case "sorcerer":
		_, on = SorcererListSpell(spell)
	case "warlock":
		_, on = WarlockListSpell(spell)
	case "wizard":
		_, on = WizardListSpell(spell)
	}
	return on
}

// NormalCastMax is the highest spell level the sheet can normally cast: the
// highest slot it has, spent or not, or of its playable spells, or 0.
func NormalCastMax(sheet *CharacterSheet) int {
	highest := 0
	if sheet == nil || sheet.Spellcasting == nil {
		return 0
	}
	for _, r := range sheet.Resources {
		if level, err := strconv.Atoi(strings.TrimPrefix(strings.TrimPrefix(r.ID, "pact-slot-"), "spell-slot-")); err == nil && r.Maximum > 0 {
			highest = max(highest, level)
		}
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

// ItemReceipt is one confirmed item action.
type ItemReceipt struct {
	TinderboxFire  *TinderboxFireReceipt `json:"tinderbox_fire,omitempty"`
	HeldSummons    *HeldSummonsReceipt   `json:"held_summons,omitempty"`
	OilSquare      *OilSquareReceipt     `json:"oil_square,omitempty"`
	Lamp           *LampReceipt          `json:"lamp,omitempty"`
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
	// Action is the action the use took: utilize, magic, bonus or short-rest, or
	// study for a session with a magic book.
	Action     string `json:"action"`
	FastHands  bool   `json:"fast_hands,omitempty"`
	TimeBefore int    `json:"time_before"`
	TimeAfter  int    `json:"time_after"`
	// AttunedBefore and AttunedAfter count the actor's attuned items.
	AttunedBefore int                  `json:"attuned_before"`
	AttunedAfter  int                  `json:"attuned_after"`
	Whistle       *SignalWhistleResult `json:"whistle,omitempty"`
	// Effect is the lasting effect of a worn item that the use started or ended.
	Effect *PotionEffect `json:"effect,omitempty"`
	Jump   *RangerEffect `json:"jump,omitempty"`
	// Study is one session with a manual or tome that raises an ability score.
	Study *StudyReceipt `json:"study,omitempty"`
	// Lit says whether a Flame Tongue burns now.
	Lit *bool `json:"lit,omitempty"`
	// Healed is what a Periapt of Health gave back, and SlotRegained the level of
	// the spell slot a Pearl of Power did.
	Healed       *PeriaptHealing `json:"healed,omitempty"`
	SlotRegained int             `json:"slot_regained,omitempty"`
	Reason       string          `json:"reason"`
	SourceIDs    []string        `json:"source_ids"`
}

// ItemRecharge is one item's recharge at one dawn.
type ItemRecharge struct {
	ItemID string `json:"item_id"`
	// Spells are the spells it can cast again.
	Spells []string `json:"spells,omitempty"`
	WandRecharge
}

// ItemLabel is the item's name.
func ItemLabel(id string) string {
	switch id {
	case SignalWhistleID:
		return "Signal Whistle"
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
