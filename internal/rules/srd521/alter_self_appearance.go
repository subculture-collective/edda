package srd521

import (
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
)

const (
	AlterSelfAppearanceRulingKey = "srd521_alter_self_appearance_ruling"
	AlterSelfAppearanceStateKey  = "srd521_alter_self_appearance"
)

// AlterSelfLookMax is how many characters describe a changed appearance.
const AlterSelfLookMax = 300

// AlterSelfAppearanceRuling is the GM-authorized cosmetic form. It cannot
// change the caster's size, basic body plan, or game statistics.
type AlterSelfAppearanceRuling struct {
	Description    string `json:"description"`
	SameSize       bool   `json:"same_size"`
	SameBasicShape bool   `json:"same_basic_shape"`
}

func (r AlterSelfAppearanceRuling) Valid() bool {
	return r.SameSize && r.SameBasicShape && utf8.RuneCountInString(strings.TrimSpace(r.Description)) > 0 && utf8.RuneCountInString(r.Description) <= AlterSelfLookMax
}

type AlterSelfAppearanceState struct {
	Cast        uuid.UUID `json:"cast_id"`
	Description string    `json:"description"`
}
