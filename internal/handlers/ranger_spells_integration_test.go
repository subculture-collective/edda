//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http/httptest"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/config"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/server"
	"github.com/charmbracelet/log"
	"os"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// newRangerEnv is one campaign with an isolated total level 13 Ranger (Wisdom
// +3, proficiency +5: spell save DC 16, spell attack +8) who chose Druidic
// Warrior, an ally Fighter with Armor Class 19 and the helpers the circle
// tests share. The Ranger's slots are 4, 3, 3 and 1.
func newRangerEnv(t *testing.T, name string, spells ...string) *circleEnv {
	t.Helper()
	ctx := context.Background()
	q := statedb.New(testPool)
	e := &circleEnv{t: t, dice: &cohortDice{face: 3}, slots: "[4,3,3,1,0,0,0,0,0]"}
	c, err := q.CreateCampaign(ctx, statedb.CreateCampaignParams{Name: name, RulesVersion: "srd-5.2.1", Status: "active", CreatedBy: dbutil.ToPgtype(testUserID)})
	e.must(err)
	e.campaign = dbutil.FromPgtype(c.ID)
	t.Cleanup(func() { _, _ = testPool.Exec(ctx, `DELETE FROM campaigns WHERE id=$1`, e.campaign) })
	e.must(testPool.QueryRow(ctx, `INSERT INTO locations(campaign_id,name,location_type) VALUES($1,'Thicket','room') RETURNING id`, e.campaign).Scan(&e.location))
	stats := []byte(`{"srd521":{"class":"ranger","abilities":{"strength":10,"dexterity":12,"constitution":14,"intelligence":10,"wisdom":16,"charisma":10},"skills":["survival","stealth","perception"],"armor":"none","hit_dice":13,"casting":{"verbal":true,"somatic":true,"focus":true,"prepared":false,"shield_prepared":false,"slots":0,"spell_cohort":{"profile":"ranger-spell-cohort-isolated-v1","isolated_entitlement":true,"druidic_warrior":true,"spells":` + e.encode(spells) + `,"slots":` + e.slots + `}}},"custom":{"keep":7}}`)
	fighter, err := os.ReadFile("../rules/srd521/testdata/fighter1.json")
	e.must(err)
	e.bram = e.character("Bram", fighter, 1, 12, 0)
	e.mira = e.character("Mira", stats, 13, 108, 120000)
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, e.bram, e.encode(e.targetRuling(5, "none", true)))
	return e
}

// sheetOf is the character's sheet as the sheet endpoint lists it now.
func (e *circleEnv) sheetOf(id uuid.UUID) *srd521.CharacterSheet {
	e.t.Helper()
	pc, err := statedb.New(testPool).GetPlayerCharacterByID(context.Background(), dbutil.ToPgtype(id))
	e.must(err)
	sheet, err := game.ProjectCharacterSheet(context.Background(), testPool, pc)
	e.must(err)
	return sheet
}

// setClock sets the campaign clock to second of the campaign.
func (e *circleEnv) setClock(now int) {
	e.exec(`INSERT INTO campaign_time(campaign_id,day,hour,minute,second) VALUES($1,$2,$3,$4,$5) ON CONFLICT(campaign_id) DO UPDATE SET day=EXCLUDED.day,hour=EXCLUDED.hour,minute=EXCLUDED.minute,second=EXCLUDED.second`, e.campaign, now/86400+1, (now/3600)%24, (now/60)%60, now%60)
}

func (e *circleEnv) slotsLeft() string {
	return e.scalar(`SELECT stats#>>'{srd521,casting,spell_cohort,slots}' FROM player_characters WHERE id=$1`, e.mira)
}

// TestIntegrationRangerCastsTheSharedSpells shows the Ranger casting spells the
// cohort already runs, with its own Wisdom and half-caster slots.
func TestIntegrationRangerCastsTheSharedSpells(t *testing.T) {
	e := newRangerEnv(t, "Ranger shared spells", "cure-wounds", "aid", "fog-cloud", "detect-magic")
	sheet := e.sheetOf(e.mira)
	if srd521.CohortClass(sheet) != "ranger" || sheet.MaxHP.Value != 108 || sheet.Spellcasting.Ability != "wisdom" || sheet.Proficiency.Value != 5 {
		t.Fatalf("sheet: scope=%s hp=%d", sheet.Scope, sheet.MaxHP.Value)
	}
	if got := sheet.Spellcasting.Spells[0].SlotLevels; !slices.Equal(got, []int{1, 2, 3, 4}) {
		t.Fatalf("Cure Wounds slots: %v", got)
	}
	// Cure Wounds heals 2d8 + Wisdom (3 + 3 + 3 = 9) from a level 1 slot; the
	// Ranger's level 5 slot doesn't exist.
	e.exec(`UPDATE player_characters SET hp=50 WHERE id=$1`, e.mira)
	e.unavailable("cure-wounds", 5, "level 5")
	heal := e.cast("cure-wounds", 1, e.mira)
	if heal.Total != 9 || e.scalar(`SELECT hp::text FROM player_characters WHERE id=$1`, e.mira) != "59" || e.slotsLeft() != "[3, 3, 3, 1, 0, 0, 0, 0, 0]" {
		t.Fatalf("Cure Wounds: %+v slots=%s", heal, e.slotsLeft())
	}
	// A fifth cast of level 1 and 2 slots runs out at the Ranger's counts.
	for range 3 {
		e.cast("cure-wounds", 1, e.mira)
	}
	e.unavailable("cure-wounds", 1, "No level 1 spell slot")
	// Aid runs on a level 2 slot: +5 maximum Hit Points for 8 hours.
	if aid := e.cast("aid", 2, e.mira); len(aid.Results) != 1 || e.sheetOf(e.mira).MaxHP.Value != 113 {
		t.Fatalf("Aid: %+v hp=%d", aid, e.sheetOf(e.mira).MaxHP.Value)
	}
	e.refill()
	if e.slotsLeft() != "[4, 3, 3, 1, 0, 0, 0, 0, 0]" {
		t.Fatalf("refill: %s", e.slotsLeft())
	}
}

func TestIntegrationRangerLongstriderBarkskinAndDarkvision(t *testing.T) {
	e := newRangerEnv(t, "Ranger sheet spells", "longstrider", "barkskin", "darkvision")
	base := e.sheetOf(e.mira)
	if base.Defenses["armor-class"].Value != 11 || base.Speed != nil || len(base.Senses) != 0 {
		t.Fatalf("base: ac=%d speed=%v senses=%v", base.Defenses["armor-class"].Value, base.Speed, base.Senses)
	}

	// Longstrider: a level 1 slot touches one creature; a level 2 slot, two.
	e.unavailable("longstrider", 0, "level 1")
	preview := e.prepare(e.spell("longstrider", 1))
	if !preview.Available || preview.MaxTargets != 0 {
		t.Fatalf("level 1 preview: %+v", preview)
	}
	if p := e.prepare(e.spell("longstrider", 2)); p.MaxTargets != 2 || len(p.Targets) != 2 {
		t.Fatalf("level 2 preview: %+v", p)
	}
	before := campaignSnapshot(t, e.campaign)
	e.prepare(e.spell("longstrider", 2))
	if e.dice.calls != 0 || campaignSnapshot(t, e.campaign) != before {
		t.Fatal("a preview wrote or rolled")
	}
	e.cast("longstrider", 1, e.mira)
	e.setClock(28800)
	if sheet := e.sheetOf(e.mira); sheet.Speed == nil || sheet.Speed.Value != 40 || sheet.Speed.Derivation[len(sheet.Speed.Derivation)-1].Label != "Longstrider" {
		t.Fatalf("Speed: %+v", sheet.Speed)
	}
	// A second cast doesn't stack: the same +10 on its own clock.
	e.cast("longstrider", 2, e.mira, e.bram)
	if e.sheetOf(e.mira).Speed.Value != 40 || e.sheetOf(e.bram).Speed.Value != 40 {
		t.Fatalf("Speeds: %d %d", e.sheetOf(e.mira).Speed.Value, e.sheetOf(e.bram).Speed.Value)
	}
	// Too many targets for the slot are refused with no change.
	over := e.request(e.spell("longstrider", 1), e.mira)
	over.ActionID, over.TargetID, over.TargetIDs = uuid.New(), uuid.Nil, []uuid.UUID{e.mira, e.bram}
	if _, err := e.engine().ConfirmAction(context.Background(), e.campaign, over); err == nil {
		t.Fatal("two targets with a level 1 slot")
	}
	// It ends after an hour.
	e.setClock(28800 + 3600)
	if sheet := e.sheetOf(e.bram); sheet.Speed != nil {
		t.Fatalf("expired Speed: %+v", sheet.Speed)
	}
	e.refill()

	// Barkskin: a Bonus Action; Armor Class 11 becomes 17, Armor Class 19 stays.
	e.setClock(28800)
	bark := e.cast("barkskin", 2, e.mira)
	if bark.SlotLevel != 2 || e.sheetOf(e.mira).Defenses["armor-class"].Value != 17 {
		t.Fatalf("Barkskin: %+v ac=%d", bark, e.sheetOf(e.mira).Defenses["armor-class"].Value)
	}
	e.cast("barkskin", 2, e.bram)
	if ac := e.sheetOf(e.bram).Defenses["armor-class"]; ac.Value != 19 || strings.Contains(e.encode(ac), "Barkskin") {
		t.Fatalf("Armor Class 19 changed: %+v", ac)
	}
	// An unwilling creature is not offered.
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, e.bram, e.encode(e.targetRuling(5, "none", false)))
	if p := e.prepare(e.spell("barkskin", 2)); len(p.Targets) != 1 {
		t.Fatalf("an unwilling creature was offered: %+v", p.Targets)
	}
	e.setClock(28800 + 3600)
	if e.sheetOf(e.mira).Defenses["armor-class"].Value != 11 {
		t.Fatal("Barkskin outlived its hour")
	}
	e.refill()

	// Darkvision: 150 feet for 8 hours, replacing nothing it adds to.
	e.setClock(28800)
	e.cast("darkvision", 2, e.mira)
	if sheet := e.sheetOf(e.mira); len(sheet.Senses) != 1 || sheet.Senses[0].Feet != 150 || sheet.Senses[0].ID != "darkvision" {
		t.Fatalf("senses: %+v", sheet.Senses)
	}
	e.setClock(28800 + 8*3600 - 1)
	if len(e.sheetOf(e.mira).Senses) != 1 {
		t.Fatal("Darkvision ended early")
	}
	e.setClock(28800 + 8*3600)
	if len(e.sheetOf(e.mira).Senses) != 0 {
		t.Fatal("Darkvision outlived its 8 hours")
	}
}

// checkOf runs an ability check or saving throw for actor and returns its receipt.
func (e *circleEnv) checkOf(actor uuid.UUID, kind, ability, skill string) srd521.CheckReceipt {
	e.t.Helper()
	intent := game.ActionIntent{ActorID: actor, Kind: kind, Ability: ability, Skill: skill}
	return receiptAs[srd521.CheckReceipt](e.t, e.confirm(e.request(intent)))
}

func TestIntegrationRangerEnhanceAbility(t *testing.T) {
	e := newRangerEnv(t, "Ranger Enhance Ability", "enhance-ability")
	e.unavailable("enhance-ability", 2, "Choose one")
	e.unavailable("enhance-ability:constitution", 2, "Choose one")
	e.unavailable("enhance-ability:strength", 1, "level 2")
	if p := e.prepare(e.spell("enhance-ability:strength", 3)); p.MaxTargets != 2 || len(p.Targets) != 2 {
		t.Fatalf("level 3: %+v", p)
	}
	// Bram has no Advantage on a Strength (Athletics) check yet.
	if before := e.checkOf(e.bram, srd521.AbilityCheck, "strength", "athletics"); before.Mode != "ordinary" {
		t.Fatalf("before: %+v", before)
	}
	cast := e.cast("enhance-ability:strength", 2, e.bram)
	if cast.After == nil || cast.After.Spell != "enhance-ability" || cast.After.ExpiresAt-cast.After.StartedAt != 3600 || e.concentrating() != "enhance-ability" {
		t.Fatalf("Enhance Ability: %+v", cast)
	}
	// Strength ability checks have Advantage, no other ability does (a saving
	// throw gets none: see the rules test).
	boosted := e.checkOf(e.bram, srd521.AbilityCheck, "strength", "athletics")
	if boosted.Mode != "advantage" || !slices.Contains(boosted.AdvantageFrom, "Enhance Ability") || len(boosted.Dice) != 2 {
		t.Fatalf("Strength check: %+v", boosted)
	}
	if other := e.checkOf(e.bram, srd521.AbilityCheck, "wisdom", "perception"); other.Mode != "ordinary" {
		t.Fatalf("Wisdom check: %+v", other)
	}
	// The caster isn't a target of this cast.
	if mine := e.checkOf(e.mira, srd521.AbilityCheck, "strength", ""); mine.Mode != "ordinary" {
		t.Fatalf("the caster: %+v", mine)
	}
	// A new concentration ends it.
	e.cast("enhance-ability:wisdom", 3, e.mira, e.bram)
	if wis := e.checkOf(e.bram, srd521.AbilityCheck, "wisdom", "perception"); wis.Mode != "advantage" {
		t.Fatalf("Wisdom: %+v", wis)
	}
	if str := e.checkOf(e.bram, srd521.AbilityCheck, "strength", "athletics"); str.Mode != "ordinary" {
		t.Fatalf("the replaced cast still applies: %+v", str)
	}
	// Ending the concentration, or an hour, ends it.
	e.action(srd521.EndConcentration)
	if wis := e.checkOf(e.bram, srd521.AbilityCheck, "wisdom", "perception"); wis.Mode != "ordinary" {
		t.Fatalf("after Concentration ended: %+v", wis)
	}
	e.refill()
	e.cast("enhance-ability:dexterity", 2, e.bram)
	e.setClock(28800 + 3600)
	if dex := e.checkOf(e.bram, srd521.AbilityCheck, "dexterity", "acrobatics"); dex.Mode != "ordinary" {
		t.Fatalf("after an hour: %+v", dex)
	}
}

func TestIntegrationRangerStoneskin(t *testing.T) {
	e := newRangerEnv(t, "Ranger Stoneskin", "stoneskin")
	e.unavailable("stoneskin", 4, "diamond dust")
	dust := func(gp int) uuid.UUID {
		var id uuid.UUID
		e.must(testPool.QueryRow(context.Background(), `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,properties,quantity) VALUES($1,$2,'Diamond dust','misc','common',$3,1) RETURNING id`, e.campaign, e.mira, e.encode(map[string]any{"srd521_id": "diamond-dust", "value_gp": gp})).Scan(&id))
		return id
	}
	dust(99)
	e.unavailable("stoneskin", 4, "diamond dust")
	pinch := dust(100)
	e.unavailable("stoneskin", 3, "level 4")
	// An unwilling creature is not offered, and nothing is consumed by a preview.
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, e.bram, e.encode(e.targetRuling(5, "none", false)))
	if p := e.prepare(e.spell("stoneskin", 4)); len(p.Targets) != 1 || p.Targets[0].ID != e.mira {
		t.Fatalf("targets: %+v", p.Targets)
	}
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, e.bram, e.encode(e.targetRuling(5, "none", true)))
	if e.scalar(`SELECT quantity::text FROM items WHERE id=$1`, pinch) != "1" {
		t.Fatal("a preview consumed the dust")
	}
	// A failed history write rolls the whole cast back, dust included.
	req := e.request(e.spell("stoneskin", 4), e.bram)
	snapshot := campaignSnapshot(t, e.campaign)
	restore := rejectHistory(t, "Stoneskin (Magic action")
	_, failure := e.engine().ConfirmAction(context.Background(), e.campaign, req)
	restore()
	if failure == nil || campaignSnapshot(t, e.campaign) != snapshot {
		t.Fatalf("history failure partially committed: %v", failure)
	}
	cast := e.confirm(req)
	if !sameTurnResult(cast, e.confirm(req)) || e.scalar(`SELECT quantity::text FROM items WHERE id=$1`, pinch) != "0" {
		t.Fatal("the dust was not consumed exactly once")
	}
	sources := e.sheetOf(e.bram).Resistances
	types := []string{}
	for _, s := range sources {
		if s.Name == "Stoneskin" {
			types = append(types, s.DamageType)
		}
	}
	slices.Sort(types)
	if !slices.Equal(types, []string{"bludgeoning", "piercing", "slashing"}) || len(e.sheetOf(e.mira).Resistances) != 0 {
		t.Fatalf("Resistances: %v / %+v", types, e.sheetOf(e.mira).Resistances)
	}
	// Ending the caster's Concentration ends it.
	e.action(srd521.EndConcentration)
	for _, s := range e.sheetOf(e.bram).Resistances {
		if s.Name == "Stoneskin" {
			t.Fatal("Stoneskin outlived its concentration")
		}
	}
	e.refill()
	e.unavailable("stoneskin", 4, "diamond dust")
}

func TestIntegrationRangerStoneskinHalvesPhysicalDamageInAnEncounter(t *testing.T) {
	e := newRangerEnv(t, "Ranger Stoneskin damage", "stoneskin")
	e.exec(`INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,properties,quantity) VALUES($1,$2,'Diamond dust','misc','common',$3,1)`, e.campaign, e.mira, e.encode(map[string]any{"srd521_id": "diamond-dust", "value_gp": 100}))
	e.cast("stoneskin", 4, e.mira)
	startWaveEncounter(t, e, false)
	e.dice.face = 20
	turn := e.endTurnWith(20)
	if len(turn.NPC) != 1 || turn.NPC[0].Resistance == nil {
		t.Fatalf("the foe's attack: %+v", turn.NPC)
	}
	r := turn.NPC[0].Resistance
	t.Logf("attack: type=%s damage=%d resistance=%+v", turn.NPC[0].DamageType, turn.NPC[0].Damage, r)
	if r.After != r.Before/2 || len(r.Applied) != 1 || r.Applied[0].DamageType != turn.NPC[0].DamageType || r.Applied[0].Origin != "Stoneskin" {
		t.Fatalf("not halved: %+v", r)
	}
}

func TestIntegrationRangerGoodberry(t *testing.T) {
	e := newRangerEnv(t, "Ranger Goodberry", "goodberry")
	e.unavailable("goodberry", 0, "level 1")
	berries := func() string {
		return e.scalar(`SELECT count(*)::text FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND properties ? 'srd521_goodberry'`, e.campaign, e.mira)
	}
	before := campaignSnapshot(t, e.campaign)
	e.prepare(e.spell("goodberry", 1))
	if e.dice.calls != 0 || campaignSnapshot(t, e.campaign) != before || berries() != "0" {
		t.Fatal("a preview created berries")
	}
	req := e.request(e.spell("goodberry", 1), e.mira)
	restore := rejectHistory(t, "Goodberry (Magic action")
	_, failure := e.engine().ConfirmAction(context.Background(), e.campaign, req)
	restore()
	if failure == nil || campaignSnapshot(t, e.campaign) != before {
		t.Fatalf("history failure partially committed: %v", failure)
	}
	first := e.confirm(req)
	if !sameTurnResult(first, e.confirm(req)) || berries() != "10" {
		t.Fatalf("berries: %s", berries())
	}
	// Ten separate items of one each, whose 24 hours start at creation and
	// don't restart when handed over.
	if e.scalar(`SELECT count(*)::text FROM items WHERE campaign_id=$1 AND properties ? 'srd521_goodberry' AND quantity=1 AND name='Goodberry' AND item_type='consumable'`, e.campaign) != "10" || e.slotsLeft() != "[3, 3, 3, 1, 0, 0, 0, 0, 0]" {
		t.Fatalf("items or slot: %s", e.slotsLeft())
	}
	var properties []byte
	e.must(testPool.QueryRow(context.Background(), `SELECT properties FROM items WHERE campaign_id=$1 AND properties ? 'srd521_goodberry' LIMIT 1`, e.campaign).Scan(&properties))
	if !srd521.GoodberryLive(properties, 28800) || !srd521.GoodberryLive(properties, 28800+24*3600-1) || srd521.GoodberryLive(properties, 28800+24*3600) {
		t.Fatalf("expiry: %s", properties)
	}
	e.exec(`UPDATE items SET player_character_id=$2 WHERE campaign_id=$1 AND properties ? 'srd521_goodberry'`, e.campaign, e.bram)
	e.must(testPool.QueryRow(context.Background(), `SELECT properties FROM items WHERE campaign_id=$1 AND properties ? 'srd521_goodberry' LIMIT 1`, e.campaign).Scan(&properties))
	if srd521.GoodberryLive(properties, 28800+24*3600) {
		t.Fatal("handing a berry over restarted its time")
	}
	// A second cast makes ten more; it never reuses the first ten.
	e.cast("goodberry", 1, e.mira)
	if e.scalar(`SELECT count(*)::text FROM items WHERE campaign_id=$1 AND properties ? 'srd521_goodberry'`, e.campaign) != "20" {
		t.Fatal("a second cast did not make ten more")
	}
}

func TestIntegrationRangerFindTraps(t *testing.T) {
	e := newRangerEnv(t, "Ranger Find Traps", "find-traps")
	trap := func(name string, distance int, sight bool, kind, danger string) {
		e.exec(`INSERT INTO npcs(campaign_id,name,hp,alive,location_id,properties) VALUES($1,$2,1,true,$3,$4)`, e.campaign, name, e.location, e.encode(map[string]any{"srd521_trap": map[string]any{"profile": "trap-v1", "actor_ids": []uuid.UUID{e.mira}, "location_id": e.location, "distance_feet": distance, "line_of_sight": sight, "kind": kind, "danger": danger}}))
	}
	// Nothing ruled: a safe, honest answer.
	none := e.cast("find-traps", 2, e.mira)
	if !strings.Contains(none.Results[0].Outcome, "does not establish that none is present") {
		t.Fatalf("no traps: %+v", none)
	}
	e.refill()
	trap("North door plate", 80, true, "created", "poison darts")
	trap("Floor over the sinkhole", 60, true, "natural", "a collapsing floor")
	trap("Wall glyph behind the pillar", 40, false, "created", "a blast of fire")
	trap("Far tripwire", 121, true, "created", "a falling net")
	// The preview names no trap, danger or place.
	preview := e.prepare(e.spell("find-traps", 2))
	if raw := e.encode(preview); !preview.Available || strings.Contains(raw, "poison") || strings.Contains(raw, "North") || strings.Contains(raw, "darts") {
		t.Fatalf("preview: %s", raw)
	}
	cast := e.cast("find-traps", 2, e.mira)
	raw := e.encode(cast)
	// Only the created trap in sight within 120 feet is sensed, by the nature of
	// its danger. Where it is, what it is called and the others stay unknown.
	if len(cast.Results) != 1 || !strings.Contains(cast.Results[0].Outcome, "poison darts") || strings.Contains(raw, "North") || strings.Contains(raw, "80 feet") || strings.Contains(raw, "distance") || strings.Contains(raw, "sinkhole") || strings.Contains(raw, "fire") || strings.Contains(raw, "net") {
		t.Fatalf("Find Traps: %s", raw)
	}
	// A malformed ruling is not read.
	e.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_trap,extra}','true') WHERE name='North door plate'`)
	e.refill()
	if again := e.cast("find-traps", 2, e.mira); strings.Contains(e.encode(again), "poison") {
		t.Fatalf("an inexact ruling was read: %+v", again)
	}
}

func TestIntegrationRangerPoisonSpray(t *testing.T) {
	e := newRangerEnv(t, "Ranger Poison Spray", "poison-spray")
	near := e.creature("Near", 200, 30, "none")
	far := e.creature("Far", 200, 31, "none")
	got := func(p *game.ActionPreview) []uuid.UUID {
		var ids []uuid.UUID
		for _, t := range p.Targets {
			ids = append(ids, t.ID)
		}
		return ids
	}
	if offered := got(e.prepare(e.spell("poison-spray", 0))); !slices.Equal(offered, []uuid.UUID{near}) || slices.Contains(offered, far) {
		t.Fatalf("targets: %v", offered)
	}
	e.unavailable("poison-spray", 1, "no slot")
	// A spell attack +8 against Armor Class 14: 3 + 8 = 11 misses, nothing happens.
	if miss := e.cast("poison-spray", 0, near); e.hp(near) != "200" || !strings.HasPrefix(miss.Results[0].Outcome, "miss") || e.slotsLeft() != "[4, 3, 3, 1, 0, 0, 0, 0, 0]" {
		t.Fatalf("miss: %+v", miss)
	}
	// 8 + 8 = 16 hits: 3d12 of 8 (total level 13), no saving throw.
	e.dice.face = 8
	hit := e.cast("poison-spray", 0, near)
	if hit.Total != 24 || len(hit.Dice) != 3 || e.hp(near) != "176" {
		t.Fatalf("hit: %+v hp=%s", hit, e.hp(near))
	}
	// Without Druidic Warrior the Ranger can't have it.
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,spell_cohort,druidic_warrior}','false') WHERE id=$1`, e.mira)
	pc, err := statedb.New(testPool).GetPlayerCharacterByID(context.Background(), dbutil.ToPgtype(e.mira))
	e.must(err)
	if _, err := game.ProjectCharacterSheet(context.Background(), testPool, pc); err == nil {
		t.Fatal("a Ranger without Druidic Warrior has Poison Spray")
	}
}

func TestIntegrationRangerEntangle(t *testing.T) {
	e := newRangerEnv(t, "Ranger Entangle", "entangle", "spike-growth")
	rival := e.creature("Rival", 200, 5, "none")
	e.exec(`UPDATE npcs SET properties=properties||jsonb_build_object('srd521_target',jsonb_build_object('profile','unarmored-fixture-v1','actor_id',$2::text,'distance_feet',5)) WHERE id=$1`, rival, e.mira.String())

	// The creature's Strength saving throw must be ruled outside an encounter too.
	e.area("entangle", areaOptions{distance: 90, size: 20, creatures: []uuid.UUID{rival}})
	e.unavailable("entangle", 1, "can't resolve")
	e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterStart}, rival))
	if !e.encounter().Active().Player {
		e.action(combat.EncounterEndTurn)
	}
	// The creature's Strength saving throw must be ruled; guessing is refused.
	e.unavailable("entangle", 1, "can't resolve")
	e.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_defense,strength_save_modifier}','2') WHERE id=$1`, rival)
	for name, o := range map[string]areaOptions{
		"too far":   {distance: 91, size: 20, creatures: []uuid.UUID{rival}},
		"too small": {distance: 90, size: 15, creatures: []uuid.UUID{rival}},
		"no path":   {distance: 90, size: 20, creatures: []uuid.UUID{rival}, clear: true},
	} {
		e.area("entangle", o)
		if p := e.prepare(e.spell("entangle", 1)); p.Available {
			t.Fatalf("%s offered", name)
		}
	}
	e.area("entangle", areaOptions{distance: 90, size: 20, creatures: []uuid.UUID{rival}})
	e.unavailable("entangle", 0, "level 1")

	before, calls := campaignSnapshot(t, e.campaign), e.dice.calls
	if p := e.prepare(e.spell("entangle", 1)); !p.Available || e.dice.calls != calls || campaignSnapshot(t, e.campaign) != before || strings.Contains(e.encode(p), "strength") {
		t.Fatalf("preview: %+v", p)
	}
	// A success (d20 20 + 2 against DC 16) restrains nothing, but the plants
	// still turn the ground into Difficult Terrain.
	e.dice.face = 20
	saved := e.cast("entangle", 1, e.mira)
	if len(e.actorOf(rival).Instances) != 0 || !strings.Contains(saved.Results[len(saved.Results)-1].Outcome, "succeeds on the Strength save") || strings.Contains(e.encode(saved), "DC") {
		t.Fatalf("a success restrained or disclosed the DC: %+v", saved)
	}
	if z := e.encounter().Zone; z == nil || z.Spell != "entangle" || !z.Rule().Difficult || !slices.Equal(z.Members, []uuid.UUID{rival}) {
		t.Fatalf("zone: %+v", e.encounter().Zone)
	}
	e.action(srd521.EndConcentration)
	e.refill()
	e.endTurnWith(3)

	// A failure (3 + 2 = 5): Restrained from the spell; its Speed is 0.
	e.dice.face = 3
	held := e.cast("entangle", 1, e.mira)
	instances := e.actorOf(rival).Instances
	if len(instances) != 1 || instances[0].Condition != srd521.ConditionRestrained || instances[0].Source != srd521.EntangleSource || !strings.Contains(held.Results[len(held.Results)-1].Outcome, "Restrained") {
		t.Fatalf("held: %+v instances=%+v", held, instances)
	}
	// The caster isn't saved against her own spell, even when ruled inside.
	// A creature that enters later is not restrained, and another source of
	// Restrained stays when the spell ends.
	e.mutateEncounter(func(enc *combat.Encounter) {
		for i := range enc.Actors {
			if enc.Actors[i].ID == e.mira {
				enc.Actors[i].Instances = append(enc.Actors[i].Instances, srd521.ConditionInstance{ID: "entangle:" + enc.Zone.CastID, Condition: srd521.ConditionRestrained, Source: srd521.EntangleSource})
			}
			if enc.Actors[i].ID == rival {
				enc.Actors[i].Instances = append(enc.Actors[i].Instances, srd521.ConditionInstance{ID: "net", Condition: srd521.ConditionRestrained, Source: "srd-5.2.1:content/net"})
			}
		}
	})
	e.endTurnWith(3)
	// Escape takes Strength (Athletics) against the caster's save DC; the DC stays hidden.
	if p := e.prepare(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterEscape, Skill: "acrobatics"}); p.Available || !strings.Contains(p.Reason, "Athletics") {
		t.Fatalf("Acrobatics: %+v", p)
	}
	escape := game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterEscape, Skill: "athletics"}
	failed := receiptAs[engine.EscapeReceipt](t, e.confirm(e.request(escape)))
	if failed.Escaped || failed.Check.DC != nil || !e.actorOf(e.mira).Has(srd521.ConditionRestrained) {
		t.Fatalf("failed escape: %+v", failed)
	}
	e.endTurnWith(3)
	e.dice.face = 20
	freed := receiptAs[engine.EscapeReceipt](t, e.confirm(e.request(escape)))
	e.dice.face = 3
	if !freed.Escaped || e.actorOf(e.mira).Has(srd521.ConditionRestrained) || !e.actorOf(rival).Has(srd521.ConditionRestrained) {
		t.Fatalf("escape: %+v", freed)
	}
	// The plants disappear with the spell: the creature is free, and a
	// different Restrained source remains.
	e.action(srd521.EndConcentration)
	enc := e.encounter()
	if enc.Zone != nil || len(e.actorOf(rival).Instances) != 1 || e.actorOf(rival).Instances[0].ID != "net" {
		t.Fatalf("after the spell: zone=%+v instances=%+v", enc.Zone, e.actorOf(rival).Instances)
	}
}

func TestIntegrationRangerSpikeGrowth(t *testing.T) {
	e := newRangerEnv(t, "Ranger Spike Growth", "spike-growth")
	rival := startWaveEncounter(t, e, false)
	e.unavailable("spike-growth", 2, "ruled sphere")
	e.area("spike-growth", areaOptions{distance: 151, size: 20, creatures: []uuid.UUID{rival}})
	e.unavailable("spike-growth", 2, "ruled sphere")
	e.area("spike-growth", areaOptions{distance: 150, size: 20, creatures: []uuid.UUID{rival}})
	e.unavailable("spike-growth", 1, "level 2")
	cast := e.cast("spike-growth", 2, e.mira)
	// Concentration up to 10 minutes; Difficult Terrain, no save, no damage.
	if cast.After == nil || cast.After.ExpiresAt-cast.After.StartedAt != 600 || strings.Contains(e.encode(cast), "damage") || e.hp(rival) != "200" {
		t.Fatalf("Spike Growth: %+v", cast)
	}
	z := e.encounter().Zone
	if z == nil || z.Spell != "spike-growth" || !z.Rule().Difficult || z.Rule().Obscurement != "" || len(z.Rule().Triggers) != 0 {
		t.Fatalf("zone: %+v", z)
	}
	// Standing inside takes nothing, and neither does a creature outside.
	e.endTurnWith(3)
	hpOf := func() string { return e.scalar(`SELECT hp::text FROM player_characters WHERE id=$1`, e.mira) }
	e.area("spike-growth", areaOptions{distance: 150, size: 20, creatures: []uuid.UUID{rival}})
	before := hpOf()
	if moved := payloadOf(t, e.action(combat.EncounterMove)); len(moved.Saves) != 0 || hpOf() != before {
		t.Fatalf("outside: %+v", moved.Saves)
	}
	e.endTurnWith(3)
	// Ruled inside, each 5 feet traveled takes 2d4 Piercing damage, more than
	// once a turn: the two damage dice, then the Concentration save.
	e.area("spike-growth", areaOptions{distance: 150, size: 20, creatures: []uuid.UUID{rival, e.mira}})
	before = hpOf()
	for i := range 2 {
		e.dice.queue = []int{2, 3, 15}
		req := e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterMove})
		result := e.confirm(req)
		moved := payloadOf(t, result)
		if len(moved.Saves) != 1 || moved.Saves[0].Trigger != "moves" || moved.Saves[0].Feet != 5 || !slices.Equal(moved.Saves[0].Dice, []int{2, 3}) || moved.Saves[0].Damage != 5 || !strings.Contains(result.Narrative, "takes 5 piercing damage") {
			t.Fatalf("step %d: %+v %s", i, moved.Saves, result.Narrative)
		}
		after := hpOf()
		if !sameTurnResult(result, e.confirm(req)) || hpOf() != after {
			t.Fatal("replay applied twice")
		}
	}
	if e.scalar(`SELECT ($1::int-hp)::text FROM player_characters WHERE id=$2`, before, e.mira) != "10" {
		t.Fatalf("two steps: %s to %s", before, hpOf())
	}
	// A failed Concentration save ends the spikes: the next step is free.
	e.dice.queue = []int{1, 1, 1}
	e.action(combat.EncounterMove)
	if e.encounter().Zone != nil || e.concentrating() != "" {
		t.Fatalf("zone outlived the failed save: %+v", e.encounter().Zone)
	}
	e.endTurnWith(3)
	before = hpOf()
	if moved := payloadOf(t, e.action(combat.EncounterMove)); len(moved.Saves) != 0 || hpOf() != before {
		t.Fatalf("after the spell ended: %+v", moved.Saves)
	}
}

func TestIntegrationRangerAlarm(t *testing.T) {
	e := newRangerEnv(t, "Ranger Alarm", "alarm")
	alarms := func() []srd521.AlarmWard {
		var raw []byte
		e.must(testPool.QueryRow(context.Background(), `SELECT COALESCE(stats#>'{srd521,casting,spell_cohort,alarms}','[]'::jsonb) FROM player_characters WHERE id=$1`, e.mira).Scan(&raw))
		var wards []srd521.AlarmWard
		e.must(json.Unmarshal(raw, &wards))
		return wards
	}
	e.unavailable("alarm", 1, "Choose one")
	e.unavailable("alarm:ritual", 0, "Choose one")
	e.unavailable("alarm:audible", 1, "ruled cube")
	// The ruled area is a cube of at most 20 feet within 30 feet.
	for name, o := range map[string]areaOptions{
		"21 feet": {distance: 30, size: 21},
		"too far": {distance: 31, size: 10},
		"no path": {distance: 30, size: 10, clear: true},
		"no size": {distance: 30, size: 0},
		"unknown": {distance: 30, size: 10, creatures: []uuid.UUID{uuid.New()}},
	} {
		e.area("alarm", o)
		if p := e.prepare(e.spell("alarm:audible", 1)); p.Available {
			t.Fatalf("%s offered", name)
		}
	}
	e.area("alarm", areaOptions{distance: 30, size: 10, creatures: []uuid.UUID{e.bram}})
	e.unavailable("alarm:audible", 0, "level 1")
	e.unavailable("alarm:ritual-audible", 1, "no slot")
	before := campaignSnapshot(t, e.campaign)
	if p := e.prepare(e.spell("alarm:audible", 1)); !p.Available || campaignSnapshot(t, e.campaign) != before || len(alarms()) != 0 {
		t.Fatalf("preview: %+v", p)
	}
	// A 1-minute casting: 60 seconds pass and a level 1 slot is spent; the ward
	// starts when the casting completes, lasts 8 hours and names who it spares.
	audible := e.cast("alarm:audible", 1, e.mira)
	wards := alarms()
	if audible.TimeAfter-audible.TimeBefore != 60 || audible.SlotLevel != 1 || len(wards) != 1 || wards[0].Mode != "audible" || wards[0].SizeFeet != 10 || !slices.Equal(wards[0].Excluded, []string{e.bram.String()}) || wards[0].StartedAt != audible.TimeAfter || wards[0].ExpiresAt-wards[0].StartedAt != 8*3600 {
		t.Fatalf("Alarm: %+v wards=%+v", audible, wards)
	}
	if !strings.Contains(audible.Results[0].Outcome, "handbell") || e.slotsLeft() != "[3, 3, 3, 1, 0, 0, 0, 0, 0]" {
		t.Fatalf("receipt: %+v slots=%s", audible, e.slotsLeft())
	}
	// A Ritual: 10 minutes longer, no slot, a mental alarm; the first ward stays.
	e.area("alarm", areaOptions{distance: 0, size: 20})
	ritual := e.cast("alarm:ritual-mental", 0, e.mira)
	wards = alarms()
	if ritual.TimeAfter-ritual.TimeBefore != 660 || ritual.SlotLevel != 0 || e.slotsLeft() != "[3, 3, 3, 1, 0, 0, 0, 0, 0]" || len(wards) != 2 || wards[1].Mode != "mental" || len(wards[1].Excluded) != 0 {
		t.Fatalf("Ritual: %+v wards=%+v", ritual, wards)
	}
	if !strings.Contains(ritual.Results[0].Outcome, "wakes you") {
		t.Fatalf("mental outcome: %+v", ritual.Results)
	}
	// The sheet still projects with live wards, and ended ones are dropped by the next cast.
	e.sheetOf(e.mira)
	e.setClock(ritual.TimeAfter + 8*3600)
	e.refill()
	e.cast("alarm:mental", 1, e.mira)
	if wards = alarms(); len(wards) != 1 || wards[0].Mode != "mental" {
		t.Fatalf("ended wards kept: %+v", wards)
	}
}

func TestIntegrationRangerHuntersMark(t *testing.T) {
	e := newRangerEnv(t, "Ranger Hunter's Mark", "hunters-mark", "poison-spray")
	rival := e.creature("Rival", 200, 60, "none")
	e.creature("Far owl", 200, 91, "none")
	got := func(p *game.ActionPreview) []uuid.UUID {
		var ids []uuid.UUID
		for _, t := range p.Targets {
			ids = append(ids, t.ID)
		}
		return ids
	}
	e.unavailable("hunters-mark", 0, "level 1")
	if offered := got(e.prepare(e.spell("hunters-mark", 1))); !slices.Equal(offered, []uuid.UUID{rival}) {
		t.Fatalf("targets: %v", offered)
	}
	// The duration follows the slot: 1 hour, 8 hours with level 3 or 4, 24 with 5 or more.
	for slot, want := range map[int]int{1: 3600, 3: 8 * 3600} {
		cast := e.cast("hunters-mark", slot, rival)
		if cast.After == nil || cast.After.Spell != "hunters-mark" || cast.After.ExpiresAt-cast.After.StartedAt != want || !slices.Equal(cast.After.RecipientIDs, []string{rival.String()}) || e.concentrating() != "hunters-mark" {
			t.Fatalf("slot %d: %+v", slot, cast)
		}
	}
	e.refill()

	// In an encounter the mark rides each of the caster's hits: an Unarmed
	// Strike (the d6 shows 6 here), and a critical hit rolls two dice.
	rival = startWaveEncounter(t, e, false)
	e.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_target,distance_feet}','60') WHERE id=$1`, rival)
	strike := func(face int) srd521.UnarmedReceipt {
		e.dice.face = face
		defer func() { e.dice.face = 3 }()
		return receiptAs[srd521.UnarmedReceipt](t, e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterUnarmed, EntryID: "damage"}, rival)))
	}
	// Unmarked (the mark was on a creature from the earlier cast: this rival is a new one).
	if plain := strike(15); plain.Attack == nil || plain.Attack.HuntersMark != nil {
		t.Fatalf("an unmarked creature took Hunter's Mark: %+v", plain.Attack)
	}
	e.endTurnWith(3)
	cast := e.cast("hunters-mark", 1, rival)
	if cast.After == nil || e.concentrating() != "hunters-mark" {
		t.Fatalf("mark: %+v", cast)
	}
	hpBefore := e.hp(rival)
	hit := strike(15)
	if hit.Attack == nil || hit.Attack.Outcome != "hit" || hit.Attack.HuntersMark == nil || hit.Attack.HuntersMark.Damage != 6 || len(hit.Attack.HuntersMark.Dice) != 1 {
		t.Fatalf("hit: %+v", hit.Attack)
	}
	if want := e.parseHP(hpBefore) - hit.Attack.Damage - 6; e.parseHP(e.hp(rival)) != want {
		t.Fatalf("Hit Points %s, want %d", e.hp(rival), want)
	}
	e.endTurnWith(3)
	crit := strike(20)
	if crit.Attack == nil || crit.Attack.Outcome != "critical-hit" || crit.Attack.HuntersMark == nil || len(crit.Attack.HuntersMark.Dice) != 2 || crit.Attack.HuntersMark.Damage != 12 {
		t.Fatalf("critical: %+v", crit.Attack)
	}
	// A miss adds nothing, and the mark isn't once per turn: a spell attack adds too.
	e.endTurnWith(3)
	e.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_target,distance_feet}','30') WHERE id=$1`, rival)
	e.dice.face = 1
	miss := e.cast("poison-spray", 0, rival)
	e.dice.face = 3
	e.endTurnWith(3)
	e.dice.face = 15
	spray := e.cast("poison-spray", 0, rival)
	e.dice.face = 3
	if strings.Contains(miss.Results[0].Outcome, "Hunter's Mark") || !strings.Contains(spray.Results[0].Outcome, "Hunter's Mark") || !strings.Contains(spray.Results[0].Outcome, "6 Force") {
		t.Fatalf("spell attacks: miss=%+v hit=%+v", miss.Results, spray.Results)
	}
	// A weapon hit carries the mark too: an equipped Shortsword.
	e.endTurnWith(3)
	var sword uuid.UUID
	e.must(testPool.QueryRow(context.Background(), `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,equipped,properties)VALUES($1,$2,'Shortsword','weapon','common',true,'{"srd521_id":"shortsword"}')RETURNING id`, e.campaign, e.mira).Scan(&sword))
	e.dice.face = 15
	blade := receiptAs[srd521.AttackReceipt](t, e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: srd521.MartialAttack, EntryID: sword.String()}, rival)))
	e.dice.face = 3
	if blade.Weapon != "Shortsword" || blade.Outcome != "hit" || blade.HuntersMark == nil || blade.HuntersMark.Damage != 6 {
		t.Fatalf("weapon hit: %+v", blade)
	}
	// Ending the concentration ends the mark.
	e.action(srd521.EndConcentration)
	e.endTurnWith(3)
	if after := strike(15); after.Attack == nil || after.Attack.HuntersMark != nil {
		t.Fatalf("the mark outlived the concentration: %+v", after.Attack)
	}
}

func (e *circleEnv) parseHP(s string) int {
	e.t.Helper()
	var n int
	e.must(json.Unmarshal([]byte(s), &n))
	return n
}

func TestIntegrationRangerAnimalFriendship(t *testing.T) {
	e := newRangerEnv(t, "Ranger Animal Friendship", "animal-friendship", "poison-spray")
	rival := e.creature("Wolf", 200, 5, "none")
	e.exec(`UPDATE npcs SET properties=properties||jsonb_build_object('srd521_target',jsonb_build_object('profile','unarmored-fixture-v1','actor_id',$2::text,'distance_feet',5)) WHERE id=$1`, rival, e.mira.String())
	setBeast := func(value string) {
		e.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_defense,beast}',$2::jsonb) WHERE id=$1`, rival, value)
	}
	// A creature's charm is tracked only in an encounter.
	setBeast("true")
	e.unavailable("animal-friendship", 1, "active encounter")
	e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterStart}, rival))
	if !e.encounter().Active().Player {
		e.action(combat.EncounterEndTurn)
	}
	// A creature whose type is unstated is unverified and isn't offered.
	e.exec(`UPDATE npcs SET properties=properties #- '{srd521_spell_defense,beast}' WHERE id=$1`, rival)
	e.unavailable("animal-friendship", 1, "No eligible")
	setBeast("true")
	e.unavailable("animal-friendship", 0, "level 1")
	if p := e.prepare(e.spell("animal-friendship", 2)); p.MaxTargets != 2 || len(p.Targets) != 1 {
		t.Fatalf("level 2: %+v", p)
	}

	// A success (d20 20 + Wisdom 1 against DC 16) charms nothing.
	e.dice.face = 20
	saved := e.cast("animal-friendship", 1, rival)
	if e.actorOf(rival).Has(srd521.ConditionCharmed) || !strings.Contains(saved.Results[0].Outcome, "succeeds on the Wisdom save") || strings.Contains(e.encode(saved), "DC") {
		t.Fatalf("success: %+v", saved)
	}
	e.refill()
	e.endTurnWith(3)

	// A failure (3 + 1 = 4): Charmed by the caster, so it can't attack her.
	e.dice.face = 3
	charmed := e.cast("animal-friendship", 1, rival)
	instances := e.actorOf(rival).Instances
	if len(instances) != 1 || instances[0].Condition != srd521.ConditionCharmed || instances[0].Source != srd521.AnimalFriendshipSource || instances[0].Creator != e.mira.String() || !strings.Contains(charmed.Results[0].Outcome, "Charmed by you") || charmed.After != nil {
		t.Fatalf("charmed: %+v instances=%+v", charmed, instances)
	}
	if turn := e.endTurnWith(3); len(turn.NPC) != 0 || !e.actorOf(rival).Has(srd521.ConditionCharmed) {
		t.Fatalf("the charmed creature attacked its charmer: %+v", turn.NPC)
	}
	// Damage to it ends the spell: a Poison Spray hit (d20 15 + 8 against AC 14).
	e.dice.face = 15
	e.cast("poison-spray", 0, rival)
	e.dice.face = 3
	if e.actorOf(rival).Has(srd521.ConditionCharmed) {
		t.Fatal("damage did not end Animal Friendship")
	}
	e.refill()

	// A creature ruled not to be a Beast: the slot is spent and no save is
	// rolled, but the receipt reads as a successful save and says nothing more.
	e.endTurnWith(3)
	setBeast("false")
	calls := e.dice.calls
	invalid := e.cast("animal-friendship", 1, rival)
	if e.slotsLeft() != "[3, 3, 3, 1, 0, 0, 0, 0, 0]" || e.dice.calls != calls || e.actorOf(rival).Has(srd521.ConditionCharmed) || !strings.Contains(invalid.Results[0].Outcome, "succeeds on the Wisdom save") || strings.Contains(strings.ToLower(e.encode(invalid)), "beast") {
		t.Fatalf("invalid target: %+v slots=%s", invalid, e.slotsLeft())
	}
}

func TestIntegrationRangerPassWithoutTrace(t *testing.T) {
	e := newRangerEnv(t, "Ranger Pass without Trace", "pass-without-trace")
	stealth := func(id uuid.UUID) int { return e.sheetOf(id).Skills["stealth"].Value }
	// Mira: Dexterity +1 and proficiency +5. Bram: Dexterity +1, untrained.
	miraBase, bramBase := stealth(e.mira), stealth(e.bram)
	if miraBase != 6 || bramBase != 1 {
		t.Fatalf("base Stealth: %d %d", miraBase, bramBase)
	}
	e.unavailable("pass-without-trace", 1, "level 2")
	p := e.prepare(e.spell("pass-without-trace", 2))
	if !p.Available || p.MaxTargets != srd521.PassWithoutTraceMaxTargets || len(p.Targets) != 2 {
		t.Fatalf("preview: %+v", p)
	}
	// The caster alone: the chosen list names only her.
	cfg := config.Config{}
	cfg.Server.JWTSecret = "ranger-trace-integration"
	router := server.NewRouterWithProvider(log.New(io.Discard), e.engine(), statedb.New(testPool), nil, testPool, testUserID, cfg, nil)
	body := encodeJSON(t, e.request(e.spell("pass-without-trace", 2), e.mira))
	confirm := func(user uuid.UUID) *httptest.ResponseRecorder {
		t.Helper()
		token, err := auth.GenerateToken(user, cfg.Server.JWTSecret, time.Hour)
		e.must(err)
		req := httptest.NewRequest("POST", "/api/v1/campaigns/"+e.campaign.String()+"/action/confirm", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	if rejected := confirm(uuid.New()); rejected.Code < 400 || stealth(e.mira) != miraBase {
		t.Fatalf("foreign confirmation: %d %s", rejected.Code, rejected.Body)
	}
	res := confirm(testUserID)
	if res.Code != 200 {
		t.Fatalf("authenticated confirmation: %d %s", res.Code, res.Body)
	}
	if !strings.Contains(res.Body.String(), "Tracks are not simulated") || strings.Contains(res.Body.String(), "leave no tracks") {
		t.Fatalf("actual HTTP receipt: %s", res.Body)
	}
	replay := confirm(testUserID)
	if replay.Code != 200 || replay.Body.String() != res.Body.String() {
		t.Fatal("authenticated replay changed receipt")
	}
	var outcome struct {
		Events []struct {
			Details struct {
				Receipt srd521.CohortCastReceipt `json:"receipt"`
			} `json:"details"`
		} `json:"resolution_events"`
	}
	e.must(json.Unmarshal(res.Body.Bytes(), &outcome))
	if len(outcome.Events) != 1 {
		t.Fatalf("unexpected public resolution events: %s", res.Body)
	}
	cast := outcome.Events[0].Details.Receipt
	if cast.After == nil || cast.After.Spell != "pass-without-trace" || cast.After.ExpiresAt-cast.After.StartedAt != 3600 || !slices.Equal(cast.After.RecipientIDs, []string{e.mira.String()}) {
		t.Fatalf("cast: %+v", cast)
	}
	if got := cast.Results; len(got) != 1 || got[0].Target != "Pass without Trace" ||
		!strings.Contains(got[0].Outcome, "+10 bonus to Dexterity (Stealth) checks while inside") ||
		!strings.Contains(got[0].Outcome, "Tracks are not simulated") || strings.Contains(got[0].Outcome, "leave no tracks") {
		t.Fatalf("receipt should describe the live aura without promising track suppression: %+v", got)
	}
	if stealth(e.mira) != miraBase+10 || stealth(e.bram) != bramBase {
		t.Fatalf("Stealth: %d %d", stealth(e.mira), stealth(e.bram))
	}
	// +10 to Dexterity (Stealth) only: no other skill, ability or save changes.
	sheet := e.sheetOf(e.mira)
	if sheet.Skills["perception"].Value != e.sheetOf(e.mira).Skills["perception"].Value || sheet.Skills["perception"].Value != 3+5 || sheet.Skills["acrobatics"].Value != 1 || sheet.Saves["dexterity"].Value != 6 {
		t.Fatalf("other values changed: perception=%d acrobatics=%d", sheet.Skills["perception"].Value, sheet.Skills["acrobatics"].Value)
	}
	if last := sheet.Skills["stealth"].Derivation[len(sheet.Skills["stealth"].Derivation)-1]; last.Label != "Pass without Trace" || last.Value != 10 {
		t.Fatalf("derivation: %+v", sheet.Skills["stealth"].Derivation)
	}
	e.refill()

	// A chosen creature has it only while within 30 feet of the caster.
	e.cast("pass-without-trace", 2, e.mira, e.bram)
	if stealth(e.bram) != bramBase+10 {
		t.Fatalf("Bram inside: %d", stealth(e.bram))
	}
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, e.bram, e.encode(e.targetRuling(31, "none", true)))
	if stealth(e.bram) != bramBase || stealth(e.mira) != miraBase+10 {
		t.Fatalf("Bram outside: %d, Mira %d", stealth(e.bram), stealth(e.mira))
	}
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, e.bram, e.encode(e.targetRuling(30, "total", true)))
	if stealth(e.bram) != bramBase {
		t.Fatal("Total Cover let the aura through")
	}
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, e.bram, e.encode(e.targetRuling(30, "none", true)))
	if stealth(e.bram) != bramBase+10 {
		t.Fatal("30 feet is inside")
	}
	// Ending the concentration, or an hour, ends it for everyone.
	e.action(srd521.EndConcentration)
	if stealth(e.mira) != miraBase || stealth(e.bram) != bramBase {
		t.Fatalf("after Concentration ended: %d %d", stealth(e.mira), stealth(e.bram))
	}
	e.refill()
	e.cast("pass-without-trace", 2, e.mira)
	e.setClock(28800 + 3600)
	if stealth(e.mira) != miraBase {
		t.Fatal("the aura outlived its hour")
	}
}
