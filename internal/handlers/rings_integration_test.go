//go:build integration

package handlers_test

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// ring puts a bought ring on the actor and attunes to it.
func (f *featureTable) ring(family string) uuid.UUID {
	f.t.Helper()
	id := f.magic("Ring", "misc", "rare", boughtMagic(family, "standard", ""))
	f.act(srd521.EquipmentEquip, id.String(), uuid.Nil)
	f.act(srd521.ItemAttune, id.String(), uuid.Nil)
	return id
}

// #2357 I28: a Ring of Evasion turns a failed Dexterity save into a success for
// a Reaction and a charge, answers no other save, and regains charges at dawn.
func TestIntegrationRingOfEvasion(t *testing.T) {
	f := newThiefTable(t, 5, false)
	ring := f.ring(srd521.RingOfEvasionID)
	hp := f.hp()
	declare := func(id, ability string) *game.ActionPreview {
		t.Helper()
		f.declare(`{"id":"` + id + `","ability":"` + ability + `","dc":25,"dc_known":true,"on_success":"half","damage_type":"fire","dice_count":2,"die_sides":6}`)
		p := f.previewIntent(game.ActionIntent{Kind: srd521.SaveDamageResolve, EntryID: id})
		if offered := strings.Contains(strings.Join(p.Options, " "), "until you choose the Ring of Evasion"); offered != (ability == "dexterity") {
			t.Fatalf("%s: %+v", ability, p)
		}
		return p
	}
	// 2d6 (6, 3), d20 2: the save fails and waits.
	waiting := receiptAs[srd521.SaveDamageReceipt](t, f.roll(f.request(declare("s1", "dexterity"), uuid.Nil), 6, 3, 2))
	if !slices.Equal(waiting.Waiting, []string{srd521.FailedSaveRing, srd521.FailedSaveAccept}) || f.hp() != hp || !strings.Contains(encodeJSON(t, f.sheet().FailedSave.Choices), "Ring of Evasion") {
		t.Fatalf("waiting: %+v", waiting)
	}
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(game.ActionIntent{Kind: srd521.FailedSaveChoice, EntryID: srd521.FailedSaveRing})
	if !p.Available || !slices.Equal(p.Costs, []game.ActionCost{{ResourceID: "reaction", Amount: 1}, {ResourceID: "item-charge:" + ring.String(), Amount: 1}}) || !strings.Contains(p.Options[0], "1 of the 3 charges") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, append([][2]string{{"items", "UPDATE"}}, actionStages...)...)
	request, result := f.races(request)
	r := receiptAs[srd521.SaveDamageReceipt](t, result)
	if r.Outcome != "success" || r.Check.Outcome != "success" || r.Ring == nil || r.Ring.Before != 3 || r.Ring.After != 2 || f.hp() != hp-4 || f.failedSaveWaits() || f.itemProperty(ring, srd521.ItemChargesKey) != "2" {
		t.Fatalf("receipt: %+v hp %d", r, f.hp())
	}
	if !strings.Contains(result.Narrative, "Reaction: the Ring of Evasion turns the failed save (total") || !strings.Contains(result.Narrative, "spends 1 charge and has 2 left") {
		t.Fatal(result.Narrative)
	}
	f.replays(request, result)

	// Another ability's save, or an empty ring, leaves the failure alone.
	f.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, f.actor)
	f.roll(f.request(declare("s2", "constitution"), uuid.Nil), 6, 3, 2)
	f.exec(`UPDATE items SET properties=properties||'{"srd521_charges":0}' WHERE id=$1`, ring)
	f.declare(`{"id":"s3","ability":"dexterity","dc":25,"dc_known":true,"on_success":"half","damage_type":"fire","dice_count":2,"die_sides":6}`)
	f.act(srd521.SaveDamageResolve, "s3", uuid.Nil, 1, 1, 2)
	if f.failedSaveWaits() || f.hp() != hp-11 {
		t.Fatalf("without the ring: hp %d of %d", f.hp(), hp)
	}
	// 1d3 at each dawn: a 2. The ring starts fresh on day 3, so the skipped days
	// give it nothing.
	f.exec(`UPDATE items SET properties=properties-'`+srd521.ItemDawnsKey+`' WHERE id=$1`, ring)
	f.exec(`INSERT INTO campaign_time(campaign_id,day,hour,minute,second) VALUES($1,3,22,0,0) ON CONFLICT(campaign_id) DO UPDATE SET day=3,hour=22,minute=0,second=0`, f.campaign)
	f.act(srd521.LongRest, "", uuid.Nil, 2)
	if got := f.itemProperty(ring, srd521.ItemChargesKey); got != "2" {
		t.Fatalf("after the dawn: %s charges", got)
	}
}

// #2357 I28: a Ring of Feather Falling softens a fall from any height, before a
// live Feather Fall is used up, and only for whoever is attuned to it.
func TestIntegrationRingOfFeatherFalling(t *testing.T) {
	for _, attuned := range []bool{false, true} {
		e := newCircleEnv(t, "Feather ring")
		e.setClock(1000)
		e.wears(srd521.RingOfFeatherFallID, attuned)
		e.exec(`UPDATE player_characters SET hp=80,max_hp=80,stats=jsonb_set(stats,'{srd521_feather_fall}','{"cast_id":"c1","caster_id":"x","started_at":990,"expires_at":1050}') WHERE id=$1`, e.mira)
		fall := e.declareFall(e.mira, 900)
		intent := game.ActionIntent{ActorID: e.mira, Kind: srd521.FallResolve, EntryID: fall}
		p := e.prepare(intent)
		if !p.Available || strings.Contains(p.Options[0], "Ring of Feather Falling: descend 60 feet each round and land without falling damage; you do not fall Prone") != attuned {
			t.Fatalf("attuned %v: %+v", attuned, p)
		}
		e.dice.face = 1
		result := e.confirm(e.request(intent))
		r := receiptAs[srd521.FallReceipt](t, result)
		if attuned != (r.Ring == "Ring of Feather Falling" && r.Damage == 0 && len(r.Dice) == 0 && !r.ProneAfter && !r.FeatherFall) || attuned != strings.Contains(result.Narrative, "Ring of Feather Falling: Mira descends 60 feet each round and lands without damage.") {
			t.Fatalf("attuned %v: %+v; %s", attuned, r, result.Narrative)
		}
		if e.scalar(`SELECT (stats ? 'srd521_feather_fall')::text FROM player_characters WHERE id=$1`, e.mira) != "true" {
			t.Fatalf("attuned %v: the spell ended", attuned)
		}
		water := e.declareFall(e.mira, 50)
		e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_fall,landing}','"water"') WHERE id=$1`, e.mira)
		e.setClock(5000)
		if p := e.prepare(game.ActionIntent{ActorID: e.mira, Kind: srd521.FallResolve, EntryID: water, Skill: "athletics"}); p.Available == attuned || attuned && !strings.Contains(p.Reason, "Ring of Feather Falling lands you without damage; no Reaction is needed") {
			t.Fatalf("attuned %v: %+v", attuned, p)
		}
	}
}

// #2357 I28: with a Ring of Free Action on, magic can't paralyze or restrain and
// Difficult Terrain costs nothing extra, but no nonmagical restraint gives way.
func TestIntegrationRingOfFreeAction(t *testing.T) {
	e := newCircleEnv(t, "Free Action")
	e.wears(srd521.RingOfFreeActionID, true)
	apply := func(condition, source string) *srd521.ConditionInstanceReceipt {
		t.Helper()
		tx, err := testPool.Begin(context.Background())
		e.must(err)
		defer func() { _ = tx.Rollback(context.Background()) }()
		r, err := engine.ApplyConditionInstance(context.Background(), tx, e.campaign, e.mira, nil, srd521.ConditionInstance{ID: "x", Condition: condition, Source: source}, e.dice)
		e.must(err)
		return r
	}
	for _, condition := range []string{srd521.ConditionParalyzed, srd521.ConditionRestrained} {
		if spell := apply(condition, srd521.HoldPersonSource); spell.Applied || !spell.Immune {
			t.Fatalf("%s from magic: %+v", condition, spell)
		}
	}
	if poisoned := apply(srd521.ConditionPoisoned, srd521.StinkingCloudSource); !poisoned.Applied {
		t.Fatal("the ring kept Poisoned away")
	}

	rival := startWaveEncounter(t, e, true)
	e.area("web", areaOptions{distance: 60, size: 20, creatures: []uuid.UUID{e.mira, rival}, anchor: srd521.WebAnchored})
	e.cast("web", 2, e.mira)
	if a := e.actorOf(e.mira); !a.FreeMovement || !a.RingFree || e.encounter().MoveCost() != 5 {
		t.Fatalf("in the webs: %+v at %d feet a step", a, e.encounter().MoveCost())
	}
	e.endTurnWith(3)
	if e.actorOf(e.mira).Has(srd521.ConditionRestrained) || !e.actorOf(rival).Has(srd521.ConditionRestrained) {
		t.Fatalf("the web: %+v, %+v", e.actorOf(e.mira).Instances, e.actorOf(rival).Instances)
	}
	e.mutateEncounter(func(enc *combat.Encounter) {
		for i := range enc.Actors {
			if enc.Actors[i].Player {
				enc.Actors[i].Instances = []srd521.ConditionInstance{{ID: "grip", Condition: srd521.ConditionGrappled, Source: "srd-5.2.1:content/rules-glossary/unarmed-strike", Creator: rival.String(), Hand: srd521.GrappleHandMain, ReachFeet: 5, EscapeDC: 30}}
			}
		}
		enc.ResetBudget()
	})
	if p := e.prepare(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterEscape, Skill: srd521.FreeEscapeSkill}); p.Available || e.offersFreeEscape() {
		t.Fatalf("the ring opened a grip: %+v", p)
	}
}

// #2357 I28: a Ring of Warmth takes 2d8 from Cold damage, before any Resistance,
// and rolls nothing for another type.
func TestIntegrationRingOfWarmth(t *testing.T) {
	f := newThiefTable(t, 5, false)
	f.ring(srd521.RingOfWarmthID)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_resistances}','[{"id":"test:cold","damage_type":"cold","name":"Test ward","origin":"a test","ends":"when the test ends"}]') WHERE id=$1`, f.actor)
	hp := f.hp()
	declare := func(id, damage string) engine.PreparedAction {
		t.Helper()
		f.declare(`{"id":"` + id + `","ability":"constitution","dc":25,"dc_known":true,"on_success":"half","damage_type":"` + damage + `","dice_count":4,"die_sides":8}`)
		return f.request(f.previewIntent(game.ActionIntent{Kind: srd521.SaveDamageResolve, EntryID: id}), uuid.Nil)
	}
	// 4d8 (8, 8, 3, 2) = 21, a failed save, and 2d8 (4, 3) = 7: 14, halved to 7.
	request := declare("s1", "cold")
	faces := []int{8, 8, 3, 2, 2, 4, 3}
	f.rollsBack(request, faces, actionStages...)
	request, result := f.races(request, faces...)
	r := receiptAs[srd521.SaveDamageReceipt](t, result)
	if r.Damage != 7 || f.hp() != hp-7 || r.Resistance == nil || r.Resistance.Before != 21 || r.Resistance.Warmed == nil || r.Resistance.Warmed.After != 14 {
		t.Fatalf("cold: %+v %+v", r, r.Resistance)
	}
	if !strings.Contains(result.Narrative, "Ring of Warmth takes 7 (2d8) from Cold damage, 21 to 14.") {
		t.Fatal(result.Narrative)
	}
	f.replays(request, result)
	f.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, f.actor)
	f.roll(declare("s2", "fire"), 1, 1, 1, 1, 2)
	if f.hp() != hp-4 {
		t.Fatalf("fire: %d of %d", f.hp(), hp)
	}
}

// #2357 I28: a Ring of Regeneration gives 1d6 for every 10 minutes that pass
// while it is worn, whoever passed them, and forgets the time it is off.
func TestIntegrationRingOfRegeneration(t *testing.T) {
	f := newThiefTable(t, 5, false)
	ring := f.ring(srd521.RingOfRegenerationID)
	paid := func() string { return f.itemProperty(ring, srd521.ItemRegeneratedKey) }
	pass := func(seconds int) {
		t.Helper()
		now := f.clock() + seconds
		f.exec(`INSERT INTO campaign_time(campaign_id,day,hour,minute,second) VALUES($1,$2,$3,$4,$5) ON CONFLICT(campaign_id) DO UPDATE SET day=$2,hour=$3,minute=$4,second=$5`, f.campaign, now/86400+1, now/3600%24, now/60%60, now%60)
	}
	if paid() != strconv.Itoa(f.clock()) {
		t.Fatalf("put on at %d: paid to %q", f.clock(), paid())
	}
	full := f.hp()
	f.exec(`UPDATE player_characters SET hp=5 WHERE id=$1`, f.actor)
	start := f.clock()
	// The storyteller passes 25 minutes: two 10-minute spans are paid with the
	// next confirmed action, and 5 minutes are kept.
	pass(25 * 60)
	check := game.ActionIntent{Kind: srd521.AbilityCheck, Ability: "strength"}
	request := f.request(f.previewIntent(check), uuid.Nil)
	faces := []int{10, 4, 2}
	f.rollsBack(request, faces, append([][2]string{{"items", "UPDATE"}}, actionStages...)...)
	request, result := f.races(request, faces...)
	if f.hp() != 11 || paid() != strconv.Itoa(start+20*60) || !strings.Contains(result.Narrative, "regains 6 Hit Points from the Ring of Regeneration (2d6 over the time that passed), 5 to 11.") {
		t.Fatalf("hp %d, paid to %s: %s", f.hp(), paid(), result.Narrative)
	}
	f.replays(request, result)
	pass(4 * 60)
	f.roll(f.request(f.previewIntent(check), uuid.Nil), 10)

	// It stops at the maximum.
	f.exec(`UPDATE player_characters SET hp=max_hp-3 WHERE id=$1`, f.actor)
	pass(3600)
	f.roll(f.request(f.previewIntent(check), uuid.Nil), 10, 5)
	if f.hp() != full {
		t.Fatalf("hp %d of %d", f.hp(), full)
	}

	// Off for an hour: that time is never paid.
	f.exec(`UPDATE player_characters SET hp=5 WHERE id=$1`, f.actor)
	f.act(srd521.EquipmentRemove, ring.String(), uuid.Nil)
	if paid() != "" {
		t.Fatalf("taken off, but paid to %s", paid())
	}
	pass(3600)
	f.act(srd521.EquipmentEquip, ring.String(), uuid.Nil)
	if f.hp() != 5 || paid() != strconv.Itoa(f.clock()) {
		t.Fatalf("back on: hp %d, paid to %s at %d", f.hp(), paid(), f.clock())
	}
}
