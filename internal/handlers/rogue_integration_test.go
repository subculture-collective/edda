//go:build integration

package handlers_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// newRogueTable is a Rogue of level, Strength 16 (+3, which its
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
	save := game.ActionIntent{Kind: srd521.SaveDamageResolve, EntryID: "s1"}
	luck := game.ActionIntent{Kind: srd521.FailedSaveChoice, EntryID: srd521.FailedSaveLuck}
	f.declare(declaration)
	hp := f.hp()
	// 2d6 rolls 6 and 4; the save d20 2 + 7 = 9 fails and waits.
	if r := receiptAs[srd521.SaveDamageReceipt](t, f.roll(f.request(f.previewIntent(save), uuid.Nil), 6, 4, 2)); !slices.Equal(r.Waiting, []string{srd521.FailedSaveLuck, srd521.FailedSaveAccept}) || f.hp() != hp {
		t.Fatalf("waiting: %+v", r)
	}
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(luck)
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "Stroke of Luck") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	// It counts as 20 + 7 and rolls nothing.
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, actionStages...)
	request, result := f.races(request)
	got := receiptAs[srd521.SaveDamageReceipt](t, result)
	if got.Outcome != "success" || got.StrokeOfLuck == nil || got.StrokeOfLuck.Original.Total != 9 || got.Check.Total != 27 || got.Damage != 5 || f.hp() != hp-5 || f.ledger().LuckSpent != 1 || f.failedSaveWaits() {
		t.Fatalf("receipt: %+v hp %d ledger %+v", got, f.hp(), f.ledger())
	}
	f.replays(request, result)
	// Spent until a Short or Long Rest: the next failure applies at once.
	f.declare(declaration)
	if r := receiptAs[srd521.SaveDamageReceipt](t, f.roll(f.request(f.previewIntent(save), uuid.Nil), 1, 1, 2)); len(r.Waiting) != 0 || r.Outcome != "failure" {
		t.Fatalf("spent: %+v", r)
	}
	if short := f.restOnce(game.ActionIntent{Kind: srd521.ShortRest}); len(short.Recovered) != 1 || f.ledger().LuckSpent != 0 {
		t.Fatalf("short rest: %+v", short)
	}
	// A level 19 Rogue has none.
	young := newResourceTable(t, "rogue", 19, 10)
	young.declare(declaration)
	if r := receiptAs[srd521.SaveDamageReceipt](t, young.roll(young.request(young.previewIntent(save), uuid.Nil), 1, 1, 2)); len(r.Waiting) != 0 || r.Outcome != "failure" {
		t.Fatalf("level 19: %+v", r)
	}
}

// kit gives the Rogue a bought Poisoner's Kit on its person, unequipped.
func (f *featureTable) kit() {
	f.t.Helper()
	f.exec(`INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,equipped,properties)VALUES($1,$2,'Poisoner''s Kit','misc','common',false,'{"srd521_item":"srd-5.2.1:content/items/poisoners-kit/variant/standard"}')`, f.campaign, f.actor)
}

// foeHas reports a condition on the foe now.
func (f *featureTable) foeHas(condition string) bool {
	f.t.Helper()
	for _, a := range f.encounter().Actors {
		if !a.Player && a.Has(condition) {
			return true
		}
	}
	return false
}

// #1112 (#2158): Cunning Strike's Poison costs 1d6 and needs a Poisoner's Kit
// on the Rogue's person. The level 5 Rogue's save DC is 13 (8 + Dexterity 2 +
// Proficiency 3); the Wolf (Constitution save +1) saves against it, and again
// at the end of each of its turns.
func TestIntegrationRogueCunningPoison(t *testing.T) {
	f, _ := newRogueTable(t, 5)
	rapier := f.equip("rapier", "Rapier")
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.act(combat.EncounterSteadyAim, "", uuid.Nil)
	// Without the kit Poison is refused, and a kit that is not on the Rogue's
	// person does not count.
	f.refused(attackIntent(rapier, "cunning-poison"), "Poisoner's Kit")
	f.kit()
	p := f.previewIntent(attackIntent(rapier, "cunning-poison"))
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "Poison (1d6, Poisoner's Kit)") || !strings.Contains(strings.Join(p.Options, " "), "2d6") {
		t.Fatalf("preview: %+v", p)
	}
	// d20s 15 and 3, d8 2, then 2d6 of 3 and 4, and the Wolf's Constitution
	// save (+1) of 2: it fails DC 13.
	request := f.request(p, f.target)
	faces := []int{15, 3, 2, 3, 4, 2}
	f.rollsBack(request, faces, actionStages[1:]...)
	request, result := f.races(request, faces...)
	r := receiptAs[srd521.AttackReceipt](t, result)
	c := r.CunningStrike
	if r.SneakAttack == nil || len(r.SneakAttack.Dice) != 2 || c == nil || c.Forgone != 1 || c.DC != 13 || !c.Applied || c.Save == nil || c.Save.Ability != "constitution" || !f.foeHas(srd521.ConditionPoisoned) || len(f.encounter().TurnEffectsOn(f.target)) != 1 {
		t.Fatalf("poison: %+v %+v", r.SneakAttack, c)
	}
	f.replays(request, result)

	// The Wolf's turn: the bite has Disadvantage while it is Poisoned (d20 1
	// and 1 miss); at the end of its turn its save of 3 (+1) fails again.
	turn := f.act(combat.EncounterEndTurn, "", uuid.Nil, 1, 1, 3)
	saves := payloadOf(t, turn).Saves
	if len(saves) != 1 || saves[0].Success || !f.foeHas(srd521.ConditionPoisoned) || !strings.Contains(turn.Narrative, "continues") {
		t.Fatalf("first repeat: %+v %s", saves, turn.Narrative)
	}
	// A save of 18 ends it, and only its own instance.
	turn = f.act(combat.EncounterEndTurn, "", uuid.Nil, 1, 1, 18)
	saves = payloadOf(t, turn).Saves
	if len(saves) != 1 || !saves[0].Success || f.foeHas(srd521.ConditionPoisoned) || len(f.encounter().TurnEffects) != 0 || len(f.encounter().Afflictions) != 0 {
		t.Fatalf("ending save: %+v %s", saves, turn.Narrative)
	}
}

// newDeviousTable is a level 14 Rogue (Sneak Attack 7d6, save DC 15) with a
// Rapier against a Wolf with 400 Hit Points at 5 feet.
func newDeviousTable(t *testing.T) (*featureTable, uuid.UUID) {
	t.Helper()
	f, _ := newRogueTable(t, 14)
	f.exec(`UPDATE npcs SET hp=400 WHERE id=$1`, f.target)
	rapier := f.equip("rapier", "Rapier")
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	return f, rapier
}

// #1119, #1120, #1121 (#2158): Devious Strikes adds Daze, Knock Out and
// Obscure to Cunning Strike from level 14.
func TestIntegrationRogueKnockOut(t *testing.T) {
	f, rapier := newDeviousTable(t)
	f.act(combat.EncounterSteadyAim, "", uuid.Nil)
	// The six dice leave one of the seven.
	p := f.previewIntent(attackIntent(rapier, "cunning-knock-out"))
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "Knock Out (6d6)") || !strings.Contains(strings.Join(p.Options, " "), "rolls 1d6") {
		t.Fatalf("preview: %+v", p)
	}
	// Two effects that need more dice than the Rogue has are refused.
	f.refused(attackIntent(rapier, "cunning-knock-out", "cunning-trip"), "leaves no Sneak Attack die")
	hp := func() int { return f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) }
	// d20s 15 and 3, d8 2, 1d6 of 4, and the Wolf's Constitution save (+1) of
	// 2 fails DC 15.
	request := f.request(p, f.target)
	faces := []int{15, 3, 2, 4, 2}
	f.rollsBack(request, faces, actionStages[1:]...)
	request, result := f.races(request, faces...)
	r := receiptAs[srd521.AttackReceipt](t, result)
	c := r.CunningStrike
	if r.SneakAttack == nil || len(r.SneakAttack.Dice) != 1 || c == nil || c.Forgone != 6 || c.DC != 15 || !c.Applied || !f.foeHas(srd521.ConditionUnconscious) || !f.encounter().KnockedOut(f.target) || !strings.Contains(c.Note, "or until it takes damage") {
		t.Fatalf("knock out: %+v %+v", r.SneakAttack, c)
	}
	f.replays(request, result)
	after := hp()

	// Its turn is lost and the save at its end (d20 2) fails; it stays down.
	turn := f.act(combat.EncounterEndTurn, "", uuid.Nil, 2)
	saves := payloadOf(t, turn).Saves
	if len(saves) != 1 || saves[0].Success || !f.foeHas(srd521.ConditionUnconscious) || hp() != after {
		t.Fatalf("repeat: %+v hp %d", saves, hp())
	}
	// Any damage ends it, and only its own instance: a hit on the sleeper has
	// Advantage and is a Critical Hit within 5 feet (2d8, 14d6 of ones).
	faces = []int{15, 3, 2, 2}
	for range 14 {
		faces = append(faces, 1)
	}
	hit := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, rapier.String(), f.target, faces...))
	if hit.Outcome != "critical-hit" || f.foeHas(srd521.ConditionUnconscious) || f.encounter().KnockedOut(f.target) || len(f.encounter().Afflictions) != 0 || hp() >= after {
		t.Fatalf("damage: %+v unconscious %t", hit, f.foeHas(srd521.ConditionUnconscious))
	}
}

func TestIntegrationRogueKnockOutEndsOnASuccessfulSave(t *testing.T) {
	f, rapier := newDeviousTable(t)
	f.act(combat.EncounterSteadyAim, "", uuid.Nil)
	f.act(srd521.MartialAttack, rapier.String()+"+cunning-knock-out", f.target, 15, 3, 2, 4, 2)
	if !f.foeHas(srd521.ConditionUnconscious) {
		t.Fatal("not knocked out")
	}
	// Its save at the end of its turn (d20 18 + 1 = 19) succeeds.
	turn := f.act(combat.EncounterEndTurn, "", uuid.Nil, 18)
	if saves := payloadOf(t, turn).Saves; len(saves) != 1 || !saves[0].Success || f.foeHas(srd521.ConditionUnconscious) || len(f.encounter().TurnEffects) != 0 || !strings.Contains(turn.Narrative, "Knock Out") {
		t.Fatalf("save: %+v %s", saves, turn.Narrative)
	}
}

func TestIntegrationRogueObscure(t *testing.T) {
	f, rapier := newDeviousTable(t)
	f.act(combat.EncounterSteadyAim, "", uuid.Nil)
	// d20s 15 and 3, d8 2, 4d6 of ones, and the Wolf's Dexterity save (+2) of 2
	// fails DC 15.
	r := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, rapier.String()+"+cunning-obscure", f.target, 15, 3, 2, 1, 1, 1, 1, 2))
	c := r.CunningStrike
	if r.SneakAttack == nil || len(r.SneakAttack.Dice) != 4 || c == nil || c.Forgone != 3 || !c.Applied || !f.foeHas(srd521.ConditionBlinded) || c.Save.Ability != "dexterity" {
		t.Fatalf("obscure: %+v %+v", r.SneakAttack, c)
	}
	// Blinded, its bite has Disadvantage (d20s 1 and 1 miss); the condition
	// ends as its turn does, with no save.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1, 1)
	if f.foeHas(srd521.ConditionBlinded) || len(f.encounter().Timed) != 0 {
		t.Fatalf("still blinded: %+v", f.encounter().Timed)
	}
	// A save that succeeds (d20 18) blinds nothing.
	f.act(combat.EncounterSteadyAim, "", uuid.Nil)
	r = receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, rapier.String()+"+cunning-obscure", f.target, 15, 3, 2, 1, 1, 1, 1, 18))
	if r.CunningStrike.Applied || f.foeHas(srd521.ConditionBlinded) || r.CunningStrike.Save.Outcome != "success" {
		t.Fatalf("saved: %+v", r.CunningStrike)
	}
}

func TestIntegrationRogueDaze(t *testing.T) {
	f, rapier := newDeviousTable(t)
	f.act(combat.EncounterSteadyAim, "", uuid.Nil)
	// 2d6 of ones leave 5d6; the Wolf's Constitution save (+1) of 2 fails.
	r := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, rapier.String()+"+cunning-daze", f.target, 15, 3, 2, 1, 1, 1, 1, 1, 2))
	c := r.CunningStrike
	if len(r.SneakAttack.Dice) != 5 || c.Forgone != 2 || !c.Applied || len(f.encounter().TurnEffectsOn(f.target)) != 1 {
		t.Fatalf("daze: %+v %+v", r.SneakAttack, c)
	}
	// Out of reach, its one thing this turn is the move: it closes the
	// distance and does not bite (no dice).
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		distance := 30
		e.Space.DistanceFeet = &distance
		return nil
	})
	hp := f.hp()
	turn := f.act(combat.EncounterEndTurn, "", uuid.Nil)
	if f.hp() != hp || *f.encounter().Space.DistanceFeet != 5 || len(f.encounter().TurnEffects) != 0 || f.encounter().Budget.Dazed || !strings.Contains(turn.Narrative, "dazed") {
		t.Fatalf("dazed wolf: hp %d->%d distance %d %s", hp, f.hp(), *f.encounter().Space.DistanceFeet, turn.Narrative)
	}
	// Its next turn is ordinary: the bite (d20 1) is rolled.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
}

func TestIntegrationRogueImprovedCunningStrike(t *testing.T) {
	f, rapier := newDeviousTable(t)
	f.act(combat.EncounterSteadyAim, "", uuid.Nil)
	f.refused(attackIntent(rapier, "cunning-daze", "cunning-daze"), "")
	f.refused(attackIntent(rapier, "cunning-daze", "cunning-obscure", "cunning-trip"), "")
	p := f.previewIntent(attackIntent(rapier, "cunning-daze", "cunning-obscure"))
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "rolls 2d6") || !slices.Contains(p.SourceIDs, "srd-5.2.1:content/rogue/improved-cunning-strike") {
		t.Fatalf("preview: %+v", p)
	}
	// 7d6 - 2 - 3 = 2d6; then each effect rolls its own save: Daze's
	// Constitution (+1) 2 fails, Obscure's Dexterity (+2) 2 fails.
	request := f.request(p, f.target)
	faces := []int{15, 3, 2, 1, 1, 2, 2}
	f.rollsBack(request, faces, actionStages[1:]...)
	request, result := f.races(request, faces...)
	r := receiptAs[srd521.AttackReceipt](t, result)
	c := r.CunningStrike
	if len(r.SneakAttack.Dice) != 2 || c.Forgone != 5 || len(c.Effects) != 2 || !c.Effects[0].Applied || !c.Effects[1].Applied || c.Effects[0].Effect != "daze" || c.Effects[1].Effect != "obscure" || !f.foeHas(srd521.ConditionBlinded) || len(f.encounter().TurnEffectsOn(f.target)) != 1 {
		t.Fatalf("improved: %+v %+v", r.SneakAttack, c)
	}
	f.replays(request, result)
}

func TestIntegrationRogueDeviousStrikesNeedLevel14(t *testing.T) {
	f, _ := newRogueTable(t, 13)
	rapier := f.equip("rapier", "Rapier")
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.refused(attackIntent(rapier, "cunning-daze"), "Devious Strikes")
	// Improved Cunning Strike (level 11) allows two basic effects.
	p := f.previewIntent(attackIntent(rapier, "cunning-trip", "cunning-withdraw"))
	if !p.Available {
		t.Fatalf("two effects at 13: %+v", p)
	}
	g, _ := newRogueTable(t, 10)
	tenRapier := g.equip("rapier", "Rapier")
	g.act(combat.EncounterStart, "", g.target, 18, 1)
	g.refused(attackIntent(tenRapier, "cunning-trip", "cunning-withdraw"), "Improved Cunning Strike")
}

// wolfSpace declares the Wolf's distance, line of sight and cover to the
// Rogue, keeping its stat-block profile.
func (f *featureTable) wolfSpace(distance int, sight bool, cover string) {
	f.t.Helper()
	_, version, err := srd521.BeastRecord("wolf-v1")
	f.must(err)
	f.exec(`UPDATE npcs SET properties=$2 WHERE id=$1`, f.target, fmt.Sprintf(`{"srd521_target":{"profile":"wolf-v1","actor_id":"%s","distance_feet":%d,"line_of_sight":%t,"cover":"%s","pack_ally":{"present":false},"beast":{"version":"%s","action_id":"bite","target_size":"medium"}}}`, f.actor, distance, sight, cover, version))
}

// A Thief's Stealth Attack (Supreme Sneak, level 9): the Dagger attack from
// Hide keeps the Invisible condition for the rest of the turn, and the end of
// the turn keeps it only behind Three-Quarters or Total Cover.
func TestIntegrationThiefStealthAttackHoldsHideThroughTheTurn(t *testing.T) {
	for _, tc := range []struct {
		cover string
		kept  bool
	}{{"three-quarters", true}, {"half", false}} {
		t.Run(tc.cover, func(t *testing.T) {
			f, dagger := newRogueTable(t, 9)
			f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,subclass}','"thief"') WHERE id=$1`, f.actor)
			stealth := game.ActionIntent{Kind: srd521.MartialAttack, EntryID: dagger.String() + "+cunning-stealth-attack"}
			f.act(combat.EncounterStart, "", f.target, 18, 1)

			// Cunning Action: Hide behind Three-Quarters Cover, out of sight.
			f.wolfSpace(10, false, "three-quarters")
			f.act(combat.EncounterHide, combat.CunningActionEntry, uuid.Nil, 13)
			if f.playerActor().Hidden == nil {
				t.Fatal("the Rogue did not hide")
			}
			// The preview is inert, names the 1d6 and what survives.
			f.wolfSpace(5, true, "three-quarters")
			before := campaignSnapshot(t, f.campaign)
			p := f.previewIntent(stealth)
			options := strings.Join(p.Options, " ")
			if !p.Available || !strings.Contains(options, "Stealth Attack (1d6") || !strings.Contains(options, "4d6") || campaignSnapshot(t, f.campaign) != before {
				t.Fatalf("preview: %+v", p)
			}
			request := f.request(p, f.target)
			// d20s 15 and 3 (hidden: Advantage), d4 2, then 4d6 of 3, 4, 5 and 6.
			faces := []int{15, 3, 2, 3, 4, 5, 6}
			f.rollsBack(request, faces, actionStages[1:]...)
			request, result := f.races(request, faces...)
			f.replays(request, result)
			hit := receiptAs[srd521.AttackReceipt](t, result)
			if hit.SneakAttack == nil || len(hit.SneakAttack.Dice) != 4 || hit.CunningStrike == nil || hit.CunningStrike.Forgone != 1 || len(hit.CunningStrike.Effects) != 1 || !hit.CunningStrike.Effects[0].Applied || !strings.Contains(result.Narrative, "stay hidden") {
				t.Fatalf("attack: %+v %s", hit, result.Narrative)
			}
			player := f.playerActor()
			if player.Hidden == nil || !player.Hidden.StealthAttack || !player.Conditions.HasFromSource(srd521.ConditionInvisible, srd521.HideSource) {
				t.Fatalf("Hide did not survive the attack roll: %+v", player)
			}

			// The turn ends in the declared cover. A Rogue who stays hidden is
			// searched for: the Wolf's Wisdom (Perception) check rolls a 2.
			f.wolfSpace(10, false, tc.cover)
			var search []int
			if tc.kept {
				search = []int{2}
			}
			f.act(combat.EncounterEndTurn, "", uuid.Nil, search...)
			player = f.playerActor()
			if kept := player.Hidden != nil && player.Conditions.HasFromSource(srd521.ConditionInvisible, srd521.HideSource); kept != tc.kept || (player.Hidden != nil && player.Hidden.StealthAttack) {
				t.Fatalf("cover %s: kept=%v hidden=%+v", tc.cover, kept, player.Hidden)
			}
		})
	}

	// Without Supreme Sneak the option is refused, and with no Sneak Attack
	// damage (no Advantage) the attack roll ends Hide as usual.
	f, dagger := newRogueTable(t, 9)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.refused(game.ActionIntent{Kind: srd521.MartialAttack, EntryID: dagger.String() + "+cunning-stealth-attack"}, "Supreme Sneak")
	g, dagger := newRogueTable(t, 9)
	g.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,subclass}','"thief"') WHERE id=$1`, g.actor)
	g.act(combat.EncounterStart, "", g.target, 18, 1)
	g.wolfSpace(10, false, "three-quarters")
	g.act(combat.EncounterHide, combat.CunningActionEntry, uuid.Nil, 13)
	// A Dagger throw's counterpart: a miss deals no Sneak Attack damage.
	g.wolfSpace(5, true, "three-quarters")
	g.act(srd521.MartialAttack, dagger.String()+"+cunning-stealth-attack", g.target, 2, 1)
	if player := g.playerActor(); player.Hidden != nil || player.Conditions.Has(srd521.ConditionInvisible) {
		t.Fatalf("a missed Stealth Attack kept Hide: %+v", player)
	}
}
