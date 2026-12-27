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
	other.refused(detonate, "is gone")
	harmless := palm()
	if p := harmless.previewIntent(game.ActionIntent{Kind: combat.EncounterEndPalm}); !p.Available || len(p.Costs) != 0 {
		t.Fatalf("harmless: %+v", p)
	}
}

// The vibrations outlast the fight (#820, #821): the Monk ends them or sets them
// off later, however far away the creature is on the same plane.
func TestIntegrationQuiveringPalmAfterTheFight(t *testing.T) {
	palm := func() *featureTable {
		f := monkFocusTable(t, 17)
		f.openHand()
		f.exec(`UPDATE npcs SET hp=200 WHERE id=$1`, f.target)
		f.act(combat.EncounterStart, "", f.target, 18, 1)
		f.act(combat.EncounterUnarmed, "martial-arts+palm", f.target, 15, 5)
		sceneTable{ruledTable: ruledTable{f}}.breaksOff()
		f.advance(48, 0)
		return f
	}
	saves := func(f *featureTable) int {
		return f.number(`SELECT count(*) FROM npcs WHERE id=$1 AND properties->>'srd521_palm_save'='1'`, f.target)
	}
	away := func(f *featureTable, plane string) {
		f.exec(`WITH far AS (INSERT INTO locations(campaign_id,name,properties) VALUES($2,'Far away',$3::jsonb) RETURNING id) UPDATE npcs SET location_id=(SELECT id FROM far) WHERE id=$1`, f.target, f.campaign, `{"srd521_plane":"`+plane+`"}`)
	}
	detonate := game.ActionIntent{Kind: combat.EncounterEndPalm, EntryID: srd521.PalmDetonateEntry}

	f := palm()
	hp := f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target)
	away(f, "")
	f.refused(game.ActionIntent{Kind: combat.EncounterEndPalm, EntryID: srd521.PalmDetonateAttackEntry}, "Only a fight")
	before := campaignSnapshot(t, f.campaign)
	p := f.offered(detonate)
	if !p.Available || len(p.Costs) != 0 || len(p.Targets) != 1 || p.Targets[0].DistanceFeet != nil || p.TargetChoice != game.TargetRequired || saves(f) != 1 || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, f.target)
	// The wolf's Constitution save d20 5 + 1 fails against DC 16.
	faces := []int{5, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11}
	f.rollsBack(request, faces, actionStages[1:]...)
	request, result := f.races(request, faces...)
	got := receiptAs[srd521.PalmReceipt](t, result)
	if got.Detonation == nil || got.Detonation.Taken != 65 || f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != hp-65 || f.sheet().QuiveringPalm != nil || saves(f) != 0 {
		t.Fatalf("detonated: %s", result.Narrative)
	}
	f.replays(request, result)
	f.refused(detonate, "No creature is under")

	// Ending them does nothing to the creature.
	g := palm()
	ended := receiptAs[srd521.PalmReceipt](t, g.act(combat.EncounterEndPalm, "", uuid.Nil))
	if !ended.Ended || g.sheet().QuiveringPalm != nil || g.number(`SELECT hp FROM npcs WHERE id=$1`, g.target) != hp || saves(g) != 0 {
		t.Fatalf("ended: %+v", ended)
	}

	// Another plane is out of reach, and so is a dead creature. The blow kills.
	h := palm()
	away(h, "Astral Plane")
	h.refused(detonate, "not on your plane")
	away(h, "Material Plane")
	h.exec(`UPDATE npcs SET hp=20 WHERE id=$1`, h.target)
	killed := h.act(combat.EncounterEndPalm, srd521.PalmDetonateEntry, h.target, append([]int{20}, faces[1:]...)...)
	if !strings.Contains(killed.Narrative, "drops to 0 Hit Points") || h.number(`SELECT count(*) FROM npcs WHERE id=$1 AND NOT alive`, h.target) != 1 {
		t.Fatalf("killed: %s", killed.Narrative)
	}
	h.vibrate(86400)
	h.refused(detonate, "is dead")

	// In a later fight against another creature it takes the Monk's action.
	later := palm()
	other := later.addNPC("Goblin", 10)
	away(later, "")
	later.exec(`UPDATE npcs SET properties=$2::jsonb WHERE id=$1`, other, `{"srd521_target":`+rosterRuling(t, later.actor, "goblin-warrior", 5)+`}`)
	later.act(combat.EncounterStart, "", other, 18, 1)
	if p := later.previewIntent(detonate); !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "action", Amount: 1}) {
		t.Fatalf("later: %+v", p)
	}
	later.act(combat.EncounterEndPalm, srd521.PalmDetonateEntry, later.target, faces...)
	if later.encounter().Budget.Action || later.number(`SELECT hp FROM npcs WHERE id=$1`, later.target) != hp-65 {
		t.Fatal("later fight")
	}
}

// From level 13 Deflect Attacks answers any damage type (#810).
func TestIntegrationDeflectAnyDamageType(t *testing.T) {
	for level, offered := range map[int]bool{12: false, 13: true} {
		f := newMonkTable(t, level, experienceFor(level))
		f.facesFoe("violet-fungus", "", 18, 5)
		hp := f.hp()
		// Two Rotting Touches: the second misses, and waits behind a held first.
		faces := []int{15, 6}
		if !offered {
			faces = append(faces, 2)
		}
		f.act(combat.EncounterEndTurn, "", uuid.Nil, faces...)
		reaction := f.encounter().Reaction
		if waits := reaction != nil && reaction.Pending != nil && reaction.Pending.Deflect != nil; waits != offered {
			t.Fatalf("level %d: a necrotic hit waits for Deflect Attacks: %v", level, waits)
		}
		if !offered {
			if f.hp() != hp-6 {
				t.Fatalf("level %d took %d", level, hp-f.hp())
			}
			continue
		}
		// d10 1 + 3 + 13 takes 6 to 0.
		got := receiptAs[srd521.DeflectReceipt](t, f.act(combat.EncounterDeflect, "", uuid.Nil, 1, 2))
		if got.DamageAfter != 0 || f.hp() != hp {
			t.Fatalf("deflected: %+v", got)
		}
	}
}

// A redirect needs an attacker the Monk sees and that isn't behind Total Cover (#797).
func TestIntegrationRedirectNeedsAVisibleAttacker(t *testing.T) {
	redirect := game.ActionIntent{Kind: combat.EncounterDeflect, EntryID: srd521.RedirectEntry}
	for name, hide := range map[string]func(e *combat.Encounter){
		"unseen":      func(e *combat.Encounter) { e.Space.LineOfSight = new(bool) },
		"total cover": func(e *combat.Encounter) { e.Space.Cover = "total" },
	} {
		f := monkFocusTable(t, 5)
		f.act(combat.EncounterStart, "", f.target, 18, 1)
		f.act(combat.EncounterEndTurn, "", uuid.Nil, 15, 6)
		if p := f.previewIntent(redirect); !p.Available {
			t.Fatalf("%s: %+v", name, p)
		}
		f.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
			space := *e.Space
			e.Space = &space
			hide(e)
			return nil
		})
		f.refused(redirect, "You can't see the attacker, or it has Total Cover")
		if p := f.previewIntent(game.ActionIntent{Kind: combat.EncounterDeflect}); !p.Available {
			t.Fatalf("%s: the reduction alone: %+v", name, p)
		}
	}
}

// Body and Mind raises Dexterity and Wisdom by 4 at level 20 (#816), and
// everything built on them follows.
func TestIntegrationBodyAndMind(t *testing.T) {
	f := monkFocusTable(t, 20)
	sheet := f.sheet()
	if sheet.Abilities["dexterity"].Score != 20 || sheet.Abilities["wisdom"].Score != 18 || sheet.Defenses["armor-class"].Value != 19 || sheet.FocusSaveDC.Value != 18 {
		t.Fatalf("scores: %+v AC %d", sheet.Abilities, sheet.Defenses["armor-class"].Value)
	}
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	hit := receiptAs[srd521.UnarmedReceipt](t, f.act(combat.EncounterUnarmed, "martial-arts+dex", f.target, 10, 4))
	if s := hit.Attack; s.Total != 21 || s.Damage != 9 {
		t.Fatalf("strike: %+v", s)
	}
}

// From level 10 a Monk goes without food and drink and gains no Exhaustion (#809).
func TestIntegrationMonkGoesWithoutFoodAndDrink(t *testing.T) {
	for level, spared := range map[int]bool{9: false, 10: true} {
		f, _, _ := nutritionFixture(t, "medium")
		monk := newMonkTable(t, level, experienceFor(level))
		f.exec(`UPDATE player_characters p SET stats=jsonb_set(p.stats,'{srd521}',m.stats->'srd521'),level=m.level,experience=m.experience,hp=m.hp,max_hp=m.max_hp FROM player_characters m WHERE p.id=$1 AND m.id=$2`, f.actor, monk.actor)
		eng := f.featureEngine()
		for day := 1; day <= 6; day++ {
			scene, err := eng.RulingScene(t.Context(), f.campaign, testUserID, f.actor)
			f.must(err)
			none, whole := 0, true
			d := game.NutritionDeclaration{Actor: f.actor, Location: *scene.Location, Revision: scene.Nutrition.Revision, Quarters: &none, WholeDay: &whole, Water: &game.WaterDeclaration{Pints: &none}}
			f.faces.faces, f.faces.calls = nil, 0
			r, err := eng.DeclareNutritionDay(t.Context(), f.campaign, testUserID, d)
			f.must(err)
			if (r.Exhaustion == nil && r.Water.Exhaustion == nil) != spared {
				t.Fatalf("level %d, day %d: %+v %+v", level, day, r, r.Water)
			}
			if !spared {
				break
			}
			if r.Check != nil || r.ZeroStreak != day || !strings.Contains(r.Reason, "Self-Restoration") || !strings.Contains(r.Water.Reason, "Self-Restoration") {
				t.Fatalf("day %d: %+v %+v", day, r, r.Water)
			}
		}
	}
}
