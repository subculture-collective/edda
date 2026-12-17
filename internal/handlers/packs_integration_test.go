//go:build integration

package handlers_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestIntegrationEquipmentPacks(t *testing.T) {

	for _, slug := range []string{"burglars-pack", "diplomats-pack", "dungeoneers-pack", "entertainers-pack", "explorers-pack", "priests-pack", "scholars-pack"} {
		f := newThiefTable(t, 5, true)
		id := f.item("Label", `{"srd521_id":"`+slug+`"}`, false)
		f.exec("UPDATE items SET rarity='common' WHERE id=$1", id)
		entry := id.String() + ":unpack"
		got := f.itemOnce(srd521.ItemUse, entry, nil, [2]string{"items", "DELETE"}, [2]string{"items", "INSERT"}, [2]string{"session_logs", "INSERT"})
		if got.Unpacked == nil || got.Unpacked.Identity != srd521.EquipmentIdentityForSlug(slug) {
			t.Fatal(slug, got)
		}
		for _, child := range got.Unpacked.Contents {
			var count int
			f.must(testPool.QueryRow(t.Context(), `SELECT count(*) FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND properties->>'srd521_id'=$3 AND quantity=$4 AND properties#>>'{srd521_acquisition,unit}'=$5 AND NOT equipped`, f.campaign, f.actor, child.Item, child.Quantity, child.Unit).Scan(&count))
			if count != 1 {
				t.Fatal(child)
			}
		}
		if f.previewIntent(game.ActionIntent{Kind: srd521.ItemUse, EntryID: entry}).Available {
			t.Fatal("consumed pack remains available")
		}
	}
}

func TestIntegrationEquipmentPackInventory(t *testing.T) {
	c := newClassTable(t, "fighter1.json", 1, 12, 0, nil)
	c.item("Legacy", "misc", "{}", false)
	c.item("Worn", "misc", `{"srd521_id":"explorers-pack"}`, true)
	c.item("Fine", "misc", `{"srd521_id":"clothes-fine"}`, true)
	id := c.item("Trade", "misc", `{"srd521_item":"srd-5.2.1:content/items/explorers-pack/variant/standard"}`, false)
	call := campaignActionHTTP(t, c)
	raw := call("GET", "/character/inventory", "", 200)
	if strings.Count(raw, `"can_unpack":true`) != 1 || !strings.Contains(raw, "required-for-admission") {
		t.Fatal(raw)
	}

	path := "/character/action-preview?actor_id=" + c.actor.String() + "&kind=item-use&entry_id=" + id.String() + ":unpack"
	var preview game.ActionPreview
	c.must(json.Unmarshal([]byte(call("GET", path, "", 200)), &preview))
	if !preview.Available {
		t.Fatal(preview.Reason)
	}
	body, err := json.Marshal(engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: preview.ExpectedRevision, Intent: preview.Intent})
	c.must(err)
	call("POST", "/action/confirm", string(body), 200)
	saved := campaignSnapshot(t, c.campaign)
	call("POST", "/action/confirm", string(body), 200)
	raw = call("GET", "/character/inventory", "", 200)
	if strings.Contains(raw, "can_unpack") || !strings.Contains(raw, "backpack") || saved != campaignSnapshot(t, c.campaign) {
		t.Fatal("reload or retry changed inventory")
	}
}

func TestIntegrationEquipmentPackStack(t *testing.T) {
	f := newThiefTable(t, 9, true)
	id := f.item("Stack", `{"srd521_id":"explorers-pack"}`, false)
	f.exec("UPDATE items SET rarity='common',quantity=2 WHERE id=$1", id)
	entry := id.String() + ":unpack"
	f.itemOnce(srd521.ItemUse, entry, nil, [2]string{"items", "UPDATE"})
	var n int
	f.must(testPool.QueryRow(t.Context(), "SELECT quantity FROM items WHERE id=$1", id).Scan(&n))
	if n != 1 {
		t.Fatal(n)
	}
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.refused(game.ActionIntent{Kind: srd521.ItemUse, EntryID: entry}, "outside encounters")
}

func TestIntegrationWarlockScholarsPack(t *testing.T) {
	c := newChoiceTable(t, "warlock", 1, 10, 0)
	a := game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: "a"}
	p, err := c.engine().PreviewCreationChoice(engine.WithActor(t.Context(), c.actor), c.campaign, "a")
	c.must(err)
	if p == nil || !p.Available || p.Intent.Kind != a.Kind {
		t.Fatalf("terminal choice: %+v", p)
	}
	creation := confirmChoiceOnce(t, c, a, [2]string{"items", "INSERT"})
	if creation.GoldPieces != 15 {
		t.Fatalf("expected 15 GP and no pack purchase: %+v", creation)
	}
	var pack, sourceBook uuid.UUID
	c.must(testPool.QueryRow(t.Context(), `SELECT id FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND properties->>'srd521_id'='scholars-pack'`, c.campaign, c.actor).Scan(&pack))
	c.must(testPool.QueryRow(t.Context(), `SELECT id FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND properties->>'srd521_id'='book-occult-lore' AND quantity=1`, c.campaign, c.actor).Scan(&sourceBook))
	preview, err := c.engine().PreviewPack(engine.WithActor(t.Context(), c.actor), c.campaign, pack)
	c.must(err)
	if preview == nil || !preview.Available {
		t.Fatalf("terminal unpack: %+v", preview)
	}
	intent := game.ActionIntent{Kind: srd521.ItemUse, EntryID: pack.String() + ":unpack"}
	request := c.request(intent, uuid.Nil)
	call := campaignActionHTTP(t, c)
	path := "/character/action-preview?actor_id=" + c.actor.String() + "&kind=item-use&entry_id=" + intent.EntryID
	var browser game.ActionPreview
	c.must(json.Unmarshal([]byte(call("GET", path, "", 200)), &browser))
	if !browser.Available || browser.ExpectedRevision != preview.ExpectedRevision {
		t.Fatalf("authenticated browser preview: %+v", browser)
	}
	if request.ExpectedRevision != preview.ExpectedRevision {
		t.Fatalf("expected shared HTTP and terminal revision: %+v", preview)
	}
	c.rollsBack(request, nil, [2]string{"items", "DELETE"}, [2]string{"items", "INSERT"}, [2]string{"session_logs", "INSERT"})
	// Competing action IDs still unpack just once.
	ch := make(chan error, 2)
	competing := request
	competing.ActionID = uuid.New()
	for _, r := range []engine.PreparedAction{request, competing} {
		e := c.engine()
		go func() { _, err := e.ConfirmAction(t.Context(), c.campaign, r); ch <- err }()
	}
	if (<-ch == nil) == (<-ch == nil) {
		t.Fatal("expected one unpack winner")
	}
	var receiptID string
	c.must(testPool.QueryRow(t.Context(), `SELECT properties#>>'{srd521_acquisition,receipt}' FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND properties->>'srd521_id'='book'`, c.campaign, c.actor).Scan(&receiptID))
	if receiptID != request.ActionID.String() && receiptID != competing.ActionID.String() {
		t.Fatalf("child of unknown receipt %q", receiptID)
	}
	if receiptID == competing.ActionID.String() {
		request = competing
	}
	after := characterItems(t, c.campaign)
	got := receiptAs[srd521.ItemReceipt](t, c.confirm(request))
	if got.Unpacked == nil || len(got.Unpacked.Contents) != 8 || !slices.Equal(after, characterItems(t, c.campaign)) {
		t.Fatalf("pack replay: %+v", got)
	}
	want := map[string]int{"backpack": 1, "book": 1, "ink": 1, "ink-pen": 1, "lamp": 1, "oil": 10, "parchment": 10, "tinderbox": 1}
	var gold, packCount, books, occultCount int
	c.must(testPool.QueryRow(t.Context(), `SELECT COALESCE(sum((properties->>'srd521_gold')::int),0),count(*) FILTER (WHERE id=$2),COALESCE(sum(quantity) FILTER (WHERE properties->>'srd521_id' IN ('book','book-occult-lore')),0),count(*) FILTER (WHERE id=$3 AND NOT (properties ? 'srd521_acquisition')) FROM items WHERE campaign_id=$1`, c.campaign, pack, sourceBook).Scan(&gold, &packCount, &books, &occultCount))
	if gold != 15 || packCount != 0 || books != 2 || occultCount != 1 {
		t.Fatalf("gold=%d pack=%d books=%d occult=%d", gold, packCount, books, occultCount)
	}
	for _, item := range got.Unpacked.Contents {
		if want[item.Item] != item.Quantity {
			t.Fatalf("unexpected contents: %+v", got.Unpacked.Contents)
		}
		delete(want, item.Item)
	}
	if len(want) != 0 {
		t.Fatalf("missing items %v", want)
	}
}
