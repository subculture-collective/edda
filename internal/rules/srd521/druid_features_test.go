package srd521

import (
	"testing"

	"github.com/google/uuid"
)

// #640: Druidic is a Druid's from level 1, and a Rogue can choose it with Thieves' Cant.
func TestDruidicKnowledge(t *testing.T) {
	druid := resourceBuild(t, "druid", 1, 10)
	if got, knows := DruidicKnowledge(&druid.build, druid.sheet()); !knows || got.Language != DruidicLanguage || got.SourceID != DruidicSource {
		t.Fatalf("druid: %+v %t", got, knows)
	}
	rogue := resourceBuild(t, "rogue", 1, 10)
	if _, knows := DruidicKnowledge(&rogue.build, rogue.sheet()); knows {
		t.Fatal("a Rogue knows Druidic without choosing it")
	}
	rogue.build.Features.Language = DruidicLanguage
	if got, knows := DruidicKnowledge(&rogue.build, rogue.sheet()); !knows || got.SourceID == DruidicSource {
		t.Fatalf("rogue: %+v %t", got, knows)
	}
	ranger := resourceBuild(t, "ranger", 5, 10)
	if _, knows := DruidicKnowledge(&ranger.build, ranger.sheet()); knows {
		t.Fatal("a Ranger knows Druidic")
	}
	if _, knows := DruidicKnowledge(nil, nil); knows {
		t.Fatal("nobody knows Druidic")
	}
}

// #650: Wild Companion casts Find Familiar with a spell slot or a use of Wild Shape.
func TestWildCompanionForms(t *testing.T) {
	for choice, want := range map[string]struct{ cast, shape bool }{
		"companion-slot-owl": {cast: true}, "companion-shape-owl": {cast: true, shape: true},
		"owl": {}, "companion-owl": {}, "companion-shape-imp": {}, "companion-slot-": {},
	} {
		if WildCompanionCast(choice) != want.cast || WildCompanionShapeCast(choice) != want.shape {
			t.Errorf("%s: %t %t", choice, WildCompanionCast(choice), WildCompanionShapeCast(choice))
		}
	}
	for level, want := range map[int]bool{1: false, 2: true} {
		if got := hasWildCompanion(&druidCaster(resourceBuild(t, "druid", level, 10)).build, level); got != want {
			t.Errorf("level %d: %t", level, got)
		}
	}
}

// #670: Land's Aid rolls 2d6, 3d6 from level 10 and 4d6 from level 14, for the damage and
// again for the healing. A save halves the damage.
func TestLandsAidDiceAndDC(t *testing.T) {
	for level, want := range map[int]int{3: 2, 9: 2, 10: 3, 13: 3, 14: 4, 20: 4} {
		if got := LandsAidDice(level); got != want {
			t.Errorf("level %d: %dd6", level, got)
		}
	}
	damage, healing, dealt, healed, err := LandsAidRolls(10, &faceDice{faces: []int{6, 5, 2}}, &faceDice{faces: []int{1, 2, 3}}, true)
	if err != nil || len(damage) != 3 || dealt != 13 || len(healing) != 3 || healed != 6 {
		t.Fatalf("%v %d, %v %d: %v", damage, dealt, healing, healed, err)
	}
	if _, healing, _, healed, err := LandsAidRolls(3, &faceDice{faces: []int{1, 1}}, &faceDice{}, false); err != nil || healing != nil || healed != 0 {
		t.Fatalf("nobody to heal: %v %d %v", healing, healed, err)
	}
	if LandsAidDamage(13, false) != 13 || LandsAidDamage(13, true) != 6 {
		t.Fatal("a save doesn't halve the damage")
	}
	f := resourceBuild(t, "druid", 5, 10)
	sheet := f.sheet()
	if want := 8 + sheet.Abilities["wisdom"].Modifier.Value + 3; LandsAidDC(sheet) != want {
		t.Fatalf("DC %d, want %d", LandsAidDC(sheet), want)
	}
	if LandsAidReason(sheet) == "" {
		t.Fatal("a Druid without the Circle of the Land uses it")
	}
	f.build.Features.Subclass = CircleOfTheLand
	if reason := LandsAidReason(f.sheet()); reason != "" {
		t.Fatal(reason)
	}
	f.build.Features.WildShapeSpent = 2
	if LandsAidReason(f.sheet()) == "" {
		t.Fatal("used without a Wild Shape use")
	}
	id := uuid.New()
	if got, heals, err := LandsAidHeal("heal:" + id.String()); got != id || !heals || err != nil {
		t.Fatalf("%s %t %v", got, heals, err)
	}
	for _, entry := range []string{id.String(), "heal:", "heal:" + uuid.Nil.String(), "harm:" + id.String()} {
		if _, _, err := LandsAidHeal(entry); err == nil {
			t.Errorf("%s was read", entry)
		}
	}
}

// #1001: a completed Short Rest takes an Exhaustion level from a Ranger with Tireless, and
// from nobody else. A Long Rest does so for everyone.
func TestRestExhaustionSource(t *testing.T) {
	tired := func(class string, level int) *CharacterSheet {
		sheet := resourceBuild(t, class, level, 10).sheet()
		sheet.Exhaustion = 1
		return sheet
	}
	event := func(event string) *EffectReceipt {
		return &EffectReceipt{Kind: LongRest, Recharge: &RechargeEvent{Event: event}}
	}
	ranger := tired("ranger", 10)
	fresh := *ranger
	fresh.Exhaustion = 0
	for name, tc := range map[string]struct {
		sheet  *CharacterSheet
		effect *EffectReceipt
		want   string
	}{
		"Tireless":                 {ranger, &EffectReceipt{Kind: ShortRest}, TirelessExhaustionSource},
		"Tireless, a stopped rest": {ranger, event(RestCompleted), TirelessExhaustionSource},
		"a Long Rest":              {ranger, event(LongRestCompleted), LongRestExhaustionSource},
		"level 9":                  {tired("ranger", 9), &EffectReceipt{Kind: ShortRest}, ""},
		"another class":            {tired("fighter", 10), &EffectReceipt{Kind: ShortRest}, ""},
		"not tired":                {&fresh, event(LongRestCompleted), ""},
		"no rest":                  {ranger, &EffectReceipt{Kind: "potion"}, ""},
		"nothing":                  {ranger, nil, ""},
	} {
		if got := RestExhaustionSource(tc.sheet, tc.effect); got != tc.want {
			t.Errorf("%s: %q", name, got)
		}
	}
}
