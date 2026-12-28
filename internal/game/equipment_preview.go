package game

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// equipmentActivationKey keeps the legacy fixture identities strict and
// recognizes the purchased shapes of armor and Shields. A bought Shield needs
// separate verification of its settled receipt before use.
func equipmentActivationKey(raw []byte) string {
	var props map[string]json.RawMessage
	if json.Unmarshal(raw, &props) != nil {
		return ""
	}
	if len(props) == 1 {
		var key string
		if json.Unmarshal(props["srd521_id"], &key) == nil {
			return key
		}
		return ""
	}
	var identity string
	if len(props) != 2 || json.Unmarshal(props["srd521_item"], &identity) != nil {
		return ""
	}
	key, _, _ := strings.Cut(strings.TrimPrefix(identity, "srd-5.2.1:content/items/"), "/")
	if identity != srd521.EquipmentIdentityForSlug(key) || !srd521.IsWearable(key) {
		return ""
	}
	var purchase struct {
		Kind    string    `json:"kind"`
		Receipt uuid.UUID `json:"receipt"`
		PriceCP int       `json:"price_cp"`
	}
	if json.Unmarshal(props["srd521_acquisition"], &purchase) != nil || purchase.Kind != "purchase" || purchase.Receipt == uuid.Nil || purchase.PriceCP <= 0 {
		return ""
	}
	return key
}

func prepareEquipment(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, lock bool) (*StoredAction, error) {
	p, err := PrepareCharacterAction(ctx, campaign, pc, ActionIntent{ActorID: intent.ActorID, Kind: srd521.AbilityCheck, Ability: "strength"})
	if err != nil {
		return nil, err
	}
	p.Intent = intent
	r := &StoredAction{Preview: p}
	if !p.Available {
		return r, nil
	}
	p.Available = false
	p.Modifier = nil
	p.Reason = "Only armor, a Shield, a weapon, a Spellcasting Focus, your spellbook or a magic item Edda plays can be worn or held."
	id, err := uuid.Parse(intent.EntryID)
	if err != nil {
		return r, nil
	}
	if hands, err := prepareHands(ctx, database, campaign, pc, intent, p, id, lock); err != nil || hands != nil {
		return hands, err
	}
	if worn, err := prepareWorn(ctx, database, campaign, pc, intent, p, id, lock); err != nil || worn != nil {
		return worn, err
	}
	if intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 {
		return r, nil
	}
	locking := ""
	if lock {
		locking = " FOR UPDATE"
	}
	// Fingerprint and lock the selected item plus ALL equipped items: a second
	// suit, another held item or changed ownership must invalidate the preview.
	rows, err := database.Query(ctx, `SELECT id,item_type,rarity,properties,equipped,quantity,updated_at FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND (id=$3 OR equipped) ORDER BY id`+locking, campaign.ID, pc.ID, id)
	if err != nil {
		return nil, err
	}
	type item struct {
		ID           uuid.UUID
		Type, Rarity string
		Properties   []byte
		Equipped     bool
		Quantity     int
		Updated      time.Time
	}
	items := []item{}
	for rows.Next() {
		var i item
		if err = rows.Scan(&i.ID, &i.Type, &i.Rarity, &i.Properties, &i.Equipped, &i.Quantity, &i.Updated); err != nil {
			rows.Close()
			return nil, err
		}
		items = append(items, i)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return nil, err
	}
	var selected *item
	worn, suits, shields := "none", 0, 0
	for n := range items {
		i := &items[n]
		key, _, ok := wearable(i.Rarity, i.Properties)
		if i.ID == id {
			selected = i
			if i.Type != "armor" || i.Quantity != 1 || !ok {
				return r, nil
			}
		}
		if !i.Equipped || i.Type != "armor" {
			continue
		}
		if i.Quantity != 1 || !ok {
			return r, nil
		}
		if key == "shield" {
			shields++
		} else {
			suits++
			worn = key
		}
	}
	if selected == nil || suits > 1 || shields > 1 {
		return r, nil
	}
	held, err := ReadHeldObjects(ctx, database, campaign.ID, pc.ID, lock)
	if err != nil {
		return nil, err
	}
	var e struct {
		Build srd521.Build `json:"srd521"`
	}
	if err = json.Unmarshal(pc.Stats, &e); err != nil {
		return nil, err
	}
	if build := cmp.Or(e.Build.Armor, "none"); build != worn || e.Build.Shield != (shields == 1) {
		p.Reason = "The inventory and the character record disagree about what is worn, so equipment can’t change here."
		return r, nil
	}
	key, name, _ := wearable(selected.Rarity, selected.Properties)
	magic := selected.Rarity != "common"
	if key == "shield" && !magic && readItemIdentity(selected.Properties).Bought {
		verified, err := verifyPurchasedShield(ctx, database, campaign.ID, pc.ID, id, selected.Properties)
		if err != nil {
			return nil, err
		}
		if !verified {
			p.ExpectedRevision = ""
			p.Reason = "The bought Shield has no matching paid purchase receipt."
			return r, nil
		}
	}
	if intent.Kind == srd521.EquipmentEquip {
		gear, err := readGear(ctx, database, campaign.ID, pc.ID, lock)
		if err != nil {
			return nil, err
		}
		packed, err := packedOwner(gear, id)
		if err != nil {
			return nil, err
		}
		if packed != uuid.Nil {
			p.Reason = "Take the item out of its container before equipping it."
			return r, nil
		}
	}
	if intent.Kind == srd521.EquipmentEquip && key == "shield" {
		if e.Build.Shield {
			p.Reason = "You already carry a Shield; you can use only one."
			return r, nil
		}
		grapples, err := grapplingHands(ctx, database, campaign.ID, pc.ID)
		if err != nil {
			return nil, err
		}
		if reason := handsReason(held, len(grapples)); reason != "" {
			p.Reason = reason
			return r, nil
		}
	}
	if intent.Kind == srd521.EquipmentEquip && key != "shield" && worn != "none" {
		p.Reason = "Take off the armor you are wearing first; one suit is worn at a time."
		return r, nil
	}
	// The older caster fixtures state their components as always at hand, so
	// they must keep a hand free. A class record's hands are read at each cast.
	if hands := len(held.Drop); e.Build.Casting != nil && e.Build.Features == nil && (hands > 1 || (intent.Kind == srd521.EquipmentEquip && key == "shield" && hands >= 1)) {
		p.Reason = "This character needs a free hand for spell components."
		return r, nil
	}
	now, err := ReadSpellClock(ctx, database, campaign.ID)
	if err != nil {
		return nil, err
	}
	before, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		return r, nil
	}
	receipt, err := srd521.ChangeEquipment(&e.Build, intent.Kind, key, selected.Equipped, now)
	if err != nil {
		p.Reason = err.Error()
		return r, nil
	}
	var stats map[string]json.RawMessage
	if err = json.Unmarshal(pc.Stats, &stats); err != nil {
		return nil, err
	}
	if stats["srd521"], err = json.Marshal(e.Build); err != nil {
		return nil, err
	}
	changed, err := json.Marshal(stats)
	if err != nil {
		return nil, err
	}
	what := key
	if magic {
		item, _ := srd521.ReadMagicItem(selected.Properties)
		receipt.Name, what = item.Name, item.Name
		receipt.SourceIDs = append(receipt.SourceIDs, item.Listing.Identity)
		if changed, err = srd521.WithWorn(changed, id.String(), selected.Properties, receipt.EquippedAfter); err != nil {
			return nil, err
		}
	}
	after, err := srd521.Project(changed, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		return r, nil
	}
	receipt.ItemID = id.String()
	receipt.ACBefore = before.Defenses["armor-class"].Value
	receipt.ACAfter = after.Defenses["armor-class"].Value
	receipt.SpeedBefore, receipt.SpeedAfter = before.WalkingSpeed(), after.WalkingSpeed()
	encoded, err := json.Marshal([]any{p.ExpectedRevision, items, held, now, intent})
	if err != nil {
		return nil, err
	}
	p.ExpectedRevision = fmt.Sprintf("equipment-v1:%x", sha256.Sum256(encoded))
	r.Equipment = receipt
	r.Build = &e.Build
	p.Available = true
	p.Reason = ""
	p.CostStatus = "fixture-only"
	p.Costs = []ActionCost{{ResourceID: "campaign-seconds", Amount: receipt.TimeAfter - now}}
	p.Options = []string{fmt.Sprintf("%s %s; AC %d to %d; %d seconds of uninterrupted downtime. Shield: one Utilize action, accounted as six seconds outside combat.", intent.Kind, what, receipt.ACBefore, receipt.ACAfter, receipt.TimeAfter-now)}
	carriers, err := ReadTransports(ctx, database, campaign.ID, lock)
	if err != nil {
		return nil, err
	}
	if carrierOf(carriers, id) != nil {
		p.Available = false
		p.Reason = "Retrieve " + name + " from cargo first."
		return r, nil
	}
	if key == "leather-armor" && !magic && e.Build.Class == "warlock" {
		p.Options = []string{fmt.Sprintf("%s Leather Armor (11 + Dexterity modifier), AC %d to %d in 60 seconds. Light armor training from Warlock. No Strength requirement or Stealth penalty.", intent.Kind, receipt.ACBefore, receipt.ACAfter)}
	}
	if magic {
		item, _ := srd521.ReadMagicItem(selected.Properties)
		p.Options = append(p.Options, item.Name+": "+item.Gives()+".")
	}
	for _, penalty := range after.ArmorPenalties {
		if !slices.Contains(before.ArmorPenalties, penalty) {
			p.Options = append(p.Options, penalty)
		}
	}
	if receipt.SpeedBefore != 0 && receipt.SpeedAfter != 0 {
		p.Options = append(p.Options, fmt.Sprintf("Speed %d to %d feet.", receipt.SpeedBefore, receipt.SpeedAfter))
	}
	p.SourceIDs = receipt.SourceIDs
	return r, nil
}

// wearableName names a suit or the Shield in a sentence: "Leather Armor",
// "the Shield".
func wearableName(key string) string {
	switch key {
	case "":
		return ""
	case "shield":
		return "the Shield"
	}
	words := strings.Split(key, "-")
	for i, word := range words {
		words[i] = strings.ToUpper(word[:1]) + word[1:]
	}
	return strings.Join(words, " ")
}

// ArmorHint reports that the owner can put on or take off this armor or
// Shield or worn magic item, or hold or put away this weapon, wand, focus or
// spellbook, now.
func ArmorHint(ctx context.Context, db statedb.DBTX, c statedb.Campaign, pc statedb.PlayerCharacter, item statedb.Item) bool {
	if db == nil || item.PlayerCharacterID != pc.ID || item.CampaignID != c.ID {
		return false
	}
	_, use := srd521.ReadHandItem(item.Properties)
	if !use && item.ItemType == "armor" {
		_, _, use = wearable(item.Rarity, item.Properties)
	} else if !use {
		magic, ok := srd521.ReadMagicItem(item.Properties)
		use = ok && magic.WornGear()
	}
	if !use {
		return false
	}
	kind := srd521.EquipmentEquip
	if item.Equipped {
		kind = srd521.EquipmentRemove
	}
	a, err := PrepareStoredAction(ctx, db, campaignToDomain(c), playerCharacterToDomain(pc), ActionIntent{ActorID: uuid.UUID(pc.ID.Bytes), Kind: kind, EntryID: uuid.UUID(item.ID.Bytes).String()}, false)
	return err == nil && a != nil && a.Preview != nil && a.Preview.Available
}
