//go:build integration

package handlers_test

import (
	"encoding/json"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"strings"
	"testing"
)

func arcanaCraftStats(t *testing.T, tool string, trained bool) []byte {
	t.Helper()
	var stats map[string]any
	if err := json.Unmarshal(craftStats(t, tool), &stats); err != nil {
		t.Fatal(err)
	}
	b := stats["srd521"].(map[string]any)
	if trained {
		skills := b["skills"].([]any)
		skills[0] = "arcana"
		b["skills"] = skills
	}
	out, err := json.Marshal(stats)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestIntegrationMagicCraftingPotion(t *testing.T) {
	f := newCoinFixture(t, arcanaCraftStats(t, "Herbalism Kit", true), `{"srd521_gold":0,"srd521_pp":50}`)
	product := srd521.ResistancePotionIdentity
	f.item("Herbalism Kit", "misc", `{"srd521_item":"`+srd521.HerbalismKitIdentity+`"}`, false, 1)
	f.unavailable(startQuery(product, "10pp"), "raw materials")
	f.craftRuling(product, srd521.RulingMaterialAvailability, "true")
	f.unavailable(startQuery(product, "9pp"), "must equal the price")
	start := f.craftReady(startQuery(product, "10pp"))
	f.rollsBack(start, craftStartStages...)
	p, err := f.engine().PreviewCraftAction(engine.WithActor(f.ctx, f.actor), f.campaign, game.ActionIntent{Kind: srd521.CraftStart, EntryID: product, Coins: &srd521.CoinTender{Paid: srd521.Coins{PP: 10}}})
	f.must(err)
	if p.ExpectedRevision != start.ExpectedRevision || !p.Available {
		t.Fatalf("TUI preview %+v", p)
	}
	_, errs := f.race(start, start)
	if errs[0] != nil && errs[1] != nil {
		t.Fatalf("race: %v", errs)
	}
	project := f.craftProject(start.ActionID)
	f.wantHolding(srd521.Coins{PP: 40})
	before := f.snapshot()
	f.confirm(start)
	if f.snapshot() != before {
		t.Fatal("start replay wrote")
	}
	f.setDay(5)
	for day := 1; day <= 4; day++ {
		f.work(project, day)
	}
	if f.crafted(product) != 0 {
		t.Fatal("created before completion")
	}
	last := f.craftReady(workQuery(project, 5, 8))
	f.rollsBack(last, append([]string{"INSERT items"}, craftDayStages...)...)
	_, errs = f.race(last, last)
	if errs[0] != nil && errs[1] != nil {
		t.Fatalf("race: %v", errs)
	}
	before = f.snapshot()
	f.confirm(last)
	if before != f.snapshot() {
		t.Fatal("replay wrote")
	}
	if n := f.count(`SELECT count(*) FROM items WHERE campaign_id=$1 AND properties->>'srd521_item'=$2 AND rarity='uncommon' AND NOT equipped AND NOT properties ? 'srd521_id'`, f.campaign, product); n != 1 {
		t.Fatalf("created %d", n)
	}
	f.omits(f.history(), "100 GP", "raw-material-availability", "holding")
	if p := f.preview(workQuery(project, 5, 8)); p.Available || !strings.Contains(p.Reason, "already complete") {
		t.Fatalf("completed preview %+v", p)
	}
}

func TestIntegrationMagicCraftingPlate(t *testing.T) {
	f := newCoinFixture(t, arcanaCraftStats(t, "Smith’s Tools", true), `{"srd521_gold":0,"srd521_pp":1000}`)
	f.item("Smith’s Tools", "misc", `{"srd521_item":"`+srd521.SmithsToolsIdentity+`"}`, false, 1)
	product := srd521.PlusOnePlateIdentity
	f.craftRuling(product, srd521.RulingMaterialAvailability, "true")
	f.unavailable(startQuery(product, "200pp"), "exactly one owned, unequipped Plate Armor")
	helper := f.character(f.campaign, "Bren", arcanaCraftStats(t, "Smith’s Tools", true))
	novice := f.character(f.campaign, "Novice", arcanaCraftStats(t, "Smith’s Tools", false))
	f.unavailable(startQuery(product, "350pp", "assistants", novice.String()), "Arcana proficiency")
	if options := strings.Join(f.ready(startQuery(product, "350pp", "assistants", helper.String())).Options, " "); !strings.Contains(options, "25 workdays") {
		t.Fatal(options)
	}
	// Make the existing Plate Armor via the real nonmagical ledger: 75
	// assisted days. The item and its completion receipt are not forged.
	f.craftRuling(srd521.PlateArmorIdentity, srd521.RulingMaterialAvailability, "true")
	project := f.startCraft(startQuery(srd521.PlateArmorIdentity, "75pp", "assistants", helper.String()))
	f.setDay(75)
	for day := 1; day <= 75; day++ {
		f.work(project, day)
	}
	var original uuid.UUID
	f.must(testPool.QueryRow(f.ctx, `SELECT item_id FROM srd521_crafting_projects WHERE id=$1`, project).Scan(&original))
	start := f.craftReady(startQuery(product, "200pp", "assistants", helper.String()))
	f.rollsBack(start, append([]string{"DELETE items"}, craftStartStages...)...)
	f.confirm(start)
	if f.count(`SELECT count(*) FROM items WHERE id=$1`, original) != 0 {
		t.Fatal("incorporated armor survived")
	}
	f.wantHolding(srd521.Coins{PP: 725})
	magic := f.craftProject(start.ActionID)
	if n := f.count(`SELECT required_days FROM srd521_crafting_projects WHERE id=$1`, magic); n != 25 {
		t.Fatalf("days %d", n)
	}
	f.setDay(100)
	for i := 76; i <= 100; i++ {
		f.work(magic, i)
	}
	if n := f.count(`SELECT count(*) FROM items WHERE campaign_id=$1 AND properties->>'srd521_item'=$2 AND properties->>'srd521_base'=$3 AND rarity='rare' AND NOT equipped`, f.campaign, product, srd521.PlateArmorIdentity); n != 1 {
		t.Fatalf("created %d", n)
	}
	// Buying the base is independent of the crafted path. A bought ordinary
	// armor cannot substitute for a ledger-made one.
	bought := f.item("Plate Armor", "armor", `{"srd521_item":"`+srd521.PlateArmorIdentity+`"}`, false, 1)
	f.craftRuling(product, srd521.RulingMaterialAvailability, "true")
	f.unavailable(startQuery(product, "200pp"), "exactly one owned, unequipped Plate Armor")
	f.unavailable(startQuery(product, "199pp"), "must equal the price")
	cash := f.craftReady(startQuery(product, "350pp"))
	f.rollsBack(cash, craftStartStages...)
	f.confirm(cash)
	f.wantHolding(srd521.Coins{PP: 375})
	if f.count(`SELECT count(*) FROM items WHERE id=$1`, bought) != 1 {
		t.Fatal("cash path consumed the held armor")
	}
}

func TestIntegrationMagicCraftingWand(t *testing.T) {
	// The same isolated Cleric casting entitlement used by the preparation owner.
	stats := `{"srd521":{"class":"cleric","skills":["arcana","religion"],"armor":"none","hit_dice":1,
 "abilities":{"strength":10,"dexterity":12,"constitution":14,"intelligence":10,"wisdom":16,"charisma":10},
 "features":{"profile":"class-feature-isolated-v1","isolated_entitlement":true,"armor_class":14},
 "casting":{"verbal":true,"somatic":true,"focus":true,"spell_cohort":{"profile":"cleric-cast-isolated-v1","isolated_entitlement":true,"spells":["detect-magic"],"slots":[0,0,0,0,0,0,0,0,0]}}},
 "srd521_creation":{"tool":"Woodcarver’s Tools"}}`
	var v map[string]any
	if err := json.Unmarshal([]byte(stats), &v); err != nil {
		t.Fatal(err)
	}
	v["srd521"].(map[string]any)["features"].(map[string]any)["profile"] = srd521.FeatureFixtureProfile
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	f := newCoinFixture(t, raw, `{"srd521_gold":0,"srd521_pp":50}`)
	_, err = testPool.Exec(f.ctx, `UPDATE player_characters SET hp=10,max_hp=10 WHERE id=$1`, f.actor)
	f.must(err)
	product := srd521.MagicDetectionWandIdentity
	f.item("Woodcarver’s Tools", "misc", `{"srd521_item":"`+srd521.WoodcarversToolIdentity+`"}`, false, 1)
	materialEngine, dice := f.materialEngine(75)
	f.must(materialEngine.SetSettlement(f.ctx, f.campaign, testUserID, game.Settlement{LocationID: f.market, Class: "city"}))
	check, err := materialEngine.RecordCraftRuling(f.ctx, f.campaign, testUserID, f.materialRequest(product))
	f.must(err)
	if check.MaterialCheck == nil || !check.MaterialCheck.Available || dice.calls.Load() != 1 {
		t.Fatal("wand material check", check)
	}
	project := f.startCraft(startQuery(product, "20pp"))
	first := f.craftReady(workQuery(project, 1, 8))
	f.rollsBack(first, craftDayStages...)
	_, errs := f.race(first, first)
	if errs[0] != nil && errs[1] != nil {
		t.Fatalf("wand day race %v", errs)
	}
	before := f.snapshot()
	f.confirm(first)
	if f.snapshot() != before {
		t.Fatal("wand day replay wrote")
	}
	f.setDay(3)
	f.unavailable(workQuery(project, 2, 8), "earlier Detect Magic preparation cannot be verified")
	stale := f.craftReady(workQuery(project, 3, 8))
	_, err = testPool.Exec(f.ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,spell_cohort,spells}','[]') WHERE id=$1`, f.actor)
	f.must(err)
	f.refused(stale, engine.ErrActionRefresh)
	f.unavailable(workQuery(project, 3, 8), "Detect Magic prepared")
	_, err = testPool.Exec(f.ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,spell_cohort,spells}','["detect-magic"]') WHERE id=$1`, f.actor)
	f.must(err)
	for i := 3; i <= 11; i++ {
		f.setDay(i)
		f.work(project, i)
	}
	if n := f.count(`SELECT count(*) FROM items WHERE campaign_id=$1 AND properties->>'srd521_item'=$2 AND rarity='uncommon' AND NOT equipped AND NOT properties ? 'srd521_id'`, f.campaign, product); n != 1 {
		t.Fatalf("wand count %d", n)
	}
}
