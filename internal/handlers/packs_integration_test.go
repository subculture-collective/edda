//go:build integration

package handlers_test

import (
	"encoding/json"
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
