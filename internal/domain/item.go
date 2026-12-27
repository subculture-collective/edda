package domain

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
)

type ItemType string

const (
	ItemTypeWeapon     ItemType = "weapon"
	ItemTypeArmor      ItemType = "armor"
	ItemTypeConsumable ItemType = "consumable"
	ItemTypeQuest      ItemType = "quest"
	ItemTypeMisc       ItemType = "misc"
)

type Item struct {
	CanConsult     bool     `json:"-"`
	CanChangeArmor bool     `json:"-"`
	CanWrite       bool     `json:"-"`
	ToolTasks      []string `json:"-"`
	CanUnpack      bool     `json:"-"`
	ClothingTraits []string `json:"-"`
	// Casts are the spells its owner can cast from it.
	Casts []ItemCastOption `json:"-"`
	// SpellbookCopy says what copying its spell into the owner's spellbook
	// takes, or is empty.
	SpellbookCopy string `json:"-"`
	// BookWork says what a Wizard can do with this book.
	BookWork          []string `json:"-"`
	ID                uuid.UUID
	CampaignID        uuid.UUID
	PlayerCharacterID *uuid.UUID
	Name              string
	Description       string
	ItemType          ItemType
	Rarity            string
	Properties        json.RawMessage
	Equipped          bool
	Quantity          int
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

// ItemCastOption is one spell an item casts, with the options it can be cast
// with. Required says one of them must be named. Levels are the levels a charged
// item can cast it at now, when it has more than one.
type ItemCastOption struct {
	ID       string // The spell's.
	Label    string
	Level    int
	Levels   []int
	Options  []string
	Required bool
}

func (i *Item) Validate() error {
	if i.Name == "" {
		return errors.New("item name is required")
	}
	if i.CampaignID == uuid.Nil {
		return errors.New("item campaign_id is required")
	}
	if i.Quantity < 0 {
		return errors.New("item quantity cannot be negative")
	}
	switch i.ItemType {
	case ItemTypeWeapon, ItemTypeArmor, ItemTypeConsumable, ItemTypeQuest, ItemTypeMisc:
	default:
		return errors.New("invalid item type")
	}
	return nil
}
