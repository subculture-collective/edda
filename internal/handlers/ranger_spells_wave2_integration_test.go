//go:build integration

package handlers_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func (e *circleEnv) diamondDust(gp int) uuid.UUID {
	e.t.Helper()
	var id uuid.UUID
	e.must(testPool.QueryRow(context.Background(), `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,properties,quantity) VALUES($1,$2,'Diamond dust','misc','common',$3,1) RETURNING id`, e.campaign, e.mira, e.encode(map[string]any{"srd521_id": "diamond-dust", "value_gp": gp})).Scan(&id))
	return id
}

func (e *circleEnv) setStat(key string, value any) {
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$2]::text[],$3::jsonb) WHERE id=$1`, e.mira, key, e.encode(value))
}

func TestIntegrationRangerDruidcraftAndElementalism(t *testing.T) {
	e := newRangerEnv(t, "Ranger Druidcraft", "druidcraft", "elementalism")
	e.unavailable("druidcraft", 0, "Choose one")
	e.unavailable("druidcraft:bloom", 1, "no slot")
	// The weather sensor shows only a ruled forecast for the caster's scene.
	e.unavailable("druidcraft:weather", 0, "ruled forecast")
	e.setStat("srd521_weather", map[string]any{"profile": "weather-v1", "location_id": uuid.New(), "forecast": "rain"})
	e.unavailable("druidcraft:weather", 0, "ruled forecast")
	e.setStat("srd521_weather", map[string]any{"profile": "weather-v1", "location_id": e.location, "forecast": "meteors"})
	e.unavailable("druidcraft:weather", 0, "ruled forecast")
	e.setStat("srd521_weather", map[string]any{"profile": "weather-v1", "location_id": e.location, "forecast": "rain", "extra": true})
	e.unavailable("druidcraft:weather", 0, "ruled forecast")
	e.setStat("srd521_weather", map[string]any{"profile": "weather-v1", "location_id": e.location, "forecast": "rain"})

	before, calls := campaignSnapshot(t, e.campaign), e.dice.calls
	preview := e.prepare(e.spell("druidcraft:weather", 0))
	if !preview.Available || e.dice.calls != calls || campaignSnapshot(t, e.campaign) != before || strings.Contains(e.encode(preview), "rain") {
		t.Fatalf("preview: %+v", preview)
	}
	req := e.request(e.spell("druidcraft:weather", 0), e.mira)
	first := e.confirm(req)
	cast := receiptAs[srd521.CohortCastReceipt](t, first)
	if !strings.Contains(cast.Results[0].Outcome, "small cloud") || !strings.Contains(cast.Results[0].Outcome, "rain") || cast.SlotLevel != 0 || e.slotsLeft() != "[4, 3, 3, 1, 0, 0, 0, 0, 0]" || e.dice.calls != calls {
		t.Fatalf("weather: %+v", cast)
	}
	if !sameTurnResult(first, e.confirm(req)) {
		t.Fatal("a replay differs")
	}
	for _, choice := range []string{"bloom", "sensory", "fire"} {
		got := e.cast("druidcraft:"+choice, 0, e.mira)
		if strings.Contains(e.encode(got), "damage") {
			t.Errorf("%s: %+v", choice, got)
		}
	}
	// Elementalism: every option is harmless, and a sculpt takes a listed material.
	for _, choice := range []string{"air", "earth", "fire", "water", "sculpt-dirt", "sculpt-mist"} {
		got := e.cast("elementalism:"+choice, 0, e.mira)
		if len(got.Results) != 1 || strings.Contains(e.encode(got), "damage") {
			t.Errorf("%s: %+v", choice, got)
		}
	}
	e.unavailable("elementalism:sculpt-stone", 0, "Choose one")
	e.unavailable("elementalism", 0, "Choose one")
	if e.scalar(`SELECT hp::text FROM player_characters WHERE id=$1`, e.mira) != "108" {
		t.Fatal("a harmless effect changed Hit Points")
	}
	// Without Druidic Warrior the Ranger can't have either cantrip.
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,spell_cohort,druidic_warrior}','false') WHERE id=$1`, e.mira)
	e.unavailable("druidcraft:bloom", 0, "unavailable")
}

func TestIntegrationRangerProduceFlame(t *testing.T) {
	e := newRangerEnv(t, "Ranger Produce Flame", "produce-flame")
	near := e.creature("Near", 200, 60, "none")
	far := e.creature("Far", 200, 61, "none")
	flame := func() string {
		return e.scalar(`SELECT COALESCE(stats#>>'{srd521,casting,spell_cohort,flame,cast_id}','') FROM player_characters WHERE id=$1`, e.mira)
	}
	// Nothing to hurl or dismiss yet.
	e.unavailable("produce-flame:attack", 0, "no flame")
	e.unavailable("produce-flame:extinguish", 0, "No flame")
	e.unavailable("produce-flame", 1, "no slot")

	e.setClock(1000)
	cast := e.cast("produce-flame", 0, e.mira)
	first := flame()
	if first == "" || !strings.Contains(cast.Reason, "Bonus Action") || e.slotsLeft() != "[4, 3, 3, 1, 0, 0, 0, 0, 0]" || e.concentrating() != "" {
		t.Fatalf("cast: %+v flame=%s", cast, first)
	}
	// Hurling: a Magic action ranged spell attack within 60 feet at the foe in sight.
	p := e.prepare(e.spell("produce-flame:attack", 0))
	if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != near || slices.ContainsFunc(p.Targets, func(t game.ActionTarget) bool { return t.ID == far }) {
		t.Fatalf("attack targets: %+v", p)
	}
	if len(p.Costs) != 1 || p.Costs[0].ResourceID != "magic-action" {
		t.Fatalf("hurling costs a Magic action: %+v", p.Costs)
	}
	// 3 + 8 = 11 against Armor Class 14 misses.
	if miss := e.cast("produce-flame:attack", 0, near); e.hp(near) != "200" || !strings.HasPrefix(miss.Results[0].Outcome, "miss") {
		t.Fatalf("miss: %+v", miss)
	}
	// 8 + 8 = 16 hits for 3d8 (total level 13) Fire damage; the flame stays.
	e.dice.face = 8
	hit := e.cast("produce-flame:attack", 0, near)
	if hit.Total != 24 || len(hit.Dice) != 3 || e.hp(near) != "176" || flame() != first || e.slotsLeft() != "[4, 3, 3, 1, 0, 0, 0, 0, 0]" {
		t.Fatalf("hit: %+v hp=%s flame=%s", hit, e.hp(near), flame())
	}
	// It lasts 10 minutes.
	e.setClock(1000 + 600)
	e.unavailable("produce-flame:attack", 0, "no flame")
	e.setClock(1000)
	// Casting again ends the earlier flame.
	e.cast("produce-flame", 0, e.mira)
	if flame() == first || flame() == "" {
		t.Fatalf("recast: %s", flame())
	}
	// Dismissal costs no action.
	dismissed := e.cast("produce-flame:extinguish", 0, e.mira)
	if flame() != "" || len(dismissed.Results) != 1 {
		t.Fatalf("dismissal: %+v flame=%s", dismissed, flame())
	}
	e.unavailable("produce-flame:attack", 0, "no flame")
}

func TestIntegrationRangerProtectionFromEnergy(t *testing.T) {
	e := newRangerEnv(t, "Ranger Protection from Energy", "protection-from-energy")
	e.unavailable("protection-from-energy", 3, "Choose one")
	e.unavailable("protection-from-energy:force", 3, "Choose one")
	e.unavailable("protection-from-energy:poison", 3, "Choose one")
	e.unavailable("protection-from-energy:fire", 2, "level 3")
	e.setClock(1000)
	cast := e.cast("protection-from-energy:fire", 3, e.bram)
	if cast.After == nil || cast.After.Choice != "fire" || cast.After.ExpiresAt-cast.After.StartedAt != 3600 || e.concentrating() != "protection-from-energy" {
		t.Fatalf("cast: %+v", cast)
	}
	resisted := func(id uuid.UUID) []string {
		var out []string
		for _, s := range e.sheetOf(id).Resistances {
			if s.Name == "Protection from Energy" {
				out = append(out, s.DamageType)
			}
		}
		return out
	}
	if got := resisted(e.bram); !slices.Equal(got, []string{"fire"}) || len(resisted(e.mira)) != 0 {
		t.Fatalf("Resistances: %v / %v", got, resisted(e.mira))
	}
	// A new cast with another type replaces it; ending Concentration ends it.
	e.cast("protection-from-energy:thunder", 3, e.bram)
	if got := resisted(e.bram); !slices.Equal(got, []string{"thunder"}) {
		t.Fatalf("replaced: %v", got)
	}
	e.action(srd521.EndConcentration)
	if len(resisted(e.bram)) != 0 {
		t.Fatal("outlived its concentration")
	}
	e.refill()
	e.cast("protection-from-energy:acid", 3, e.mira)
	e.setClock(1000 + 3600)
	if len(resisted(e.mira)) != 0 {
		t.Fatal("outlived its hour")
	}
	// An unwilling creature is not offered.
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, e.bram, e.encode(e.targetRuling(5, "none", false)))
	if p := e.prepare(e.spell("protection-from-energy:cold", 3)); len(p.Targets) != 1 {
		t.Fatalf("an unwilling creature was offered: %+v", p.Targets)
	}
}

func TestIntegrationRangerWaterBreathingWaterWalkAndNondetection(t *testing.T) {
	e := newRangerEnv(t, "Ranger Water spells", "water-breathing", "water-walk", "nondetection")
	listed := func(id uuid.UUID, spell string) bool {
		return slices.ContainsFunc(e.sheetOf(id).Capabilities, func(c srd521.Capability) bool { return c.ID == spell })
	}
	e.setClock(1000)
	// Up to ten willing creatures in sight within 30 feet; the caster and the
	// owner's other characters here.
	p := e.prepare(e.spell("water-breathing", 3))
	if !p.Available || p.MaxTargets != 10 || len(p.Targets) != 2 {
		t.Fatalf("preview: %+v", p)
	}
	e.cast("water-breathing", 3, e.mira, e.bram)
	if !listed(e.mira, "water-breathing") || !listed(e.bram, "water-breathing") {
		t.Fatal("not listed")
	}
	e.setClock(1000 + 24*3600 - 1)
	if !listed(e.bram, "water-breathing") {
		t.Fatal("ended early")
	}
	e.setClock(1000 + 24*3600)
	if listed(e.bram, "water-breathing") {
		t.Fatal("outlived its 24 hours")
	}
	// Water Walk lasts an hour. As a Ritual it takes no slot.
	e.setClock(1000)
	e.unavailable("water-walk:ritual", 3, "no slot")
	slots := e.slotsLeft()
	ritual := e.cast("water-walk:ritual", 0, e.mira)
	if ritual.SlotLevel != 0 || !listed(e.mira, "water-walk") || e.slotsLeft() != slots || ritual.TimeAfter-ritual.TimeBefore != 606 {
		t.Fatalf("ritual: %+v slots=%s", ritual, e.slotsLeft())
	}
	// The hour starts when the 10 minutes longer casting is complete.
	e.setClock(ritual.TimeAfter + 3600 - 1)
	if !listed(e.mira, "water-walk") {
		t.Fatal("ended early")
	}
	e.setClock(ritual.TimeAfter + 3600)
	if listed(e.mira, "water-walk") {
		t.Fatal("outlived its hour")
	}
	// An unwilling creature is not offered.
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, e.bram, e.encode(e.targetRuling(5, "none", false)))
	if p := e.prepare(e.spell("water-walk", 3)); len(p.Targets) != 1 {
		t.Fatalf("an unwilling creature was offered: %+v", p.Targets)
	}
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, e.bram, e.encode(e.targetRuling(31, "none", true)))
	if p := e.prepare(e.spell("water-walk", 3)); len(p.Targets) != 1 {
		t.Fatalf("a creature at 31 feet was offered: %+v", p.Targets)
	}
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, e.bram, e.encode(e.targetRuling(5, "none", true)))

	// Nondetection consumes diamond dust worth 25+ GP, once.
	e.setClock(5000)
	e.unavailable("nondetection", 3, "diamond dust")
	e.diamondDust(24)
	e.unavailable("nondetection", 3, "diamond dust")
	dust := e.diamondDust(25)
	e.unavailable("nondetection", 2, "level 3")
	req := e.request(e.spell("nondetection", 3), e.bram)
	first := e.confirm(req)
	if !sameTurnResult(first, e.confirm(req)) || e.scalar(`SELECT quantity::text FROM items WHERE id=$1`, dust) != "0" || !listed(e.bram, "nondetection") || listed(e.mira, "nondetection") {
		t.Fatal("Nondetection")
	}
	e.setClock(5000 + 8*3600)
	if listed(e.bram, "nondetection") {
		t.Fatal("outlived its 8 hours")
	}
}

func TestIntegrationRangerLocateAnimalsOrPlants(t *testing.T) {
	e := newRangerEnv(t, "Ranger Locate Animals or Plants", "locate-animals-or-plants")
	e.unavailable("locate-animals-or-plants", 2, "Choose one")
	e.unavailable("locate-animals-or-plants:dragon", 2, "Choose one")
	find := func(kind, direction string, distance int) map[string]any {
		return map[string]any{"kind": kind, "direction": direction, "distance_feet": distance}
	}
	e.setStat("srd521_locate_nature", map[string]any{"profile": "locate-nature-v1", "location_id": e.location, "finds": []any{
		find("wolf", "north", 3000), find("wolf", "east", 900), find("oak", "up", 100), find("deer", "south", 26401),
	}})
	// The preview discloses nothing it found.
	preview := e.prepare(e.spell("locate-animals-or-plants:wolf", 2))
	if raw := uuidPattern.ReplaceAllString(e.encode(preview), ""); !preview.Available || strings.Contains(raw, "to the east") || strings.Contains(raw, "900") {
		t.Fatalf("preview: %s", raw)
	}
	wolf := e.cast("locate-animals-or-plants:wolf", 2, e.mira)
	if !strings.Contains(wolf.Results[0].Outcome, "900 feet") || !strings.Contains(wolf.Results[0].Outcome, "east") || strings.Contains(uuidPattern.ReplaceAllString(e.encode(wolf), ""), "3000") {
		t.Fatalf("wolf: %+v", wolf)
	}
	// Beyond 5 miles, an absent kind: nothing, with no invention.
	for _, kind := range []string{"deer", "bear"} {
		none := e.cast("locate-animals-or-plants:"+kind, 2, e.mira)
		if !strings.Contains(none.Results[0].Outcome, "none is sensed within 5 miles") {
			t.Errorf("%s: %+v", kind, none)
		}
	}
	// As a Ritual: no slot.
	before := e.slotsLeft()
	ritual := e.cast("locate-animals-or-plants:ritual-oak", 0, e.mira)
	if ritual.SlotLevel != 0 || e.slotsLeft() != before || !strings.Contains(ritual.Results[0].Outcome, "100 feet") {
		t.Fatalf("ritual: %+v", ritual)
	}
	// An inexact ruling finds nothing.
	e.refill()
	e.setStat("srd521_locate_nature", map[string]any{"profile": "locate-nature-v1", "location_id": e.location, "finds": []any{find("wolf", "sideways", 10)}})
	if got := e.cast("locate-animals-or-plants:wolf", 2, e.mira); !strings.Contains(got.Results[0].Outcome, "none is sensed") {
		t.Fatalf("a bad ruling was read: %+v", got)
	}
}

func TestIntegrationRangerWindWall(t *testing.T) {
	e := newRangerEnv(t, "Ranger Wind Wall", "wind-wall")
	near := e.creature("Near", 200, 5, "none")
	e.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_defense,strength_save_modifier}','2') WHERE id=$1`, near)
	ruled := func(o areaOptions, grounded any) {
		e.area("wind-wall", o)
		e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_areas,wind-wall,grounded}',$2::jsonb) WHERE id=$1`, e.mira, e.encode(grounded))
	}
	e.unavailable("wind-wall", 3, "ruled wall")
	for name, c := range map[string]struct {
		o        areaOptions
		grounded any
	}{
		"51 feet long": {areaOptions{distance: 120, size: 51, creatures: []uuid.UUID{near}}, true},
		"too far":      {areaOptions{distance: 121, size: 50, creatures: []uuid.UUID{near}}, true},
		"no path":      {areaOptions{distance: 120, size: 50, creatures: []uuid.UUID{near}, clear: true}, true},
		"floating":     {areaOptions{distance: 120, size: 50, creatures: []uuid.UUID{near}}, false},
	} {
		ruled(c.o, c.grounded)
		if p := e.prepare(e.spell("wind-wall", 3)); p.Available {
			t.Fatalf("%s offered", name)
		}
	}
	ruled(areaOptions{distance: 120, size: 50, creatures: []uuid.UUID{near}}, true)
	e.unavailable("wind-wall", 2, "level 3")
	before, calls := campaignSnapshot(t, e.campaign), e.dice.calls
	if p := e.prepare(e.spell("wind-wall", 3)); !p.Available || e.dice.calls != calls || campaignSnapshot(t, e.campaign) != before || strings.Contains(e.encode(p), "strength") {
		t.Fatalf("preview: %+v", p)
	}
	// 3 + 2 = 5 against DC 16 fails: 4d8 of 3 is 12 Bludgeoning.
	cast := e.cast("wind-wall", 3, e.mira)
	if cast.Total != 12 || len(cast.Dice) != 4 || e.hp(near) != "188" || cast.After == nil || cast.After.ExpiresAt-cast.After.StartedAt != 60 {
		t.Fatalf("Wind Wall: %+v hp=%s", cast, e.hp(near))
	}
	if !strings.Contains(e.encode(cast), "fails the Strength save") {
		t.Fatalf("outcome: %s", e.encode(cast))
	}
	// A success (20 + 2) takes half of 5d8 (one more die with a level 4 slot): 20 of 40.
	e.dice.face = 20
	ruled(areaOptions{distance: 120, size: 20, creatures: []uuid.UUID{near}}, true)
	half := e.cast("wind-wall", 4, e.mira)
	if half.Total != 40 || len(half.Dice) != 5 || e.hp(near) != "168" {
		t.Fatalf("half: %+v hp=%s", half, e.hp(near))
	}
	// Its damage is not repeated: the wall just stands until Concentration ends.
	e.setClock(28800 + 30)
	if e.hp(near) != "168" {
		t.Fatal("the wall damaged again")
	}
	e.action(srd521.EndConcentration)
	if e.concentrating() != "" {
		t.Fatal("concentration")
	}
}

// Wind Wall turns aside an ordinary missile crossing it, either way: the
// bandit's bolt and the ranger's arrow miss on a natural 20, and hit when the
// ruling puts the bandit on the caster's side.
func TestIntegrationRangerWindWallDeflectsMissiles(t *testing.T) {
	_, version, err := srd521.BanditRecord()
	if err != nil {
		t.Fatal(err)
	}
	for name, walled := range map[string]bool{"across the wall": true, "same side": false} {
		e := newRangerEnv(t, "Ranger Wind Wall "+name, "wind-wall")
		var bow uuid.UUID
		e.must(testPool.QueryRow(context.Background(), `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,equipped,properties)VALUES($1,$2,'Longbow','weapon','common',true,'{"srd521_id":"longbow"}')RETURNING id`, e.campaign, e.mira).Scan(&bow))
		e.exec(`INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties)VALUES($1,$2,'Arrows','misc','common',5,'{"srd521_id":"arrows"}')`, e.campaign, e.mira)
		bandit := e.creature("Bandit", 200, 30, "none")
		e.exec(`UPDATE npcs SET properties=properties||jsonb_build_object('srd521_target',$2::jsonb) WHERE id=$1`, bandit, fmt.Sprintf(`{"profile":"bandit-v1","actor_id":"%s","distance_feet":30,"line_of_sight":true,"cover":"none","bandit":{"version":"%s","action_id":"light-crossbow"}}`, e.mira, version))
		e.area("wind-wall", areaOptions{distance: 60, size: 20})
		e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_areas,wind-wall,grounded}','true') WHERE id=$1`, e.mira)
		behind := []uuid.UUID{}
		if walled {
			behind = append(behind, bandit)
		}
		e.setStat("srd521_wind_wall_barrier", map[string]any{"profile": "wind-wall-barrier-v1", "location_id": e.location, "behind_ids": behind})
		// Cast before the fight; its Concentration carries the wall into it.
		e.cast("wind-wall", 3, e.mira)
		e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterStart}, bandit))
		if !e.encounter().Active().Player {
			t.Fatal("the foe went first")
		}
		e.dice.face = 20
		turn := e.action(combat.EncounterEndTurn)
		if strings.Contains(e.encode(turn), `"wind_wall":true`) != walled {
			t.Fatalf("%s: the bolt: %s", name, e.encode(turn))
		}
		shot := e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: srd521.MartialAttack, EntryID: bow.String()}, bandit))
		if strings.Contains(e.encode(shot), `"wind_wall":true`) != walled || (e.hp(bandit) == "200") != walled {
			t.Fatalf("%s: the arrow: hp=%s %s", name, e.hp(bandit), e.encode(shot))
		}
	}
}

func TestIntegrationRangerHuntersMarkMoves(t *testing.T) {
	e := newRangerEnv(t, "Ranger Hunter's Mark moves", "hunters-mark")
	owl := e.creature("Owl", 30, 40, "none")
	wolf := e.creature("Wolf", 30, 60, "none")
	e.setClock(1000)
	// No mark yet: the same reason whatever the cause.
	const reason = "only after the marked creature has dropped to 0"
	e.unavailable("hunters-mark:move", 0, reason)
	e.unavailable("hunters-mark:move", 1, "spends no slot")
	cast := e.cast("hunters-mark", 1, owl)
	markedOf := func() string {
		return e.scalar(`SELECT COALESCE(stats#>>'{srd521,casting,concentration,recipient_ids,0}','') FROM player_characters WHERE id=$1`, e.mira)
	}
	if markedOf() != owl.String() || cast.After == nil {
		t.Fatalf("mark: %+v", cast)
	}
	started, expires := cast.After.StartedAt, cast.After.ExpiresAt
	slots := e.slotsLeft()
	// The owl lives: it can't move, and says nothing of its Hit Points.
	e.unavailable("hunters-mark:move", 0, reason)
	e.exec(`UPDATE npcs SET hp=0,alive=false WHERE id=$1`, owl)
	p := e.prepare(e.spell("hunters-mark:move", 0))
	if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != wolf || len(p.Costs) != 1 || p.Costs[0].ResourceID != "bonus-action" {
		t.Fatalf("preview: %+v", p)
	}
	req := e.request(e.spell("hunters-mark:move", 0), wolf)
	first := e.confirm(req)
	moved := receiptAs[srd521.CohortCastReceipt](t, first)
	if !sameTurnResult(first, e.confirm(req)) || markedOf() != wolf.String() || e.slotsLeft() != slots || moved.SlotLevel != 0 || moved.After == nil || moved.After.StartedAt != started || moved.After.ExpiresAt != expires || moved.After.ID != cast.After.ID {
		t.Fatalf("move: %+v marked=%s slots=%s", moved, markedOf(), e.slotsLeft())
	}
	// The mark can't move again while its new creature lives.
	e.unavailable("hunters-mark:move", 0, reason)
	// A mark that ended can't move.
	e.exec(`UPDATE npcs SET hp=0,alive=false WHERE id=$1`, wolf)
	e.setClock(1000 + 3600)
	e.unavailable("hunters-mark:move", 0, reason)
}

func TestIntegrationRangerSpeakWithPlants(t *testing.T) {
	e := newRangerEnv(t, "Ranger Speak with Plants", "speak-with-plants")
	e.unavailable("speak-with-plants", 2, "level 3")
	// With no ruling the plants say nothing of the past day.
	none := e.cast("speak-with-plants", 3, e.mira)
	if !strings.Contains(none.Results[0].Outcome, "tell nothing") || none.SlotLevel != 3 {
		t.Fatalf("none: %+v", none)
	}
	e.refill()
	events := []any{map[string]any{"hours_ago": 20, "event": "a cart passed"}, map[string]any{"hours_ago": 3, "event": "two riders rested"}, map[string]any{"hours_ago": 30, "event": "a fire burned"}}
	e.setStat("srd521_plant_facts", map[string]any{"profile": "plant-facts-v1", "location_id": e.location, "events": events})
	preview := e.prepare(e.spell("speak-with-plants", 3))
	if raw := e.encode(preview); !preview.Available || strings.Contains(raw, "riders") {
		t.Fatalf("preview: %s", raw)
	}
	told := e.cast("speak-with-plants", 3, e.mira)
	out := told.Results[0].Outcome
	if !strings.Contains(out, "3 hours ago, two riders rested") || !strings.Contains(out, "20 hours ago, a cart passed") || strings.Contains(out, "fire") || strings.Contains(out, "uproot;") {
		t.Fatalf("told: %s", out)
	}
	// A ruling for another scene, or with an extra field, tells nothing.
	e.refill()
	e.setStat("srd521_plant_facts", map[string]any{"profile": "plant-facts-v1", "location_id": uuid.New(), "events": events})
	if got := e.cast("speak-with-plants", 3, e.mira); strings.Contains(e.encode(got), "riders") {
		t.Fatalf("a foreign ruling was read: %+v", got)
	}
}
