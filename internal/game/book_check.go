package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

type BookRuling struct {
	Actor uuid.UUID `json:"actor_id"`
	Item  uuid.UUID `json:"item_id"`
	srd521.BookStudy
}
type BookConsultation struct {
	BookRuling
	ID   uuid.UUID    `json:"id"`
	Roll srd521.Check `json:"-"`
}

func OrdinaryBook(properties []byte, kind, rarity string, equipped bool, quantity int) bool {
	if equipped || quantity != 1 {
		return false
	}
	switch ownedTool(properties, kind, rarity) {
	case "book", "book-occult-lore", srd521.EquipmentIdentityForSlug("book"):
		return true
	}
	return false
}

func pendingBook(stats []byte) *BookConsultation {
	var data struct {
		Study *BookConsultation `json:"srd521_book_check"`
	}
	if json.Unmarshal(stats, &data) != nil || data.Study == nil || data.Study.ID == uuid.Nil {
		return nil
	}
	return data.Study
}

func BookHint(ctx context.Context, db statedb.DBTX, c statedb.Campaign, pc statedb.PlayerCharacter, item statedb.Item) bool {
	if db == nil || item.CampaignID != c.ID || item.PlayerCharacterID != pc.ID || !OrdinaryBook(item.Properties, item.ItemType, item.Rarity, item.Equipped, int(item.Quantity)) {
		return false
	}
	b := pendingBook(pc.Stats)
	if b == nil || b.Item != dbutil.FromPgtype(item.ID) {
		return false
	}
	a, err := PrepareStoredAction(ctx, db, campaignToDomain(c), playerCharacterToDomain(pc), ActionIntent{ActorID: dbutil.FromPgtype(pc.ID), Kind: srd521.ItemUse, EntryID: b.Item.String() + ":consult"}, false)
	return err == nil && a != nil && a.Preview != nil && a.Preview.Available
}

func prepareBook(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, a *StoredAction, sheet *srd521.CharacterSheet, lock bool) (*StoredAction, error) {
	p := a.Preview
	p.Reason = "Consultation needs a matching GM ruling and a carried nonfiction Book outside combat."
	b := pendingBook(pc.Stats)
	if b == nil || b.Actor != pc.ID || b.Item != a.Item.ItemID || p.Intent.EntryID != b.Item.String()+":consult" {
		return a, nil
	}
	roll, ok := b.BookStudy.Roll()
	if !ok {
		return a, nil
	}
	e, err := ReadEncounter(ctx, db, c.ID)
	if err != nil {
		return nil, err
	}
	if e != nil && e.Status == "active" {
		return a, nil
	}
	carriers, err := ReadTransports(ctx, db, c.ID, lock)
	if err != nil {
		return nil, err
	}
	if carrierOf(carriers, b.Item) != nil {
		return a, nil
	}
	gear, err := readGear(ctx, db, c.ID, pc.ID, lock)
	if err != nil {
		return nil, err
	}
	packed, err := packedOwner(gear, b.Item)
	if err != nil {
		return nil, err
	}
	if packed != uuid.Nil {
		p.Reason = "Take the Book out of its Backpack before consulting it."
		return a, nil
	}
	conditions, err := srd521.DecodeConditions(pc.Stats)
	if err != nil {
		return nil, err
	}
	if srd521.SelfCourage(sheet, &conditions) {
		conditions = srd521.SuppressFrightened(conditions)
	}
	roll.Conditions, roll.Roller = &conditions, pc.ID.String()
	if fail, _, _, err := srd521.ConditionCheck(srd521.Combatant{ID: roll.Roller, Conditions: conditions}, roll.Senses, nil); err != nil || fail != "" {
		return a, nil
	}
	if roll.Guidance, err = GuidanceCastID(ctx, db, c.ID, pc.ID, roll.Skill, a.Clock); err != nil {
		return nil, err
	}
	if roll.Enhanced, err = EnhanceAbilityCastID(ctx, db, c.ID, pc.ID, roll.Ability, a.Clock); err != nil {
		return nil, err
	}
	modifier, sources, err := srd521.CheckModifier(sheet, roll)
	if err != nil || sheet.UntrainedArmorBlocks(roll.Ability) != "" {
		return a, nil
	}
	b.Roll = roll
	a.Item.Book = b
	p.ExpectedRevision = fmt.Sprintf("book-v1:%x", sha256.Sum256([]byte(p.ExpectedRevision+"|"+b.ID.String()+"|"+roll.Guidance+"|"+roll.Enhanced)))
	p.Available, p.Reason, p.Targets, p.Costs, p.CostStatus = true, "", nil, nil, "none"
	p.Modifier, p.SourceIDs = &modifier, sources
	p.Options = []string{fmt.Sprintf("Consult the Book on %s for this Intelligence (%s) check. Total modifier %+d includes +5 from the book. DC %d.", b.Topic, b.Skill, modifier.Value, b.DC)}
	return a, nil
}
