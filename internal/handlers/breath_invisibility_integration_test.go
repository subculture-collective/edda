//go:build integration

package handlers_test

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestIntegrationBreathBreaksOnlyDamagingRecipientsInvisibility(t *testing.T) {
	f := newCoverage7Table(t, srd521.DragonsBreathSpell, srd521.InvisibilitySpell, srd521.GreaterInvisibilitySpell)
	var bram uuid.UUID
	f.must(testPool.QueryRow(t.Context(), `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,level,experience,status,current_location_id,abilities)
 SELECT campaign_id,user_id,'Bram',stats,hp,max_hp,level,experience,'active',current_location_id,abilities
 FROM player_characters WHERE id=$1 RETURNING id`, f.actor).Scan(&bram))
	ruled := func(actor uuid.UUID) map[string]any {
		return map[string]any{"profile": "spell-target-v1", "actor_ids": []uuid.UUID{actor}, "location_id": f.location(), "hidden": false, "distance_feet": 0, "line_of_sight": true, "cover": "none", "willing": true}
	}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, bram, encodeJSON(t, ruled(f.actor)))
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, f.actor, encodeJSON(t, ruled(bram)))
	prepare := func(actor uuid.UUID, entry string, slot int) *game.ActionPreview {
		campaign, pc, err := game.ReadActionSnapshot(t.Context(), testPool, f.campaign, actor, testUserID, false)
		f.must(err)
		plan, err := game.PrepareStoredAction(t.Context(), testPool, campaign, pc, game.ActionIntent{ActorID: actor, Kind: srd521.SpellCast, EntryID: entry, SlotLevel: slot}, false)
		f.must(err)
		return plan.Preview
	}
	cast := func(actor uuid.UUID, entry string, slot int, targets ...uuid.UUID) *engine.TurnResult {
		req := f.request(prepare(actor, entry, slot), targets[0])
		if len(targets) > 1 {
			req.TargetID = uuid.Nil
			req.TargetIDs = targets
		}
		return f.roll(req)
	}
	cast(f.actor, "dragons-breath:fire", 2, bram)
	cast(bram, "invisibility", 3, bram, f.actor)
	check := func(actor uuid.UUID, want string) {
		t.Helper()
		now, err := game.ReadSpellClock(t.Context(), testPool, f.campaign)
		f.must(err)
		got, err := game.SpellInvisibility(t.Context(), testPool, f.campaign, actor, now)
		f.must(err)
		if got != want {
			t.Fatalf("actor %s invisibility source %q, want %q", actor, got, want)
		}
	}
	check(bram, srd521.InvisibilitySource)
	check(f.actor, srd521.InvisibilitySource)
	area := map[string]any{"profile": "spell-area-v1", "location_id": f.location(), "hidden": false, "distance_feet": 0, "clear_path": true, "size_feet": 15, "creature_ids": []uuid.UUID{f.target}, "half_cover_ids": []uuid.UUID{}, "three_quarters_cover_ids": []uuid.UUID{}, "object_ids": []uuid.UUID{}}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_areas}',jsonb_build_object('dragons-breath',$2::jsonb)) WHERE id=$1`, bram, encodeJSON(t, area))
	foe := ruled(bram)
	foe["max_hp"], foe["dexterity_save_modifier"], foe["willing"] = 200, 1, false
	f.exec(`UPDATE npcs SET properties=jsonb_set(jsonb_set(properties,'{srd521_spell_target}',$2::jsonb),'{srd521_resistances}','[{"id":"fire-resistance","damage_type":"fire","name":"Fire Resistance","origin":"srd-5.2.1:content/test","ends":"after this case"}]') WHERE id=$1`, f.target, encodeJSON(t, foe))
	ready := func() engine.PreparedAction { return f.request(prepare(bram, "dragons-breath:repeat", 0), bram) }
	hp := f.hpOf(f.target)
	zero := receiptAs[srd521.CohortCastReceipt](t, f.roll(ready(), 1, 1, 1, 20))
	if f.hpOf(f.target) != hp || zero.SlotLevel != 0 || len(zero.Results) != 1 || !strings.Contains(zero.Results[0].Outcome, "1 fire") {
		t.Fatalf("expected rolled Fire fully mitigated, got %+v (hp=%d)", zero, f.hpOf(f.target))
	}
	check(bram, srd521.InvisibilitySource)
	check(f.actor, srd521.InvisibilitySource)
	f.exec(`UPDATE npcs SET properties=properties-'srd521_resistances' WHERE id=$1`, f.target)
	req := ready()
	f.rollsBack(req, []int{5, 5, 5, 3}, actionStages...)
	check(bram, srd521.InvisibilitySource)
	req, result := f.races(req, 5, 5, 5, 3)
	f.replays(req, result)
	check(bram, "")
	check(f.actor, srd521.InvisibilitySource)
	if f.hpOf(f.target) != hp-15 {
		t.Fatalf("damage/confirmation duplicated or missing: hp=%d", f.hpOf(f.target))
	}

	// A fresh greater spell is separately concentrated on by Bram; the other
	// caster still owns the live breath grant. Another damaging exhalation does
	// not remove the greater spell.
	cast(bram, "greater-invisibility", 4, bram)
	check(bram, srd521.GreaterInvisibilitySource)
	f.roll(ready(), 5, 5, 5, 3)
	if f.hpOf(f.target) != hp-30 {
		t.Fatalf("greater case did not actually deal damage: hp=%d", f.hpOf(f.target))
	}
	check(bram, srd521.GreaterInvisibilitySource)
}
