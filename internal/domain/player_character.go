package domain

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
)

type PlayerCharacter struct {
	ID                uuid.UUID
	CampaignID        uuid.UUID
	UserID            uuid.UUID
	Name              string
	Description       string
	Stats             json.RawMessage
	HP                int
	MaxHP             int
	Experience        int
	Level             int
	Status            string
	Abilities         json.RawMessage
	CurrentLocationID *uuid.UUID
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

// ErrCharacterNameRequired refuses a player character with a blank name.
var ErrCharacterNameRequired = errors.New("character name is required")

// MaxCharacterNameRunes is the longest name a player character can be given,
// not counting surrounding white space.
const MaxCharacterNameRunes = 64

// ErrCharacterNameTooLong refuses a name over MaxCharacterNameRunes.
var ErrCharacterNameTooLong = fmt.Errorf("character name must be %d characters or fewer", MaxCharacterNameRunes)

// CharacterNameBlank reports whether a name shows nothing: it is empty or holds
// only white space, controls, format characters such as U+200B, and other code
// points that are not drawn.
func CharacterNameBlank(name string) bool {
	return !strings.ContainsFunc(name, func(r rune) bool {
		return !unicode.IsSpace(r) && !unicode.IsControl(r) &&
			!unicode.In(r, unicode.Cf, unicode.Other_Default_Ignorable_Code_Point, unicode.Variation_Selector)
	})
}

// ValidateCharacterName is the rule for a name given to a player character: it
// must show something and fit within MaxCharacterNameRunes. Names saved before
// the limit stay valid, so use CharacterNameBlank to check a saved name.
func ValidateCharacterName(name string) error {
	if CharacterNameBlank(name) {
		return ErrCharacterNameRequired
	}
	if utf8.RuneCountInString(strings.TrimSpace(name)) > MaxCharacterNameRunes {
		return ErrCharacterNameTooLong
	}
	return nil
}

func (pc *PlayerCharacter) Validate() error {
	if err := ValidateCharacterName(pc.Name); err != nil {
		return err
	}
	if pc.CampaignID == uuid.Nil {
		return errors.New("player character campaign_id is required")
	}
	if pc.UserID == uuid.Nil {
		return errors.New("player character user_id is required")
	}
	if pc.Level < 1 {
		return errors.New("player character level must be at least 1")
	}
	return nil
}
