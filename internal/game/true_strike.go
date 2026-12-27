package game

import (
	"context"
	"encoding/json"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// readTrueStrikeScroll reads the scroll True Strike is cast from, if the intent
// names one, and binds it to the sheet. It says why the scroll can't be read,
// or "".
func readTrueStrikeScroll(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, result *StoredAction, sheet *srd521.CharacterSheet, itemID uuid.UUID, lock bool) (string, error) {
	if itemID == uuid.Nil {
		return "", nil
	}
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
		return "", err
	}
	spell, _ := srd521.CohortSpellByID(srd521.TrueStrikeSpell)
	srd521.BindClassCasting(&envelope.Build, sheet, spell.ID)
	item, reason, err := readItemCast(ctx, database, campaign, pc, &envelope.Build, sheet, spell, itemID, 0, lock)
	if err != nil || reason != "" {
		return reason, err
	}
	srd521.BindItemCasting(&envelope.Build, sheet, spell.ID, item.Casting)
	result.Scroll = item
	return "", nil
}

// TrueStrikeLevel is the level True Strike's Radiant dice are read at: the
// caster's own, or a scribed scroll's.
func (s *StoredAction) TrueStrikeLevel(own int) int {
	if s.Scroll == nil {
		return own
	}
	return s.Scroll.Scroll.CantripLevel(own)
}

// trueStrikeReason says why the character can't cast True Strike with this
// weapon, or "". A scroll it reads stands for having the cantrip. now is the
// campaign's clock, at which a pact bond may be over.
func trueStrikeReason(stats []byte, sheet *srd521.CharacterSheet, level int, w srd521.Weapon, properties []byte, scroll *ItemCast, now int) string {
	var source struct {
		Build srd521.Build `json:"srd521"`
	}
	if json.Unmarshal(stats, &source) != nil ||
		level < 1 || level > 20 || scroll == nil && !srd521.CohortEntitledAt(&source.Build, srd521.CasterClassLevel(sheet), srd521.TrueStrikeSpell) {
		return "You don't have the True Strike cantrip."
	}
	if !source.Build.Casting.Somatic {
		return "True Strike requires Somatic gestures, not Verbal components."
	}
	pact := srd521.ReadPactMark(properties)
	if !srd521.TrueStrikeTraining(sheet, w, pact.Bonded && !srd521.DecodePactAway(properties).Lapsed(now)) {
		return "True Strike requires proficiency with that weapon."
	}
	var item struct {
		ValueCP *int `json:"value_cp"`
	}
	_ = json.Unmarshal(properties, &item)
	price, err := srd521.EquipmentListingFor(srd521.EquipmentIdentityForSlug(w.ID))
	// A conjured pact weapon vanishes with its bond, so it is worth nothing.
	if err != nil || price.PriceCP < 1 || pact.Bonded && !pact.Magic || item.ValueCP != nil && *item.ValueCP < 1 {
		return "True Strike requires that weapon to be worth at least 1 CP."
	}
	return ""
}
