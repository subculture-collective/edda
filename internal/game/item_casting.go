package game

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// ItemCast is the owned item a spell is cast from, as the preparation read it.
type ItemCast struct {
	ID         uuid.UUID
	Quantity   int
	Properties []byte
	UpdatedAt  time.Time
	Record     srd521.ItemRecord
	Scroll     *srd521.ScrollRequest
	Casting    *srd521.ItemCasting
}

// LaterDC is the save DC the item's lasting effects keep, or 0 without an item.
func (c *ItemCast) LaterDC() int {
	if c == nil {
		return 0
	}
	return c.Casting.LaterDC()
}

// casting is the item's casting, or nil without an item.
func (c *ItemCast) casting() *srd521.ItemCasting {
	if c == nil {
		return nil
	}
	return c.Casting
}

// costly reads the owned component a spell needs. An item's spell needs none.
func (p *CohortPlan) costly(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, id string, minGP int, lock bool) (*CohortMaterial, error) {
	if p.Item != nil {
		return &CohortMaterial{Waived: true}, nil
	}
	return readCostlyItem(ctx, database, campaign, actor, id, minGP, lock)
}

// readItemCast reads the owned item a spell is to be cast from and says why it
// can't be, or "".
func readItemCast(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, build *srd521.Build, sheet *srd521.CharacterSheet, spell srd521.CohortSpell, itemID uuid.UUID, lock bool) (*ItemCast, string, error) {
	c, err := readOwnItem(ctx, database, campaign.ID, pc.ID, itemID, lock)
	if err != nil {
		return nil, "", err
	}
	if c == nil {
		return nil, "That is not one of your items.", nil
	}
	if c.Record.ID != srd521.SpellScrollID {
		return nil, "Edda casts no spell from that item.", nil
	}
	if c.Record.Scroll == nil || c.Record.Scroll.Spell != spell.ID {
		return nil, "That scroll does not hold " + spell.Label + ".", nil
	}
	req := scrollRequest(c.Record, build, sheet, true)
	if req.Level < spell.Level || spell.Level == 0 && req.Level != 0 {
		return nil, "The scroll's spell and level are not known.", nil
	}
	reason := srd521.ScrollReason(sheet, req)
	if reason == "" {
		reason = srd521.ItemCastGap(spell.ID)
	}
	c.Scroll, c.Casting = &req, srd521.ScrollCasting(req)
	return c, reason, nil
}

// readOwnItem reads one item of the character, or nil when it has none with
// that ID. An item whose record Edda can't read has an empty Record.
func readOwnItem(ctx context.Context, database statedb.DBTX, campaign, actor, itemID uuid.UUID, lock bool) (*ItemCast, error) {
	locking := ""
	if lock {
		locking = " FOR UPDATE"
	}
	c := &ItemCast{ID: itemID}
	var equipped bool
	err := database.QueryRow(ctx, `SELECT properties,equipped,quantity,updated_at FROM items WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity>0`+locking, dbutil.ToPgtype(itemID), dbutil.ToPgtype(campaign), dbutil.ToPgtype(actor)).Scan(&c.Properties, &equipped, &c.Quantity, &c.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if record, ok := srd521.DecodeItemRecord(itemID.String(), c.Properties, true, equipped); ok {
		c.Record = record
	}
	return c, nil
}

// ItemSpells are the spells this character can cast from an owned item, as its
// spell list shows them. It is empty for an item Edda casts nothing from.
func ItemSpells(pc statedb.PlayerCharacter, item statedb.Item) []srd521.Spell {
	if item.PlayerCharacterID != pc.ID || item.Quantity < 1 {
		return nil
	}
	return itemSpells(playerCharacterToDomain(pc), dbutil.FromPgtype(item.ID), item.Properties)
}

// ReadItemSpells are the spells the character can cast from their item with
// this ID.
func ReadItemSpells(ctx context.Context, database statedb.DBTX, pc domain.PlayerCharacter, itemID uuid.UUID) ([]srd521.Spell, error) {
	var properties []byte
	err := database.QueryRow(ctx, `SELECT properties FROM items WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity>0`, dbutil.ToPgtype(itemID), dbutil.ToPgtype(pc.CampaignID), dbutil.ToPgtype(pc.ID)).Scan(&properties)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return itemSpells(pc, itemID, properties), nil
}

// CanCast reports a character with a way to cast the spell: their own, an item
// they carry and can read, or an item's live casting whose later uses remain. A
// GM rules on a spell's scene only for such a character.
func CanCast(ctx context.Context, database statedb.DBTX, pc domain.PlayerCharacter, spell string) (bool, error) {
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err != nil || !srd521.IsSpellCohortFixture(sheet) || json.Unmarshal(pc.Stats, &envelope) != nil {
		return false, nil
	}
	if srd521.CohortEntitledAt(&envelope.Build, srd521.CasterClassLevel(sheet), spell) || srd521.ItemCastLives(&envelope.Build, spell) {
		return true, nil
	}
	rows, err := database.Query(ctx, `SELECT id,properties FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND quantity>0 AND properties->>'srd521_id'=$3 ORDER BY id`, dbutil.ToPgtype(pc.CampaignID), dbutil.ToPgtype(pc.ID), srd521.SpellScrollID)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	held := false
	for rows.Next() {
		var id uuid.UUID
		var properties []byte
		if err := rows.Scan(&id, &properties); err != nil {
			return false, err
		}
		held = held || slices.ContainsFunc(itemSpells(pc, id, properties), func(s srd521.Spell) bool { return s.ID == spell })
	}
	return held, rows.Err()
}

func itemSpells(pc domain.PlayerCharacter, itemID uuid.UUID, properties []byte) []srd521.Spell {
	record, ok := srd521.DecodeItemRecord(itemID.String(), properties, true, false)
	if !ok || record.ID != srd521.SpellScrollID || record.Scroll == nil || !IsCohortBuild(pc.Stats) {
		return nil
	}
	spell, ok := srd521.ItemSpell(record.Scroll.Spell, record.Scroll.Level)
	if !ok {
		return nil
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		return nil
	}
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if json.Unmarshal(pc.Stats, &envelope) != nil || srd521.ScrollReason(sheet, scrollRequest(record, &envelope.Build, sheet, true)) != "" {
		return nil
	}
	if r := readLoreRuling(pc.Stats, pc.CurrentLocationID); spell.ID == srd521.LegendLoreSpell && r != nil {
		spell.Choices = r.Choices()
	}
	return []srd521.Spell{spell}
}

// scrollRequest is a reader's request to read an owned scroll.
func scrollRequest(item srd521.ItemRecord, build *srd521.Build, sheet *srd521.CharacterSheet, played bool) srd521.ScrollRequest {
	req := srd521.ScrollRequest{ItemFacts: item.ItemFacts, Spell: item.Scroll.Spell, Level: item.Scroll.Level, EffectQualified: played, OnClassList: srd521.SpellOnClassList(build.Class, item.Scroll.Spell), NormalMax: srd521.NormalCastMax(sheet), Scribe: item.Scribe}
	if sheet.Spellcasting != nil {
		req.Ability = sheet.Spellcasting.Ability
	}
	return req
}

// castCommand is the terminal's command for a casting with this option: from the
// item the intent names, or from the caster's own slot of the spell's level.
func castCommand(intent ActionIntent, spell srd521.CohortSpell, choice string) string {
	if intent.ItemID != uuid.Nil {
		return "/spell scroll:" + intent.ItemID.String() + ":" + choice
	}
	return fmt.Sprintf("/spell %s:%s slot=%d", spell.ID, choice, spell.Level)
}

// scrollNote says what reading a scroll costs and rolls.
func scrollNote(sheet *srd521.CharacterSheet, req srd521.ScrollRequest) string {
	note := fmt.Sprintf("Read the Spell Scroll of %s (level %d): no slot or Material component, even where the spell's text names one; %s. The scroll is used up when the spell is cast.", req.SpellName(), req.Level, scrollValues(req))
	switch {
	case srd521.HasUseMagicDevice(sheet) && srd521.ThiefScrollCheckDC(req.Level) > 0:
		note += fmt.Sprintf(" Use Magic Device: Intelligence (Arcana) check, DC %d; on a failure the scroll disintegrates.", srd521.ThiefScrollCheckDC(req.Level))
	case srd521.HasUseMagicDevice(sheet):
		note += " Use Magic Device: you read it with Intelligence."
	case req.Level > req.NormalMax:
		note += fmt.Sprintf(" It is above the level you can cast: %s check, DC %d; on a failure the spell vanishes from the scroll.", srd521.AbilityLabel(req.Ability), 10+req.Level)
	}
	return note
}

// scrollValues names a scroll's save DC and attack bonus.
func scrollValues(req srd521.ScrollRequest) string {
	values := fmt.Sprintf("save DC %d, attack bonus %+d", req.SaveDC(), req.AttackBonus())
	if req.Scribe != nil {
		values += fmt.Sprintf(", saved from its level %d scribe", req.Scribe.Level)
	}
	return values
}

// itemCastRoute says why this action can't come from an item, or "". Only a
// spell of the cohort path does.
func itemCastRoute(intent ActionIntent, stats []byte) string {
	switch {
	case intent.Kind != srd521.SpellCast:
		return "Only a spell is cast from an item."
	case srd521.IsClassBlessEntry(intent.EntryID):
		return "That casting spends your own spell slot. Choose the item's spell instead."
	case !IsCohortBuild(stats):
		return "Edda does not cast a spell from an item for this character yet."
	}
	return ""
}

// refusedItemCast is an action from an item that no path plays.
func refusedItemCast(ctx context.Context, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, reason string) (*StoredAction, error) {
	preview, err := PrepareCharacterAction(ctx, campaign, pc, ActionIntent{ActorID: intent.ActorID, Kind: srd521.AbilityCheck, Ability: "wisdom"})
	if err != nil {
		return nil, err
	}
	preview.Intent, preview.Available, preview.Modifier = intent, false, nil
	preview.Reason = reason
	return &StoredAction{Preview: preview}, nil
}
