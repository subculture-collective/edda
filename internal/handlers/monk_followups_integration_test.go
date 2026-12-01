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
)

func (f *featureTable) openHand() {
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,monk}',stats->'srd521'->'monk'||'{"subclass":"warrior-of-the-open-hand"}') WHERE id=$1`, f.actor)
}

// vibrate puts Quivering Palm in the wolf for days more campaign days (or
// before now, when negative).
func (f *featureTable) vibrate(expires int) {
	now := f.campaignClock()
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,monk,quivering_palm}',$2::jsonb) WHERE id=$1`, f.actor, fmt.Sprintf(`{"target_id":"%s","target":"Wolf","started_at":%d,"expires_at":%d}`, f.target, now-10, now+expires))
}

func TestIntegrationHeightenedFlurryAndOpenHandTechnique(t *testing.T) {
	// Level 10 Open Hand: Martial Arts d8, Strength 12, Focus save DC 14. The
	// wolf has 11 Hit Points, AC 12, Strength +2, Dexterity +2, Constitution +1.
	f := monkFocusTable(t, 10)
	f.openHand()
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	hp := f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target)

	entry := "martial-arts+flurry+hand-addle+hand-topple+hand-none"
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(strike(entry))
	options := strings.Join(p.Options, " ")
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "monks-focus", Amount: 1}) || !strings.Contains(options, "three Unarmed Strikes") || !strings.Contains(options, "Topple: a Dexterity saving throw against DC 14") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, f.target)
	// Strike 1 hits (d20 15, d8 1) and Addles; strike 2 hits and Topples: the
	// wolf's Dexterity save d20 3 + 2 fails; strike 3 has Advantage against the
	// Prone wolf (d20 15 and 4, d8 1) and takes no technique.
	faces := []int{15, 1, 15, 1, 3, 15, 4, 1}
	f.rollsBack(request, faces, actionStages[1:]...)
	request, result := f.races(request, faces...)
	got := receiptAs[srd521.UnarmedReceipt](t, result)
	if len(got.Strikes) != 3 || len(got.Techniques) != 2 || got.Techniques[0].Effect != "addle" || !got.Techniques[1].Applied || got.Techniques[1].Strike != 2 || got.Techniques[1].Save.Outcome != "failure" || got.Focus == nil || *got.Focus != (srd521.FocusSpend{Before: 10, After: 9}) {
		t.Fatalf("receipt: %+v effect %s", got, got.Effect)
	}
	if f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != hp-6 || f.monkField("focus_spent") != 1 {
		t.Fatalf("hp %d focus spent %d", f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target), f.monkField("focus_spent"))
	}
	f.replays(request, result)
	if foe := f.foe(); !foe.NoOpportunity || !foe.Prone {
		t.Fatalf("foe: %+v", foe)
	}

	// Push moves the creature away from the Monk; a push beyond reach leaves
	// the second strike unmade, and the Focus Point is spent once.
	g := monkFocusTable(t, 10)
	g.openHand()
	g.act(combat.EncounterStart, "", g.target, 18, 1)
	pushed := receiptAs[srd521.UnarmedReceipt](t, g.act(combat.EncounterUnarmed, "martial-arts+flurry+hand-push10", g.target, 15, 1, 4))
	if len(pushed.Strikes) != 1 || len(pushed.Techniques) != 1 || !pushed.Techniques[0].Applied || pushed.Techniques[0].PushedFeet != 10 || pushed.Techniques[0].Save.Ability != "strength" || g.encounter().FoeDistance() != 15 || g.monkField("focus_spent") != 1 || !strings.Contains(pushed.Effect, "out of reach") {
		t.Fatalf("push: %+v distance %d", pushed, g.encounter().FoeDistance())
	}
	// A save that succeeds changes nothing, and Push uses Strength, not
	// Constitution.
	h := monkFocusTable(t, 10)
	h.openHand()
	h.act(combat.EncounterStart, "", h.target, 18, 1)
	held := receiptAs[srd521.UnarmedReceipt](t, h.act(combat.EncounterUnarmed, "martial-arts+flurry+hand-push+hand-none", h.target, 15, 1, 18, 15, 1, 15, 1))
	if len(held.Strikes) != 3 || held.Techniques[0].Applied || h.encounter().FoeDistance() != 5 {
		t.Fatalf("held: %+v", held)
	}
	// A miss gives no technique.
	i := monkFocusTable(t, 10)
	i.openHand()
	i.act(combat.EncounterStart, "", i.target, 18, 1)
	missed := receiptAs[srd521.UnarmedReceipt](t, i.act(combat.EncounterUnarmed, "martial-arts+flurry+hand-addle+hand-addle", i.target, 2, 2, 2))
	if len(missed.Techniques) != 0 || i.foe().NoOpportunity {
		t.Fatalf("miss: %+v", missed.Techniques)
	}

	// Refusals: a technique with no Flurry or without the subclass, more
	// techniques than strikes, and a level 9 Flurry has only two strikes.
	plain := monkFocusTable(t, 10)
	plain.act(combat.EncounterStart, "", plain.target, 18, 1)
	plain.refused(strike("martial-arts+flurry+hand-addle"), "Warrior of the Open Hand")
	plain.refused(strike("martial-arts+hand-addle"), "Choose Unarmed Strike")
	plain.refused(strike("martial-arts+flurry+hand-addle+hand-addle+hand-addle+hand-addle"), "Choose Unarmed Strike")
	young := monkFocusTable(t, 9)
	young.openHand()
	young.act(combat.EncounterStart, "", young.target, 18, 1)
	young.refused(strike("martial-arts+flurry+hand-addle+hand-addle+hand-addle"), "2 strikes")
	two := receiptAs[srd521.UnarmedReceipt](t, young.act(combat.EncounterUnarmed, "martial-arts+flurry", young.target, 15, 1, 15, 1))
	if len(two.Strikes) != 2 {
		t.Fatalf("level 9 strikes: %d", len(two.Strikes))
	}
}

func TestIntegrationPerfectFocusAtInitiative(t *testing.T) {
	// Level 15 has 15 Focus Points.
	for name, tc := range map[string]struct {
		spent      int
		entry      string
		faces      []int
		wantSpent  int
		wantOption bool
	}{
		"none left gains four": {15, "", []int{18, 1}, 11, true},
		"three gains one":      {12, "", []int{18, 1}, 11, true},
		"four is unchanged":    {11, "", []int{18, 1}, 11, false},
		"five is unchanged":    {10, "", []int{18, 1}, 10, false},
		"metabolism, not both": {12, srd521.UncannyMetabolismEntry, []int{18, 1, 4}, 0, false},
	} {
		f := monkFocusTable(t, 15)
		f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,monk,focus_spent}',to_jsonb($2::int)) WHERE id=$1`, f.actor, tc.spent)
		before := campaignSnapshot(t, f.campaign)
		p := f.previewIntent(game.ActionIntent{Kind: combat.EncounterStart, EntryID: tc.entry})
		if got := strings.Contains(strings.Join(p.Options, " "), "Perfect Focus"); !p.Available || got != tc.wantOption || campaignSnapshot(t, f.campaign) != before {
			t.Fatalf("%s: preview %v %+v", name, got, p)
		}
		request := f.request(p, f.target)
		if tc.wantOption || tc.entry != "" {
			f.rollsBack(request, tc.faces, actionStages[:1]...)
		}
		request, result := f.races(request, tc.faces...)
		if f.monkField("focus_spent") != tc.wantSpent {
			t.Errorf("%s: focus spent %d, want %d", name, f.monkField("focus_spent"), tc.wantSpent)
		}
		f.replays(request, result)
	}
	// Level 14 has no Perfect Focus.
	young := monkFocusTable(t, 14)
	young.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,monk,focus_spent}','14') WHERE id=$1`, young.actor)
	young.act(combat.EncounterStart, "", young.target, 18, 1)
	if young.monkField("focus_spent") != 14 {
		t.Errorf("level 14 regained Focus: %d", young.monkField("focus_spent"))
	}
}

func TestIntegrationQuiveringPalmDetonation(t *testing.T) {
	// Level 17 Open Hand: Focus save DC 16. The wolf's Constitution save is +1
	// and the ten d12 faces 2 to 11 add up to 65.
	palm := func() *featureTable {
		f := monkFocusTable(t, 17)
		f.openHand()
		f.exec(`UPDATE npcs SET hp=200 WHERE id=$1`, f.target)
		f.act(combat.EncounterStart, "", f.target, 18, 1)
		f.vibrate(86400 * 17)
		return f
	}
	damage := []int{2, 3, 4, 5, 6, 7, 8, 9, 10, 11}
	f := palm()
	detonate := game.ActionIntent{Kind: combat.EncounterEndPalm, EntryID: srd521.PalmDetonateEntry}
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(detonate)
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "action", Amount: 1}) || !strings.Contains(strings.Join(p.Options, " "), "10d12 Force") || len(p.Targets) != 1 || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, f.target)
	faces := append([]int{5}, damage...)
	f.rollsBack(request, faces, actionStages[1:]...)
	request, result := f.races(request, faces...)
	got := receiptAs[srd521.PalmReceipt](t, result)
	if got.Detonation == nil || got.Detonation.Damage != 65 || got.Detonation.Half || got.Detonation.Taken != 65 || got.Detonation.Save.Outcome != "failure" || got.Detonation.DC != 16 || f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != 135 {
		t.Fatalf("failed save: %+v", got.Detonation)
	}
	f.replays(request, result)
	if f.sheet().QuiveringPalm != nil || f.encounter().Budget.Action || f.monkField("focus_spent") != 0 {
		t.Fatalf("after: palm %+v budget %+v focus %d", f.sheet().QuiveringPalm, f.encounter().Budget, f.monkField("focus_spent"))
	}
	// It happens once.
	f.refused(detonate, "No creature is under")
	f.refused(game.ActionIntent{Kind: combat.EncounterEndPalm}, "No creature is under")

	// A successful save halves it, and forgoing one attack takes an attack of
	// the Attack action, leaving the other.
	g := palm()
	attack := game.ActionIntent{Kind: combat.EncounterEndPalm, EntryID: srd521.PalmDetonateAttackEntry}
	if p := g.previewIntent(attack); !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "attack-action", Amount: 1}) {
		t.Fatalf("attack preview: %+v", p)
	}
	half := receiptAs[srd521.PalmReceipt](t, g.roll(g.request(g.previewIntent(attack), g.target), append([]int{20}, damage...)...))
	if half.Detonation == nil || half.Detonation.Damage != 32 || !half.Detonation.Half || g.number(`SELECT hp FROM npcs WHERE id=$1`, g.target) != 168 {
		t.Fatalf("half: %+v", half.Detonation)
	}
	if b := g.encounter().Budget; b.Action || b.Attacks != 1 {
		t.Fatalf("budget: %+v", b)
	}
	if p := g.previewIntent(strike("martial-arts")); !p.Available || p.Costs[0].ResourceID != "extra-attack" {
		t.Fatalf("the other attack: %+v", p)
	}

	// With the Attack action already under way, the forgone attack is one of
	// its remaining ones.
	h := palm()
	h.act(combat.EncounterUnarmed, "martial-arts", h.target, 2)
	if p := h.previewIntent(attack); !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "extra-attack", Amount: 1}) {
		t.Fatalf("mid-action preview: %+v", p)
	}
	h.act(combat.EncounterEndPalm, srd521.PalmDetonateAttackEntry, h.target, append([]int{5}, damage...)...)
	if b := h.encounter().Budget; b.Attacks != 0 {
		t.Fatalf("mid-action budget: %+v", b)
	}
	h.refused(strike("martial-arts"), "no eligible action")

	// Refusals: expired vibrations, no action left, a forged entry, another
	// creature, a Monk below level 17 and an ordinary harmless end that needs
	// nothing.
	e := palm()
	e.vibrate(-1)
	e.refused(detonate, "No creature is under")
	spent := palm()
	spent.act(combat.EncounterDodge, "", uuid.Nil)
	spent.refused(detonate, "no eligible action")
	forged := palm()
	forged.refused(game.ActionIntent{Kind: combat.EncounterEndPalm, EntryID: "detonate-twice"}, "Quivering Palm")
	forged.refused(game.ActionIntent{Kind: combat.EncounterEndPalm, EntryID: srd521.PalmDetonateEntry, Skill: "athletics"}, "Quivering Palm")
	other := palm()
	other.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,monk,quivering_palm,target_id}',to_jsonb($2::text)) WHERE id=$1`, other.actor, uuid.NewString())
	other.refused(detonate, "not in this encounter")
	harmless := palm()
	if p := harmless.previewIntent(game.ActionIntent{Kind: combat.EncounterEndPalm}); !p.Available || len(p.Costs) != 0 {
		t.Fatalf("harmless: %+v", p)
	}
}
