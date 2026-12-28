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

func TestIntegrationWriting(t *testing.T) {
	f := newThiefTable(t, 5, true)
	add := func(slug string) uuid.UUID {
		id := f.item("Supply", `{"srd521_id":"`+slug+`"}`, false)
		f.exec("UPDATE items SET rarity='common' WHERE id=$1", id)
		return id
	}
	paper := add("parchment")
	entry := paper.String() + ":write-10"
	preview := func(id string) *game.ActionPreview {
		return f.previewIntent(game.ActionIntent{Kind: srd521.ItemUse, EntryID: id})
	}
	f.exec("UPDATE items SET quantity=11 WHERE id=$1", paper)
	add("ink-pen")
	if preview(entry).Available {
		t.Fatal("no ink")
	}
	ink := add("ink")
	for _, bad := range []string{":write-0", ":write-01", ":write-11", ":write-1:unpack", ":write-10:utilize-1"} {
		if preview(paper.String() + bad).Available {
			t.Fatal(bad)
		}
	}
	if preview(uuid.New().String() + ":write-1").Available {
		t.Fatal("unknown paper")
	}
	stale := f.request(preview(entry), uuid.Nil)
	f.exec(`UPDATE items SET properties=properties||'{"srd521_ink_pages":499}' WHERE id=$1`, ink)
	if _, err := f.engine().ConfirmAction(t.Context(), f.campaign, stale); err == nil {
		t.Fatal("stale ink")
	}
	f.exec("UPDATE items SET quantity=2 WHERE id=$1", ink)
	r := f.itemOnce(srd521.ItemUse, entry, nil, [2]string{"items", "UPDATE"}, [2]string{"session_logs", "INSERT"})
	if r.Action != "write" || !strings.Contains(r.Reason, "about 2500") || !strings.Contains(r.Reason, "That bottle of ink is empty.") || f.itemProperty(ink, game.InkUsageKey) != "0" || preview(entry).Available {
		t.Fatal(r)
	}
	f.itemOnce(srd521.ItemUse, paper.String()+":write-1", nil, [2]string{"items", "DELETE"}, [2]string{"session_logs", "INSERT"})
	if preview(paper.String()+":write-1").Available || f.itemProperty(ink, game.InkUsageKey) != "1" || f.quantity(ink) != 1 {
		t.Fatal("usage")
	}
	// Paper too, and the last bottle is gone when it is empty.
	sheets := add("paper")
	f.exec("UPDATE items SET quantity=20 WHERE id=$1", sheets)
	f.exec(`UPDATE items SET properties=properties||'{"srd521_ink_pages":490}' WHERE id=$1`, ink)
	r = f.itemOnce(srd521.ItemUse, sheets.String()+":write-10", nil, [2]string{"items", "DELETE"}, [2]string{"session_logs", "INSERT"})
	if r.Item != "Paper" || !strings.Contains(r.Reason, "Used 10 paper sheets") || f.quantity(sheets) != 10 || f.number("SELECT count(*)::int FROM items WHERE id=$1", ink) != 0 {
		t.Fatal(r)
	}
}

func TestIntegrationWritingPackHTTP(t *testing.T) {
	c := newChoiceTable(t, "warlock", 1, 10, 0)
	confirmChoiceOnce(t, c, game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: "a"}, [2]string{"items", "INSERT"})
	find := func(slug string) uuid.UUID {
		var id uuid.UUID
		c.must(testPool.QueryRow(t.Context(), `SELECT id FROM items WHERE player_character_id=$1 AND campaign_id=$2 AND properties->>'srd521_id'=$3`, c.actor, c.campaign, slug).Scan(&id))
		return id
	}
	c.confirm(c.request(game.ActionIntent{Kind: srd521.ItemUse, EntryID: find("scholars-pack").String() + ":unpack"}, uuid.Nil))
	paper := find("parchment")
	call := campaignActionHTTP(t, c)
	if strings.Count(call("GET", "/character/inventory", "", 200), `"can_write":true`) != 1 {
		t.Fatal("inventory")
	}
	p, err := c.engine().PreviewWriting(engine.WithActor(t.Context(), c.actor), c.campaign, paper, 10)
	c.must(err)
	var browser game.ActionPreview
	c.must(json.Unmarshal([]byte(call("GET", "/character/action-preview?actor_id="+c.actor.String()+"&kind=item-use&entry_id="+paper.String()+":write-10", "", 200)), &browser))
	if !p.Available || !browser.Available || browser.ExpectedRevision != p.ExpectedRevision || browser.Intent != p.Intent {
		t.Fatal(p.Reason, browser.Reason)
	}
	req := engine.PreparedAction{ActionID: uuid.New(), Intent: p.Intent, ExpectedRevision: p.ExpectedRevision}
	bad := req
	bad.Intent.ActorID = uuid.New()
	c.refused(bad, engine.ErrActionRefresh)
	raw, err := json.Marshal(req)
	c.must(err)
	for range 2 {
		if !strings.Contains(call("POST", "/action/confirm", string(raw), 200), "about 2500") {
			t.Fatal("receipt")
		}
	}
	if strings.Contains(call("GET", "/character/inventory", "", 200), `"can_write":true`) {
		t.Fatal("spent paper")
	}
}
