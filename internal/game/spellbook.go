package game

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// spellbookStats reads the stats of character p with its spellbook as it is
// now: away when the item isn't among the character's, and with the spells of
// new levels written once it is (srd521.WizardSpellbook).
const spellbookStats = `(CASE
 WHEN p.stats#>>'{srd521,features,spellbook,item}' IS NULL THEN p.stats
 WHEN NOT EXISTS (SELECT 1 FROM items i WHERE i.id::text=p.stats#>>'{srd521,features,spellbook,item}' AND i.campaign_id=p.campaign_id AND i.player_character_id=p.id AND i.quantity>0)
  THEN jsonb_set(p.stats,'{srd521,features,spellbook,away}','true'::jsonb)
 WHEN p.stats#>'{srd521,features,spellbook,unwritten}' IS NOT NULL
  THEN jsonb_set(p.stats#-'{srd521,features,spellbook,away}'#-'{srd521,features,spellbook,unwritten}','{srd521,features,spellbook,book}',(p.stats#>'{srd521,features,spellbook,book}')||(p.stats#>'{srd521,features,spellbook,unwritten}'))
 ELSE p.stats#-'{srd521,features,spellbook,away}' END)`

// WithSpellbook returns the character with its spellbook as it is now. Without
// a database, or for a character whose spellbook is no item, nothing changes.
func WithSpellbook(ctx context.Context, database statedb.DBTX, pc statedb.PlayerCharacter) (statedb.PlayerCharacter, error) {
	if database == nil || !bytes.Contains(pc.Stats, []byte(`"spellbook"`)) {
		return pc, nil
	}
	var stats []byte
	if err := database.QueryRow(ctx, `SELECT `+spellbookStats+` FROM player_characters p WHERE p.id=$1 AND p.campaign_id=$2`, pc.ID, pc.CampaignID).Scan(&stats); err != nil {
		return pc, fmt.Errorf("read the spellbook: %w", err)
	}
	pc.Stats = stats
	return pc, nil
}

// BookWorkPlan is a Wizard's work with one of its books, or with a text that
// holds Wizard spells.
type BookWorkPlan struct {
	Item *ItemCast
	Book srd521.OwnedBook
	Work srd521.BookWork
	Now  int
}

// workBook prepares writing spells in or from a book, or taking another own
// spellbook into use. The EntryID names the item and the spells.
func (e *economyPreparation) workBook(ctx context.Context) error {
	e.preview.SourceIDs = append(srd521.SpellbookWorkSources(), srd521.CoinSourceID)
	id, spells, use, ok := srd521.ParseBookWork(e.intent.EntryID)
	itemID, err := uuid.Parse(id)
	if !ok || err != nil {
		return e.refuse("Choose a book and the spells to write.")
	}
	item, err := readOwnItem(ctx, e.database, e.campaign.ID, e.pc.ID, itemID, e.lock)
	if err != nil {
		return err
	}
	if item == nil {
		return e.refuse("Choose a book you carry.")
	}
	var name string
	if err := e.database.QueryRow(ctx, `SELECT name FROM items WHERE id=$1`, db.ToPgUUID(itemID)).Scan(&name); err != nil {
		return err
	}
	book, ok := srd521.ReadOwnedBook(name, item.Properties)
	if !ok {
		return e.refuse("Choose a Book, a spellbook or a text that holds spells.")
	}
	conditions, err := srd521.DecodeConditions(e.pc.Stats)
	if err != nil {
		return e.refuse("This character cannot copy a spell in its current state.")
	}
	if conditions.Has(srd521.ConditionBlinded) {
		return e.refuse("You are Blinded and can't read the book.")
	}
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(e.pc.Stats, &envelope); err != nil {
		return e.refuse("This character cannot copy a spell in its current state.")
	}
	offer, err := srd521.OfferBook(&envelope.Build, e.pc.Level, itemID.String(), e.pc.ID.String(), book)
	if err != nil {
		return e.refuse("Only a Wizard writes in a spellbook.")
	}
	work, err := srd521.PlanBookWork(&envelope.Build, offer, book, spells, use)
	if err != nil {
		return e.refuse(sentence(sentenceStart(err.Error())))
	}
	if _, _, err := srd521.ApplyBookWork(&envelope.Build, e.pc.Level, work, itemID.String(), book); err != nil {
		return e.refuse("You can't write that now.")
	}
	now, err := ReadSpellClock(ctx, e.database, e.campaign.ID)
	if err != nil {
		return err
	}
	for _, line := range bookWorkLines(work) {
		e.say("%s", line)
	}
	if work.PriceCP > 0 {
		if ok, err := e.pay(ctx, work.PriceCP); err != nil || !ok {
			return err
		}
	}
	e.plan.Book = &BookWorkPlan{Item: item, Book: book, Work: *work, Now: now}
	e.plan.Receipt.SourceIDs = srd521.SpellbookWorkSources()
	return nil
}

func bookSpellNames(spells []srd521.BookSpell) string {
	var names []string
	for _, s := range spells {
		names = append(names, s.Name)
	}
	return joinNames(names)
}

func bookWorkLines(w *srd521.BookWork) []string {
	names := bookSpellNames(w.Spells)
	price := fmt.Sprintf("%s and %s", hourCount(w.Hours), srd521.FormatCoinValue(w.PriceCP))
	switch w.Work {
	case srd521.WorkNew:
		return []string{
			fmt.Sprintf("Write %s in a blank Book: %s. It becomes your spellbook.", names, price),
			"A prepared spell you leave out stays prepared, and you can write it later. It is lost if you prepare another spell in its place first. The spells that only the missing book holds are gone until you have it back.",
		}
	case srd521.WorkBackup:
		return []string{
			fmt.Sprintf("Copy %s from your spellbook into a blank Book: %s.", names, price),
			"The Book becomes a second spellbook of yours. What you add to the first one later isn't in it.",
		}
	case srd521.WorkAdd:
		return []string{fmt.Sprintf("Copy %s from your spellbook into this one: %s.", names, price)}
	case srd521.WorkWrite:
		return []string{fmt.Sprintf("Write %s in your spellbook from memory: %s.", names, price)}
	case srd521.WorkFound:
		return []string{fmt.Sprintf("Copy %s into your spellbook: %s. You can prepare %s from then on.", names, price, itOrThem(len(w.Spells)))}
	}
	lines := []string{"Make this your spellbook. The other one keeps the spells written in it."}
	if len(w.Lacks) > 0 {
		lines = append(lines, fmt.Sprintf("It doesn't hold %s, which you have prepared. Write %s in it before you prepare another spell in %s place.", joinNames(w.Lacks), itOrThem(len(w.Lacks)), itsOrTheir(len(w.Lacks))))
	}
	return lines
}

func hourCount(n int) string {
	if n == 1 {
		return "1 hour"
	}
	return fmt.Sprintf("%d hours", n)
}

func itOrThem(n int) string {
	if n == 1 {
		return "it"
	}
	return "them"
}

func itsOrTheir(n int) string {
	if n == 1 {
		return "its"
	}
	return "their"
}

// BookWorkOutcome is the public line about finished work with a book.
func BookWorkOutcome(name string, w *srd521.BookWork) string {
	names := bookSpellNames(w.Spells)
	var done string
	switch w.Work {
	case srd521.WorkNew:
		done = fmt.Sprintf("%s writes a new spellbook with %s", name, names)
	case srd521.WorkBackup, srd521.WorkAdd:
		done = fmt.Sprintf("%s copies %s into a second spellbook", name, names)
	case srd521.WorkWrite:
		done = fmt.Sprintf("%s writes %s in the spellbook", name, names)
	case srd521.WorkFound:
		done = fmt.Sprintf("%s copies %s into the spellbook", name, names)
	default:
		return fmt.Sprintf("%s now uses another spellbook.", name)
	}
	return fmt.Sprintf("%s. %s and %s are spent.", done, sentenceStart(hourCount(w.Hours)), srd521.FormatCoinValue(w.PriceCP))
}

func sentenceStart(text string) string { return strings.ToUpper(text[:1]) + text[1:] }

// WizardBookHint says what a Wizard can do with a book it carries, or nil. pc
// has its spellbook as it is now (WithSpellbook).
func WizardBookHint(pc statedb.PlayerCharacter, item statedb.Item) *srd521.BookOffer {
	if item.PlayerCharacterID != pc.ID || item.Quantity < 1 {
		return nil
	}
	book, ok := srd521.ReadOwnedBook(item.Name, item.Properties)
	if !ok {
		return nil
	}
	character, id := playerCharacterToDomain(pc), db.FromPgUUID(item.ID)
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if json.Unmarshal(pc.Stats, &envelope) != nil {
		return nil
	}
	offer, err := srd521.OfferBook(&envelope.Build, character.Level, id.String(), character.ID.String(), book)
	if err != nil {
		return nil
	}
	return offer
}

// MarkBookReader keeps the caster of Identify as a reader of another Wizard's
// spellbook (PDF p. 78). Any other item stays as it is.
func MarkBookReader(ctx context.Context, tx statedb.DBTX, campaign, item, character uuid.UUID) error {
	_, err := tx.Exec(ctx, `UPDATE items SET properties=properties||jsonb_build_object($4::text,coalesce(properties->$4,'[]'::jsonb)||to_jsonb($3::text)),updated_at=now()
 WHERE campaign_id=$1 AND id=$2 AND properties->>'srd521_id'=$5 AND properties ? $6 AND NOT coalesce(properties->$4,'[]'::jsonb) ? $3`,
		campaign, item, character.String(), srd521.BookReadersKey, srd521.SpellbookID, srd521.BookSpellsKey)
	return err
}

// WizardBookLines describe the offer for the terminal's inventory.
func WizardBookLines(offer *srd521.BookOffer, id uuid.UUID) []string {
	if offer == nil {
		return nil
	}
	var lines []string
	if len(offer.Holds) > 0 {
		lines = append(lines, "Holds "+joinNames(offer.Holds)+".")
	}
	if offer.Work != "" {
		var spells []string
		for _, s := range offer.Spells {
			spells = append(spells, fmt.Sprintf("%s (%s, %s)", s.ID, hourCount(s.Hours), srd521.FormatCoinValue(s.PriceCP)))
		}
		what := map[string]string{
			srd521.WorkNew: "write a new spellbook in it from your prepared spells", srd521.WorkBackup: "copy your spellbook into it",
			srd521.WorkAdd: "copy more spells into it", srd521.WorkWrite: "write the spells it lacks", srd521.WorkFound: "copy its spells into your spellbook",
		}[offer.Work]
		lines = append(lines, fmt.Sprintf("/copy-spell %s=SPELL,SPELL to %s: %s.", id, what, strings.Join(spells, ", ")))
	}
	if offer.Use {
		lines = append(lines, "/copy-spell "+srd521.BookEntry(id.String(), nil)+" to make it your spellbook.")
	}
	if offer.Reason != "" {
		lines = append(lines, offer.Reason)
	}
	return lines
}
