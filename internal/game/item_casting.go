package game

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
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
	// Vials is how many vials of an oil its user needs, or 0 for anything else.
	Vials int
}

// LaterDC is the save DC the item's lasting effects keep, or 0 without an item.
func (c *ItemCast) LaterDC() int {
	if c == nil {
		return 0
	}
	return c.Casting.LaterDC()
}

// Charged reports an item that casts from its charges and stays.
func (c *ItemCast) Charged() bool { return c != nil && c.Scroll == nil && !c.Own() }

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

// fastHandsNote says what the Bonus Action of a Thief's Fast Hands does.
const fastHandsNote = "Fast Hands: it takes your Bonus Action instead of the Magic action."

// quickly uses the item with Fast Hands when the player asks for that, and says why it
// can't, or "".
func (c *ItemCast) quickly(intent ActionIntent, sheet *srd521.CharacterSheet, spell srd521.CohortSpell) string {
	if !intent.FastHands {
		return ""
	}
	return c.Casting.FastHands(sheet, spell)
}

// readItemCast reads the owned item a spell is to be cast from and says why it
// can't be, or "". level is the level a charged item is to cast it at, or 0 for
// its lowest.
func readItemCast(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, build *srd521.Build, sheet *srd521.CharacterSheet, spell srd521.CohortSpell, itemID uuid.UUID, level int, lock bool) (*ItemCast, string, error) {
	if itemID == WishSource || itemID == InterventionSource {
		return readWishCast(ctx, database, campaign.ID, pc, build, sheet, spell, itemID)
	}
	c, err := readOwnItem(ctx, database, campaign.ID, pc.ID, itemID, lock)
	if err != nil {
		return nil, "", err
	}
	if c == nil {
		return nil, "That is not one of your items.", nil
	}
	srd521.BindItemCaster(build, sheet)
	if reason, err := itemRests(ctx, database, campaign.ID, pc, c, spell.ID); err != nil || reason != "" {
		return nil, reason, err
	}
	if c.Record.ID != srd521.SpellScrollID {
		casting, reason := srd521.SpellItemCasting(c.Record.ItemFacts, spell, level)
		if reason == "" {
			casting.Fit(sheet)
		}
		if reason == "" && casting.Dose == srd521.CastingTenMinutes {
			now, err := ReadSpellClock(ctx, database, campaign.ID)
			if err != nil {
				return nil, "", err
			}
			size, err := resizedNow(ctx, database, campaign.ID, pc.ID, srd521.CharacterSize(pc.Stats), now)
			if err != nil {
				return nil, "", err
			}
			if c.Vials = srd521.OilVials(size); c.Vials > c.Quantity {
				reason = fmt.Sprintf("It takes %d vials to cover a %s creature, and you have %d.", c.Vials, size, c.Quantity)
			}
		}
		if reason == "" && casting.Dose == "" && c.Quantity != 1 {
			reason = "Edda can't tell which " + casting.Label + " of the stack you hold."
		}
		if reason == "" && casting.Dark {
			now, err := ReadSpellClock(ctx, database, campaign.ID)
			if err != nil {
				return nil, "", err
			}
			if reason, err = needsShadow(ctx, database, campaign.ID, pc, casting.Label, now); err != nil {
				return nil, "", err
			}
		}
		if reason == "" && casting.Wish {
			reason = wishReason(pc.Stats, spell)
		}
		if reason == "" && casting.Pulled {
			reason = srd521.PullReason(build, sheet, c.Record, spell)
		}
		if reason == "" && casting.Pending != nil {
			now, err := ReadSpellClock(ctx, database, campaign.ID)
			if err != nil {
				return nil, "", err
			}
			if now > casting.Pending.Until {
				reason = "The magic that came out of the " + casting.Label + " is lost."
			}
		}
		if reason != "" {
			return nil, reason, nil
		}
		c.Casting = casting
		return c, "", nil
	}
	if c.Record.Scroll == nil {
		return nil, "The scroll's spell and level are not known.", nil
	}
	req := scrollRequest(c.Record, build, sheet, true)
	if castsByWish(req.Spell, spell.ID) {
		c.Scroll, c.Casting = &req, srd521.WishCasting(nil, spell, 0)
		c.Casting.Scroll, c.Casting.SaveDC, c.Casting.Attack = true, req.SaveDC(), req.AttackBonus()
		return c, cmp.Or(srd521.ScrollReason(sheet, req), wishReason(pc.Stats, spell)), nil
	}
	if req.Spell != spell.ID {
		return nil, "That scroll does not hold " + spell.Label + ".", nil
	}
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

// needsShadow refuses an item that works only in Dim Light or Darkness where the light is
// ruled to be Bright.
func needsShadow(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, name string, now int) (string, error) {
	light, ruled, err := PlayerLight(ctx, database, campaign, pc.ID, pc.Stats, pc.CurrentLocationID, now)
	if err != nil || !ruled || srd521.InShadow(light) {
		return "", err
	}
	return "The " + name + " needs Dim Light or Darkness, and you are in Bright Light.", nil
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

// itemRests says why an item can't do this now, or "": what it did the last time isn't over,
// or it rests since then.
func itemRests(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, c *ItemCast, power string) (string, error) {
	item, well := c.Record, c.Record.ID == srd521.WellOfManyWorldsID
	if !srd521.IsItemPower(power) {
		return "", nil
	}
	now, err := ReadSpellClock(ctx, database, campaign)
	if err != nil {
		return "", err
	}
	if srd521.StrikeBinds(power) {
		left, err := srd521.DecodeLeftGear(pc.Stats)
		if err != nil {
			return "", err
		}
		for _, g := range left {
			switch {
			case g.ItemID != c.ID.String():
			case g.Holds != "":
				return "Your " + item.Name + " holds " + g.Holder + ". Release it first.", nil
			default:
				return "Your " + item.Name + " lies where a creature got out of it. Call it back first.", nil
			}
		}
	}
	atWork := StoryMagicOn(pc.Stats, pc.CurrentLocationID, now)
	if reason := srd521.StrikeUnmet(power, func(need string) bool {
		return slices.ContainsFunc(atWork, func(m StoryMagic) bool { return m.Spell == need })
	}); reason != "" {
		return reason, nil
	}
	for _, m := range atWork {
		switch {
		case well && m.Spell == power:
			return "Your " + item.Name + " lies open at " + m.Place + ". Fold it up there first.", nil
		case m.Spell == power && m.Told != nil && m.Told.Item == c.ID && !m.Contract().Once && !m.Contract().Many:
			return "Your " + item.Name + " is at work already: “" + m.What + "”.", nil
		}
	}
	switch {
	case item.ReadyAt <= now || !srd521.ItemRests(item.ID, power):
		return "", nil
	case well:
		return "Your " + item.Name + " can't open another portal for " + srd521.TimeLeft(item.ReadyAt-now) + ".", nil
	}
	return "Your " + item.Name + " can't do that again for " + srd521.TimeLeft(item.ReadyAt-now) + ".", nil
}

// FoldWell takes the cloth of a Well of Many Worlds back from where it lay open.
func FoldWell(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID) error {
	if _, err := database.Exec(ctx, `UPDATE items SET properties=properties-$3::text,updated_at=clock_timestamp() WHERE campaign_id=$1 AND player_character_id=$2 AND properties ? $3::text`, campaign, actor, srd521.ItemOpenKey); err != nil {
		return fmt.Errorf("fold up the well: %w", err)
	}
	return nil
}

// ItemSpells are the spells this character can cast from an owned item, as its
// spell list shows them. It is empty for an item Edda casts nothing from.
func ItemSpells(pc statedb.PlayerCharacter, item statedb.Item) []srd521.Spell {
	if item.PlayerCharacterID != pc.ID || item.Quantity < 1 {
		return nil
	}
	return itemSpells(playerCharacterToDomain(pc), dbutil.FromPgtype(item.ID), item.Properties, item.Equipped)
}

// ReadItemSpells are the spells the character can cast from their item with
// this ID.
func ReadItemSpells(ctx context.Context, database statedb.DBTX, pc domain.PlayerCharacter, itemID uuid.UUID) ([]srd521.Spell, error) {
	var properties []byte
	var equipped bool
	err := database.QueryRow(ctx, `SELECT properties,equipped FROM items WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity>0`, dbutil.ToPgtype(itemID), dbutil.ToPgtype(pc.CampaignID), dbutil.ToPgtype(pc.ID)).Scan(&properties, &equipped)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return itemSpells(pc, itemID, properties, equipped), nil
}

// CanCast reports a character with a way to cast the spell: their own, an item
// they carry and can read, or an item's live casting whose later uses remain. A
// GM rules on a spell's scene only for such a character.
func CanCast(ctx context.Context, database statedb.DBTX, pc domain.PlayerCharacter, spell string) (bool, error) {
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err != nil || json.Unmarshal(pc.Stats, &envelope) != nil {
		return false, nil
	}
	level := srd521.CasterClassLevel(sheet)
	if srd521.IsSpellCohortFixture(sheet) && (srd521.CohortEntitledAt(&envelope.Build, level, spell) || srd521.ItemCastLives(&envelope.Build, spell)) || (spell == srd521.WishSpell || castsByWish(srd521.WishSpell, spell)) && OwnWish(pc) != uuid.Nil {
		return true, nil
	}
	return ownsItemSpell(ctx, database, pc, spell, append(srd521.SpellItems(), srd521.SpellScrollID))
}

// ItemReacts reports a character that owns an item which casts the Reaction spell for them
// now: a Spell Scroll of it that they can read, or an item with the charges.
func ItemReacts(ctx context.Context, database statedb.DBTX, pc domain.PlayerCharacter, spell string) (bool, error) {
	return ownsItemSpell(ctx, database, pc, spell, append(srd521.SpellItems(), srd521.SpellScrollID))
}

// ownsItemSpell reports a character that can cast the spell now from an item
// with one of these ids.
func ownsItemSpell(ctx context.Context, database statedb.DBTX, pc domain.PlayerCharacter, spell string, ids []string) (bool, error) {
	rows, err := database.Query(ctx, `SELECT id,properties,equipped FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND quantity>0 AND (split_part(split_part(properties->>'srd521_item','/items/',2),'/',1)=ANY($3::text[]) OR properties->>'srd521_id'=ANY($3::text[])) ORDER BY id`, dbutil.ToPgtype(pc.CampaignID), dbutil.ToPgtype(pc.ID), ids)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	held := false
	for rows.Next() {
		var id uuid.UUID
		var properties []byte
		var equipped bool
		if err := rows.Scan(&id, &properties, &equipped); err != nil {
			return false, err
		}
		held = held || slices.ContainsFunc(itemSpells(pc, id, properties, equipped), func(s srd521.Spell) bool { return s.ID == spell || castsByWish(s.ID, spell) })
	}
	return held, rows.Err()
}

func itemSpells(pc domain.PlayerCharacter, itemID uuid.UUID, properties []byte, equipped bool) []srd521.Spell {
	record, ok := srd521.DecodeItemRecord(itemID.String(), properties, true, equipped)
	hat := ok && record.ID == srd521.HatOfManySpellsID
	if ok && srd521.IsSpellItem(record.ID) && castsFromItems(pc.Stats) && !hat {
		return srd521.SpellItemSpells(record.ItemFacts)
	}
	if !ok || !hat && (record.ID != srd521.SpellScrollID || record.Scroll == nil) || !castsFromItems(pc.Stats) {
		return nil
	}
	var spell srd521.Spell
	if !hat {
		if spell, ok = srd521.ItemSpell(record.Scroll.Spell, record.Scroll.Level); !ok {
			return nil
		}
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		return nil
	}
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if json.Unmarshal(pc.Stats, &envelope) != nil {
		return nil
	}
	if hat {
		return append(srd521.SpellItemSpells(record.ItemFacts), srd521.PullSpells(&envelope.Build, sheet, record)...)
	}
	if srd521.ScrollReason(sheet, scrollRequest(record, &envelope.Build, sheet, true)) != "" {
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
// item the intent names, by a Wish, or from the caster's own slot of the spell's level.
func castCommand(intent ActionIntent, item *ItemCast, spell srd521.CohortSpell, choice string) string {
	switch {
	case item.Own():
		return "/spell wish:" + spell.ID + ":" + choice
	case item.Charged():
		return "/spell item:" + intent.ItemID.String() + ":" + spell.ID + ":" + choice
	case spell.Wished:
		return "/spell scroll:" + intent.ItemID.String() + ":" + spell.ID + ":" + choice
	case intent.ItemID != uuid.Nil:
		return "/spell scroll:" + intent.ItemID.String() + ":" + choice
	}
	return fmt.Sprintf("/spell %s:%s slot=%d", spell.ID, choice, spell.Level)
}

func init() {
	cohortRules[srd521.WandOfParalysisID] = "A thin blue ray streaks toward a creature you can see within 60 feet. It makes a Constitution saving throw or is Paralyzed for 1 minute, and saves again at the end of each of its turns. It is the wand's own power: no spell is cast. Edda's limit: a creature in the active encounter."
	cohortEncounterSpells = append(cohortEncounterSpells, srd521.WandOfParalysisID)
	for id, rule := range srd521.ItemStrikes() {
		cohortRules[id] = rule
		cohortEncounterSpells = append(cohortEncounterSpells, id)
	}
}

// scrollNote says what reading a scroll costs and rolls.
func scrollNote(sheet *srd521.CharacterSheet, req srd521.ScrollRequest) string {
	if req.Spell == srd521.TrueStrikeSpell {
		note := "Read the Spell Scroll of True Strike: no spell slot, and the scroll is used up when you attack. It is still your own weapon attack, with your spellcasting ability and Proficiency Bonus and a weapon you are proficient with."
		if req.Scribe != nil {
			note += fmt.Sprintf(" Its extra Radiant dice are those of its level %d scribe.", req.Scribe.Level)
		}
		return note
	}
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

// itemNote says what casting from the item costs and rolls.
func (c *ItemCast) itemNote(sheet *srd521.CharacterSheet, spell srd521.CohortSpell) string {
	note := c.castNote(sheet, spell)
	if c.Casting.Quick {
		note += " " + fastHandsNote
	}
	return note
}

func (c *ItemCast) castNote(sheet *srd521.CharacterSheet, spell srd521.CohortSpell) string {
	duplicates := "Wish duplicates " + spell.Label
	if c.Casting.Level > 0 {
		duplicates += fmt.Sprintf(" at level %d", c.Casting.Level)
	}
	duplicates += ". It takes the Wish's own action and spoken words: the spell's casting time, components and other requirements don't matter. It causes no stress."
	const spends = " It spends Divine Intervention, which comes back after 2d4 Long Rests."
	switch {
	case c.Casting.Pulled:
		return c.Casting.CastNote(c.Record.ItemFacts, spell)
	case c.slotted():
		return duplicates + fmt.Sprintf(" It spends a level %d spell slot.", c.Casting.PaidSlot)
	case c.Own() && c.Casting.Wish:
		return duplicates + spends
	case c.Own():
		return "Cast Wish with Divine Intervention: no spell slot." + spends
	case c.Charged() && c.Casting.Wish:
		wish := *c.Casting
		wish.Level = srd521.WishLevel
		return wish.CastNote(c.Record.ItemFacts, srd521.CohortSpell{ID: srd521.WishSpell, Label: "Wish"}) + " " + duplicates
	case c.Casting.Wish:
		return scrollNote(sheet, *c.Scroll) + " " + duplicates
	case !c.Charged():
		return scrollNote(sheet, *c.Scroll)
	}
	return c.Casting.CastNote(c.Record.ItemFacts, spell)
}

// cost is what casting from the item takes: a scroll itself, or its charges.
func (c *ItemCast) cost(sheet *srd521.CharacterSheet) []ActionCost {
	switch {
	case c.slotted():
		return []ActionCost{{ResourceID: srd521.SlotResource(sheet, c.Casting.PaidSlot), Amount: 1}}
	case c.Own():
		return []ActionCost{{ResourceID: srd521.ResourceDivineIntervention, Amount: 1}}
	case !c.Charged():
		return []ActionCost{{ResourceID: "item:" + c.ID.String(), Amount: 1}}
	case c.Casting.Dose != "":
		return []ActionCost{{ResourceID: "item:" + c.ID.String(), Amount: max(1, c.Vials)}}
	case c.Casting.Charges > 0:
		return []ActionCost{{ResourceID: "item-charge:" + c.ID.String(), Amount: c.Casting.Charges}}
	}
	return nil
}

// scrollValues names a scroll's save DC and attack bonus.
func scrollValues(req srd521.ScrollRequest) string {
	values := fmt.Sprintf("save DC %d, attack bonus %+d", req.SaveDC(), req.AttackBonus())
	if req.Scribe != nil {
		values += fmt.Sprintf(", saved from its level %d scribe", req.Scribe.Level)
	}
	return values
}

// reactionSpells are the spells a player casts by answering what waits for the
// Reaction in an encounter.
var reactionSpells = map[string]string{
	combat.EncounterHellishRebuke: srd521.HellishRebukeSpell,
	combat.EncounterShield:        srd521.ShieldSpell,
	combat.EncounterCounterspell:  srd521.CounterspellSpell,
}

// readReactionSpell says why the intent can't cast its Reaction spell now, or
// "". It reads the scroll the intent names and binds it to the sheet, and
// checks the spell slot when it names none.
func readReactionSpell(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, result *StoredAction, sheet *srd521.CharacterSheet, intent ActionIntent, lock bool) (string, error) {
	spell, _ := srd521.CohortSpellByID(reactionSpells[intent.Kind])
	p := result.Preview
	if intent.ItemID == uuid.Nil {
		if intent.SlotLevel < 1 {
			return "Choose the spell slot for " + spell.Label + ".", nil
		}
		_, reason := reactionSpellSlot(pc.Stats, sheet, spell.ID, intent.EntryID, intent.SlotLevel)
		return reason, nil
	}
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
		return "", err
	}
	if intent.EntryID != "" {
		return "That casting is your own. Choose the item's spell instead.", nil
	}
	srd521.BindClassCasting(&envelope.Build, sheet, spell.ID)
	item, reason, err := readItemCast(ctx, database, campaign, pc, &envelope.Build, sheet, spell, intent.ItemID, 0, lock)
	if err != nil || reason != "" {
		return reason, err
	}
	if intent.SlotLevel != 0 && intent.SlotLevel != item.Casting.Level {
		return "The item casts " + spell.Label + " at its own level.", nil
	}
	srd521.BindItemCasting(&envelope.Build, sheet, spell.ID, item.Casting)
	if reason := srd521.CohortBuildComponents(&envelope.Build, spell); reason != "" {
		return reason, nil
	}
	encoded, err := json.Marshal([]any{p.ExpectedRevision, item})
	if err != nil {
		return "", err
	}
	p.ExpectedRevision = fmt.Sprintf("reaction-item-v1:%x", sha256.Sum256(encoded))
	p.Intent.SlotLevel = item.Casting.Level
	p.SourceIDs = append(p.SourceIDs, item.Casting.Source)
	result.Scroll = item
	return "", nil
}

// reactionCasting names what a Reaction spell is cast with and what it costs.
func (s *StoredAction) reactionCasting(sheet *srd521.CharacterSheet) (string, []ActionCost) {
	slot := s.Preview.Intent.SlotLevel
	if s.Scroll != nil {
		with := fmt.Sprintf("level %d %s", slot, srd521.SpellScrollItem)
		if s.Scroll.Charged() {
			with = s.Scroll.Casting.Paid()
		}
		return with, append([]ActionCost{{ResourceID: "reaction", Amount: 1}}, s.Scroll.cost(sheet)...)
	}
	return fmt.Sprintf("level %d slot", slot), []ActionCost{{ResourceID: "reaction", Amount: 1}, {ResourceID: srd521.SlotResource(sheet, slot), Amount: 1}}
}

// scrollOption is the preview's line about reading the scroll, or nothing.
func (s *StoredAction) scrollOption(sheet *srd521.CharacterSheet) []string {
	if s.Scroll == nil {
		return nil
	}
	if s.Scroll.Charged() {
		spell, _ := srd521.CohortSpellByID(s.Scroll.Casting.Spell)
		return []string{s.Scroll.itemNote(sheet, spell)}
	}
	return []string{scrollNote(sheet, *s.Scroll.Scroll)}
}

// castsTrueStrike reports a weapon attack made by casting True Strike.
func castsTrueStrike(intent ActionIntent) bool {
	_, options, ok := srd521.ParseWeaponEntry(intent.EntryID)
	return intent.Kind == srd521.MartialAttack && ok && options.TrueStrike != ""
}

// itemCastRoute says why this action can't come from an item, or "". Only a
// spell of the cohort path does.
func itemCastRoute(intent ActionIntent, stats []byte) string {
	switch {
	case intent.Kind != srd521.SpellCast && reactionSpells[intent.Kind] == "" && !castsTrueStrike(intent):
		return "Only a spell is cast from an item."
	case srd521.IsClassBlessEntry(intent.EntryID):
		return "That casting spends your own spell slot. Choose the item's spell instead."
	case !castsFromItems(stats):
		return "Edda does not cast a spell from an item for this character yet."
	}
	return ""
}

// refusedAction is the preview of an action that no path plays, with the reason.
func refusedAction(ctx context.Context, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, reason string) (*StoredAction, error) {
	preview, err := PrepareCharacterAction(ctx, campaign, pc, ActionIntent{ActorID: intent.ActorID, Kind: srd521.AbilityCheck, Ability: "wisdom"})
	if err != nil {
		return nil, err
	}
	preview.Intent, preview.Available, preview.Modifier = intent, false, nil
	preview.Reason = reason
	return &StoredAction{Preview: preview}, nil
}

// tooBigForBands says why the Iron Bands can't close around a creature, or "".
func tooBigForBands(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, enc *combat.Encounter, t CohortTarget) (string, error) {
	size := ""
	if enc != nil && enc.Status == "active" {
		facts, _ := enc.FactsOf(t.ID)
		if block, ok := BlockOf(facts); ok {
			size = enc.SizeNow(t.ID, srd521.LargestSize(block.Sizes))
		}
	}
	if size == "" {
		facts, err := ReadCreatureFacts(ctx, database, campaign, t.ID, pc.ID, pc.CurrentLocationID, false)
		if err != nil || facts == nil {
			return "", err
		}
		if size, err = creatureSizeNow(ctx, database, campaign, t.ID, facts.Properties); err != nil {
			return "", nil // A size that nobody stated is the storyteller's to judge.
		}
	}
	if size == "gargantuan" {
		return t.Name + " is Gargantuan, too big for the Iron Bands.", nil
	}
	return "", nil
}
