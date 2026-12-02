//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

func rollChoice(entry string) game.ActionIntent {
	return game.ActionIntent{Kind: combat.EncounterRollChoice, EntryID: entry}
}

// holdDie gives the character a live d8 Bardic Inspiration die at the
// default campaign clock (08:00).
func (f *featureTable) holdDie() {
	f.t.Helper()
	f.exec(`UPDATE player_characters SET stats=stats||'{"srd521_bardic_inspiration":{"die":8,"given_by":"bard-1","given_at":28800,"expires_at":32400}}'::jsonb WHERE id=$1`, f.actor)
}

func (f *featureTable) holdsDie() bool {
	return f.number(`SELECT CASE WHEN stats ? 'srd521_bardic_inspiration' THEN 1 ELSE 0 END FROM player_characters WHERE id=$1`, f.actor) == 1
}

func (f *featureTable) heroic(held bool) {
	f.t.Helper()
	f.exec(`UPDATE player_characters SET stats=stats||jsonb_build_object('srd521_heroic_inspiration',$2::boolean) WHERE id=$1`, f.actor, held)
}

// Stroke of Luck (#1125 extended): the level 20 Rogue's missed Dagger attack
// (d20 2 + Strength 3 + Proficiency 6 = 11 against the Wolf's AC 13) waits;
// the d20 becomes a 20, a Critical Hit with the Dagger's d4 doubled.
func TestIntegrationRollWindowStrokeOfLuckOnAMissedAttack(t *testing.T) {
	f, dagger := newRogueTable(t, 20)
	strike := attackIntent(dagger)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	request := f.request(f.previewIntent(strike), f.target)
	f.rollsBack(request, []int{2}, actionStages[1:]...)
	result := f.roll(request, 2)
	miss := receiptAs[srd521.AttackReceipt](t, result)
	w := f.encounter().Active().Roll
	if miss.Outcome != "miss" || miss.Total != 11 || w == nil || !slices.Equal(w.Options, []string{srd521.RollLuck, srd521.RollAccept}) || wolfHP(f) != 40 || !strings.Contains(result.Narrative, "Choose a feature") {
		t.Fatalf("held miss: %+v %+v %s", miss, w, result.Narrative)
	}
	f.replays(request, result)

	// Everything else waits, and a choice the Rogue lacks is refused.
	f.refused(game.ActionIntent{Kind: combat.EncounterEndTurn}, "waits for your choice")
	f.refused(strike, "waits for your choice")
	f.refused(rollChoice(srd521.RollFate), "not available")
	f.refused(game.ActionIntent{Kind: combat.EncounterRollChoice, EntryID: srd521.RollLuck, Ability: "dexterity"}, "Choose one of")

	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(rollChoice(srd521.RollLuck))
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "Critical Hit") || !slices.Equal(p.Costs, []game.ActionCost{{ResourceID: srd521.FeatureStrokeOfLuck, Amount: 1}}) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	picked := f.request(p, uuid.Nil)
	f.rollsBack(picked, []int{3, 4}, actionStages...)
	done := f.roll(picked, 3, 4)
	hit := receiptAs[srd521.AttackReceipt](t, done)
	// 20 + 9 = 29; the Dagger's 1d4 doubled (3 + 4) plus Strength 3.
	if hit.Outcome != "critical-hit" || hit.Die != 20 || hit.Total != 29 || hit.Damage != 10 || hit.RollChoice == nil || !hit.RollChoice.Spent || wolfHP(f) != 30 || f.ledger().LuckSpent != 1 || f.encounter().Active().Roll != nil {
		t.Fatalf("luck: %+v hp %d", hit, wolfHP(f))
	}
	f.replays(picked, done)
	f.refused(rollChoice(srd521.RollLuck), "No failed roll")
}

// Improve Fate (#397 extended) on the level 19 Fighter's failed Hide check:
// d20 10 + Dexterity 1 = 11 against DC 15, plus 2d4 (3, 2) = 16 hides it. A
// natural 1 attack roll opens nothing: Improve Fate can't change it.
func TestIntegrationRollWindowImproveFateOnAFailedHide(t *testing.T) {
	f := newBoonEncounter(t, srd521.FeatBoonOfFate, "strength", nil)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	miss := receiptAs[srd521.AttackReceipt](t, f.roll(f.request(f.previewIntent(attackIntent(f.weapon)), f.target), 1))
	if miss.Outcome != "miss" || f.encounter().Active().Roll != nil || f.fateSpent() {
		t.Fatalf("natural 1: %+v", miss)
	}
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	f.wolfSpace(10, false, "three-quarters")
	result := f.act(combat.EncounterHide, "", uuid.Nil, 10)
	if w := f.encounter().Active().Roll; w == nil || w.Action != combat.RollHide || f.playerActor().Hidden != nil || !strings.Contains(result.Narrative, "fails. Choose a feature") {
		t.Fatalf("hide window: %+v %s", w, result.Narrative)
	}
	p := f.previewIntent(rollChoice(srd521.RollFate))
	picked := f.request(p, uuid.Nil)
	f.rollsBack(picked, []int{3, 2}, actionStages...)
	done := f.roll(picked, 3, 2)
	hide := receiptAs[engine.HideReceipt](t, done)
	if !hide.Hidden || hide.Check.Total != 16 || hide.Check.Outcome != "success" || hide.DiscoveryDC != 16 || hide.RollChoice == nil || !f.fateSpent() || f.playerActor().Hidden == nil {
		t.Fatalf("fate: %+v", hide)
	}
	f.replays(picked, done)
}

// Tactical Mind (#738) on the class feature Fighter's failed Hide check
// (Dexterity 2, d20 5 = 7 against DC 15): 1d10 of 2 still fails and spends
// nothing; on a second Hide, 1d10 of 10 succeeds and spends one Second Wind.
func TestIntegrationRollWindowTacticalMindOnAFailedHide(t *testing.T) {
	f := newResourceTable(t, "fighter", 2, 10)
	f.monkWolfFoe(5)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.wolfSpace(10, false, "three-quarters")
	f.act(combat.EncounterHide, "", uuid.Nil, 5)
	if w := f.encounter().Active().Roll; w == nil || !slices.Equal(w.Options, []string{srd521.RollTactical, srd521.RollAccept}) {
		t.Fatalf("window: %+v", w)
	}
	p := f.previewIntent(rollChoice(srd521.RollTactical))
	if !p.Available || !slices.Equal(p.Costs, []game.ActionCost{{ResourceID: srd521.FeatureSecondWind, Amount: 1}}) || !strings.Contains(strings.Join(p.Options, " "), "only if it then succeeds") {
		t.Fatalf("preview: %+v", p)
	}
	failed := receiptAs[engine.HideReceipt](t, f.roll(f.request(p, uuid.Nil), 2))
	if failed.Hidden || failed.Check.Total != 9 || failed.RollChoice.Spent || f.ledger().SecondWindSpent != 0 || f.encounter().Active().Roll != nil {
		t.Fatalf("still failed: %+v %+v", failed, f.ledger())
	}
	f.act(combat.EncounterEndTurn, "", uuid.Nil)
	f.act(combat.EncounterHide, "", uuid.Nil, 5)
	done := receiptAs[engine.HideReceipt](t, f.roll(f.request(f.previewIntent(rollChoice(srd521.RollTactical)), uuid.Nil), 10))
	if !done.Hidden || done.Check.Total != 17 || !done.RollChoice.Spent || f.ledger().SecondWindSpent != 1 {
		t.Fatalf("success: %+v %+v", done, f.ledger())
	}
	// A Fighter of level 1 has no Tactical Mind: a failed Hide opens nothing.
	g := newResourceTable(t, "fighter", 1, 10)
	g.monkWolfFoe(5)
	g.act(combat.EncounterStart, "", g.target, 18, 1)
	g.wolfSpace(10, false, "three-quarters")
	g.act(combat.EncounterHide, "", uuid.Nil, 5)
	if g.encounter().Active().Roll != nil {
		t.Fatal("level 1 opened a window")
	}
}

// Peerless Skill (#525) on the level 14 College of Lore Bard's failed Hide
// check (d20 5 + Dexterity 2 = 7 against DC 15). Its own d10 of 1 leaves 8,
// a failure that spends nothing; on the next Hide a d10 of 8 makes 15 and
// spends one Bardic Inspiration use. Edda plays no Bard
// weapon attack, so the attack roll is covered by the rules tests.
func TestIntegrationRollWindowPeerlessSkillOnAFailedHide(t *testing.T) {
	f := newResourceTable(t, "bard", 14, 16)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,subclass}','"college-of-lore"') WHERE id=$1`, f.actor)
	if sheet := f.sheet(); !srd521.HasFeature(sheet, srd521.FeaturePeerlessSkill) {
		t.Fatalf("no Peerless Skill: %+v", sheet.Capabilities)
	}
	f.monkWolfFoe(5)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.wolfSpace(10, false, "three-quarters")
	f.act(combat.EncounterHide, "", uuid.Nil, 5)
	if w := f.encounter().Active().Roll; w == nil || !slices.Equal(w.Options, []string{srd521.RollPeerless, srd521.RollAccept}) {
		t.Fatalf("window: %+v", w)
	}
	failed := receiptAs[engine.HideReceipt](t, f.roll(f.request(f.previewIntent(rollChoice(srd521.RollPeerless)), uuid.Nil), 1))
	if failed.Hidden || failed.Check.Total != 8 || failed.RollChoice.Die != 10 || failed.RollChoice.Spent || f.ledger().InspirationSpent != 0 {
		t.Fatalf("still failed: %+v %+v", failed, f.ledger())
	}
	f.act(combat.EncounterEndTurn, "", uuid.Nil)
	f.act(combat.EncounterHide, "", uuid.Nil, 5)
	done := receiptAs[engine.HideReceipt](t, f.roll(f.request(f.previewIntent(rollChoice(srd521.RollPeerless)), uuid.Nil), 8))
	if !done.Hidden || done.Check.Total != 15 || !done.RollChoice.Spent || f.ledger().InspirationSpent != 1 {
		t.Fatalf("success: %+v %+v", done, f.ledger())
	}
}

// A held Bardic Inspiration die (#512) and Heroic Inspiration on the level 5
// Rogue's missed Dagger attack (d20 2 + 6 = 8 against AC 13).
func TestIntegrationRollWindowHeldDieAndHeroicInspiration(t *testing.T) {
	f, dagger := newRogueTable(t, 5)
	f.holdDie()
	f.heroic(true)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.roll(f.request(f.previewIntent(attackIntent(dagger)), f.target), 2)
	if w := f.encounter().Active().Roll; w == nil || !slices.Equal(w.Options, []string{srd521.RollInspiration, srd521.RollHeroic, srd521.RollAccept}) {
		t.Fatalf("window: %+v", w)
	}
	// The die's 8 makes 16, a hit; it is expended, Heroic Inspiration kept.
	hit := receiptAs[srd521.AttackReceipt](t, f.roll(f.request(f.previewIntent(rollChoice(srd521.RollInspiration)), uuid.Nil), 8, 2))
	if hit.Outcome != "hit" || hit.Total != 16 || hit.Damage != 5 || hit.RollChoice.GivenBy != "bard-1" || f.holdsDie() || !f.holdsHeroic() || wolfHP(f) != 35 {
		t.Fatalf("die: %+v", hit)
	}

	// Next turn: Heroic Inspiration rerolls a miss into a natural 1, which
	// still misses; it is spent and the miss applies.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	f.roll(f.request(f.previewIntent(attackIntent(dagger)), f.target), 3)
	if w := f.encounter().Active().Roll; w == nil || !slices.Equal(w.Options, []string{srd521.RollHeroic, srd521.RollAccept}) {
		t.Fatalf("second window: %+v", w)
	}
	miss := receiptAs[srd521.AttackReceipt](t, f.roll(f.request(f.previewIntent(rollChoice(srd521.RollHeroic)), uuid.Nil), 1))
	if miss.Outcome != "miss" || miss.Die != 1 || miss.RollChoice.NewDie != 1 || f.holdsHeroic() || wolfHP(f) != 35 || f.encounter().Active().Roll != nil {
		t.Fatalf("heroic: %+v", miss)
	}

	// Accepting spends and rolls nothing.
	f.heroic(true)
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	f.roll(f.request(f.previewIntent(attackIntent(dagger)), f.target), 3)
	accepted := receiptAs[srd521.AttackReceipt](t, f.roll(f.request(f.previewIntent(rollChoice(srd521.RollAccept)), uuid.Nil)))
	if accepted.Outcome != "miss" || accepted.Total != 9 || !f.holdsHeroic() || f.encounter().Active().Roll != nil {
		t.Fatalf("accept: %+v", accepted)
	}
}
