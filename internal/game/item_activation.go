package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// ItemPlan is the server-only part of an item action: the item row, the
// actor's other attunements and what the use costs.
type ItemPlan struct {
	TinderboxFire *TinderboxFirePlan
	HeldSummons   *HeldSummonsPlan
	OilSquare     *OilSquarePlan
	Lamp          *LampPlan
	Goodberry     *GoodberryPlan
	// Vials is how many vials of an oil the character needs, or 0 for anything else.
	Vials           int
	PurchasedSignal bool
	Book            *BookConsultation
	Writing         *WritingPlan
	Tool            *srd521.ToolRoll
	Pack            *srd521.EquipmentPack
	// Potion is the potion or oil the use drinks or applies.
	Potion *srd521.Potion
	// Study is the session with a manual or tome the use spends.
	Study        *srd521.StudyReceipt
	MissileLevel int
	ItemID       uuid.UUID
	Record       srd521.ItemRecord
	Properties   []byte
	Quantity     int
	// Attuned are the actor's attunements to its other items.
	Attuned []srd521.Attunement
	// Bonus says the use takes the Bonus Action; FastHands that the Thief's
	// Fast Hands makes it one.
	Bonus, FastHands bool
	// Free says the use takes no action, and Laden that something that flies has a heavy
	// load on it.
	Free, Laden bool
	// Encounter says the use is open in an active encounter.
	Encounter bool
}

// NamesTarget reports a use whose confirmation names one of the offered targets:
// the character who gets a Goodberry, or the weapon an oil coats.
func (p *ItemPlan) NamesTarget() bool {
	return p != nil && (p.Goodberry != nil && p.Goodberry.Give || p.Potion != nil && p.Potion.ID == srd521.OilOfSharpnessID)
}

// prepareItemActivation previews using, attuning to or ending attunement to
// one owned item. It reads and fingerprints every item of the actor, rolls
// nothing and writes nothing.
func prepareItemActivation(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, lock bool) (*StoredAction, error) {
	preview, err := PrepareCharacterAction(ctx, campaign, pc, ActionIntent{ActorID: intent.ActorID, Kind: srd521.AbilityCheck, Ability: "wisdom"})
	if err != nil {
		return nil, err
	}
	preview.Intent = intent
	result := &StoredAction{Preview: preview}
	if !preview.Available {
		return result, nil
	}
	preview.Available, preview.Modifier = false, nil
	preview.Reason = "Choose one of your items."
	if gem, found := strings.CutSuffix(intent.EntryID, InstantSummonsCrushSuffix); found {
		return prepareHeldSummons(ctx, database, campaign, pc, intent, result, gem, lock)
	}
	if strings.HasSuffix(intent.EntryID, TinderboxFireSuffix) {
		return prepareTinderboxFire(ctx, database, campaign, pc, intent, result, lock)
	}
	if strings.HasSuffix(intent.EntryID, srd521.OilSquarePour) || strings.HasSuffix(intent.EntryID, srd521.OilSquareIgnite) {
		return prepareOilSquare(ctx, database, campaign, pc, intent, result, lock)
	}
	rawBerry, giveBerry := strings.CutSuffix(intent.EntryID, ":give")
	rawBerry, eatBerry := strings.CutSuffix(rawBerry, ":eat")
	if giveBerry || eatBerry {
		return prepareGoodberry(ctx, database, campaign, pc, intent, result, rawBerry, giveBerry, lock)
	}
	rawEntry, laden := strings.CutSuffix(intent.EntryID, srd521.LadenEntry)
	rawEntry, consult := strings.CutSuffix(rawEntry, ":consult")
	if consult && (strings.Contains(rawEntry, ":") || intent != (ActionIntent{ActorID: pc.ID, Kind: srd521.ItemUse, EntryID: intent.EntryID})) {
		return result, nil
	}
	rawEntry, count, writing := strings.Cut(rawEntry, ":write-")
	if writing && ((count != "1" && count != "10") || strings.Contains(rawEntry, ":") || intent != (ActionIntent{ActorID: pc.ID, Kind: srd521.ItemUse, EntryID: intent.EntryID})) {
		return result, nil
	}
	rawEntry, unpack := strings.CutSuffix(rawEntry, ":unpack")
	rawEntry, index, utilize := strings.Cut(rawEntry, ":utilize-")
	n, parseErr := strconv.Atoi(index)
	if utilize && (unpack || parseErr != nil || n < 1 || strconv.Itoa(n) != index) {
		return result, nil
	}
	if (unpack || utilize) && (intent != (ActionIntent{ActorID: pc.ID, Kind: srd521.ItemUse, EntryID: intent.EntryID}) || strings.Contains(rawEntry, ":")) {
		return result, nil
	}
	itemEntry, charges, missiles := strings.Cut(rawEntry, ":missiles-")
	level := 0
	if missiles {
		level = map[string]int{"1": 1, "2": 2, "3": 3}[charges]
		if level == 0 || intent != (ActionIntent{Kind: srd521.ItemUse, ActorID: pc.ID, EntryID: intent.EntryID}) || strings.Contains(strings.TrimSuffix(itemEntry, ":"+srd521.FastHandsEntry), ":") {
			return result, nil
		}
	}
	entry, fastHands, ok := srd521.ParseItemEntry(itemEntry)
	if !ok || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 || (fastHands && intent.Kind != srd521.ItemUse) {
		return result, nil
	}
	itemID, err := uuid.Parse(entry)
	if err != nil {
		return result, nil
	}
	var toolID string
	locking := ""
	if lock {
		locking = " FOR UPDATE"
	}
	rows, err := database.Query(ctx, `SELECT id,properties,equipped,quantity,updated_at,item_type,rarity,name FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND quantity>0 ORDER BY id`+locking, dbutil.ToPgtype(campaign.ID), dbutil.ToPgtype(pc.ID))
	if err != nil {
		return nil, err
	}
	var seen []any
	plan := &ItemPlan{ItemID: itemID, FastHands: fastHands, Laden: laden}
	var supplies []writingItem
	if writing {
		if rawEntry != itemID.String() {
			rows.Close()
			return result, nil
		}
		pages, _ := strconv.Atoi(count)
		plan.Writing = &WritingPlan{Pages: pages}
	}
	found := false
	var weapons []potionWeapon
	for rows.Next() {
		var id uuid.UUID
		var properties []byte
		var equipped bool
		var quantity int
		var updated time.Time
		var kind, rarity, name string
		if err := rows.Scan(&id, &properties, &equipped, &quantity, &updated, &kind, &rarity, &name); err != nil {
			rows.Close()
			return nil, err
		}
		seen = append(seen, id, string(properties), equipped, quantity, updated)
		record, ok := srd521.DecodeItemRecord(id.String(), properties, true, equipped)
		if !ok {
			continue
		}
		if writing {
			identity, used := writingSupply(properties, kind, rarity, equipped)
			if identity != "" {
				supplies = append(supplies, writingItem{id, identity, quantity, used})
			}
		}
		if weapon, ok := coatable(id, name, quantity, properties); ok {
			weapons = append(weapons, weapon)
		}
		if id == itemID {
			if intent == (ActionIntent{Kind: srd521.ItemUse, ActorID: pc.ID, EntryID: itemID.String()}) &&
				quantity == 1 && !equipped && kind == "misc" && rarity == "common" {
				plan.PurchasedSignal = purchasedSignalShape(properties)
			}
			if consult && !OrdinaryBook(properties, kind, rarity, equipped, quantity) {
				continue
			}
			found, plan.Record, plan.Properties, plan.Quantity = true, record, properties, quantity
			if utilize {
				toolID = ownedTool(properties, kind, rarity)
			}
			if unpack {
				plan.Pack = OwnedPack(properties, kind, rarity, quantity, equipped)
			}
		} else if record.Attuned {
			plan.Attuned = append(plan.Attuned, srd521.Attunement{Instance: record.Instance, Item: record.CopyOf()})
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if !found {
		preview.Reason = "That is not one of your items."
		return result, nil
	}
	if result.Clock, err = ReadSpellClock(ctx, database, campaign.ID); err != nil {
		return nil, err
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		preview.Reason = "Item actions are unavailable for this character build."
		return result, nil
	}
	item := plan.Record
	if writing {
		e, err := ReadEncounter(ctx, database, campaign.ID)
		if err != nil {
			return nil, err
		}
		if e != nil && e.Status == "active" {
			preview.Reason = "Write outside an encounter."
			return result, nil
		}
		carriers, err := ReadTransports(ctx, database, campaign.ID, lock)
		if err != nil {
			return nil, err
		}
		lit := ""
		if light := readLightEffect(pc.Stats); light.Active(result.Clock) {
			lit = light.ItemID
		}
		for _, supply := range supplies {
			plan.Writing.consider(supply, itemID, carriers, lit)
		}
		seen = append(seen, intent.EntryID, plan.Writing)
	}
	encoded, err := json.Marshal([]any{preview.ExpectedRevision, itemID, fastHands, seen, result.Clock})
	if err != nil {
		return nil, err
	}
	preview.ExpectedRevision = fmt.Sprintf("item-v1:%x", sha256.Sum256(encoded))
	result.Item = plan
	if plan.PurchasedSignal {
		return preparePurchasedSignal(ctx, database, campaign, pc, result, lock)
	}
	if consult {
		return prepareBook(ctx, database, campaign, pc, result, sheet, lock)
	}
	if writing {
		plan.Writing.preview(preview)
		return result, nil
	}
	if utilize {
		preview.Reason = "That tool task is unavailable."
		if itemID.String() != rawEntry {
			return result, nil
		}
		plan.Tool = srd521.PrepareToolRoll(toolID, n, pc.Stats, sheet)
		if plan.Tool == nil {
			return result, nil
		}
		transports, err := ReadTransports(ctx, database, campaign.ID, lock)
		if err != nil {
			return nil, err
		}
		if carrierOf(transports, itemID) != nil {
			return result, nil
		}
		gear, err := readGear(ctx, database, campaign.ID, pc.ID, lock)
		if err != nil {
			return nil, err
		}
		packed, err := packedOwner(gear, itemID)
		if err != nil {
			return nil, err
		}
		if packed != uuid.Nil {
			preview.Reason = "Take the tools out of their container before using them."
			return result, nil
		}
		previewTool(preview, plan.Tool, sheet)
		return result, nil
	}
	if unpack {
		preview.Reason = "That pack is unavailable."
		if plan.Pack == nil || intent.EntryID != itemID.String()+":unpack" {
			return result, nil
		}
		transports, err := ReadTransports(ctx, database, campaign.ID, lock)
		if err != nil {
			return nil, err
		}
		if carrierOf(transports, itemID) != nil {
			return result, nil
		}
		if light := readLightEffect(pc.Stats); light.Active(result.Clock) && light.ItemID == itemID.String() {
			return result, nil
		}
		preview.Available, preview.Reason = true, ""
		preview.Targets = nil
		preview.Options = []string{"Unpack one " + plan.Pack.Name + " into your inventory: " + plan.Pack.Summary() + "."}
		preview.SourceIDs = []string{plan.Pack.Identity}
		preview.Costs = []ActionCost{{ResourceID: "pack:" + itemID.String(), Amount: 1}}
		preview.CostStatus = "fixture-only"
		return result, nil
	}
	if missiles {
		if fastHands {
			if preview.Reason = srd521.FastHandsObjectReason(sheet, true, item.ID, srd521.ActionMagic); preview.Reason != "" {
				return result, nil
			}
			plan.Bonus = true
		}
		return prepareMissileWand(ctx, database, campaign, pc, result, level, lock)
	}
	preview.Targets = []ActionTarget{{ID: pc.ID, Label: pc.Name + " (self)"}}
	preview.CostStatus = "fixture-only"
	reason := ""
	attuned := func(on bool) []string {
		stats, err := srd521.WithAttuned(pc.Stats, itemID.String(), on)
		if err != nil {
			return nil
		}
		return maximumNote(pc, stats, result.Clock)
	}
	switch intent.Kind {
	case srd521.ItemAttune:
		reason = srd521.AttuneReason(sheet, plan.Attuned, srd521.AttuneRequest{ItemFacts: item.ItemFacts, FocusedShortRest: true})
		if item.Attuned {
			reason = "You are already attuned to that item."
		}
		preview.Options = []string{fmt.Sprintf("Attune: spend a Short Rest (one hour) focusing on the item. You can be attuned to at most %d items; you are attuned to %d others. The hour recovers nothing else; spend Hit Dice with a Short Rest.", srd521.AttunementLimit(sheet), len(plan.Attuned))}
		preview.Options = append(preview.Options, attuned(true)...)
		preview.Costs = []ActionCost{{ResourceID: "short-rest", Amount: 1}}
		preview.SourceIDs = []string{"srd-5.2.1:content/magic-items/attunement", "srd-5.2.1:content/rules-glossary/short-rest"}
	case srd521.ItemUnattune:
		reason = srd521.UnattuneReason(item)
		preview.Options = []string{"End attunement: spend a Short Rest (one hour) focusing on the item. The hour recovers nothing else."}
		preview.Options = append(preview.Options, attuned(false)...)
		preview.Costs = []ActionCost{{ResourceID: "short-rest", Amount: 1}}
		preview.SourceIDs = []string{"srd-5.2.1:content/magic-items/attunement", "srd-5.2.1:content/rules-glossary/short-rest"}
	case srd521.ItemUse:
		if potion, ok := srd521.ReadPotion(plan.Properties); ok && !fastHands {
			encounter, err := ReadEncounter(ctx, database, campaign.ID)
			if err != nil {
				return nil, err
			}
			size, err := resizedNow(ctx, database, campaign.ID, pc.ID, srd521.CharacterSize(pc.Stats), result.Clock)
			if err != nil {
				return nil, err
			}
			reason = preparePotion(sheet, potion, weapons, size, encounter, plan, preview)
			if potion.ID == srd521.PhilterOfLoveID && (encounter == nil || encounter.Status != "active") {
				// The storyteller says who is here to be seen.
				if err := gather(ctx, database, campaign, pc, companyFeet, true, result, lock); err != nil {
					return nil, err
				}
			}
			break
		}
		reason = prepareItemUse(pc, sheet, plan, result)
		if power, ok := srd521.WornPowerOf(item.ID); reason == "" && ok && power.Dark && srd521.LiveWornPower(pc.Stats, item.Instance, result.Clock) == nil {
			if reason, err = needsShadow(ctx, database, campaign.ID, pc, item.Name, result.Clock); err != nil {
				return nil, err
			}
		}
	default:
		return result, nil
	}
	if reason != "" {
		preview.Reason = reason
		return result, nil
	}
	preview.Available, preview.Reason = true, ""
	return result, nil
}

// prepareItemUse fills the preview of one item use and names why it is
// unavailable, or "".
func prepareItemUse(pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, plan *ItemPlan, result *StoredAction) string {
	p, item := result.Preview, plan.Record
	action := srd521.ItemActivation(item.ID)
	if plan.FastHands {
		potion, isPotion := srd521.ReadPotion(plan.Properties)
		power, _ := srd521.WornPowerOf(item.ID)
		ending := srd521.LiveWornPower(pc.Stats, item.Instance, result.Clock) != nil
		magic, _ := srd521.ReadMagicItem(plan.Properties)
		toggle, _, _ := srd521.LightToggle(item.ID, magic.Lit)
		if item.ID == srd521.RingOfJumpingID || toggle == "bonus" || isPotion && potion.Apply == 0 || ending && power.End == srd521.EndsWithBonus || !ending && power.Bonus {
			return "It already takes a Bonus Action."
		}
		if ending && power.End == srd521.EndsFreely {
			return "It takes no action."
		}
		if isPotion {
			return "Applying an oil takes the time its description gives."
		}
		if reason := srd521.FastHandsObjectReason(sheet, true, item.ID, action); reason != "" {
			return reason
		}
		plan.Bonus = true
	}
	cost := func(action string) {
		resource := action + "-action"
		if plan.Bonus {
			resource = "bonus-action"
		}
		p.Costs = append([]ActionCost{{ResourceID: resource, Amount: 1}}, p.Costs...)
		if plan.FastHands {
			p.Options = append(p.Options, "Fast Hands: Use an Object with your Bonus Action instead of an action.")
			p.SourceIDs = append(p.SourceIDs, srd521.FastHandsSource)
		}
	}
	if book, ok := srd521.ReadAbilityBook(plan.Properties); ok {
		return prepareStudy(pc, sheet, book, plan, result)
	}
	if power, ok := srd521.WornPowerOf(item.ID); ok {
		if reason := srd521.WornPowerReason(sheet, pc.Stats, item, result.Clock); reason != "" {
			return reason
		}
		plan.Encounter = true
		p.SourceIDs = []string{power.Source()}
		if plan.Laden && !power.Loads() {
			return "Choose one of your items."
		}
		if power.End == "" || srd521.LiveWornPower(pc.Stats, item.Instance, result.Clock) == nil {
			p.Options = append([]string{fmt.Sprintf("%s: %s.", item.Name, power.Does())}, power.LoadText(item.Size, plan.Laden)...)
			if power.Free {
				plan.Free, p.Costs = true, []ActionCost{}
				return ""
			}
			if power.Strains && item.Strained {
				p.Options = append(p.Options, fmt.Sprintf("You used it since your last Long Rest: make a DC %d Constitution saving throw or gain 1 Exhaustion level.", srd521.XRaySaveDC))
			}
			if item.Charges != nil {
				p.Costs = []ActionCost{{ResourceID: "item-charge:" + plan.ItemID.String(), Amount: 1}}
			}
			if item.Left != nil {
				p.Options = append(p.Options, "Left until a Long Rest: "+srd521.TimeLeft(*item.Left)+".")
			}
			if power.Bonus {
				plan.Bonus = true
				cost("bonus")
				return ""
			}
			cost(srd521.ActionMagic)
			return ""
		}
		if plan.Laden {
			return "You use it already: end that first."
		}
		p.Options = []string{fmt.Sprintf("%s: %s.", item.Name, power.Ends())}
		if power.Spell == srd521.FlySpell && HasFlyLanding(pc.Stats) {
			p.Options = append(p.Options, "You are in the air: unless something else holds you up, you fall.")
		}
		switch power.End {
		case srd521.EndsFreely:
			plan.Free, p.Costs = true, []ActionCost{}
		case srd521.EndsWithBonus:
			plan.Bonus = true
			cost("bonus")
		default:
			cost(power.End)
		}
		return ""
	}
	switch item.ID {
	case srd521.SignalWhistleID:
		distance := srd521.SignalWhistleFeet
		if reason := srd521.SignalWhistleReason(item.ItemFacts, srd521.ActionUtilize, &distance); reason != "" {
			return reason
		}
		plan.Encounter = true
		p.Options = []string{fmt.Sprintf("Blow the Signal Whistle: a high-pitched sound audible out to %d feet, which ends Hide. The whistle is not used up.", srd521.SignalWhistleFeet)}
		p.SourceIDs = []string{"srd-5.2.1:content/items/signal-whistle", "srd-5.2.1:content/rules-glossary/utilize"}
		cost(srd521.ActionUtilize)
	case srd521.RingOfJumpingID:
		if reason := srd521.RingOfJumpingReason(item.ItemFacts, true, pc.ID.String(), pc.ID.String()); reason != "" {
			return reason
		}
		plan.Bonus, plan.Encounter = true, true
		p.Options = []string{"Ring of Jumping: cast Jump on yourself, no slot or components. For 1 minute you can jump up to 30 feet once on each of your turns by spending 10 feet of movement."}
		p.SourceIDs = []string{"srd-5.2.1:content/items/ring-of-jumping", "srd-5.2.1:content/spells/jump"}
		cost("bonus")
	case srd521.FlameTongueID, srd521.GemOfBrightnessID:
		if reason := srd521.LightToggleReason(item.ItemFacts); reason != "" {
			return reason
		}
		magic, _ := srd521.ReadMagicItem(plan.Properties)
		takes, does, _ := srd521.LightToggle(item.ID, magic.Lit)
		plan.Bonus, plan.Encounter = plan.Bonus || takes == "bonus", true
		p.Options = []string{item.Name + ": " + does + "."}
		p.SourceIDs = []string{"srd-5.2.1:content/items/" + item.ID}
		cost(takes)
	case srd521.PeriaptOfHealthID, srd521.PearlOfPowerID:
		if reason := srd521.WornUseReason(sheet, pc.Stats, item, result.Clock); reason != "" {
			return reason
		}
		plan.Encounter = true
		does := "regain 2d4 + 2 Hit Points"
		if item.ID == srd521.PearlOfPowerID {
			does = fmt.Sprintf("regain an expended level %d spell slot, the highest it can give back", srd521.PearlSlot(sheet))
		}
		p.Options = []string{fmt.Sprintf("%s: %s. It can't be used again until the next dawn.", item.Name, does)}
		p.Costs = []ActionCost{{ResourceID: "item-charge:" + plan.ItemID.String(), Amount: 1}}
		p.SourceIDs = []string{"srd-5.2.1:content/items/" + item.ID}
		cost(srd521.ActionMagic)
	case srd521.SpellScrollID:
		return scrollUseReason(pc, sheet, item, p)
	default:
		return noItemAction(plan.Properties)
	}
	return ""
}

// noItemAction says why an item can't be used as an action.
func noItemAction(properties []byte) string {
	item, ok := srd521.ReadMagicItem(properties)
	switch {
	case !ok || !item.Playable():
		return "Edda does not activate that item."
	case item.NeedsAttunement() && !item.Armor() && !item.WornGear():
		return "This item has no action: it works while you hold it and are attuned to it."
	case item.NeedsAttunement():
		return "This item has no action: it works while you wear it and are attuned to it."
	case item.WornGear() || item.Armor():
		return "This item has no action: it works while you wear it."
	}
	return "This item has no action of its own: " + item.Gives() + "."
}

// scrollUseReason says how the scroll's spell is cast, or why this character
// can't. A scroll is no item action: its spell is cast from it
// (item_casting.go).
func scrollUseReason(pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, item srd521.ItemRecord, p *ActionPreview) string {
	if item.Scroll == nil {
		return "The scroll's spell and level are not known."
	}
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
		return "Item actions are unavailable for this character build."
	}
	req := scrollRequest(item, &envelope.Build, sheet, srd521.ItemCastGap(item.Scroll.Spell) == "")
	p.SourceIDs = []string{"srd-5.2.1:content/items/spell-scroll", "srd-5.2.1:content/spells/" + req.Spell}
	if req.Scribe != nil {
		p.SourceIDs = append(p.SourceIDs, srd521.ScrollScribingSourceID)
	}
	p.Options = []string{fmt.Sprintf("Spell Scroll of %s (level %d): %s.", req.SpellName(), req.Level, scrollValues(req))}
	if reason := srd521.ScrollReason(sheet, req); reason != "" {
		return reason
	}
	return "Choose " + req.SpellName() + " among your spells to cast it from this scroll."
}

// SpendKind is what the action spends in an encounter: an item use that takes
// the Bonus Action spends that, one that takes no action nothing, and every other
// action spends its own kind.
func (s *StoredAction) SpendKind(intent ActionIntent) string {
	if s.EndsPotionMist {
		return srd521.EndGaseousFormBonus
	}
	if s.Item != nil && s.Item.Bonus {
		return srd521.ItemUseBonus
	}
	if s.Item != nil && s.Item.Free {
		return srd521.ItemUseFree
	}
	// A Utilize may be paid for with Haste's extra action.
	if s.Item != nil && intent.Kind == srd521.ItemUse && (s.Item.Lamp != nil || s.Item.OilSquare != nil || srd521.ItemActivation(s.Item.Record.ID) == srd521.ActionUtilize) {
		return combat.EncounterUtilize
	}
	if s.Hands != nil {
		return s.Hands.spendKind()
	}
	if s.Worn != nil && s.Worn.Item.Family == srd521.IounStoneID {
		if s.Worn.On {
			return srd521.ItemUse
		}
		return combat.EncounterStonesDown
	}
	if s.Gear != nil {
		return s.Gear.spendKind()
	}
	if s.Backpack != nil && s.Backpack.Spends != "" {
		return s.Backpack.Spends
	}
	return SpendKind(intent)
}
