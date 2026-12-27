//go:build integration

package handlers_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/llm"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func bookIntent(item uuid.UUID, spells ...string) game.ActionIntent {
	return game.ActionIntent{Kind: srd521.SpellbookCopy, EntryID: srd521.BookEntry(item.String(), spells)}
}

// ownBook makes the table's spellbook an item the Wizard carries.
func (f *featureTable) ownBook() uuid.UUID {
	f.t.Helper()
	book := f.item("Spellbook", fmt.Sprintf(`{"srd521_id":"spellbook","srd521_wizard_owner":%q}`, f.actor), false)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,spellbook,item}',to_jsonb($2::text)) WHERE id=$1`, f.actor, book.String())
	return book
}

// loses and finds move an item away from the character and back, as the
// storyteller's take_item and give_item do.
func (f *featureTable) loses(item uuid.UUID) {
	f.t.Helper()
	f.exec(`UPDATE items SET player_character_id=NULL WHERE id=$1`, item)
}

func (f *featureTable) finds(item uuid.UUID) {
	f.t.Helper()
	f.exec(`UPDATE items SET player_character_id=$2 WHERE id=$1`, item, f.actor)
}

func (f *featureTable) blankBook() uuid.UUID {
	f.t.Helper()
	return f.item("Book", `{"srd521_id":"book"}`, false)
}

// offer is what the inventory says the Wizard can do with a book.
func (f *featureTable) offer(item uuid.UUID) *srd521.BookOffer {
	f.t.Helper()
	pc, row := f.record(item)
	pc, err := game.WithSpellbook(f.t.Context(), testPool, pc)
	f.must(err)
	return game.WizardBookHint(pc, row)
}

// offers checks the offer's work and its spells' IDs.
func (f *featureTable) offers(item uuid.UUID, work string, use bool, spells ...string) *srd521.BookOffer {
	f.t.Helper()
	offer := f.offer(item)
	if offer == nil {
		f.t.Fatal("no offer")
	}
	var ids []string
	for _, s := range offer.Spells {
		ids = append(ids, s.ID)
	}
	if offer.Work != work || offer.Use != use || !slices.Equal(ids, spells) {
		f.t.Fatalf("offer %+v, want %q use %t %v", offer, work, use, spells)
	}
	return offer
}

// pages are the spells written on a book's item.
func (f *featureTable) pages(item uuid.UUID) []string {
	f.t.Helper()
	var spells []string
	f.must(testPool.QueryRow(f.t.Context(), `SELECT coalesce(ARRAY(SELECT jsonb_array_elements_text(properties->'srd521_book_spells')),'{}') FROM items WHERE id=$1`, item).Scan(&spells))
	return spells
}

// madeBook is the newest book of the character with that name.
func (f *featureTable) madeBook(name string) uuid.UUID {
	f.t.Helper()
	var id uuid.UUID
	f.must(testPool.QueryRow(f.t.Context(), `SELECT id FROM items WHERE player_character_id=$1 AND name=$2 AND quantity>0 ORDER BY created_at DESC,id LIMIT 1`, f.actor, name).Scan(&id))
	return id
}

func (f *featureTable) writes(intent game.ActionIntent) *srd521.BookWorkReceipt {
	f.t.Helper()
	receipt := receiptAs[srd521.EconomyReceipt](f.t, f.roll(f.request(f.previewIntent(intent), uuid.Nil)))
	if receipt.Book == nil {
		f.t.Fatalf("receipt: %+v", receipt)
	}
	return receipt.Book
}

// #1772: without its spellbook a Wizard casts what it has prepared, and
// nothing that studying the book gives. The prepared spells can be written in a
// blank Book for 1 hour and 10 GP a level each; the rest stays lost until the
// old book is back.
func TestIntegrationALostSpellbook(t *testing.T) {
	f := newWizardCastTable(t, "fireball")
	f.pouch(100000)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,spellbook,book}',(stats#>'{srd521,features,spellbook,book}')||'["detect-magic"]') WHERE id=$1`, f.actor)
	f.spend(map[string]any{"slots_spent": []int{1}})
	old, blank := f.ownBook(), f.blankBook()
	f.exec(`UPDATE items SET quantity=2 WHERE id=$1`, blank)
	scroll := f.scrollOf("web", 2)
	studies := map[string]game.ActionIntent{
		"a Ritual from the book": castIntent(srd521.DetectMagicID+":"+srd521.CohortRitual, 0),
		"a prepared list":        {Kind: srd521.LongRest, EntryID: srd521.LongRestEntry("", srd521.LongRestChoices{Prepare: []string{"magic-missile", "shield", "sleep"}})},
		"Memorize Spell":         {Kind: srd521.ShortRest, EntryID: srd521.ShortRestMemorizeEntry("", srd521.MemorizeSwap{Old: "shield", New: "sleep"})},
		"Arcane Recovery":        {Kind: srd521.ShortRest, EntryID: "+arcane-recovery=1"},
		"a scroll copied":        copyIntent(scroll),
	}
	for what, intent := range studies {
		if p := f.previewIntent(intent); !p.Available {
			t.Fatalf("%s with the book: %+v", what, p)
		}
	}
	f.offers(blank, srd521.WorkBackup, false, "magic-missile", "shield", "sleep", "detect-magic", "fireball")
	f.loses(old)
	if s := f.sheet(); s.Spellbook == nil || !s.Spellbook.Away || len(s.Spellbook.Prepared) != 3 {
		t.Fatalf("sheet: %+v", s.Spellbook)
	}
	for what, intent := range studies {
		if p := f.previewIntent(intent); p.Available {
			t.Fatalf("%s without the book: %+v", what, p)
		}
	}
	f.refused(studies["Arcane Recovery"], "it isn't with you")
	f.refused(studies["a scroll copied"], "isn't with you")
	if p := f.previewIntent(castIntent("magic-missile", 1)); !p.Available {
		t.Fatalf("a prepared spell: %+v", p)
	}
	if p := f.previewIntent(game.ActionIntent{Kind: srd521.LongRest}); !p.Available {
		t.Fatalf("a Long Rest: %+v", p)
	}

	offer := f.offers(blank, srd521.WorkNew, false, "magic-missile", "shield", "fireball")
	if s := offer.Spells[2]; s.Hours != 3 || s.PriceCP != 3000 {
		t.Fatalf("Fireball: %+v", s)
	}
	f.refused(bookIntent(blank, "sleep"), "Choose spells that can be written")
	f.refused(bookIntent(blank), "spellbook")
	before := campaignSnapshot(t, f.campaign)
	intent := bookIntent(blank, "magic-missile", "fireball")
	p := f.previewIntent(intent)
	if text := strings.Join(p.Options, " "); !p.Available || campaignSnapshot(t, f.campaign) != before || !strings.Contains(text, "4 hours and 40 GP") || !strings.Contains(text, "It becomes your spellbook.") {
		t.Fatalf("preview: %+v", p)
	}
	now := f.clock()
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, copyStages...)
	request, result := f.races(request)
	f.replays(request, result)
	receipt := receiptAs[srd521.EconomyReceipt](t, result)
	if b := receipt.Book; b == nil || b.Work != srd521.WorkNew || b.Hours != 4 || b.PriceCP != 4000 || b.TimeAfter != now+4*3600 || !strings.Contains(receipt.Reason, "writes a new spellbook with Magic Missile and Fireball") {
		t.Fatalf("receipt: %+v", receipt)
	}
	fresh := f.madeBook("Spellbook")
	book := f.savedBuild().Features.Spellbook
	if fresh == old || book.Item != fresh.String() || !slices.Equal(book.Book, []string{"magic-missile", "fireball"}) || !slices.Equal(book.Remembered, []string{"shield"}) || !slices.Equal(book.Prepared, []string{"magic-missile", "shield", "fireball"}) ||
		f.quantity(blank) != 1 || f.copper() != 96000 || f.clock() != now+4*3600 || !slices.Equal(f.pages(old), []string{"magic-missile", "shield", "sleep", "fireball", "detect-magic"}) || len(f.pages(fresh)) != 0 {
		t.Fatalf("after: %+v, old pages %v, %d CP", book, f.pages(old), f.copper())
	}
	if s := f.sheet().Spellbook; s.Away || !slices.Equal(s.Remembered, []string{"shield"}) {
		t.Fatalf("sheet: %+v", s)
	}
	// Shield is still prepared, and can be written from memory.
	f.offers(fresh, srd521.WorkWrite, false, "shield")
	if w := f.writes(bookIntent(fresh, "shield")); w.Work != srd521.WorkWrite || w.Hours != 1 || w.PriceCP != 1000 {
		t.Fatalf("written: %+v", w)
	}
	if got := f.offer(fresh); got.Work != "" || !strings.Contains(got.Reason, "every spell you know") {
		t.Fatalf("offer: %+v", got)
	}

	// The old book comes back: it can be used again, and holds what it held.
	f.finds(old)
	f.offers(old, "", true)
	f.offers(fresh, "", false)
	w := f.writes(bookIntent(old))
	book = f.savedBuild().Features.Spellbook
	if w.Work != srd521.WorkSwitch || w.Hours != 0 || len(w.Lacks) != 0 || book.Item != old.String() || len(book.Book) != 5 || len(book.Remembered) != 0 || !slices.Equal(f.pages(fresh), []string{"magic-missile", "fireball", "shield"}) || len(f.pages(old)) != 0 {
		t.Fatalf("switched: %+v %+v, pages %v", w, book, f.pages(fresh))
	}
	for what, intent := range studies {
		if p := f.previewIntent(intent); !p.Available {
			t.Fatalf("%s with the old book: %+v", what, p)
		}
	}
}

// #1771: a Wizard copies its own spellbook into another book for 1 hour and
// 10 GP a level, all of it or some spells, and can use the copy when it must.
func TestIntegrationABackupSpellbook(t *testing.T) {
	f := newWizardCastTable(t, "fireball")
	f.pouch(100000)
	own, blank := f.ownBook(), f.blankBook()
	now := f.clock()
	w := f.writes(bookIntent(blank, "sleep", "fireball"))
	backup := f.madeBook("Spellbook (copy)")
	if w.Work != srd521.WorkBackup || w.Hours != 4 || w.PriceCP != 4000 || f.clock() != now+4*3600 || f.quantity(blank) != 0 || !slices.Equal(f.pages(backup), []string{"sleep", "fireball"}) || f.savedBuild().Features.Spellbook.Item != own.String() {
		t.Fatalf("backup: %+v, pages %v", w, f.pages(backup))
	}
	f.offers(backup, srd521.WorkAdd, true, "magic-missile", "shield")
	f.refused(bookIntent(backup, "sleep"), "")
	if w := f.writes(bookIntent(backup, "shield")); w.Work != srd521.WorkAdd || w.Hours != 1 || !slices.Equal(f.pages(backup), []string{"sleep", "fireball", "shield"}) {
		t.Fatalf("added: %+v, pages %v", w, f.pages(backup))
	}
	// The spellbook is stolen. The copy becomes the current one, without Magic Missile.
	f.loses(own)
	f.offers(backup, "", true)
	if p := f.previewIntent(bookIntent(backup)); !p.Available || !strings.Contains(strings.Join(p.Options, " "), "It doesn't hold Magic Missile, which you have prepared.") {
		t.Fatalf("switch: %+v", p)
	}
	if w := f.writes(bookIntent(backup)); !slices.Equal(w.Lacks, []string{"Magic Missile"}) {
		t.Fatalf("switched: %+v", w)
	}
	f.offers(backup, srd521.WorkWrite, false, "magic-missile")
	// Preparing another spell in its place forgets it.
	f.restOnce(game.ActionIntent{Kind: srd521.LongRest, EntryID: srd521.LongRestEntry("", srd521.LongRestChoices{Prepare: []string{"sleep", "shield", "fireball"}})})
	if book := f.savedBuild().Features.Spellbook; len(book.Remembered) != 0 || slices.Contains(book.Book, "magic-missile") {
		t.Fatalf("after the rest: %+v", book)
	}
	f.offers(backup, "", false)
}

// A Wizard from before spellbooks were items keeps its first book when it
// takes a copy into use.
func TestIntegrationAnOldRecordsSpellbookBecomesAnItem(t *testing.T) {
	f := newWizardCastTable(t)
	f.pouch(100000)
	f.writes(bookIntent(f.blankBook(), "sleep"))
	copied := f.madeBook("Spellbook (copy)")
	f.writes(bookIntent(copied))
	first := f.madeBook("Spellbook")
	if !slices.Equal(f.pages(first), []string{"magic-missile", "shield", "sleep"}) || f.savedBuild().Features.Spellbook.Item != copied.String() {
		t.Fatalf("pages %v", f.pages(first))
	}
	f.writes(bookIntent(first))
	if !slices.Equal(f.book(), []string{"magic-missile", "shield", "sleep"}) {
		t.Fatalf("book: %v", f.book())
	}
}

// #1767, #1770: spells found in notes or in another Wizard's spellbook are copied for
// 2 hours and 50 GP a level, of a level the Wizard can prepare. Another
// Wizard's book is sealed until Identify is cast on it.
func TestIntegrationFoundSpells(t *testing.T) {
	f := newWizardCastTable(t, srd521.IdentifySpell)
	f.pouch(100000)
	f.item("Pearl", `{"srd521_id":"`+srd521.IdentifyPearlID+`","value_gp":100}`, false)
	notes := f.item("Burned page", `{"story_item":true,"srd521_id":"spell-notes","srd521_book_spells":["web","wish","magic-missile"]}`, false)
	if offer := f.offers(notes, srd521.WorkFound, false, "web"); offer.Spells[0].Hours != 4 || offer.Spells[0].PriceCP != 10000 || !slices.Equal(offer.Holds, []string{"Magic Missile", "Web", "Wish"}) {
		t.Fatalf("notes: %+v", offer)
	}
	f.refused(bookIntent(notes, "wish"), "")
	now := f.clock()
	request := f.request(f.previewIntent(bookIntent(notes, "web")), uuid.Nil)
	f.rollsBack(request, nil, append([][2]string{{"player_characters", "UPDATE"}}, copyStages[1:]...)...)
	request, result := f.races(request)
	f.replays(request, result)
	if !slices.Contains(f.book(), "web") || f.quantity(notes) != 1 || f.copper() != 90000 || f.clock() != now+4*3600 {
		t.Fatalf("after: %v, %d CP", f.book(), f.copper())
	}

	theirs := f.item("Another Wizard's Spellbook", `{"srd521_id":"spellbook","srd521_book_spells":["haste","counterspell"]}`, false)
	if offer := f.offer(theirs); offer == nil || offer.Work != "" || offer.Use || len(offer.Holds) != 0 || !strings.Contains(offer.Reason, "Identify") {
		t.Fatalf("sealed: %+v", offer)
	}
	f.refused(bookIntent(theirs, "haste"), "Identify")
	f.refused(bookIntent(theirs), "")
	cast := f.previewIntent(castIntent(srd521.IdentifySpell, 1))
	identified := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(cast, theirs)))
	if identified.Identified == nil || !strings.Contains(identified.Reason, "It holds Counterspell and Haste") && !strings.Contains(identified.Reason, "It holds Haste and Counterspell") {
		t.Fatalf("Identify: %+v", identified)
	}
	f.offers(theirs, srd521.WorkFound, false, "haste", "counterspell")
	if w := f.writes(bookIntent(theirs, "haste")); w.Hours != 6 || w.PriceCP != 15000 || !slices.Contains(f.book(), "haste") {
		t.Fatalf("copied: %+v %v", w, f.book())
	}
	// A second Identify adds no second reader.
	f.spend(map[string]any{"spellbook": f.savedBuild().Features.Spellbook})
	f.roll(f.request(f.previewIntent(castIntent(srd521.IdentifySpell, 1)), theirs))
	if n := f.number(`SELECT jsonb_array_length(properties->'srd521_book_readers') FROM items WHERE id=$1`, theirs); n != 1 {
		t.Fatalf("%d readers", n)
	}
}

func TestIntegrationBookWorkRefusals(t *testing.T) {
	f := newWizardCastTable(t)
	own, blank := f.ownBook(), f.blankBook()
	f.refused(bookIntent(blank, "sleep"), "coin")
	pouch := f.pouch(999)
	f.refused(bookIntent(blank, "sleep"), "10 GP")
	f.exec(`UPDATE items SET properties=properties||'{"srd521_cp":9000}' WHERE id=$1`, pouch)
	if p := f.previewIntent(bookIntent(blank, "sleep")); !p.Available {
		t.Fatalf("backup: %+v", p)
	}
	for entry, want := range map[string]string{
		blank.String() + "=":            "Choose a book and the spells",
		blank.String() + "=sleep,sleep": "Choose a book and the spells",
		uuid.NewString() + "=sleep":     "Choose a book you carry",
		blank.String() + "=fireball":    "",
		own.String() + "=sleep":         "every spell you know",
		own.String() + "=use":           "",
		"nothing=sleep":                 "Choose a book",
	} {
		f.refused(game.ActionIntent{Kind: srd521.SpellbookCopy, EntryID: entry}, want)
	}
	f.refused(bookIntent(f.item("Rope", `{"srd521_id":"rope"}`, false), "sleep"), "Choose a Book, a spellbook or a text")
	stale := f.request(f.previewIntent(bookIntent(blank, "sleep")), uuid.Nil)
	f.loses(own)
	if _, err := f.featureEngine().ConfirmAction(t.Context(), f.campaign, stale); err == nil {
		t.Fatal("a stale preview was confirmed")
	}
	f.finds(own)
	f.conditions(f.encode(srd521.Conditions{Instances: []srd521.ConditionInstance{{ID: "test", Condition: srd521.ConditionBlinded, Source: srd521.BlindnessDeafnessSource}}}))
	f.refused(bookIntent(blank, "sleep"), "You are Blinded")
	f.exec(`UPDATE player_characters SET stats=stats-'srd521_conditions' WHERE id=$1`, f.actor)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.refused(bookIntent(blank, "sleep"), "during an encounter")

	other := newResourceTable(t, "sorcerer", 11, 16)
	other.pouch(90000)
	notes := other.item("Burned page", `{"srd521_id":"spell-notes","srd521_book_spells":["web"]}`, false)
	other.refused(bookIntent(notes, "web"), "Only a Wizard")
	if other.offer(notes) != nil {
		t.Fatal("a Sorcerer is offered the notes")
	}
}

// A created Wizard's Spellbook item is the book its spells are written in,
// with either equipment package. The spells of a level gained without the book
// wait, and are written when the book is back.
func TestIntegrationASpellbookFollowsItsItem(t *testing.T) {
	for _, pack := range []string{"a", "b"} {
		t.Run(pack, func(t *testing.T) {
			table, _, _ := newSpeciesTable(t, "wizard", "gnome", "rock-gnome")
			p := &playthrough{classTable: table}
			p.confirm(p.request(game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: pack}, uuid.Nil))
			f := p.fighting()
			own := f.madeBook("Spellbook")
			if item := f.savedBuild().Features.Spellbook.Item; item != own.String() {
				t.Fatalf("the sheet names %q, the item is %s", item, own)
			}
			if pack == "b" {
				return
			}
			p.toLevel(2, "wizard", 6)
			known := len(p.sheet().Spellbook.Book)
			f.loses(own)
			p.toLevel(3, "wizard", 6)
			lost := p.sheet().Spellbook
			if !lost.Away || len(lost.Book) != known || len(lost.Unwritten) < 2 {
				t.Fatalf("level 3 without the book: %+v", lost)
			}
			waiting := lost.Unwritten
			p.toLevel(4, "wizard", 6)
			lost = p.sheet().Spellbook
			if len(lost.Book) != known || len(lost.Unwritten) != len(waiting)+2 || !slices.Equal(lost.Unwritten[:len(waiting)], waiting) {
				t.Fatalf("level 4 without the book: %+v", lost)
			}
			f.finds(own)
			back := p.sheet().Spellbook
			if back.Away || len(back.Unwritten) != 0 || len(back.Book) != known+len(lost.Unwritten) {
				t.Fatalf("the book is back: %+v", back)
			}
			p.toLevel(5, "wizard", 6)
			saved := f.savedBuild().Features.Spellbook
			if len(saved.Unwritten) != 0 || len(saved.Book) != len(back.Book)+len(p.sheet().Spellbook.Book)-len(back.Book) || !slices.Equal(saved.Book[:len(back.Book)], back.Book) {
				t.Fatalf("saved at level 5: %+v", saved)
			}
		})
	}
}

// The storyteller takes the spellbook, gives it back, and hands over notes and
// another Wizard's book.
func TestIntegrationStorySpellbooks(t *testing.T) {
	w := newWizardCastTable(t)
	f := newPurseFixture(t)
	f.exec(`UPDATE player_characters p SET stats=w.stats,level=w.level,hp=w.hp,max_hp=w.max_hp,experience=w.experience FROM player_characters w WHERE p.id=$1 AND w.id=$2`, f.actor, w.actor)
	table := &featureTable{spatialFixture: f.spatialFixture, faces: f.faces}
	own := uuid.New()
	f.exec(`INSERT INTO items(id,campaign_id,player_character_id,name,item_type,rarity,properties) VALUES($1,$2,$3,'Spellbook','misc','common',jsonb_build_object('srd521_id','spellbook','srd521_wizard_owner',$4::text))`, own, f.campaign, f.actor, f.actor.String())
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,spellbook,item}',to_jsonb($2::text)) WHERE id=$1`, f.actor, own.String())
	texts := func(name, equipment string, spells ...string) llm.ToolCall {
		args := map[string]any{"quantity": 1, "reason": "Under the desk"}
		if equipment != "" {
			args["equipment"] = equipment
		} else {
			args["name"], args["description"] = name, "Scorched at the edges."
		}
		if len(spells) > 0 {
			listed := make([]any, len(spells))
			for i, spell := range spells {
				listed[i] = spell
			}
			args["spells"] = listed
		}
		return uses(domain.GiveItemTool, args)
	}
	f.refused(gives("Spellbook", 1))
	f.say("I sleep.", tells("In the morning your satchel is light.", takes("Spellbook", 1)))
	if s := table.sheet().Spellbook; s == nil || !s.Away {
		t.Fatalf("sheet: %+v", s)
	}
	turn := f.say("I follow the thief.", tells("You wrest it back.", gives("Spellbook", 1)))
	if data := resultOf(t, turn, domain.GiveItemTool); data["item_id"] != own.String() || table.sheet().Spellbook.Away {
		t.Fatalf("returned: %v", data)
	}
	turn = f.say("I search the desk.", tells("A page.", texts("Burned page", "", "Web", "misty step")))
	if data := resultOf(t, turn, domain.GiveItemTool); data["note"] != nil {
		t.Fatalf("notes: %v", data)
	}
	if page := f.has("Burned page"); len(page) != 1 || !strings.Contains(page[0].properties, `"srd521_book_spells": ["web", "misty-step"]`) {
		t.Fatalf("page: %+v", page)
	}
	turn = f.say("And the shelf?", tells("Another book.", texts("", "Spellbook", "Haste")))
	if data := resultOf(t, turn, domain.GiveItemTool); !strings.Contains(fmt.Sprint(data["note"]), "Identify") {
		t.Fatalf("a sealed book: %v", data)
	}
	if theirs := f.has("Another Wizard's Spellbook"); len(theirs) != 1 {
		t.Fatalf("their book: %+v", theirs)
	}
	f.refused(texts("Odd page", "", "Cure Wounds"))
	f.refused(texts("Odd page", "", "Fire Bolt"))
	f.refused(texts("", "Longsword", "Web"))

	// The API keeps what a sealed book holds from the player.
	var properties json.RawMessage
	f.must(testPool.QueryRow(t.Context(), `SELECT properties FROM items WHERE player_character_id=$1 AND name='Another Wizard''s Spellbook'`, f.actor).Scan(&properties))
	if shown := fmt.Sprint(game.PlayerItemProperties(properties)); strings.Contains(shown, "haste") {
		t.Fatalf("shown: %s", shown)
	}
}
