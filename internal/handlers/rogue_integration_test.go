//go:build integration

package handlers_test

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// newRogueTable is the isolated Rogue of level, Strength 16 (+3, which its
// Dagger's Finesse uses) and Proficiency Bonus 3 at level 5, holding only an
// equipped Dagger, against a Wolf with 40 Hit Points at 5 feet.
func newRogueTable(t *testing.T, level int) (*featureTable, uuid.UUID) {
	t.Helper()
	f := newResourceTable(t, "rogue", level, 10)
	f.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1`, f.actor)
	var dagger uuid.UUID
	f.must(testPool.QueryRow(t.Context(), `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,equipped,properties)VALUES($1,$2,'Dagger','weapon','common',true,'{"srd521_id":"dagger"}')RETURNING id`, f.campaign, f.actor).Scan(&dagger))
	f.monkWolfFoe(5)
	f.exec(`UPDATE npcs SET hp=40 WHERE id=$1`, f.target)
	return f, dagger
}

func TestIntegrationRogueSteadyAimSneakAttackAndUncannyDodge(t *testing.T) {
	f, dagger := newRogueTable(t, 5)
	steady := game.ActionIntent{Kind: combat.EncounterSteadyAim}
	attack := game.ActionIntent{Kind: srd521.MartialAttack, EntryID: dagger.String()}
	f.refused(steady, "No supported encounter")
	// The Rogue has no Longsword training.
	f.refused(game.ActionIntent{Kind: srd521.MartialAttack, EntryID: f.weapon.String()}, "")
	f.act(combat.EncounterStart, "", f.target, 18, 1)

	// Steady Aim: preview is inert; confirmation spends the Bonus Action and
	// leaves Speed 0.
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(steady)
	if !p.Available || len(p.Costs) != 1 || p.Costs[0].ResourceID != "bonus-action" || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("steady aim preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, actionStages[1:]...)
	request, result := f.races(request)
	f.replays(request, result)
	if b := f.encounter().Budget; !b.SteadyAim || b.BonusAction || b.Movement != 0 || !strings.Contains(result.Narrative, "Steady Aim") {
		t.Fatalf("steady aim: %+v %s", b, result.Narrative)
	}
	f.refused(steady, "Bonus Action")

	// The Dagger attack has Advantage, so Sneak Attack adds 3d6 at level 5.
	p = f.previewIntent(attack)
	options := strings.Join(p.Options, " ")
	if !p.Available || !strings.Contains(options, "Steady Aim") || !strings.Contains(options, "3d6") || p.Modifier.Value != 6 {
		t.Fatalf("attack preview: %+v", p)
	}
	wolf := f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target)
	request = f.request(p, f.target)
	// d20s 15 and 3, d4 2, then 3d6 of 3, 4 and 5: 2 + 3 + 12 = 17 piercing.
	faces := []int{15, 3, 2, 3, 4, 5}
	f.rollsBack(request, faces, actionStages[1:]...)
	request, result = f.races(request, faces...)
	hit := receiptAs[srd521.AttackReceipt](t, result)
	if hit.Weapon != "Dagger" || hit.Total != 21 || hit.SneakAttack == nil || hit.SneakAttack.Damage != 12 || hit.Damage != 17 || hit.DamageType != "piercing" || f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != wolf-17 || !strings.Contains(result.Narrative, "Sneak Attack added 12") {
		t.Fatalf("attack: %+v %s", hit, result.Narrative)
	}
	f.replays(request, result)
	if b := f.encounter().Budget; b.SteadyAim || !b.SneakAttackUsed {
		t.Fatalf("after attack: %+v", b)
	}

	// The Wolf's bite (d20 15, d6 6: 8 damage) waits for Uncanny Dodge.
	hp := f.hp()
	result = f.act(combat.EncounterEndTurn, "", uuid.Nil, 15, 6)
	e := f.encounter()
	if !e.UncannyDodgePending() || f.hp() != hp || !strings.Contains(result.Narrative, "Use Uncanny Dodge") {
		t.Fatalf("pending: %+v %s", e.Reaction, result.Narrative)
	}
	f.refused(game.ActionIntent{Kind: combat.EncounterDeflect}, "")
	before = campaignSnapshot(t, f.campaign)
	p = f.previewIntent(game.ActionIntent{Kind: combat.EncounterUncannyDodge})
	if !p.Available || len(p.Costs) != 1 || p.Costs[0].ResourceID != "reaction" || !strings.Contains(strings.Join(p.Options, " "), "to 4") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("uncanny preview: %+v", p)
	}
	request = f.request(p, uuid.Nil)
	f.rollsBack(request, nil, actionStages[1:]...)
	request, result = f.races(request)
	halved := receiptAs[srd521.HalvedDamage](t, result)
	if halved.Before != 8 || halved.After != 4 || f.hp() != hp-4 {
		t.Fatalf("uncanny: %+v hp=%d", halved, f.hp())
	}
	f.replays(request, result)
	if e := f.encounter(); !e.Active().Player || e.Reaction.Pending != nil || !e.Reaction.Available || e.Budget.SneakAttackUsed {
		t.Fatalf("resumed: %+v %+v", e.Reaction, e.Budget)
	}

	// The bite left the Rogue Prone; it stands. A new turn and no Advantage:
	// no Sneak Attack (d20 15, d4 2).
	f.act(combat.EncounterStand, "", uuid.Nil)
	plain := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, dagger.String(), f.target, 15, 2))
	if plain.SneakAttack != nil || plain.Damage != 5 {
		t.Fatalf("plain: %+v", plain)
	}
	// Moving first rules Steady Aim out.
	f.act(combat.EncounterMove, "", uuid.Nil)
	f.refused(steady, "moved")

	// Declining the next bite takes all of it.
	hp = f.hp()
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 15, 6)
	if result := f.act(combat.EncounterDecline, "", uuid.Nil); f.hp() != hp-8 || !strings.Contains(result.Narrative, "Uncanny Dodge declined") {
		t.Fatalf("decline: hp=%d %s", f.hp(), result.Narrative)
	}
}

func TestIntegrationRogueBelowTheFeatureLevels(t *testing.T) {
	f, dagger := newRogueTable(t, 2)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.refused(game.ActionIntent{Kind: combat.EncounterSteadyAim}, "level 3")
	// A level 2 Rogue has no Uncanny Dodge: the bite lands at once.
	f.act(srd521.MartialAttack, dagger.String(), f.target, 2)
	hp := f.hp()
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 15, 6)
	if e := f.encounter(); e.Reaction.Pending != nil || f.hp() != hp-8 {
		t.Fatalf("level 2: %+v hp=%d", e.Reaction, f.hp())
	}
}

func TestIntegrationRogueStrokeOfLuck(t *testing.T) {
	// Level 20: Wisdom +1 and Slippery Mind +6 make the save +7.
	f := newResourceTable(t, "rogue", 20, 10)
	const declaration = `{"id":"s1","ability":"wisdom","dc":20,"dc_known":true,"on_success":"half","damage_type":"psychic","dice_count":2,"die_sides":6}`
	luck := game.ActionIntent{Kind: srd521.SaveDamageResolve, EntryID: "s1" + srd521.StrokeOfLuckEntry}
	f.declare(declaration)
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(luck)
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "Stroke of Luck: if this save fails") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	hp := f.hp()
	request := f.request(p, uuid.Nil)
	// 2d6 rolls 6 and 4; the save d20 2 + 7 = 9 fails and counts as 20 + 7.
	faces := []int{6, 4, 2}
	f.rollsBack(request, faces, actionStages[1:]...)
	request, result := f.races(request, faces...)
	got := receiptAs[srd521.SaveDamageReceipt](t, result)
	if got.Outcome != "success" || got.StrokeOfLuck == nil || got.StrokeOfLuck.Original.Total != 9 || got.Check.Total != 27 || got.Damage != 5 || f.hp() != hp-5 || f.ledger().LuckSpent != 1 || f.declared() {
		t.Fatalf("receipt: %+v hp %d ledger %+v", got, f.hp(), f.ledger())
	}
	f.replays(request, result)
	// Spent until a Short or Long Rest.
	f.declare(declaration)
	f.refused(luck, "Short or Long Rest")
	if short := f.restOnce(game.ActionIntent{Kind: srd521.ShortRest}); len(short.Recovered) != 1 || f.ledger().LuckSpent != 0 {
		t.Fatalf("short rest: %+v", short)
	}
	// A hidden DC, and a level 19 Rogue, refuse it.
	f.declare(`{"id":"s1","ability":"wisdom","dc":20,"dc_known":false,"on_success":"half","damage_type":"psychic","dice_count":1,"die_sides":6}`)
	f.refused(luck, "hidden")
	young := newResourceTable(t, "rogue", 19, 10)
	young.declare(declaration)
	young.refused(luck, "level 20")
}
