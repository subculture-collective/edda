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

func TestIntegrationToolUtilize(t *testing.T) {
	f := newThiefTable(t, 9, true)
	id := f.item("Other label", `{"srd521_id":"thieves-tools"}`, false)
	f.exec("UPDATE items SET rarity='common' WHERE id=$1", id)
	for _, s := range []string{"0", "3", "01", "1:fast-hands", "1:unpack"} {
		if f.previewIntent(game.ActionIntent{Kind: srd521.ItemUse, EntryID: id.String() + ":utilize-" + s}).Available {
			t.Fatal(s)
		}
	}
	r := f.itemOnce(srd521.ItemUse, id.String()+":utilize-1", []int{1}, [2]string{"session_logs", "INSERT"}, [2]string{"campaigns", "UPDATE"})
	sheet := f.sheet()
	if r.Task != "pick-lock" || r.Utilize == nil || r.Utilize.DC == nil || *r.Utilize.DC != 15 || r.Utilize.Total != 10+sheet.Proficiency.Value+sheet.Abilities["dexterity"].Modifier.Value || r.Utilize.ReliableTalent == nil {
		t.Fatalf("%+v %+v", r, r.Utilize)
	}
}
func TestIntegrationToolUtilizeHTTP(t *testing.T) {
	c := newClassTable(t, "fighter1.json", 1, 12, 0, nil)
	id := c.item("Smith", "misc", `{"srd521_item":"srd-5.2.1:content/items/smiths-tools/variant/standard"}`, false)
	c.item("Smith’s Tools", "misc", "{}", false)
	call := campaignActionHTTP(t, c)
	raw := call("GET", "/character/inventory", "", 200)
	if strings.Count(raw, "tool_tasks") != 1 || !strings.Contains(raw, "DC 20") {
		t.Fatal(raw)
	}
	path := "/character/action-preview?actor_id=" + c.actor.String() + "&kind=item-use&entry_id=" + id.String() + ":utilize-1"
	before := campaignSnapshot(t, c.campaign)
	var preview game.ActionPreview
	c.must(json.Unmarshal([]byte(call("GET", path, "", 200)), &preview))
	if !preview.Available || before != campaignSnapshot(t, c.campaign) {
		t.Fatal(preview.Reason)
	}
	request := engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: preview.ExpectedRevision, Intent: preview.Intent}
	body, err := json.Marshal(request)
	c.must(err)
	call("POST", "/action/confirm", string(body), 200)
	saved := campaignSnapshot(t, c.campaign)
	call("POST", "/action/confirm", string(body), 200)
	if saved != campaignSnapshot(t, c.campaign) {
		t.Fatal("rerolled")
	}
	c.exec("DELETE FROM items WHERE id=$1", id)
	request.ActionID = uuid.New()
	body, err = json.Marshal(request)
	c.must(err)
	call("POST", "/action/confirm", string(body), 409)
}

func TestIntegrationToolUtilizeRefusesPackedTools(t *testing.T) {
	c := newClassTable(t, "fighter1.json", 1, 12, 0, nil)
	bag := c.item("Backpack", "misc", bought(srd521.BackpackIdentity), false)
	tool := c.item("Smith's Tools", "misc", bought(itemVariant("smiths-tools", "standard")), false)
	e := c.engine()
	c.must(e.DeclareBackpackVolume(t.Context(), c.campaign, testUserID, c.actor, tool, 200))
	utilize := game.ActionIntent{Kind: srd521.ItemUse, EntryID: tool.String() + ":utilize-1"}
	old := c.request(utilize, uuid.Nil)
	pack := game.ActionIntent{Kind: srd521.BackpackStore, EntryID: bag.String(), Load: &game.LoadSelection{Items: []uuid.UUID{tool}}}
	c.confirm(c.request(pack, uuid.Nil))
	before := campaignSnapshot(t, c.campaign)
	p := c.prepare(utilize)
	if p.Available || !strings.Contains(p.Reason, "container") {
		t.Fatalf("packed Utilize: available=%t reason=%q", p.Available, p.Reason)
	}
	c.refused(old, engine.ErrActionRefresh)
	if campaignSnapshot(t, c.campaign) != before {
		t.Fatal("refusal changed state")
	}
	pack.Load.Items = nil
	c.confirm(c.request(pack, uuid.Nil))
	req := c.request(utilize, uuid.Nil)
	first := c.confirm(req, 13)
	if !strings.Contains(first.Narrative, "vs DC 20") || c.confirm(req).TurnNumber != first.TurnNumber {
		t.Fatal(first.Narrative)
	}
}
