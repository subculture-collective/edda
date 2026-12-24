//go:build integration

package handlers_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

const (
	sacredFlameScroll = "srd-5.2.1:content/items/spell-scroll/variant/cantrip/spell/sacred-flame"
	sanctuaryScroll   = "srd-5.2.1:content/items/spell-scroll/variant/level-1/spell/sanctuary"
	revivifyScroll    = "srd-5.2.1:content/items/spell-scroll/variant/level-3/spell/revivify"
	calligraphers     = "Calligrapher’s Supplies"
)

// scribeFixture is a Cleric of level with Wisdom 16 and these spells
// prepared: the same casting entitlement the preparation owner uses.
func scribeFixture(t *testing.T, level int, tool string, skills []string, pouch string, spells ...string) *coinFixture {
	t.Helper()
	stats, err := json.Marshal(map[string]any{"srd521": map[string]any{
		"class": "cleric", "skills": skills, "armor": "none", "hit_dice": level,
		"abilities": map[string]int{"strength": 10, "dexterity": 12, "constitution": 14, "intelligence": 10, "wisdom": 16, "charisma": 10},
		"features":  map[string]any{"profile": srd521.FeatureFixtureProfile, "isolated_entitlement": true, "armor_class": 14},
		"casting": map[string]any{"verbal": true, "somatic": true, "focus": true, "spell_cohort": map[string]any{
			"profile": srd521.ClericCastProfile, "isolated_entitlement": true, "spells": spells, "slots": []int{0, 0, 0, 0, 0, 0, 0, 0, 0}}},
	}, "srd521_creation": map[string]any{"tool": tool}})
	if err != nil {
		t.Fatal(err)
	}
	f := newCoinFixture(t, stats, pouch)
	f.scribeLevel(level)
	return f
}

func (f *coinFixture) scribeLevel(level int) {
	f.t.Helper()
	hp := 10 + (level-1)*7
	_, err := testPool.Exec(f.ctx, `UPDATE player_characters SET level=$2,hp=$3,max_hp=$3,experience=$4,stats=jsonb_set(stats,'{srd521,hit_dice}',to_jsonb($2::int)) WHERE id=$1`, f.actor, level, hp, classLevelXP[level])
	f.must(err)
}

func (f *coinFixture) prepareSpells(spells ...string) {
	f.t.Helper()
	list, err := json.Marshal(slices.Concat([]string{}, spells))
	f.must(err)
	_, err = testPool.Exec(f.ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,spell_cohort,spells}',$2::jsonb) WHERE id=$1`, f.actor, string(list))
	f.must(err)
}

// scribed is the one scroll of the spell the actor completed.
func (f *coinFixture) scribed(spell string) (id uuid.UUID, scribe srd521.ScribeValues) {
	f.t.Helper()
	var raw []byte
	var rarity, kind string
	var quantity int
	f.must(testPool.QueryRow(f.ctx, `SELECT id,rarity,item_type,quantity,properties FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND NOT equipped AND properties->'srd521_scroll'->>'spell'=$3`, f.campaign, f.actor, spell).Scan(&id, &rarity, &kind, &quantity, &raw))
	var p struct {
		ID     string              `json:"srd521_id"`
		Item   string              `json:"srd521_item"`
		Scroll srd521.ScrollFacts  `json:"srd521_scroll"`
		Scribe srd521.ScribeValues `json:"srd521_scroll_scribe"`
	}
	f.must(json.Unmarshal(raw, &p))
	if p.ID != srd521.SpellScrollID || p.Item != srd521.ScrollVariant(p.Scroll.Level) || kind != "consumable" || quantity != 1 || (rarity == "common") != (p.Scroll.Level < 2) {
		f.t.Fatalf("scroll row: %s %s %d %s", rarity, kind, quantity, raw)
	}
	return id, p.Scribe
}

// once confirms a request under rollback at each stage, a race with itself and
// a replay, and refuses another payload under its action ID.
func (f *coinFixture) once(request engine.PreparedAction, other engine.PreparedAction, stages ...string) {
	f.t.Helper()
	f.rollsBack(request, stages...)
	if _, errs := f.race(request, request); errs[0] != nil && errs[1] != nil {
		f.t.Fatalf("race: %v", errs)
	}
	done := f.snapshot()
	f.confirm(request)
	if f.snapshot() != done {
		f.t.Fatal("the replay wrote")
	}
	other.ActionID = request.ActionID
	f.refused(other, engine.ErrActionIDConflict)
}

// #2117: a level 5 Cleric with Arcana scribes Sanctuary in one day for 25 GP.
// The shard is needed and kept, and the scroll keeps the scribe's own values.
func TestIntegrationClericScribesSanctuary(t *testing.T) {
	f := scribeFixture(t, 5, "Smith's Tools", []string{"arcana", "religion"}, `{"srd521_gold":24}`, srd521.SacredFlameSpell, srd521.SanctuarySpell)
	f.unavailable(startQuery(sanctuaryScroll, "25gp"), "the holding has 24 GP")
	f.setPouch(`{"srd521_gold":60}`)
	for product, reason := range map[string]string{
		"srd-5.2.1:content/items/spell-scroll/variant/level-2/spell/sanctuary": "at its own level, 1",
		"srd-5.2.1:content/items/spell-scroll/variant/level-2/spell/aid":       "the scribing coverage spike (#2122)",
		"srd-5.2.1:content/items/spell-scroll/variant/level-4":                 "the scribing coverage spike (#2122)",
		"srd-5.2.1:content/items/spell-scroll/variant/level-1/spell/sanctum":   "No SRD 5.2.1 spell list names that spell",
		revivifyScroll: "does not have Revivify prepared",
	} {
		f.unavailable(startQuery(product, "25gp"), reason)
	}
	// Another character's preparation, and an assistant, scribe nothing.
	helper := f.crafter("Bren", calligraphers)
	f.unavailable(startQuery(sanctuaryScroll, "25gp", "assistants", helper.String()), "takes no assistant")
	cleric := f.actor
	f.actor = helper
	f.unavailable(startQuery(sanctuaryScroll, "25gp"), "needs a Cleric's own preparation")
	f.actor = cleric

	p := f.ready(startQuery(sanctuaryScroll, "25gp"))
	if options := strings.Join(p.Options, " "); !strings.Contains(options, "pay 25 GP once") || !strings.Contains(options, "1 workday of 8 hours") || !strings.Contains(options, "It is not used up.") {
		t.Fatalf("start preview: %s", options)
	}
	start := f.request(p, uuid.Nil)
	tampered := start
	tampered.Intent.EntryID = sacredFlameScroll
	f.refused(tampered, engine.ErrActionRefresh)
	f.once(start, tampered, craftStartStages...)
	f.wantHolding(srd521.Coins{GP: 35})
	project := f.craftProject(start.ActionID)

	// A Component Pouch and a shard packed away are not the shard at hand.
	f.unavailable(workQuery(project, 1, 8), "completing the scroll needs a shard of glass from a mirror at hand")
	f.item("Component Pouch", "misc", `{"srd521_id":"component-pouch"}`, true, 1)
	f.unavailable(workQuery(project, 1, 8), "completing the scroll needs a shard of glass from a mirror at hand")
	// A ruling covers no last workday, and this project's one day is its last.
	f.craftRuling(sanctuaryScroll, srd521.RulingWorkdayWithoutComponents, "true")
	f.unavailable(workQuery(project, 1, 8), "completing the scroll needs a shard of glass from a mirror at hand")
	shard := f.item("Shard of glass", "misc", `{"srd521_id":"mirror-shard"}`, false, 1)

	f.unavailable(workQuery(project, 1, 7), "exactly 8 hours")
	stale := f.craftReady(workQuery(project, 1, 8))
	f.prepareSpells(srd521.SacredFlameSpell)
	f.refused(stale, engine.ErrActionRefresh)
	f.unavailable(workQuery(project, 1, 8), "does not have Sanctuary prepared")
	f.prepareSpells(srd521.SacredFlameSpell, srd521.SanctuarySpell)

	p = f.ready(workQuery(project, 1, 8))
	if options := strings.Join(p.Options, " "); !strings.Contains(options, "save DC 14, spell attack bonus +6 and level 5 for good") {
		t.Fatalf("workday preview: %s", options)
	}
	last := f.request(p, uuid.Nil)
	conflicting := last
	conflicting.Intent.Craft = &game.CraftSelection{Day: 1, Hours: 7}
	f.once(last, conflicting, append([]string{"INSERT items"}, craftDayStages...)...)
	scroll, values := f.scribed(srd521.SanctuarySpell)
	if values != (srd521.ScribeValues{Spell: srd521.SanctuarySpell, Class: "cleric", Level: 5, SaveDC: 14, AttackBonus: 6}) {
		t.Fatalf("saved values: %+v", values)
	}
	if n := f.count(`SELECT quantity FROM items WHERE id=$1`, shard); n != 1 {
		t.Fatalf("the shard was used up: %d", n)
	}
	f.unavailable(workQuery(project, 1, 8), "already complete")
	f.wantHolding(srd521.Coins{GP: 35})

	// The scribe's later level and Wisdom rewrite nothing on the scroll.
	f.scribeLevel(11)
	_, err := testPool.Exec(f.ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,abilities,wisdom}','20') WHERE id=$1`, f.actor)
	f.must(err)
	if again, kept := f.scribed(srd521.SanctuarySpell); again != scroll || kept != values {
		t.Fatalf("the saved values changed: %+v", kept)
	}
	// The scroll is cast from among the reader's spells, so using it as an item uses
	// nothing up, and the reader sees the scribe's values rather than the printed 13
	// and +5.
	p = f.preview(coinQuery(srd521.ItemUse, scroll.String()))
	if options := strings.Join(p.Options, " "); p.Available || !strings.Contains(p.Reason, "Choose Sanctuary among your spells") || !strings.Contains(options, "save DC 14, attack bonus +6") {
		t.Fatalf("reading Sanctuary: %+v", p)
	}
	if _, kept := f.scribed(srd521.SanctuarySpell); kept != values {
		t.Fatalf("a refused reading changed the scroll: %+v", kept)
	}
	f.omits(f.history(), sanctuaryScroll, "mirror", "save_dc", "holding", "25 GP", srd521.RulingWorkdayWithoutComponents)
}

// #2117: without Arcana, Calligrapher's Supplies carry the proficiency. They
// must be in the inventory or assigned by the GM.
func TestIntegrationClericScribesSacredFlameWithSupplies(t *testing.T) {
	f := scribeFixture(t, 5, "Smith's Tools", []string{"insight", "religion"}, `{"srd521_gold":60}`, srd521.SacredFlameSpell)
	f.unavailable(startQuery(sacredFlameScroll, "15gp"), "no recorded proficiency in Arcana or with Calligrapher’s Supplies")
	_, err := testPool.Exec(f.ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_creation,tool}',to_jsonb($2::text)) WHERE id=$1`, f.actor, calligraphers)
	f.must(err)
	f.unavailable(startQuery(sacredFlameScroll, "15gp"), "does not carry Calligrapher’s Supplies")

	// By a GM ruling.
	f.craftRuling(sacredFlameScroll, srd521.RulingAssignedTool, `"`+srd521.CalligraphersSuppliesIdentity+`"`)
	ruled := f.startCraft(startQuery(sacredFlameScroll, "15gp"))
	f.work(ruled, 1)
	if _, values := f.scribed(srd521.SacredFlameSpell); values != (srd521.ScribeValues{Spell: srd521.SacredFlameSpell, Class: "cleric", Level: 5, SaveDC: 14, AttackBonus: 6}) {
		t.Fatalf("saved values: %+v", values)
	}
	// The ruling covered that project only.
	f.unavailable(startQuery(sacredFlameScroll, "15gp"), "does not carry Calligrapher’s Supplies")

	// With the supplies in the inventory, on every workday.
	supplies := f.item(calligraphers, "misc", `{"srd521_item":"`+srd521.CalligraphersSuppliesIdentity+`"}`, false, 1)
	f.setDay(2)
	own := f.startCraft(startQuery(sacredFlameScroll, "15gp"))
	f.setDay(3)
	f.unavailable(workQuery(own, 2, 8), "Record a scribing workday on the current campaign day")
	stale := f.craftReady(workQuery(own, 3, 8))
	_, err = testPool.Exec(f.ctx, `DELETE FROM items WHERE id=$1`, supplies)
	f.must(err)
	f.refused(stale, engine.ErrActionRefresh)
	f.unavailable(workQuery(own, 3, 8), "does not carry Calligrapher’s Supplies")
	f.item(calligraphers, "misc", `{"srd521_item":"`+srd521.CalligraphersSuppliesIdentity+`"}`, false, 1)
	f.work(own, 3)
	f.wantHolding(srd521.Coins{GP: 30})
	if n := f.count(`SELECT count(*) FROM items WHERE campaign_id=$1 AND properties->'srd521_scroll'->>'spell'='sacred-flame'`, f.campaign); n != 2 {
		t.Fatalf("%d scrolls", n)
	}
	f.omits(f.history(), srd521.RulingAssignedTool, sacredFlameScroll, "15 GP")
}

// #2117: Revivify takes five days and 150 GP. Preparation is checked every day,
// and the diamond leaves only in the transaction that completes the scroll.
func TestIntegrationClericScribesRevivify(t *testing.T) {
	f := scribeFixture(t, 5, "Smith's Tools", []string{"arcana", "religion"}, `{"srd521_gold":150}`, srd521.RevivifySpell)
	cheap := f.item("Diamond", "misc", `{"srd521_id":"diamond","value_gp":299}`, false, 1)
	project := f.startCraft(startQuery(revivifyScroll, "150gp"))
	f.wantHolding(srd521.Coins{})
	// A diamond worth 299 GP is not the component.
	f.unavailable(workQuery(project, 1, 8), "you do not have a diamond worth 300 GP or more at hand")
	// The GM lets the first day count without it.
	f.craftRuling(revivifyScroll, srd521.RulingWorkdayWithoutComponents, "true")
	first := f.craftReady(workQuery(project, 1, 8))
	f.rollsBack(first, append([]string{"UPDATE srd521_crafting_rulings"}, craftDayStages...)...)
	f.confirm(first)
	diamond := f.item("Large diamond", "misc", `{"srd521_id":"diamond","value_gp":300}`, false, 1)
	diamonds := func() int { return f.count(`SELECT COALESCE(sum(quantity),0) FROM items WHERE id=$1`, diamond) }
	for day := 2; day <= 3; day++ {
		f.setDay(day)
		f.work(project, day)
	}
	f.setDay(4)
	f.prepareSpells(srd521.SacredFlameSpell)
	f.unavailable(workQuery(project, 4, 8), "does not have Revivify prepared")
	f.prepareSpells(srd521.RevivifySpell)
	f.work(project, 4)
	if diamonds() != 1 {
		t.Fatal("the diamond left before completion")
	}

	f.setDay(5)
	// Without the diamond the last day is refused, ruling or not.
	_, err := testPool.Exec(f.ctx, `UPDATE items SET properties=jsonb_set(properties,'{value_gp}','299') WHERE id=$1`, diamond)
	f.must(err)
	f.unavailable(workQuery(project, 5, 8), "completing the scroll needs a diamond worth 300 GP or more at hand")
	_, err = testPool.Exec(f.ctx, `UPDATE items SET properties=jsonb_set(properties,'{value_gp}','300') WHERE id=$1`, diamond)
	f.must(err)
	last := f.craftReady(workQuery(project, 5, 8))
	conflicting := last
	conflicting.Intent.Craft = &game.CraftSelection{Day: 4, Hours: 8}
	f.once(last, conflicting, append([]string{"INSERT items"}, craftDayStages...)...)
	if diamonds() != 0 || f.count(`SELECT quantity FROM items WHERE id=$1`, cheap) != 1 {
		t.Fatal("completion uses up exactly the diamond worth 300 GP")
	}
	if _, values := f.scribed(srd521.RevivifySpell); values != (srd521.ScribeValues{Spell: srd521.RevivifySpell, Class: "cleric", Level: 5, SaveDC: 14, AttackBonus: 6}) {
		t.Fatalf("saved values: %+v", values)
	}
	f.setDay(6)
	f.unavailable(workQuery(project, 6, 8), "already complete")
	if n := f.count(`SELECT count(*) FROM srd521_crafting_workdays WHERE project_id=$1 AND hours=8`, project); n != 5 {
		t.Fatalf("%d workdays", n)
	}
	f.omits(f.history(), "diamond", "Diamond", revivifyScroll, "150 GP", srd521.RulingWorkdayWithoutComponents)
}
