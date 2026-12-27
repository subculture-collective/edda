//go:build integration

package handlers_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// newBoonEncounter stores a level 19 Fighter that took one Epic Boon with the
// given increase, against a Wolf that stands 5 feet away with 200 Hit Points.
// Strength starts at 20, so Irresistible Offense makes it 21 (modifier +5).
func newBoonEncounter(t *testing.T, boon string, ability string, edit func(map[string]any)) *featureTable {
	t.Helper()
	feats := []map[string]any{{"grant": "level-19", "feat": boon, "increases": map[string]int{ability: 1}}}
	f := &featureTable{spatialFixture: newSpatialFixture(t), faces: &fallFaces{}}
	build := map[string]any{
		"class": "fighter", "fighting_style": "", "skills": []string{"athletics", "intimidation"}, "armor": "none", "shield": false, "second_wind": 0, "hit_dice": 19,
		"abilities":      map[string]int{"strength": 20, "dexterity": 12, "constitution": 15, "intelligence": 10, "wisdom": 10, "charisma": 8},
		"feat_selection": map[string]any{"profile": srd521.FeatSelectionFixtureProfile, "isolated_entitlement": true, "background": "criminal", "species": "human", "feats": feats},
	}
	if edit != nil {
		edit(build)
	}
	stats, err := json.Marshal(map[string]any{"srd521": build})
	f.must(err)
	f.exec(`UPDATE player_characters SET stats=$2::jsonb,hp=156,max_hp=156,level=19,experience=305000 WHERE id=$1`, f.actor, stats)
	f.monkWolfFoe(5)
	f.exec(`UPDATE npcs SET hp=200 WHERE id=$1`, f.target)
	return f
}

// resist gives the foe a Resistance source to one damage type.
func (f *featureTable) resist(id, damageType string) {
	f.t.Helper()
	f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_resistances}',COALESCE(properties->'srd521_resistances','[]'::jsonb)||$2::jsonb) WHERE id=$1`, f.target, fmt.Sprintf(`[{"id":"%s","damage_type":"%s","name":"Stone hide","origin":"srd-5.2.1:content/test","ends":"when the effect ends"}]`, id, damageType))
}

// #398: Overcome Defenses and Overwhelming Strike. Strength 20 + 1 = 21
// (+5). The Wolf resists Slashing and Fire.
func TestIntegrationBoonOfIrresistibleOffense(t *testing.T) {
	f := newBoonEncounter(t, srd521.FeatBoonOfIrresistibleOffense, "strength", nil)
	f.resist("slash", "slashing")
	f.resist("fire", "fire")
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	sword := f.equip("longsword", "Longsword")
	sheet := f.sheet()
	if sheet.Abilities["strength"].Score != 21 || !srd521.HasFeat(sheet, srd521.FeatBoonOfIrresistibleOffense) {
		t.Fatalf("sheet: %+v", sheet.Abilities["strength"])
	}

	// A modified 20 is not a 20 on the d20: nothing is added, and Slashing is
	// not halved.
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(attackIntent(sword))
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "equal to your strength score (21)") || !strings.Contains(strings.Join(p.Options, " "), "ignores Resistance") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	// d20 15 + 5 + 6 = 26 hits; d8 6 + 5 = 11 slashing, in full.
	hp := f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target)
	result := f.roll(f.request(p, f.target), 15, 6)
	r := receiptAs[srd521.AttackReceipt](t, result)
	if r.Outcome != "hit" || r.Overwhelming != nil || r.Damage != 11 || r.Resistance != nil || f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != hp-11 || strings.Contains(result.Narrative, "Overwhelming Strike") {
		t.Fatalf("modified hit: %+v %s", r, result.Narrative)
	}

	// A natural 20 adds the score (21), not the modifier, as Slashing; neither
	// part is halved, and the Critical Hit doubles only the dice (2d8).
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	hp = f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target)
	request := f.request(f.previewIntent(attackIntent(sword)), f.target)
	f.rollsBack(request, []int{20, 5, 4}, actionStages[1:]...)
	request, result = f.races(request, 20, 5, 4)
	r = receiptAs[srd521.AttackReceipt](t, result)
	if r.Outcome != "critical-hit" || r.Overwhelming == nil || r.Overwhelming.Damage != 21 || r.Overwhelming.DamageType != "slashing" || r.Overwhelming.Taken != 21 || r.Damage != 5+4+5 || r.Resistance != nil || f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != hp-14-21 {
		t.Fatalf("natural 20: %+v", r)
	}
	has(t, result.Narrative, "Overwhelming Strike")
	f.replays(request, result)

	// An Unarmed Strike is an attack roll too: 1 + 5 Bludgeoning and 21 more.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	hp = f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target)
	result = f.act(combat.EncounterUnarmed, srd521.UnarmedDamage, f.target, 20)
	u := receiptAs[srd521.UnarmedReceipt](t, result)
	if u.Attack == nil || u.Attack.Overwhelming == nil || u.Attack.Overwhelming.DamageType != "bludgeoning" || f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != hp-6-21 {
		t.Fatalf("unarmed natural 20: %+v %s", u.Attack, result.Narrative)
	}
	has(t, result.Narrative, "Overwhelming Strike")

	// Without the boon the natural 20 adds nothing and Slashing Resistance
	// halves the damage.
	g := newBoonEncounter(t, srd521.FeatBoonOfTruesight, "strength", nil)
	g.resist("slash", "slashing")
	g.act(combat.EncounterStart, "", g.target, 18, 1)
	blade := g.equip("longsword", "Longsword")
	hp = g.number(`SELECT hp FROM npcs WHERE id=$1`, g.target)
	r = receiptAs[srd521.AttackReceipt](t, g.act(srd521.MartialAttack, blade.String(), g.target, 20, 5, 4))
	// 2d8 (9) + 5 = 14 halved to 7: the boon, not the feat set, ignores it.
	if r.Overwhelming != nil || r.Resistance == nil || g.number(`SELECT hp FROM npcs WHERE id=$1`, g.target) != hp-7 {
		t.Fatalf("resisted: %+v", r)
	}
}

// #395: Peerless Aim turns a miss into a hit once until the start of the
// player's next turn. It is offered after the roll, so a hit never spends it.
func TestIntegrationBoonOfCombatProwess(t *testing.T) {
	f := newBoonEncounter(t, srd521.FeatBoonOfCombatProwess, "strength", nil)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	sword := f.equip("longsword", "Longsword")

	// d20 15 + 11 hits AC 12; d8 4 + 5.
	hit := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, sword.String(), f.target, 15, 4))
	if hit.Outcome != "hit" || f.encounter().PeerlessSpent || f.encounter().Active().Roll != nil {
		t.Fatalf("a hit spent it: %+v", hit)
	}

	// A natural 1 is a miss that Peerless Aim turns into a hit: the weapon's
	// d8 rolls once (6) with Strength +5, and the use is saved.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	hp := wolfHP(f)
	f.act(srd521.MartialAttack, sword.String(), f.target, 1)
	f.waits("missed", "Hit instead with Peerless Aim", "Accept the failure")
	if wolfHP(f) != hp || f.encounter().PeerlessSpent {
		t.Fatal("the miss was not held")
	}
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(rollChoice(srd521.RollProwess))
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "the attack hits instead") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, []int{6}, actionStages[1:]...)
	if f.encounter().PeerlessSpent {
		t.Fatal("a rolled-back confirmation spent the use")
	}
	request, result := f.races(request, 6)
	r := receiptAs[srd521.AttackReceipt](t, result)
	if r.Outcome != "hit" || r.Die != 1 || r.Damage != 11 || r.RollChoice == nil || !r.RollChoice.Spent || wolfHP(f) != hp-11 || !f.encounter().PeerlessSpent {
		t.Fatalf("Peerless Aim: %+v %s", r, result.Narrative)
	}
	has(t, result.Narrative, "Peerless Aim turns the", "into a hit")
	f.replays(request, result)

	// While it is spent, a miss stays a miss. The player's next turn brings it
	// back.
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.Budget.Action = true; return nil })
	if miss := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, sword.String(), f.target, 1)); miss.Outcome != "miss" || f.encounter().Active().Roll != nil {
		t.Fatalf("second use: %+v", miss)
	}
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	if f.encounter().PeerlessSpent {
		t.Fatal("not refreshed at the start of the player's turn")
	}
	f.act(srd521.MartialAttack, sword.String(), f.target, 1)
	again := receiptAs[srd521.AttackReceipt](t, f.act(combat.EncounterRollChoice, srd521.RollProwess, uuid.Nil, 3))
	if again.Outcome != "hit" || again.Damage != 8 {
		t.Fatalf("refreshed use: %+v", again)
	}

	// Without the boon the miss stands at once.
	g := newBoonEncounter(t, srd521.FeatBoonOfTruesight, "strength", nil)
	g.act(combat.EncounterStart, "", g.target, 18, 1)
	if miss := receiptAs[srd521.AttackReceipt](t, g.act(srd521.MartialAttack, g.equip("longsword", "Longsword").String(), g.target, 1)); miss.Outcome != "miss" || g.encounter().Active().Roll != nil {
		t.Fatalf("no boon: %+v", miss)
	}
}

// light rules the light at the player's own space ("" removes the ruling).
func (f *featureTable) light(level string) {
	f.t.Helper()
	if level == "" {
		f.exec(`UPDATE player_characters SET stats=stats-'srd521_scene_light' WHERE id=$1`, f.actor)
		return
	}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_scene_light}',jsonb_build_object('profile','scene-light-v1','location_id',current_location_id,'light',jsonb_build_object($1::text,$2::text))) WHERE id=$3`, f.actor.String(), level, f.actor)
}

func (f *featureTable) merged() bool { return f.encounter().MergedWithShadows() }

// #400: Merge with Shadows is a Bonus Action in Dim Light or Darkness that
// gives Invisible until the next action, Bonus Action or Reaction; Shadowy
// Form halves every damage type but Psychic and Radiant in those lights.
func TestIntegrationBoonOfTheNightSpirit(t *testing.T) {
	f := newBoonEncounter(t, srd521.FeatBoonOfTheNightSpirit, "dexterity", nil)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	nightSpirit := game.ActionIntent{Kind: combat.EncounterNightSpirit}

	// Bright Light and an unruled space refuse, with the same words: the
	// answer discloses nothing about the light that is there.
	for _, light := range []string{"bright", ""} {
		f.light(light)
		f.refused(nightSpirit, "needs Dim Light or Darkness at your space, and Edda has no such ruling")
	}
	f.light("dim")
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(nightSpirit)
	if !p.Available || len(p.Costs) != 1 || p.Costs[0].ResourceID != "bonus-action" || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, actionStages[1:]...)
	if f.merged() {
		t.Fatal("a rolled-back confirmation merged")
	}
	request, result := f.races(request)
	// The activation's own Bonus Action doesn't end it.
	if !f.merged() || f.encounter().Budget.BonusAction || !strings.Contains(result.Narrative, "Invisible condition") {
		t.Fatalf("activation: merged=%v %s", f.merged(), result.Narrative)
	}
	f.replays(request, result)
	f.refused(nightSpirit, "already merged")

	// Moving doesn't end it; a later action does, at once.
	f.act(combat.EncounterRetreat, "", uuid.Nil)
	if !f.merged() {
		t.Fatal("moving ended Merge with Shadows")
	}
	f.act(combat.EncounterDash, "", uuid.Nil)
	if f.merged() {
		t.Fatal("an action left Merge with Shadows in place")
	}

	// Shadowy Form: in Dim Light or Darkness the Wolf's bite (1d6 + 2
	// Piercing; a 3) is halved, 5 to 2; in Bright Light and with unknown
	// light it is not.
	bite := func(light string) *srd521.ResistanceReceipt {
		g := newBoonEncounter(t, srd521.FeatBoonOfTheNightSpirit, "dexterity", nil)
		g.act(combat.EncounterStart, "", g.target, 18, 1)
		g.light(light)
		receipts := npcReceipts(t, g.act(combat.EncounterEndTurn, "", uuid.Nil, 15, 3))
		if len(receipts) == 0 || receipts[0].Outcome == "miss" {
			t.Fatalf("%s: the bite missed: %+v", light, receipts)
		}
		return receipts[0].Resistance
	}
	for _, light := range []string{"dim", "dark"} {
		if r := bite(light); r == nil || r.Before != 5 || r.After != 2 || r.Applied[0].Source != "Shadowy Form" {
			t.Fatalf("%s: %+v", light, r)
		}
	}
	for _, light := range []string{"bright", ""} {
		if r := bite(light); r != nil {
			t.Fatalf("%q light halved the bite: %+v", light, r)
		}
	}
}

// teleport rules a destination for Blink Steps; the same trusted ruling as
// Misty Step's.
func (f *featureTable) teleport(distance int, seen, occupied bool, foe int) {
	f.t.Helper()
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_teleport}',jsonb_build_object('profile','teleport-v1','location_id',current_location_id,'hidden',false,'distance_feet',$2::int,'seen',$3::boolean,'occupied',$4::boolean,'foe_distance_feet',$5::int)) WHERE id=$1`, f.actor, distance, seen, occupied, foe)
}

// #396: Blink Steps teleport up to 30 feet to a ruled unoccupied, seen space,
// immediately after an Attack or Magic action and never as a substitute for
// walking away.
func TestIntegrationBoonOfDimensionalTravel(t *testing.T) {
	f := newBoonEncounter(t, srd521.FeatBoonOfDimensionalTravel, "strength", nil)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	sword := f.equip("longsword", "Longsword")
	blink := game.ActionIntent{Kind: combat.EncounterBlinkSteps}
	const refused = "need a ruled unoccupied space you can see within 30 feet"

	// Before any action, and with no ruling, there is nothing to follow.
	f.teleport(30, true, false, 35)
	f.refused(blink, "follow an Attack or Magic action immediately")
	f.act(srd521.MartialAttack, sword.String(), f.target, 15, 4)
	f.exec(`UPDATE player_characters SET stats=stats-'srd521_teleport' WHERE id=$1`, f.actor)
	f.refused(blink, refused)
	// A destination 31 feet away, occupied, unseen: the same refusal.
	for name, args := range map[string][3]any{"31 feet": {31, true, false}, "occupied": {30, true, true}, "unseen": {30, false, false}} {
		f.teleport(args[0].(int), args[1].(bool), args[2].(bool), 35)
		if p := f.previewIntent(blink); p.Available || !strings.Contains(p.Reason, refused) {
			t.Fatalf("%s: %+v", name, p)
		}
	}

	// The ruled destination: the foe ends 35 feet away, with no Opportunity
	// Attack and no cost; the preview is inert, and the ruling is spent.
	f.teleport(30, true, false, 35)
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(blink)
	if !p.Available || len(p.Costs) != 0 || !strings.Contains(strings.Join(p.Options, " "), "teleport 30 feet") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, actionStages[1:]...)
	if *f.encounter().Space.DistanceFeet != 5 {
		t.Fatal("a rolled-back confirmation teleported")
	}
	request, result := f.races(request)
	if d := *f.encounter().Space.DistanceFeet; d != 35 || len(npcReceipts(t, result)) != 0 || !strings.Contains(result.Narrative, "no Opportunity Attack") || f.number(`SELECT count(*) FROM player_characters WHERE id=$1 AND stats ? 'srd521_teleport'`, f.actor) != 0 {
		t.Fatalf("blink: distance %d %s", d, result.Narrative)
	}
	f.replays(request, result)
	// One teleport for the action, even with another ruling.
	f.teleport(20, true, false, 25)
	f.refused(blink, "follow an Attack or Magic action immediately")

	// A move, or the end of the turn, closes the window: walking away is not
	// the teleport.
	g := newBoonEncounter(t, srd521.FeatBoonOfDimensionalTravel, "strength", nil)
	g.act(combat.EncounterStart, "", g.target, 18, 1)
	g.act(srd521.MartialAttack, g.equip("longsword", "Longsword").String(), g.target, 15, 4)
	g.act(combat.EncounterRetreat, "", uuid.Nil, 1)
	g.teleport(30, true, false, 35)
	g.refused(blink, "follow an Attack or Magic action immediately")
	// Another action that is neither an Attack nor a Magic action doesn't open it.
	h := newBoonEncounter(t, srd521.FeatBoonOfDimensionalTravel, "strength", nil)
	h.act(combat.EncounterStart, "", h.target, 18, 1)
	h.act(combat.EncounterDodge, "", uuid.Nil)
	h.teleport(30, true, false, 35)
	h.refused(blink, "follow an Attack or Magic action immediately")

	// Without the boon the action is refused.
	k := newBoonEncounter(t, srd521.FeatBoonOfTruesight, "strength", nil)
	k.act(combat.EncounterStart, "", k.target, 18, 1)
	k.act(srd521.MartialAttack, k.equip("longsword", "Longsword").String(), k.target, 15, 4)
	k.teleport(30, true, false, 35)
	k.refused(blink, "requires the Boon of Dimensional Travel")
}
