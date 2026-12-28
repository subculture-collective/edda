//go:build integration

package handlers_test

import (
	"encoding/json"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestIntegrationBookCheck(t *testing.T) {
	c := newClassTable(t, "fighter1.json", 1, 12, 0, nil)
	item := c.item("Occult", "misc", `{"srd521_id":"book-occult-lore"}`, false)
	other := c.item("Book of Shadows", "misc", `{}`, false)
	call := campaignActionHTTP(t, c)
	entry := item.String() + ":consult"
	intent := game.ActionIntent{Kind: srd521.ItemUse, EntryID: entry}
	if c.prepare(intent).Available {
		t.Fatal("inferred from identity")
	}
	b := game.BookRuling{Actor: c.actor, Item: item, BookStudy: srd521.BookStudy{Accurate: true, Nonfiction: true, Subject: "occult", Topic: "occult", Skill: "arcana", DC: 15}}
	if c.engine().DeclareBookCheck(t.Context(), c.campaign, uuid.New(), b) == nil {
		t.Fatal("foreign GM")
	}
	declare := func(b game.BookRuling, status int) {
		t.Helper()
		raw, err := json.Marshal(b)
		c.must(err)
		call("POST", "/character/book-check", string(raw), status)
	}
	bad := b
	bad.Accurate = false
	declare(bad, 422)
	bad = b
	bad.Item = other
	declare(bad, 422)
	bad = b
	bad.Item = uuid.New()
	declare(bad, 404)
	declare(b, 204)
	stale := c.request(intent, uuid.Nil)
	declare(b, 204)
	c.refused(stale, engine.ErrActionRefresh)
	if c.prepare(game.ActionIntent{Kind: srd521.ItemUse, EntryID: entry, Skill: "nature"}).Available {
		t.Fatal("forged skill")
	}
	ctx := engine.WithActor(t.Context(), c.actor)
	before := campaignSnapshot(t, c.campaign)
	if strings.Count(call("GET", "/character/inventory", "", 200), `"can_consult":true`) != 1 {
		t.Fatal("inventory")
	}
	p, err := c.engine().PreviewConsult(ctx, c.campaign, item)
	c.must(err)
	var web game.ActionPreview
	c.must(json.Unmarshal([]byte(call("GET", "/character/action-preview?actor_id="+c.actor.String()+"&kind=item-use&entry_id="+entry, "", 200)), &web))
	if !web.Available || !p.Available || web.ExpectedRevision != p.ExpectedRevision || web.Modifier == nil || web.Modifier.Value != 5 || campaignSnapshot(t, c.campaign) != before {
		t.Fatal("preview", web.Reason, p.Reason)
	}
	req := c.request(intent, uuid.Nil)
	c.rollsBack(req, []int{11}, [2]string{"player_characters", "UPDATE"}, [2]string{"turn_attempts", "INSERT"}, [2]string{"session_logs", "INSERT"})
	first := c.confirm(req, 11)
	if !strings.Contains(first.Narrative, "17 vs DC 15") || c.confirm(req).TurnNumber != first.TurnNumber || c.prepare(intent).Available {
		t.Fatal(first.Narrative)
	}
	req.Intent.EntryID = other.String() + ":consult"
	c.refused(req, engine.ErrActionIDConflict)
}

func TestIntegrationBookCheckRace(t *testing.T) {
	f := newThiefTable(t, 5, true)
	id := f.item("Book", `{"srd521_id":"book"}`, false)
	f.exec("UPDATE items SET rarity='common' WHERE id=$1", id)
	b := game.BookRuling{Actor: f.actor, Item: id, BookStudy: srd521.BookStudy{Accurate: true, Nonfiction: true, Subject: "plants", Topic: "plants", Skill: "nature", DC: 15}}
	f.must(f.featureEngine().DeclareBookCheck(t.Context(), f.campaign, testUserID, b))
	r := f.itemOnce(srd521.ItemUse, id.String()+":consult", []int{12}, [2]string{"player_characters", "UPDATE"}, [2]string{"session_logs", "INSERT"})
	if r.Utilize == nil || r.Utilize.Skill != "nature" || r.Task != "plants" {
		t.Fatal(r)
	}
}

func TestIntegrationBookCheckRefusesPackedBook(t *testing.T) {
	c := newClassTable(t, "fighter1.json", 1, 12, 0, nil)
	bag := c.item("Backpack", "misc", bought(srd521.BackpackIdentity), false)
	book := c.item("Nonfiction Book", "misc", bought(itemVariant("book", "standard")), false)
	e := c.engine()
	c.must(e.DeclareBackpackVolume(t.Context(), c.campaign, testUserID, c.actor, book, 20))
	b := game.BookRuling{Actor: c.actor, Item: book, BookStudy: srd521.BookStudy{Accurate: true, Nonfiction: true, Subject: "plants", Topic: "plants", Skill: "nature", DC: 15}}
	c.must(e.DeclareBookCheck(t.Context(), c.campaign, testUserID, b))
	consult := game.ActionIntent{Kind: srd521.ItemUse, EntryID: book.String() + ":consult"}
	old := c.request(consult, uuid.Nil)
	pack := game.ActionIntent{Kind: srd521.BackpackStore, EntryID: bag.String(), Load: &game.LoadSelection{Items: []uuid.UUID{book}}}
	c.confirm(c.request(pack, uuid.Nil))
	before := campaignSnapshot(t, c.campaign)
	p := c.prepare(consult)
	if p.Available || !strings.Contains(p.Reason, "container") {
		t.Fatalf("packed consult: available=%t reason=%q", p.Available, p.Reason)
	}
	c.refused(old, engine.ErrActionRefresh)
	if campaignSnapshot(t, c.campaign) != before {
		t.Fatal("refusal changed state")
	}
	pack.Load.Items = nil
	c.confirm(c.request(pack, uuid.Nil))
	req := c.request(consult, uuid.Nil)
	first := c.confirm(req, 11)
	if !strings.Contains(first.Narrative, "vs DC 15") || c.confirm(req).TurnNumber != first.TurnNumber || c.prepare(consult).Available {
		t.Fatal(first.Narrative)
	}
}
