package game

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// SpellbookCopyPlan is one Spell Scroll whose spell a Wizard copies. The scroll
// is used up whether or not the check succeeds.
type SpellbookCopyPlan struct {
	Item *ItemCast
	Copy srd521.ScrollCopy
	Now  int
}

// copySpell prepares copying an owned scroll's spell into the actor's
// spellbook. EntryID names the scroll, or a book and the spells to write
// (workBook). The check decides only whether the book
// gains the spell: the price, the hours and the scroll are spent either way.
func (e *economyPreparation) copySpell(ctx context.Context) error {
	if strings.Contains(e.intent.EntryID, "=") {
		return e.workBook(ctx)
	}
	e.preview.SourceIDs = append(srd521.SpellbookCopySources(), srd521.CoinSourceID)
	itemID, err := uuid.Parse(e.intent.EntryID)
	if err != nil {
		return e.refuse("Choose one of your Spell Scrolls.")
	}
	item, err := readOwnItem(ctx, e.database, e.campaign.ID, e.pc.ID, itemID, e.lock)
	if err != nil {
		return err
	}
	if item == nil || item.Record.ID != srd521.SpellScrollID {
		return e.refuse("Choose one of your Spell Scrolls.")
	}
	if item.Record.Scroll == nil {
		return e.refuse("That scroll doesn't say which spell it holds.")
	}
	conditions, err := srd521.DecodeConditions(e.pc.Stats)
	if err != nil {
		return e.refuse("This character cannot copy a spell in its current state.")
	}
	if conditions.Has(srd521.ConditionBlinded) {
		return e.refuse("You are Blinded and can't read the scroll.")
	}
	copying, reason := scrollCopy(e.pc, item.Record)
	if copying == nil {
		return e.refuse("Can't copy this scroll: " + reason + ".")
	}
	sheet, err := srd521.Project(e.pc.Stats, e.pc.Level, e.pc.HP, e.pc.MaxHP, e.pc.Experience)
	if err != nil {
		return e.refuse("This character cannot copy a spell in its current state.")
	}
	modifier, _, err := srd521.CheckModifier(sheet, srd521.CopyCheck())
	if err != nil {
		return err
	}
	e.say("Copy %s (level %d) from the scroll into your spellbook: %d hours and %s.", copying.Name, copying.Level, copying.Hours, srd521.FormatCoinValue(copying.PriceCP))
	e.say("Intelligence (Arcana) check %+d against DC %d. If it succeeds, the spell is in your book and you can prepare it from then on. The scroll, the time and the coins are spent either way.", modifier.Value, copying.DC)
	if ok, err := e.pay(ctx, copying.PriceCP); err != nil || !ok {
		return err
	}
	now, err := ReadSpellClock(ctx, e.database, e.campaign.ID)
	if err != nil {
		return err
	}
	e.plan.Copy = &SpellbookCopyPlan{Item: item, Copy: *copying, Now: now}
	e.plan.Receipt.SourceIDs = srd521.SpellbookCopySources()
	return nil
}

// scrollCopy is what copying a scroll's spell takes this character, or nil and
// the reason it can't.
func scrollCopy(pc domain.PlayerCharacter, record srd521.ItemRecord) (*srd521.ScrollCopy, string) {
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if record.ID != srd521.SpellScrollID || record.Scroll == nil || json.Unmarshal(pc.Stats, &envelope) != nil {
		return nil, "the scroll or the character can't be read"
	}
	copying, err := srd521.PlanScrollCopy(&envelope.Build, pc.Level, record.Scroll.Spell)
	if err != nil {
		return nil, err.Error()
	}
	return copying, ""
}

// SpellbookCopyHint is what copying an owned scroll into the character's
// spellbook takes, or nil when it can't be copied.
func SpellbookCopyHint(pc statedb.PlayerCharacter, item statedb.Item) *srd521.ScrollCopy {
	if item.PlayerCharacterID != pc.ID || item.Quantity < 1 {
		return nil
	}
	record, ok := srd521.DecodeItemRecord("", item.Properties, true, false)
	if !ok {
		return nil
	}
	copying, _ := scrollCopy(playerCharacterToDomain(pc), record)
	return copying
}

// SpellbookCopyText is one line about a scroll that can be copied.
func SpellbookCopyText(c srd521.ScrollCopy) string {
	return fmt.Sprintf("copies %s into your spellbook: %d hours, %s, Arcana DC %d", c.Name, c.Hours, srd521.FormatCoinValue(c.PriceCP), c.DC)
}
