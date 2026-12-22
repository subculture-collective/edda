package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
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
	TinderboxFire   *TinderboxFirePlan
	HeldSummons     *HeldSummonsPlan
	OilSquare       *OilSquarePlan
	Lamp            *LampPlan
	Goodberry       *GoodberryPlan
	GreaterPotion   *GreaterPotionPlan
	PurchasedSignal bool
	Book            *BookConsultation
	Writing         *WritingPlan
	Tool            *srd521.ToolRoll
	Pack            *srd521.EquipmentPack
	MissileLevel    int
	ItemID          uuid.UUID
	Record          srd521.ItemRecord
	Properties      []byte
	Quantity        int
	// Attuned are the actor's attunements to its other items.
	Attuned []srd521.Attunement
	// Bonus says the use takes the Bonus Action; FastHands that the Thief's
	// Fast Hands makes it one.
	Bonus, FastHands bool
	// Encounter says the use is open in an active encounter.
	Encounter bool
	// Scroll is a Spell Scroll's reading.
	Scroll     *srd521.ScrollRequest
	LightColor string
	// Aid is the reader's own stored Aid, for an Aid scroll.
	Aid *srd521.AidEffect
}

// scrollSpells are the Spell Scroll spells whose effect an item action plays.
var scrollSpells = map[string]int{srd521.DetectMagicID: 1, srd521.AidSpell: srd521.AidScrollLevel, srd521.LightSpell: 0, srd521.SacredFlameSpell: 0}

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
	if raw, found := strings.CutSuffix(intent.EntryID, DrinkGreaterPotionSuffix); found {
		return prepareGreaterPotion(ctx, database, campaign, pc, intent, result, raw, lock)
	}
	rawBerry, giveBerry := strings.CutSuffix(intent.EntryID, ":give")
	rawBerry, eatBerry := strings.CutSuffix(rawBerry, ":eat")
	if giveBerry || eatBerry {
		return prepareGoodberry(ctx, database, campaign, pc, intent, result, rawBerry, giveBerry, lock)
	}
	rawEntry, consult := strings.CutSuffix(intent.EntryID, ":consult")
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
		if level == 0 || intent != (ActionIntent{Kind: srd521.ItemUse, ActorID: pc.ID, EntryID: intent.EntryID}) || strings.Contains(itemEntry, ":") {
			return result, nil
		}
	}
	itemEntry, lightColor, lightChoice := strings.Cut(itemEntry, ":light-")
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
	rows, err := database.Query(ctx, `SELECT id,properties,equipped,quantity,updated_at,item_type,rarity FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND quantity>0 ORDER BY id`+locking, dbutil.ToPgtype(campaign.ID), dbutil.ToPgtype(pc.ID))
	if err != nil {
		return nil, err
	}
	var seen []any
	plan := &ItemPlan{ItemID: itemID, FastHands: fastHands, LightColor: lightColor}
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
	for rows.Next() {
		var id uuid.UUID
		var properties []byte
		var equipped bool
		var quantity int
		var updated time.Time
		var kind, rarity string
		if err := rows.Scan(&id, &properties, &equipped, &quantity, &updated, &kind, &rarity); err != nil {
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
			plan.Attuned = append(plan.Attuned, srd521.Attunement{Instance: record.Instance, Item: record.ID})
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
	lightScroll := item.ID == srd521.SpellScrollID && item.Scroll != nil && item.Scroll.Spell == srd521.LightSpell
	if lightChoice && (!lightScroll || intent != (ActionIntent{ActorID: pc.ID, Kind: srd521.ItemUse, EntryID: itemID.String() + ":light-" + lightColor})) {
		return result, nil
	}
	if lightScroll && intent.Kind == srd521.ItemUse {
		if !srd521.HasUseMagicDevice(sheet) {
			preview.Reason = "Reading Light requires the Thief's Use Magic Device feature."
			return result, nil
		}
		if !slices.Contains(srd521.LightColors, lightColor) {
			preview.Reason = "Choose a Light color: " + strings.Join(srd521.LightColors, ", ") + "."
			return result, nil
		}
		result.Light = readLightEffect(pc.Stats)
		objects, err := readLightObjects(ctx, database, campaign.ID, pc.ID, lock)
		if err != nil {
			return nil, err
		}
		result.LightObjects = slices.DeleteFunc(objects, func(o LightObject) bool { return o.ID == itemID })
		seen = append(seen, intent.EntryID, result.LightObjects, result.Light)
	}
	magic := item.ID == srd521.WandOfMagicDetectionID || (item.Scroll != nil && item.Scroll.Spell == srd521.DetectMagicID)
	revision := "no-detect-magic"
	if magic && intent.Kind == srd521.ItemUse {
		if result.Magic, revision, err = readDetectMagicSubjects(ctx, database, campaign, pc, lock); err != nil {
			return nil, err
		}
	}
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
	encoded, err := json.Marshal([]any{preview.ExpectedRevision, itemID, fastHands, seen, result.Clock, revision})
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
			preview.Reason = "Take the tools out of their Backpack before using them."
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
		return prepareMissileWand(ctx, database, campaign, pc, result, level, lock)
	}
	if intent.Kind == srd521.ItemUse && !fastHands && item.ID == srd521.SpellScrollID && item.Scroll != nil && item.Scroll.Spell == srd521.SacredFlameSpell {
		return prepareFlameScroll(ctx, database, campaign, pc, sheet, result, lock)
	}
	preview.Targets = []ActionTarget{{ID: pc.ID, Label: pc.Name + " (self)"}}
	preview.CostStatus = "fixture-only"
	reason := ""
	switch intent.Kind {
	case srd521.ItemAttune:
		reason = srd521.AttuneReason(sheet, plan.Attuned, srd521.AttuneRequest{ItemFacts: item.ItemFacts, FocusedShortRest: true})
		if item.Attuned {
			reason = "You are already attuned to that item."
		}
		preview.Options = []string{fmt.Sprintf("Attune: spend a Short Rest (one hour) focusing on the item. You can be attuned to at most %d items; you are attuned to %d others. The hour recovers nothing else; spend Hit Dice with a Short Rest.", srd521.AttunementLimit(sheet), len(plan.Attuned))}
		preview.Costs = []ActionCost{{ResourceID: "short-rest", Amount: 1}}
		preview.SourceIDs = []string{"srd-5.2.1:content/magic-items/attunement", "srd-5.2.1:content/rules-glossary/short-rest"}
	case srd521.ItemUnattune:
		reason = srd521.UnattuneReason(item)
		preview.Options = []string{"End attunement: spend a Short Rest (one hour) focusing on the item. The hour recovers nothing else."}
		preview.Costs = []ActionCost{{ResourceID: "short-rest", Amount: 1}}
		preview.SourceIDs = []string{"srd-5.2.1:content/magic-items/attunement", "srd-5.2.1:content/rules-glossary/short-rest"}
	case srd521.ItemUse:
		reason = prepareItemUse(pc, sheet, plan, result)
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
		if item.ID == srd521.RingOfJumpingID {
			return "The ring already takes a Bonus Action."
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
			p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/rogue/thief/fast-hands")
		}
	}
	switch item.ID {
	case srd521.SignalWhistleID:
		distance := srd521.SignalWhistleFeet
		if reason := srd521.SignalWhistleReason(item.ItemFacts, srd521.ActionUtilize, &distance); reason != "" {
			return reason
		}
		plan.Encounter = true
		p.Options = []string{fmt.Sprintf("Blow the Signal Whistle: a high-pitched sound audible out to %d feet. The whistle is not used up.", srd521.SignalWhistleFeet)}
		p.SourceIDs = []string{"srd-5.2.1:content/items/signal-whistle", "srd-5.2.1:content/rules-glossary/utilize"}
		cost(srd521.ActionUtilize)
	case srd521.WandOfMagicDetectionID:
		if reason := srd521.WandReason(item.ItemFacts, srd521.ActionMagic); reason != "" {
			return reason
		}
		p.Options = []string{fmt.Sprintf("Wand of Magic Detection: expend 1 of its %d charges to cast Detect Magic (no slot, no components): sense magic within 30 feet for up to 10 minutes. It regains 1d3 charges each dawn.", *item.Charges)}
		if srd521.HasUseMagicDevice(sheet) {
			p.Options = append(p.Options, "Use Magic Device: roll 1d6; on a 6 the charge is not expended.")
		}
		p.Options = append(p.Options, itemDetectMagicNote)
		p.Costs = []ActionCost{{ResourceID: "item-charge:" + plan.ItemID.String(), Amount: srd521.WandChargeCost}}
		p.SourceIDs = []string{"srd-5.2.1:content/items/wand-of-magic-detection", "srd-5.2.1:content/spells/detect-magic"}
		cost(srd521.ActionMagic)
	case srd521.RingOfJumpingID:
		if reason := srd521.RingOfJumpingReason(item.ItemFacts, true, pc.ID.String(), pc.ID.String()); reason != "" {
			return reason
		}
		plan.Bonus, plan.Encounter = true, true
		p.Options = []string{"Ring of Jumping: cast Jump on yourself, no slot or components. For 1 minute you can jump up to 30 feet once on each of your turns by spending 10 feet of movement."}
		p.SourceIDs = []string{"srd-5.2.1:content/items/ring-of-jumping", "srd-5.2.1:content/spells/jump"}
		cost("bonus")
	case srd521.SpellScrollID:
		return prepareScroll(pc, sheet, plan, result)
	case srd521.CloakOfProtectionID, srd521.RingOfProtectionID, srd521.GauntletsOfOgrePowerID:
		return "This item has no action: it works while you wear it and are attuned to it."
	default:
		return "Edda does not activate that item."
	}
	return ""
}

// itemDetectMagicNote says what an item's Detect Magic keeps.
const itemDetectMagicNote = "The confirmation reports whether magic is sensed now. Edda does not hold an item's Detect Magic as your concentration, so it ends no concentration of yours and offers no follow-up study."

// prepareScroll previews reading a Spell Scroll of a spell whose effect the
// item action plays.
func prepareScroll(pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, plan *ItemPlan, result *StoredAction) string {
	p, item := result.Preview, plan.Record
	if item.Scroll == nil {
		return "The scroll's spell and level are not known."
	}
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
		return "Item actions are unavailable for this character build."
	}
	level, played := scrollSpells[item.Scroll.Spell]
	req := srd521.ScrollRequest{ItemFacts: item.ItemFacts, Spell: item.Scroll.Spell, Level: item.Scroll.Level, EffectQualified: played && level == item.Scroll.Level, OnClassList: srd521.SpellOnClassList(envelope.Build.Class, item.Scroll.Spell), NormalMax: srd521.NormalCastMax(sheet), Scribe: item.Scribe}
	if sheet.Spellcasting != nil {
		req.Ability = sheet.Spellcasting.Ability
	}
	values := fmt.Sprintf("save DC %d, attack bonus %+d", req.SaveDC(), req.AttackBonus())
	if req.Scribe != nil {
		values += fmt.Sprintf(", saved from its level %d scribe", req.Scribe.Level)
	}
	p.SourceIDs = []string{"srd-5.2.1:content/items/spell-scroll", "srd-5.2.1:content/spells/" + req.Spell}
	if req.Scribe != nil {
		p.SourceIDs = append(p.SourceIDs, srd521.ScrollScribingSourceID)
	}
	if reason := srd521.ScrollReason(sheet, req); reason != "" {
		p.Options = []string{fmt.Sprintf("Spell Scroll of %s (level %d): %s.", req.SpellName(), req.Level, values)}
		return reason
	}
	plan.Scroll = &req
	p.Costs = []ActionCost{{ResourceID: "item:" + plan.ItemID.String(), Amount: 1}, {ResourceID: "action", Amount: 1}}
	note := fmt.Sprintf("Read the Spell Scroll of %s (level %d): no slot or Material component; %s. The scroll is used up when the spell is cast.", req.SpellName(), req.Level, values)
	switch {
	case srd521.HasUseMagicDevice(sheet) && srd521.ThiefScrollCheckDC(req.Level) > 0:
		note += fmt.Sprintf(" Use Magic Device: Intelligence (Arcana) check, DC %d; on a failure the scroll disintegrates.", srd521.ThiefScrollCheckDC(req.Level))
	case srd521.HasUseMagicDevice(sheet):
		note += " Use Magic Device: you read it with Intelligence."
	case req.Level > req.NormalMax:
		note += fmt.Sprintf(" It is above the level you can cast: %s check, DC %d; on a failure the spell vanishes from the scroll.", srd521.AbilityLabel(req.Ability), 10+req.Level)
	}
	p.Options = []string{note}
	switch req.Spell {
	case srd521.DetectMagicID:
		p.Options = append(p.Options, "Detect Magic: sense magic within 30 feet for up to 10 minutes. "+itemDetectMagicNote)
	case srd521.AidSpell:
		stored, err := srd521.DecodeAid(pc.Stats)
		if err != nil {
			return "Your stored Aid can't be read."
		}
		plan.Aid = stored
		p.Options = append(p.Options, "Aid: your Hit Point maximum and current Hit Points rise by 5 for 8 hours. Fixture restriction: yourself only.")
	case srd521.LightSpell:
		if len(result.LightObjects) == 0 {
			return "Light needs one eligible carried or unattended object within touch."
		}
		p.Targets = lightTargets(result.LightObjects)
		p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/rogue/thief/use-magic-device")
		p.Options = append(p.Options, fmt.Sprintf("Touch one object to cast %s Light for one hour with no slot or components. Bright light extends 20 feet and dim light 20 feet further.", plan.LightColor))
		if result.Light.Active(result.Clock) {
			p.Options = append(p.Options, "This ends your previous Light.")
		}
	}
	return ""
}

// SpendKind is what the action spends in an encounter: an item use that takes
// the Bonus Action spends that, and every other action spends its own kind.
func (s *StoredAction) SpendKind(intent ActionIntent) string {
	if s.Item != nil && s.Item.Bonus {
		return srd521.ItemUseBonus
	}
	// A Utilize may be paid for with Haste's extra action.
	if s.Item != nil && intent.Kind == srd521.ItemUse && (s.Item.Lamp != nil || s.Item.OilSquare != nil || srd521.ItemActivation(s.Item.Record.ID) == srd521.ActionUtilize) {
		return combat.EncounterUtilize
	}
	if s.Hands != nil {
		return s.Hands.spendKind()
	}
	return SpendKind(intent)
}

// ApplyAttunedItems adds what the actor's worn, attuned items give: a Cloak
// and a Ring of Protection +1 to Armor Class and saving throws each, and
// Gauntlets of Ogre Power Strength 19. An item that is not equipped or not
// attuned gives nothing, and the base stats are never written.
func ApplyAttunedItems(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, sheet *srd521.CharacterSheet) error {
	rows, err := database.Query(ctx, `SELECT id,properties FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND quantity>0 AND equipped AND properties->'`+srd521.ItemAttunedKey+`'='true'::jsonb ORDER BY id`, campaign, actor)
	if err != nil {
		return err
	}
	defer rows.Close()
	var items []srd521.ItemFacts
	for rows.Next() {
		var id uuid.UUID
		var properties []byte
		if err := rows.Scan(&id, &properties); err != nil {
			return err
		}
		if record, ok := srd521.DecodeItemRecord(id.String(), properties, true, true); ok {
			items = append(items, record.ItemFacts)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(items) > 0 && sheet != nil {
		*sheet = *srd521.WithGauntlets(srd521.WithProtectionItems(sheet, items), items)
	}
	return nil
}
