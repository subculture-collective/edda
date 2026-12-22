//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"github.com/go-chi/chi/v5"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/charmbracelet/log"
	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/internal/world"
	"git.subcult.tv/subculture-collective/edda/pkg/api"
)

// buildCleric creates a Human Acolyte Cleric through the startup route.
func (tt *trinketTable) buildCleric(concept, background, equipment string) (int, []byte) {
	tt.t.Helper()
	class := strings.TrimPrefix(concept, "human ")
	request := api.WorldBuildRequest{Name: "Equipment creation", RulesVersion: "srd-5.2.1", Profile: &api.CampaignProfile{Genre: "fantasy", Tone: "hopeful", Themes: []string{}}, CharacterProfile: &api.CharacterProfile{Name: "Mara", Concept: concept, Background: background, RulesChoices: &world.RulesChoices{Origin: "Human", Class: class, Background: background, Equipment: equipment}}, RulesMode: "crunch"}
	data, err := json.Marshal(request)
	if err != nil {
		tt.t.Fatal(err)
	}
	return tt.serve(&trinketWorld{}, http.MethodPost, "/campaigns/start/world", string(data))
}

func characterItems(t *testing.T, campaign uuid.UUID) []string {
	t.Helper()
	rows, err := testPool.Query(context.Background(), `SELECT name||' x'||quantity||' '||item_type||CASE WHEN equipped THEN ' worn ' ELSE ' ' END||properties::text FROM items WHERE campaign_id=$1 AND player_character_id IS NOT NULL ORDER BY 1`, campaign)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	items := []string{}
	for rows.Next() {
		var item string
		if err := rows.Scan(&item); err != nil {
			t.Fatal(err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return items
}

func TestIntegrationClericCreationStartingEquipment(t *testing.T) {
	acolyte := []string{"Calligrapher's Supplies x1 misc {}", "Parchment (10) x10 misc {}", "Prayer Book x1 misc {}", "Robe x1 misc {}", "Holy Symbol x1 misc {}"}
	for choice, want := range map[string]struct {
		items      []string
		armorClass int
	}{
		"":  {append(slices.Clone(acolyte), `Coin Pouch (118 GP) x1 misc {"srd521_gold": 118}`), 11},
		"b": {append(slices.Clone(acolyte), `Coin Pouch (118 GP) x1 misc {"srd521_gold": 118}`), 11},
		"a": {append(slices.Clone(acolyte),
			`Chain Shirt x1 armor worn {"srd521_id": "chain-shirt"}`,
			`Shield x1 armor worn {"srd521_id": "shield"}`,
			`Mace x1 weapon {"srd521_id": "mace"}`,
			`Holy Symbol x1 misc {"srd521_id": "holy-symbol"}`,
			`Priest's Pack x1 misc {"srd521_id": "priests-pack"}`,
			`Coin Pouch (15 GP) x1 misc {"srd521_gold": 15}`), 16},
	} {
		tt := newTrinketTable(t, 1)
		status, body := tt.buildCleric("human cleric", "Acolyte", choice)
		var response api.WorldBuildResponse
		if status != http.StatusOK || json.Unmarshal(body, &response) != nil {
			t.Fatalf("%q: %d %s", choice, status, body)
		}
		campaign, err := uuid.Parse(response.Campaign.ID)
		if err != nil {
			t.Fatal(err)
		}
		slices.Sort(want.items)
		got := characterItems(t, campaign)
		slices.Sort(got)
		if !slices.Equal(got, want.items) {
			t.Fatalf("%q items:\n%s", choice, strings.Join(got, "\n"))
		}
		var stats []byte
		var level, hp, maxHP, xp int
		var actor uuid.UUID
		if err := testPool.QueryRow(context.Background(), `SELECT id,stats,level,hp,max_hp,experience FROM player_characters WHERE campaign_id=$1`, campaign).Scan(&actor, &stats, &level, &hp, &maxHP, &xp); err != nil {
			t.Fatal(err)
		}
		sheet, err := srd521.Project(stats, level, hp, maxHP, xp)
		if err != nil || sheet.Defenses["armor-class"].Value != want.armorClass {
			t.Fatalf("%q sheet: %v %+v", choice, err, sheet)
		}
		// Creation is the only grant: a created character is offered no more.
		owner, pc, err := game.ReadActionSnapshot(context.Background(), testPool, campaign, actor, tt.user, false)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range []string{"a", "b"} {
			prepared, err := game.PrepareStoredAction(context.Background(), testPool, owner, pc, game.ActionIntent{ActorID: actor, Kind: srd521.ChooseStartingEquipment, EntryID: entry}, false)
			if err != nil || prepared.Preview.Available {
				t.Fatalf("%q offered %s again: %v %+v", choice, entry, err, prepared.Preview)
			}
		}
		if choice != "a" {
			continue
		}
		// The Shield still comes off while the chain shirt stays on.
		var shield uuid.UUID
		if err := testPool.QueryRow(context.Background(), `SELECT id FROM items WHERE campaign_id=$1 AND name='Shield'`, campaign).Scan(&shield); err != nil {
			t.Fatal(err)
		}
		prepared, err := game.PrepareStoredAction(context.Background(), testPool, owner, pc, game.ActionIntent{ActorID: actor, Kind: srd521.EquipmentRemove, EntryID: shield.String()}, false)
		if err != nil || !prepared.Preview.Available || prepared.Equipment.ACBefore != 16 || prepared.Equipment.ACAfter != 14 {
			t.Fatalf("shield removal: %v %+v", err, prepared.Preview)
		}
	}

	// A refused choice creates nothing.
	for name, tc := range map[string]struct{ concept, background, equipment string }{
		"unknown package": {"human cleric", "Acolyte", "c"},
		"both packages":   {"human cleric", "Acolyte", "a,b"},
		"Fighter package": {"human fighter", "Soldier", "a"},
	} {
		tt := newTrinketTable(t, 1)
		if status, body := tt.buildCleric(tc.concept, tc.background, tc.equipment); status != http.StatusBadRequest || tt.campaigns() != 0 {
			t.Fatalf("%s: %d %s", name, status, body)
		}
	}
}

// newChoiceTable stores the isolated creation choice fixture for a class.
func newChoiceTable(t *testing.T, class string, level, hp, xp int) *classTable {
	t.Helper()
	return newClassTable(t, "creation_choice.json", level, hp, xp, func(b map[string]any) { b["class"] = class })
}

func choiceReceipt(t *testing.T, result *engine.TurnResult) srd521.CreationChoiceReceipt {
	t.Helper()
	var payload struct {
		Receipt srd521.CreationChoiceReceipt `json:"receipt"`
	}
	if len(result.AppliedToolCalls) != 1 || result.AppliedToolCalls[0].Tool != "srd_creation_choice" || json.Unmarshal(result.AppliedToolCalls[0].Result, &payload) != nil {
		t.Fatalf("receipt: %+v", result)
	}
	return payload.Receipt
}

// confirmChoiceOnce previews, rolls back at each write, confirms, replays and
// refuses every other way to take the choice again.
func confirmChoiceOnce(t *testing.T, c *classTable, intent game.ActionIntent, stages ...[2]string) srd521.CreationChoiceReceipt {
	t.Helper()
	before := campaignSnapshot(t, c.campaign)
	items := characterItems(t, c.campaign)
	request := c.request(intent, uuid.Nil)
	if campaignSnapshot(t, c.campaign) != before || !slices.Equal(characterItems(t, c.campaign), items) {
		t.Fatalf("%s: the preview wrote", intent.EntryID)
	}
	c.rollsBack(request, nil, append(stages, [2]string{"player_characters", "UPDATE"}, [2]string{"turn_attempts", "INSERT"}, [2]string{"session_logs", "INSERT"})...)
	if !slices.Equal(characterItems(t, c.campaign), items) {
		t.Fatalf("%s: a rollback kept items", intent.EntryID)
	}
	result := c.confirm(request)
	receipt := choiceReceipt(t, result)
	saved, granted := campaignSnapshot(t, c.campaign), characterItems(t, c.campaign)
	replay := c.confirm(request)
	if replay.TurnNumber != result.TurnNumber || choiceReceipt(t, replay).Reason != receipt.Reason || campaignSnapshot(t, c.campaign) != saved || !slices.Equal(characterItems(t, c.campaign), granted) {
		t.Fatalf("%s replay: %+v", intent.EntryID, replay)
	}
	conflict := request
	conflict.Intent.EntryID = "other"
	c.refused(conflict, engine.ErrActionIDConflict)
	again := request
	again.ActionID = uuid.New()
	c.refused(again, engine.ErrActionRefresh)
	if preview := c.prepare(intent); preview.Available {
		t.Fatalf("%s offered twice: %+v", intent.EntryID, preview)
	}
	// Starting equipment can open the background's Magic Initiate.
	if sheet := c.sheet(); slices.ContainsFunc(sheet.CreationChoices, func(o srd521.CreationChoice) bool { return o.EntryID != "background/magic-initiate" }) {
		t.Fatalf("%s still open: %+v", intent.EntryID, sheet.CreationChoices)
	}
	var kept bool
	c.must(testPool.QueryRow(context.Background(), `SELECT stats->'custom'->>'keep'='7' FROM player_characters WHERE id=$1`, c.actor).Scan(&kept))
	if !kept {
		t.Fatalf("%s: unrelated JSON lost", intent.EntryID)
	}
	return receipt
}

func TestIntegrationStartingEquipmentChoice(t *testing.T) {
	for class, hp := range map[string]int{"barbarian": 14, "druid": 10, "fighter": 12, "ranger": 12, "rogue": 10, "sorcerer": 8, "warlock": 10, "wizard": 8} {
		ids := srd521.StartingEquipmentIDs(class)
		for _, id := range ids {
			c := newChoiceTable(t, class, 1, hp, 0)
			if sheet := c.sheet(); len(sheet.CreationChoices) != len(ids) {
				t.Fatalf("%s sheet: %+v", class, sheet.CreationChoices)
			}
			pack, ok := srd521.StartingEquipmentPackage(class, id)
			if !ok {
				t.Fatalf("%s %s", class, id)
			}
			intent := game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: id}
			receipt := confirmChoiceOnce(t, c, intent, [2]string{"items", "INSERT"})
			if receipt.GoldPieces != pack.Gold || !slices.Equal(receipt.Items, pack.Items) {
				t.Fatalf("%s %s: %+v", class, id, receipt)
			}
			var records, units, gold, worn int
			c.must(testPool.QueryRow(context.Background(), `SELECT count(*),COALESCE(sum(quantity),0),COALESCE(sum((properties->>'srd521_gold')::int),0),count(*) FILTER (WHERE equipped) FROM items WHERE campaign_id=$1`, c.campaign).Scan(&records, &units, &gold, &worn))
			want := 1
			for _, item := range pack.Items {
				want += item.Quantity
			}
			if records != len(pack.Items)+1 || units != want || gold != pack.Gold || worn != 0 {
				t.Fatalf("%s %s: records=%d units=%d gold=%d worn=%d", class, id, records, units, gold, worn)
			}
			// The other packages are gone with the one taken.
			for _, other := range ids {
				if preview := c.prepare(game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: other}); other != id && preview.Available {
					t.Fatalf("%s offered two: %+v", class, preview)
				}
			}
		}
	}
	// A character that already holds coins is not given a second coin record.
	c := newChoiceTable(t, "barbarian", 1, 14, 0)
	c.item("Purse", "misc", `{"srd521_gold":3}`, false)
	if preview := c.prepare(game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: "a"}); preview.Available {
		t.Fatalf("second coin record offered: %+v", preview)
	}
}

func TestIntegrationSubclassChoice(t *testing.T) {
	for class, want := range map[string]struct {
		hp      int
		id      string
		grants  []string
		foreign string
	}{
		"barbarian": {32, "berserker", []string{"frenzy"}, "life-domain"},
		"bard":      {24, "college-of-lore", []string{"bonus-proficiencies", "cutting-words"}, "berserker"},
		"cleric":    {24, "life-domain", []string{"disciple-of-life", "life-domain-spells", "preserve-life"}, "circle-of-the-land"},
		"druid":     {24, "circle-of-the-land", []string{"circle-of-the-land-spells", "lands-aid"}, "college-of-lore"},
		"fighter":   {28, "champion", []string{"improved-critical", "remarkable-athlete"}, "thief"},
		"ranger":    {28, "hunter", []string{"hunters-lore", "hunters-prey"}, "berserker"},
		"rogue":     {24, "thief", []string{"fast-hands", "second-story-work"}, "berserker"},
		"sorcerer":  {20, "draconic-sorcery", []string{"draconic-resilience", "draconic-spells"}, "evoker"},
		"warlock":   {24, "fiend-patron", []string{"dark-ones-blessing", "fiend-spells"}, "thief"},
		"wizard":    {20, "evoker", []string{"evocation-savant", "potent-cantrip"}, "draconic-sorcery"},
	} {
		c := newChoiceTable(t, class, 3, want.hp, 900)
		for _, entry := range []string{"", "unsupported-subclass", want.foreign} {
			if preview := c.prepare(game.ActionIntent{Kind: srd521.ChooseSubclass, EntryID: entry}); preview.Available {
				t.Fatalf("%s offered %q: %+v", class, entry, preview)
			}
		}
		receipt := confirmChoiceOnce(t, c, game.ActionIntent{Kind: srd521.ChooseSubclass, EntryID: want.id})
		grants := []string{}
		for _, feature := range want.grants {
			grants = append(grants, "srd-5.2.1:character/feature/"+class+"/"+want.id+"/"+feature)
		}
		if !slices.Equal(receipt.GrantIDs, grants) || len(characterItems(t, c.campaign)) != 0 {
			t.Fatalf("%s: %+v", class, receipt)
		}
		if sheet := c.sheet(); class == "sorcerer" && (sheet.MaxHP.Value != want.hp+3 || sheet.HP.Value != want.hp || !strings.Contains(receipt.Reason, "3 maximum HP")) {
			t.Fatalf("Draconic Resilience: %+v %+v", sheet.MaxHP, sheet.HP)
		}
		if sheet := c.sheet(); len(sheet.Capabilities) != len(grants)+1 {
			t.Fatalf("%s capabilities: %+v", class, sheet.Capabilities)
		}
	}
}

func TestIntegrationBlessedStrikesAndElementalFuryChooseOnlyOne(t *testing.T) {
	for _, want := range []struct {
		class, kind, chosen, other, foreign string
	}{
		{"cleric", srd521.ChooseBlessedStrikes, "divine-strike", "potent-spellcasting", "primal-strike"},
		{"cleric", srd521.ChooseBlessedStrikes, "potent-spellcasting", "divine-strike", "primal-strike"},
		{"druid", srd521.ChooseElementalFury, "primal-strike", "potent-spellcasting", "divine-strike"},
	} {
		c := newChoiceTable(t, want.class, 7, 52, 23000)
		if sheet := c.sheet(); len(sheet.CreationChoices) != 2 {
			t.Fatalf("%s sheet: %+v", want.class, sheet.CreationChoices)
		}
		// Nothing but the class's own two options is offered, and a list is not an option.
		for _, entry := range []string{"", want.foreign, want.chosen + "," + want.other} {
			if preview := c.prepare(game.ActionIntent{Kind: want.kind, EntryID: entry}); preview.Available {
				t.Fatalf("%s offered %q: %+v", want.class, entry, preview)
			}
		}
		if preview := c.prepare(game.ActionIntent{Kind: srd521.ChooseSubclass, EntryID: want.chosen}); preview.Available {
			t.Fatalf("%s took a power option as a subclass: %+v", want.class, preview)
		}
		receipt := confirmChoiceOnce(t, c, game.ActionIntent{Kind: want.kind, EntryID: want.chosen})
		if receipt.Choice != want.chosen || len(receipt.GrantIDs) != 0 || !strings.Contains(receipt.Reason, "Only this option is active") {
			t.Fatalf("%s receipt: %+v", want.class, receipt)
		}
		// Only the chosen option is saved, and the other one stays unavailable.
		if preview := c.prepare(game.ActionIntent{Kind: want.kind, EntryID: want.other}); preview.Available {
			t.Fatalf("%s offered the second option: %+v", want.class, preview)
		}
		sheet := c.sheet()
		if len(sheet.Capabilities) != 1 || sheet.Capabilities[0].Playable || !strings.HasSuffix(strings.ReplaceAll(strings.ToLower(sheet.Capabilities[0].Label), " ", "-"), want.chosen) {
			t.Fatalf("%s capabilities: %+v", want.class, sheet.Capabilities)
		}
	}
}

func TestIntegrationCreationChoiceConcurrentConfirmationsCommitOnce(t *testing.T) {
	c := newChoiceTable(t, "ranger", 1, 12, 0)
	concurrentCreation(t, c)
}

func concurrentCreation(t *testing.T, c *classTable) {
	t.Helper()
	first := c.request(game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: "a"}, uuid.Nil)
	second := c.request(game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: "b"}, uuid.Nil)
	engines := []*engine.Engine{c.engine(), c.engine()}
	errs := make([]error, 2)
	var wait sync.WaitGroup
	for i, request := range []engine.PreparedAction{first, second} {
		wait.Add(1)
		go func() {
			defer wait.Done()
			_, errs[i] = engines[i].ConfirmAction(context.Background(), c.campaign, request)
		}()
	}
	wait.Wait()
	var attempts, coins int
	c.must(testPool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM turn_attempts WHERE campaign_id=$1),(SELECT count(*) FROM items WHERE campaign_id=$1 AND properties ? 'srd521_gold')`, c.campaign).Scan(&attempts, &coins))
	if (errs[0] == nil) == (errs[1] == nil) || attempts != 1 || coins != 1 {
		t.Fatalf("attempts=%d coins=%d errors=%v", attempts, coins, errs)
	}
}

// newMonkChoiceTable is a level 1 Monk whose proficient tool is tool.
func newMonkChoiceTable(t *testing.T, tool string) *classTable {
	t.Helper()
	return newClassTable(t, "creation_choice.json", 1, 10, 0, func(b map[string]any) {
		b["class"] = "monk"
		if tool != "" {
			b["creation_choices"].(map[string]any)["tool"] = tool
		}
	})
}

func TestIntegrationMonkStartingEquipmentHoldsTheProficientTool(t *testing.T) {
	c := newMonkChoiceTable(t, "smiths-tools")
	sheet := c.sheet()
	if len(sheet.CreationChoices) != 2 || sheet.CreationChoices[0].Tool != "smiths-tools" || !strings.Contains(sheet.CreationChoices[0].Label, "Smith's Tools") {
		t.Fatalf("sheet: %+v", sheet.CreationChoices)
	}
	receipt := confirmChoiceOnce(t, c, game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: "a"}, [2]string{"items", "INSERT"})
	pack, _ := srd521.StartingEquipmentFor("monk", "a", "smiths-tools")
	if receipt.GoldPieces != 11 || !slices.Equal(receipt.Items, pack.Items) || len(receipt.Items) != 4 {
		t.Fatalf("receipt: %+v", receipt)
	}
	var records, units, gold, worn int
	c.must(testPool.QueryRow(context.Background(), `SELECT count(*),COALESCE(sum(quantity),0),COALESCE(sum((properties->>'srd521_gold')::int),0),count(*) FILTER (WHERE equipped) FROM items WHERE campaign_id=$1`, c.campaign).Scan(&records, &units, &gold, &worn))
	// Spear 1, Dagger 5, the tool and the pack, and the coin record.
	if records != 5 || units != 1+5+1+1+1 || gold != 11 || worn != 0 {
		t.Fatalf("records=%d units=%d gold=%d worn=%d", records, units, gold, worn)
	}
	var tool int
	c.must(testPool.QueryRow(context.Background(), `SELECT count(*) FROM items WHERE campaign_id=$1 AND properties->>'srd521_id'='smiths-tools' AND name='Smith''s Tools'`, c.campaign).Scan(&tool))
	if tool != 1 {
		t.Fatalf("tool records: %d", tool)
	}

	// Package B is gold only, and a Monk with no recorded tool is offered B alone.
	b := newMonkChoiceTable(t, "lute")
	if got := confirmChoiceOnce(t, b, game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: "b"}, [2]string{"items", "INSERT"}); got.GoldPieces != 50 || len(got.Items) != 0 {
		t.Fatalf("package B: %+v", got)
	}
	n := newMonkChoiceTable(t, "")
	if sheet := n.sheet(); len(sheet.CreationChoices) != 1 || sheet.CreationChoices[0].EntryID != "b" {
		t.Fatalf("no tool: %+v", sheet.CreationChoices)
	}
	if preview := n.prepare(game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: "a"}); preview.Available {
		t.Fatalf("package A without a tool: %+v", preview)
	}
	// A package that names another tool, or both packages, is not offered.
	for _, entry := range []string{"a:lute", "a+b", "c", ""} {
		if preview := c.prepare(game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: entry}); preview.Available {
			t.Fatalf("%q was offered: %+v", entry, preview)
		}
	}
}

func TestIntegrationOriginProvenance(t *testing.T) {
	facts := []srd521.CreationGrant{
		{Kind: "skill", ID: "perception", Source: "species", SourceID: "isolated/species/1"},
		{Kind: "skill", ID: "perception", Source: "background", SourceID: "isolated/background/1"},
		{Kind: "language", ID: "elvish", Source: "language", SourceID: "isolated/language/1"},
		{Kind: "language", ID: "elvish", Source: "class", SourceID: "isolated/class/1"},
	}
	for _, mode := range []string{"replay", "concurrent"} {
		t.Run(mode, func(t *testing.T) {
			c := newClassTable(t, "creation_choice.json", 1, 14, 0, func(b map[string]any) {
				b["creation_choices"].(map[string]any)["pending_grants"] = facts
			})
			if c.sheet().Skills["perception"].Value != 0 {
				t.Fatal("pending facts applied")
			}
			if mode == "concurrent" {
				concurrentCreation(t, c)
			} else {
				receipt := confirmChoiceOnce(t, c, game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: "a"}, [2]string{"items", "INSERT"})
				data, err := json.Marshal(receipt)
				if err != nil || strings.Contains(string(data), "isolated/") {
					t.Fatal("private grant in receipt or invalid receipt")
				}
			}
			var data []byte
			c.must(testPool.QueryRow(context.Background(), "SELECT stats->'srd521'->'creation_choices' FROM player_characters WHERE id=$1", c.actor).Scan(&data))
			var f srd521.CreationChoiceFixture
			c.must(json.Unmarshal(data, &f))
			if len(f.PendingGrants) != 0 || !slices.Equal(f.Grants, facts) {
				t.Fatalf("saved sources: %+v", f)
			}
			if got := c.sheet().Skills["perception"].Value; got != 2 {
				t.Fatalf("reloaded Perception = %d", got)
			}
			f.Grants = f.WithoutSource("isolated/background/1")
			if !slices.Equal(f.Grants, []srd521.CreationGrant{facts[0], facts[2], facts[3]}) {
				t.Fatal("removed unrelated grants")
			}
			// Replace only fixture state, as a trusted owner would. No player removal command.
			data, err := json.Marshal(f)
			c.must(err)
			_, err = testPool.Exec(context.Background(), "UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,creation_choices}',$1::jsonb) WHERE id=$2", data, c.actor)
			c.must(err)
			if got := c.sheet().Skills["perception"].Value; got != 2 {
				t.Fatalf("remaining species proficiency = %d", got)
			}
		})
	}
}

func TestIntegrationOriginRolls(t *testing.T) {
	c := newClassTable(t, "creation_choice.json", 1, 14, 0, func(b map[string]any) {
		b["creation_choices"].(map[string]any)["origin"] = srd521.OriginRecord{Version: "5.2.1", Background: "soldier"}
	})
	read := func() srd521.OriginRecord {
		var data []byte
		c.must(testPool.QueryRow(context.Background(), "SELECT stats->'srd521'->'creation_choices'->'origin' FROM player_characters WHERE id=$1", c.actor).Scan(&data))
		var record srd521.OriginRecord
		c.must(json.Unmarshal(data, &record))
		return record
	}
	choose := func(entry string, dice ...int) {
		t.Helper()
		before := campaignSnapshot(t, c.campaign)
		request := c.request(game.ActionIntent{Kind: srd521.ChooseOrigin, EntryID: entry}, uuid.Nil)
		if before != campaignSnapshot(t, c.campaign) {
			t.Fatal("preview wrote")
		}
		c.rollsBack(request, dice, [2]string{"player_characters", "UPDATE"}, [2]string{"turn_attempts", "INSERT"}, [2]string{"session_logs", "INSERT"})
		result := c.confirm(request, dice...)
		saved := campaignSnapshot(t, c.campaign)
		replay := c.confirm(request)
		if result.TurnNumber != replay.TurnNumber || saved != campaignSnapshot(t, c.campaign) || choiceReceipt(t, replay).Choice != "" {
			t.Fatal("replayed or disclosed private choice")
		}
		conflict := request
		conflict.Intent.EntryID = "language-orc"
		c.refused(conflict, engine.ErrActionIDConflict)
	}
	choose("roll-language", 9)
	choose("roll-language", 10)
	if got := read().History; !slices.Equal(got, []srd521.LanguageStep{{Language: "Halfling", Roll: 10}, {Language: "Halfling", Roll: 11}}) {
		t.Fatalf("duplicate roll: %+v", got)
	}
	choose("language-dwarvish")
	if c.prepare(game.ActionIntent{Kind: srd521.ChooseOrigin, EntryID: "roll-language"}).Available {
		t.Fatal("third extra language")
	}
	choose("roll-abilities", slices.Repeat([]int{0, 2, 4, 5}, 6)...)
	// Reconnect through fresh HTTP and trusted TUI reads.
	lines := c.sheet().OriginResults
	if len(lines) != 9 || !strings.Contains(lines[1], "repeat") || !strings.Contains(lines[2], "→ 14") {
		t.Fatal(lines)
	}
	e := c.engine()
	private, err := e.OriginResults(engine.WithActor(context.Background(), c.actor), c.campaign)
	if err != nil || !slices.Equal(private, lines) {
		t.Fatal(private, err)
	}
	other := newChoiceTable(t, "barbarian", 1, 14, 0)
	for _, pair := range [][2]uuid.UUID{{other.actor, c.campaign}, {c.actor, other.campaign}, {other.actor, other.campaign}} {
		if got, _ := e.OriginResults(engine.WithActor(context.Background(), pair[0]), pair[1]); len(got) != 0 {
			t.Fatal("foreign results")
		}
	}
	router := chi.NewRouter()
	router.Use(auth.NewNoOpMiddleware(uuid.New()).Authenticate)
	router.Get("/campaigns/{id}/character", (&handlers.CharacterHandlers{Queries: c.queries, Pool: testPool}).GetCharacter)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest("GET", "/campaigns/"+c.campaign.String()+"/character", nil))
	if w.Code != 404 || strings.Contains(w.Body.String(), "Halfling") {
		t.Fatal("unauthorized character read", w.Code)
	}
	var leaked bool
	c.must(testPool.QueryRow(context.Background(), `SELECT EXISTS(SELECT 1 FROM session_logs WHERE campaign_id=$1 AND concat(player_input,llm_response,tool_calls::text) ~* 'Halfling|Dwarvish|origin_results|roll-language|roll-abilities')`, c.campaign).Scan(&leaked))
	if leaked {
		t.Fatal("origin result in public history")
	}
	record := read()
	records, done, err := srd521.CreationLanguages(record.History)
	if err != nil || !done || records[2].Language != "Dwarvish" || !slices.Equal(record.Rolls, slices.Repeat([]int{1, 3, 5, 6}, 6)) {
		t.Fatalf("reload: %+v", record)
	}
	if c.prepare(game.ActionIntent{Kind: srd521.ChooseOrigin, EntryID: "roll-abilities"}).Available {
		t.Fatal("reroll offered")
	}
}

func TestIntegrationOriginAssignment(t *testing.T) {
	c := newClassTable(t, "creation_choice.json", 1, 14, 0, func(b map[string]any) {
		b["creation_choices"].(map[string]any)["origin"] = srd521.OriginRecord{Version: "5.2.1", Background: "soldier"}
	})
	intent := func(entry string) game.ActionIntent {
		return game.ActionIntent{Kind: srd521.ChooseOrigin, EntryID: entry}
	}
	evil := intent("alignment-lawful-evil")
	if c.prepare(evil).Available {
		t.Fatal("unapproved")
	}
	ruling := func(user, actor uuid.UUID, name string, approved bool, want int) {
		t.Helper()
		logger := log.New(io.Discard)
		h := &handlers.ActionHandlers{Engine: c.engine(), Queries: c.queries, Logger: logger}
		owner := &handlers.CampaignHandlers{Queries: c.queries, Logger: logger}
		router := chi.NewRouter()
		router.Use(auth.NewNoOpMiddleware(user).Authenticate)
		router.Route("/campaigns/{id}", func(r chi.Router) {
			owner.CampaignRoutes(r).Put("/character/alignment-approval", handlers.AnyRulesWrite, h.SetAlignmentApproval)
		})
		body := fmt.Sprintf(`{"actor_id":"%s","alignment":"%s","approved":%t}`, actor, name, approved)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/campaigns/"+c.campaign.String()+"/character/alignment-approval", strings.NewReader(body)))
		if w.Code != want || strings.Contains(w.Body.String(), name) {
			t.Fatalf("ruling: %d %s", w.Code, w.Body.String())
		}
	}
	other := newChoiceTable(t, "barbarian", 1, 14, 0)
	ruling(uuid.New(), c.actor, "Lawful Evil", true, 404)
	ruling(testUserID, other.actor, "Lawful Evil", true, 404)
	ruling(testUserID, c.actor, "Neutral Good", true, 422)
	if c.prepare(evil).Available {
		t.Fatal("refused ruling wrote")
	}
	approve := func() { ruling(testUserID, c.actor, "Lawful Evil", true, 204) }
	approve()
	approve()
	if c.prepare(intent("alignment-neutral-evil")).Available {
		t.Fatal("approval crossed alignments")
	}
	request := c.request(evil, uuid.Nil)
	ruling(testUserID, c.actor, "Lawful Evil", false, 204)
	c.refused(request, engine.ErrActionRefresh)
	approve()
	approved := c.request(evil, uuid.Nil)
	c.rollsBack(approved, nil, [2]string{"player_characters", "UPDATE"}, [2]string{"turn_attempts", "INSERT"}, [2]string{"session_logs", "INSERT"})
	result := c.confirm(approved)
	if c.confirm(approved).TurnNumber != result.TurnNumber {
		t.Fatal("alignment repeated")
	}
	ruling(testUserID, c.actor, "Neutral Evil", true, 404)
	if !slices.Contains(c.sheet().OriginResults, "Alignment: Lawful Evil") {
		t.Fatal("alignment missing on reload")
	}
	var leaked bool
	c.must(testPool.QueryRow(context.Background(), `SELECT EXISTS(SELECT 1 FROM session_logs WHERE campaign_id=$1 AND concat(player_input,llm_response,tool_calls::text) ~* 'approval|evil')`, c.campaign).Scan(&leaked))
	if leaked {
		t.Fatal("private ruling in history")
	}
	raw, err := json.Marshal(result.AppliedToolCalls)
	c.must(err)
	if strings.Contains(strings.ToLower(string(raw)), "evil") || c.prepare(intent("alignment-neutral")).Available {
		t.Fatal("alignment disclosed or reopened")
	}
	for _, id := range []string{"method-standard", "assign-strength-15", "assign-dexterity-14", "assign-constitution-10", "assign-intelligence-8", "assign-wisdom-13", "assign-charisma-12"} {
		c.confirm(c.request(intent(id), uuid.Nil))
	}
	final := c.request(intent("increase-strength-2-dexterity-1"), uuid.Nil)
	c.rollsBack(final, nil, [2]string{"player_characters", "UPDATE"}, [2]string{"session_logs", "INSERT"})
	c.confirm(final)
	c.confirm(final)
	sheet := c.sheet()
	if sheet.MaxHP.Value != 12 || sheet.HP.Value != 12 || sheet.Abilities["strength"].Modifier.Value != 3 || sheet.Abilities["dexterity"].Modifier.Value != 2 {
		t.Fatal("wrong adjusted projection")
	}
}

func TestIntegrationOriginConcurrent(t *testing.T) {
	c := newClassTable(t, "creation_choice.json", 1, 14, 0, func(b map[string]any) {
		b["creation_choices"].(map[string]any)["origin"] = srd521.OriginRecord{Version: "5.2.1", Background: "sage"}
	})
	var requests []engine.PreparedAction
	for _, id := range []string{"language-orc", "language-elvish"} {
		requests = append(requests, c.request(game.ActionIntent{Kind: srd521.ChooseOrigin, EntryID: id}, uuid.Nil))
	}
	errs := make(chan error, 2)
	for _, request := range requests {
		e := c.engine()
		go func() { _, err := e.ConfirmAction(context.Background(), c.campaign, request); errs <- err }()
	}
	if (<-errs == nil) == (<-errs == nil) {
		t.Fatal("expected exactly one language confirmation")
	}
	var n int
	c.must(testPool.QueryRow(context.Background(), "SELECT jsonb_array_length(stats#>'{srd521,creation_choices,origin,languages}') FROM player_characters WHERE id=$1", c.actor).Scan(&n))
	if n != 2 {
		t.Fatalf("expected Common plus one grant, got %d", n)
	}
}

func TestIntegrationOriginDescriptiveRecords(t *testing.T) {
	c := newClassTable(t, "creation_choice.json", 1, 14, 0, func(b map[string]any) {
		b["creation_choices"].(map[string]any)["origin"] = srd521.OriginRecord{Version: "5.2.1", Background: "soldier"}
	})
	before := c.sheet()
	for _, id := range []string{"language-dwarvish", "language-elvish", "alignment-neutral-good"} {
		req := c.request(game.ActionIntent{Kind: srd521.ChooseOrigin, EntryID: id}, uuid.Nil)
		if c.confirm(req).TurnNumber != c.confirm(req).TurnNumber {
			t.Fatal("repeated", id)
		}
	}
	after := c.sheet()
	if !slices.Equal(after.OriginResults, []string{"Languages (communicate, read and write): Common, Dwarvish, Elvish", "Alignment: Neutral Good"}) {
		t.Fatal(after.OriginResults)
	}
	if after.MaxHP.Value != before.MaxHP.Value {
		t.Fatal("changed hp")
	}
	for name, a := range before.Abilities {
		if after.Abilities[name].Modifier.Value != a.Modifier.Value {
			t.Fatal("changed ability", name)
		}
	}
}

func backgroundTable(t *testing.T) *classTable {
	return newClassTable(t, "feat_selection.json", 1, 12, 0, func(b map[string]any) {
		f := b["feat_selection"].(map[string]any)
		delete(f, "background")
		f["background_choice"] = map[string]string{"version": "5.2.1"}
	})
}

func TestIntegrationBackgroundPackages(t *testing.T) {
	for _, name := range []string{"acolyte", "criminal", "sage", "soldier"} {
		for _, id := range []string{"a", "b"} {
			t.Run(name+"/"+id, func(t *testing.T) {
				c := backgroundTable(t)
				before := c.sheet()
				if len(before.CreationChoices) != 14 {
					t.Fatalf("menu: %d", len(before.CreationChoices))
				}
				entry := "background/" + name + "/" + id
				set := ""
				if name == "soldier" {
					set = "dragonchess"
					entry += "/" + set
				}
				pack, ok := srd521.ResolveBackgroundPackage(name, id, set)
				if !ok {
					t.Fatal(entry)
				}
				ctx := engine.WithActor(context.Background(), c.actor)
				preview, err := c.engine().PreviewCreationChoice(ctx, c.campaign, entry)
				c.must(err)
				if preview == nil || !preview.Available || !strings.Contains(preview.Options[0], pack.Equipment.Summary()) || len(characterItems(t, c.campaign)) != 0 {
					t.Fatalf("preview %+v", preview)
				}
				req := c.request(preview.Intent, uuid.Nil)
				if entry == "background/soldier/a/dragonchess" {
					c.rollsBack(req, nil, [2]string{"player_characters", "UPDATE"}, [2]string{"items", "INSERT"}, [2]string{"turn_attempts", "INSERT"}, [2]string{"session_logs", "INSERT"})
				}
				turn := c.confirm(req)
				if c.confirm(req).TurnNumber != turn.TurnNumber {
					t.Fatal("retry")
				}
				conflict := req
				conflict.Intent.EntryID = "background/invalid"
				c.refused(conflict, engine.ErrActionIDConflict)
				got := characterItems(t, c.campaign)
				want := []string{fmt.Sprintf("Coin Pouch (%d GP) x1 misc {\"srd521_gold\": %d}", pack.Equipment.Gold, pack.Equipment.Gold)}
				for _, item := range pack.Equipment.Items {
					want = append(want, fmt.Sprintf("%s x%d %s {\"srd521_id\": %q}", item.Name, item.Quantity, item.ItemType, item.ID))
				}
				slices.Sort(want)
				slices.Sort(got)
				if !slices.Equal(got, want) {
					t.Fatalf("items %v want %v", got, want)
				}
				after := c.sheet()
				if len(after.OriginResults) != 1 || after.OriginResults[0] != preview.Options[0] || c.prepare(preview.Intent).Available {
					t.Fatal("reload", after.OriginResults)
				}
				if len(after.FeatGrants) == 0 || after.FeatGrants[0].Grant != "background" {
					t.Fatal("missing feat")
				}
				if _, list, nested := strings.Cut(pack.Feat, "/"); nested {
					if len(after.FeatGrants[0].Compose) != 1 || !strings.Contains(after.FeatGrants[0].Compose[0], "list="+list+"+") {
						t.Fatal("wrong list")
					}
				} else if after.FeatGrants[0].Feat != pack.Feat {
					t.Fatal("wrong feat")
				}
				for _, g := range pack.Proficiencies[:2] {
					delta := after.Proficiency.Value
					if name == "soldier" {
						delta = 0
					}
					if after.Skills[g.ID].Value != before.Skills[g.ID].Value+delta {
						t.Fatal("skill", g.ID)
					}
				}
				var leaked bool
				c.must(testPool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM session_logs WHERE campaign_id=$1 AND concat(player_input,llm_response,tool_calls::text) ~* 'soldier|sage|acolyte|criminal|dragonchess')`, c.campaign).Scan(&leaked))
				if leaked {
					t.Fatal("private background disclosed")
				}
			})
		}
	}
}

func TestIntegrationBackgroundCompeting(t *testing.T) {
	c := backgroundTable(t)
	intent := func(entry string) game.ActionIntent {
		return game.ActionIntent{Kind: srd521.ChooseOrigin, EntryID: "background/" + entry}
	}
	for _, bad := range []string{"soldier/a", "soldier/b/other", "sage/a/b", "unknown/b", "acolyte/a/", "criminal/a+b"} {
		if c.prepare(intent(bad)).Available {
			t.Fatal(bad)
		}
	}
	if c.prepare(featIntent("versatile/alert")).Available {
		t.Fatal("bypassed choice")
	}
	requests := []engine.PreparedAction{c.request(intent("criminal/b"), uuid.Nil), c.request(intent("sage/b"), uuid.Nil)}
	errs := make(chan error, 2)
	for _, req := range requests {
		e := c.engine()
		go func() { _, err := e.ConfirmAction(context.Background(), c.campaign, req); errs <- err }()
	}
	if (<-errs == nil) == (<-errs == nil) || len(characterItems(t, c.campaign)) != 1 {
		t.Fatal("expected one commit")
	}
}

func TestIntegrationChampionCompetingChoice(t *testing.T) {
	c := newChoiceTable(t, "fighter", 3, 28, 900)
	first := c.request(game.ActionIntent{Kind: srd521.ChooseSubclass, EntryID: "champion"}, uuid.Nil)
	foreign := first
	foreign.ActionID, foreign.Intent.ActorID = uuid.New(), uuid.New()
	c.refused(foreign, engine.ErrActionRefresh)
	second := first
	second.ActionID = uuid.New()
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i, r := range []engine.PreparedAction{first, second} {
		wg.Go(func() {
			_, errs[i] = c.engine().ConfirmAction(t.Context(), c.campaign, r)
		})
	}
	wg.Wait()
	if (errs[0] == nil) == (errs[1] == nil) {
		t.Fatalf("competing Champion confirmations: %v", errs)
	}
	if errs[0] != nil {
		first = second
	}
	receipt := choiceReceipt(t, c.confirm(first))
	if receipt.Choice != "champion" || receipt.ClassLevel != 3 || len(receipt.GrantIDs) != 2 {
		t.Fatalf("Champion receipt: %+v", receipt)
	}
}
