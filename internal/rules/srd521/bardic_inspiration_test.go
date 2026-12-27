package srd521

import (
	"encoding/json"
	"slices"
	"testing"
)

// bardAt is an entitled isolated Bard with the given spent ledger.
func bardAt(t *testing.T, level, charisma, spent int, slots ...int) (*featureBuild, *CharacterSheet) {
	t.Helper()
	f := resourceBuild(t, "bard", level, charisma)
	f.build.Features.InspirationSpent, f.build.Features.SlotsSpent = spent, slices.Clone(slots)
	return f, f.sheet()
}

func TestBardFeaturesArePlayableAtTheirLevels(t *testing.T) {
	for _, want := range []struct {
		level                       int
		inspiration, font, superior bool
	}{{1, true, false, false}, {4, true, false, false}, {5, true, true, false}, {17, true, true, false}, {18, true, true, true}} {
		_, sheet := bardAt(t, want.level, 16, 0)
		got := [3]bool{HasFeature(sheet, FeatureBardicInspiration), HasFeature(sheet, FeatureFontOfInspiration), HasFeature(sheet, FeatureSuperiorInspiration)}
		if got != [3]bool{want.inspiration, want.font, want.superior} {
			t.Errorf("level %d: %v", want.level, got)
		}
	}
}

func TestHeldInspirationFailsClosed(t *testing.T) {
	good := `{"srd521_bardic_inspiration":{"die":6,"given_by":"bard","given_at":100,"expires_at":3700}}`
	held, err := DecodeHeldInspiration([]byte(good))
	if err != nil || held == nil || held.Die != 6 || !held.Live(3699) || held.Live(3700) {
		t.Fatalf("good %+v %v", held, err)
	}
	for _, empty := range []string{``, `{}`, `{"srd521_bardic_inspiration":null}`} {
		if held, err := DecodeHeldInspiration([]byte(empty)); held != nil || err != nil {
			t.Errorf("%q: %+v %v", empty, held, err)
		}
	}
	for _, bad := range []string{
		`{"srd521_bardic_inspiration":true}`,
		`{"srd521_bardic_inspiration":{"die":7,"given_by":"b","given_at":0,"expires_at":3600}}`,
		`{"srd521_bardic_inspiration":{"die":6,"given_by":"b","given_at":0,"expires_at":3599}}`,
		`{"srd521_bardic_inspiration":{"die":6,"given_by":"","given_at":0,"expires_at":3600}}`,
		`{"srd521_bardic_inspiration":{"die":6,"given_by":"b","given_at":0,"expires_at":3600,"extra":1}}`,
		`{"srd521_bardic_inspiration":{"die":6,"given_by":"b","given_at":0}}`,
	} {
		if _, err := DecodeHeldInspiration([]byte(bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}

func inspirationRuling(t *testing.T, edit func(m map[string]any)) []byte {
	t.Helper()
	m := map[string]any{"profile": InspirationTargetProfile, "actor_ids": []string{"bard"}, "location_id": "place", "hidden": false, "distance_feet": 60, "can_see": false, "can_hear": true}
	if edit != nil {
		edit(m)
	}
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// A creature rolls its die only for a failure that the die can still turn, and the die is
// gone once it is rolled.
func TestACreatureSpendsItsDieOnAFailureItCanTurn(t *testing.T) {
	for name, want := range map[string]struct {
		faces   []int
		spent   int
		total   int
		success bool
	}{
		"success":     {faces: []int{13}, total: 15, success: true},
		"turned":      {faces: []int{10, 3}, spent: 3, total: 15, success: true},
		"not enough":  {faces: []int{10, 2}, spent: 2, total: 14},
		"just within": {faces: []int{5, 8}, spent: 8, total: 15, success: true},
		"too far":     {faces: []int{4}, total: 6},
	} {
		spent := 0
		held := &HeldDie{Sides: 8, Spend: func(rolled int) error { spent = rolled; return nil }}
		dice := &faceDice{faces: want.faces}
		r, err := AreaSave{DC: 15, Modifier: 2, Held: held}.Roll(dice)
		if err != nil || r.Success != want.success || r.Total != want.total || spent != want.spent || r.Inspiration.Bonus() != want.spent || len(dice.faces) != 0 {
			t.Errorf("%s: %+v, spent %d, left %v, %v", name, r, spent, dice.faces, err)
		}
	}
	if r, err := (AreaSave{DC: 15, AutoFail: true, Held: &HeldDie{Sides: 8}}).Roll(&faceDice{}); err != nil || r.Success || r.Inspiration != nil {
		t.Errorf("a save that fails by itself takes no die: %+v, %v", r, err)
	}
}

func TestInspirationFactsNeedSightOrHearingWithin60Feet(t *testing.T) {
	// Hearing alone, at exactly 60 feet, is enough.
	if _, ok := ParseInspirationFacts(inspirationRuling(t, nil), "bard", "place"); !ok {
		t.Fatal("a creature that only hears the Bard at 60 feet is refused")
	}
	for name, edit := range map[string]func(m map[string]any){
		"61 feet":                func(m map[string]any) { m["distance_feet"] = 61 },
		"neither sees nor hears": func(m map[string]any) { m["can_hear"] = false },
		"unknown hearing":        func(m map[string]any) { delete(m, "can_hear") },
		"unknown sight null":     func(m map[string]any) { m["can_see"] = nil },
		"hidden":                 func(m map[string]any) { m["hidden"] = true },
		"another scene":          func(m map[string]any) { m["location_id"] = "elsewhere" },
		"another bard":           func(m map[string]any) { m["actor_ids"] = []string{"other"} },
		"another profile":        func(m map[string]any) { m["profile"] = "spell-target-v1" },
		"extra field":            func(m map[string]any) { m["willing"] = true },
		"negative distance":      func(m map[string]any) { m["distance_feet"] = -1 },
	} {
		if _, ok := ParseInspirationFacts(inspirationRuling(t, edit), "bard", "place"); ok {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestGiveInspirationSpendsOneUseAndRollsNothing(t *testing.T) {
	f, sheet := bardAt(t, 1, 12, 0)
	receipt, held, err := GiveInspiration(&f.build, sheet, "bard", "friend", "Friend", nil, 1000)
	if err != nil || receipt.Die != 6 || receipt.UsesBefore != 1 || receipt.UsesAfter != 0 || receipt.ExpiresAt != 4600 || held.GivenBy != "bard" || held.ExpiresAt != 4600 || f.build.Features.InspirationSpent != 1 {
		t.Fatalf("%+v %+v %v ledger %+v", receipt, held, err, f.build.Features)
	}
	// The die follows the Bard's level.
	_, sheet = bardAt(t, 10, 16, 0)
	b := resourceBuild(t, "bard", 10, 16).build
	if _, held, err := GiveInspiration(&b, sheet, "bard", "friend", "Friend", nil, 0); err != nil || held.Die != 10 {
		t.Fatalf("level 10 %+v %v", held, err)
	}
}

func TestGiveInspirationRefusals(t *testing.T) {
	f, sheet := bardAt(t, 1, 12, 1)
	if _, _, err := GiveInspiration(&f.build, sheet, "bard", "friend", "Friend", nil, 0); err == nil {
		t.Error("gave a die with no use left")
	}
	f, sheet = bardAt(t, 1, 12, 0)
	if _, _, err := GiveInspiration(&f.build, sheet, "bard", "bard", "Bard", nil, 0); err == nil {
		t.Error("gave a die to itself")
	}
	live := &HeldInspiration{Die: 6, GivenBy: "other", GivenAt: 0, ExpiresAt: 3600}
	if _, _, err := GiveInspiration(&f.build, sheet, "bard", "friend", "Friend", live, 100); err == nil || f.build.Features.InspirationSpent != 0 {
		t.Errorf("overwrote a live die: %v %+v", err, f.build.Features)
	}
	// An expired die is replaced.
	if _, held, err := GiveInspiration(&f.build, sheet, "bard", "friend", "Friend", live, 3600); err != nil || held.GivenAt != 3600 {
		t.Errorf("expired die kept: %+v %v", held, err)
	}
	// A Fighter and an unconscious Bard have nothing to give.
	fighter := resourceBuild(t, "fighter", 5, 10)
	if _, _, err := GiveInspiration(&fighter.build, fighter.sheet(), "f", "friend", "Friend", nil, 0); err == nil {
		t.Error("a Fighter gave a die")
	}
	down := resourceBuild(t, "bard", 1, 12)
	downSheet, err := Project(down.stats(nil), 1, 0, down.hp, down.xp)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := GiveInspiration(&down.build, downSheet, "bard", "friend", "Friend", nil, 0); err == nil {
		t.Error("a Bard at 0 HP gave a die")
	}
}

func TestFontOfInspirationConvertsOneSlotIntoOneUse(t *testing.T) {
	f, sheet := bardAt(t, 5, 16, 2, 0, 1)
	receipt, err := UseFontOfInspiration(&f.build, sheet, 2)
	if err != nil || receipt.SlotLevel != 2 || receipt.SlotsBefore != 2 || receipt.SlotsAfter != 1 || receipt.UsesBefore != 1 || receipt.UsesAfter != 2 || f.build.Features.InspirationSpent != 1 || !slices.Equal(f.build.Features.SlotsSpent, []int{0, 2}) {
		t.Fatalf("%+v %v ledger %+v", receipt, err, f.build.Features)
	}
	// A level 1 slot trims nothing it should keep.
	f, sheet = bardAt(t, 5, 16, 1)
	if _, err := UseFontOfInspiration(&f.build, sheet, 1); err != nil || f.build.Features.InspirationSpent != 0 || !slices.Equal(f.build.Features.SlotsSpent, []int{1}) {
		t.Fatalf("level 1 %v %+v", err, f.build.Features)
	}
}

func TestFontOfInspirationRefusals(t *testing.T) {
	// Full capacity, before level 5, no slot of that level, an unknown level and
	// a second conversion once nothing is expended.
	cases := map[string]struct {
		level, spent int
		slots        []int
		slot         int
	}{
		"full capacity": {5, 0, nil, 1},
		"unearned":      {4, 1, nil, 1},
		"no slot":       {5, 1, []int{4}, 1},
		"slot level 0":  {5, 1, nil, 0},
		"slot level 10": {5, 1, nil, 10},
		"absent column": {5, 1, nil, 4},
	}
	for name, c := range cases {
		f, sheet := bardAt(t, c.level, 16, c.spent, c.slots...)
		if _, err := UseFontOfInspiration(&f.build, sheet, c.slot); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	f, sheet := bardAt(t, 5, 16, 1, 0)
	if _, err := UseFontOfInspiration(&f.build, sheet, 1); err != nil {
		t.Fatal(err)
	}
	again, err := f.project()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := UseFontOfInspiration(&f.build, again, 1); err == nil {
		t.Error("a second conversion with no expended use was accepted")
	}
}

func TestSuperiorInspirationRestoresUntilTwoOnInitiative(t *testing.T) {
	// Capacity 3: remaining 0, 1, 2 and 3 become 2, 2, 2 and 3.
	for _, want := range []struct{ spent, regained, after int }{{3, 2, 2}, {2, 1, 2}, {1, 0, 2}, {0, 0, 3}} {
		f, sheet := bardAt(t, 18, 16, want.spent)
		r := SuperiorInspiration(&f.build, sheet)
		if r == nil || r.Regained != want.regained || r.UsesAfter != want.after || f.build.Features.InspirationSpent != want.spent-want.regained {
			t.Errorf("spent %d: %+v ledger %+v", want.spent, r, f.build.Features)
		}
	}
	// Capacity 1 still uses the threshold of 2: the one expended use returns and
	// nothing beyond the capacity can.
	f, sheet := bardAt(t, 18, 10, 1)
	if r := SuperiorInspiration(&f.build, sheet); r == nil || r.Regained != 1 || r.UsesAfter != 1 || f.build.Features.InspirationSpent != 0 {
		t.Errorf("capacity 1: %+v", r)
	}
	f, sheet = bardAt(t, 18, 10, 0)
	if r := SuperiorInspiration(&f.build, sheet); r == nil || r.Regained != 0 || r.UsesBefore != 1 {
		t.Errorf("capacity 1 full: %+v", r)
	}
}

func TestSuperiorInspirationIsOnlyForTheLevel18Bard(t *testing.T) {
	for _, c := range []struct {
		class string
		level int
	}{{"bard", 17}, {"bard", 5}, {"fighter", 18}, {"cleric", 18}} {
		f := resourceBuild(t, c.class, c.level, 16)
		f.build.Features.SlotsSpent = nil
		if r := SuperiorInspiration(&f.build, f.sheet()); r != nil {
			t.Errorf("%s %d: %+v", c.class, c.level, r)
		}
	}
	if SuperiorInspiration(nil, nil) != nil {
		t.Error("nil build")
	}
}

func loreBard(t *testing.T, spent int) (*featureBuild, *CharacterSheet) {
	t.Helper()
	f := resourceBuild(t, "bard", 3, 16)
	f.build.Features.Subclass, f.build.Features.InspirationSpent = CollegeOfLore, spent
	return f, f.sheet()
}

func TestCuttingWordsSubtractsFromTheAttackOrDamageRoll(t *testing.T) {
	hit := func() *AttackReceipt {
		return &AttackReceipt{Weapon: "Bite", Die: 15, Total: 17, Outcome: "hit", Damage: 7, DamageType: "piercing"}
	}
	// Attack 17 against AC 15 minus a d6 of 4 is 13: a miss with no damage.
	f, sheet := loreBard(t, 0)
	attack := hit()
	r, err := ResolveCuttingWords(&f.build, sheet, attack, 15, CuttingWordsAttack, &attackDice{values: []int{3}})
	if err != nil || r.Die != 4 || r.Before != 17 || r.After != 13 || r.OutcomeBefore != "hit" || r.OutcomeAfter != "miss" || attack.Outcome != "miss" || attack.Damage != 0 || attack.CuttingWords != r || f.build.Features.InspirationSpent != 1 || r.UsesAfter != 2 {
		t.Fatalf("%+v %v %+v", r, err, attack)
	}
	// A total that still meets the Armor Class stays a hit.
	f, sheet = loreBard(t, 0)
	attack = hit()
	if r, err = ResolveCuttingWords(&f.build, sheet, attack, 12, CuttingWordsAttack, &attackDice{values: []int{3}}); err != nil || attack.Outcome != "hit" || attack.Damage != 7 || r.After != 13 {
		t.Fatalf("still a hit: %+v %v %+v", r, err, attack)
	}
	// A natural 20 always hits, whatever is subtracted.
	f, sheet = loreBard(t, 0)
	attack = &AttackReceipt{Die: 20, Total: 22, Outcome: "critical-hit", Damage: 9}
	if _, err = ResolveCuttingWords(&f.build, sheet, attack, 30, CuttingWordsAttack, &attackDice{values: []int{5}}); err != nil || attack.Outcome != "critical-hit" || attack.Damage != 9 || attack.Total != 16 {
		t.Fatalf("natural 20: %v %+v", err, attack)
	}
	// Damage is reduced and stops at 0; the attack roll is untouched.
	f, sheet = loreBard(t, 0)
	attack = hit()
	if r, err = ResolveCuttingWords(&f.build, sheet, attack, 15, CuttingWordsDamage, &attackDice{values: []int{5}}); err != nil || attack.Damage != 1 || attack.Total != 17 || attack.Outcome != "hit" || r.Before != 7 || r.After != 1 {
		t.Fatalf("damage: %+v %v %+v", r, err, attack)
	}
	f, sheet = loreBard(t, 0)
	attack = &AttackReceipt{Die: 15, Total: 17, Outcome: "hit", Damage: 2}
	if _, err = ResolveCuttingWords(&f.build, sheet, attack, 15, CuttingWordsDamage, &attackDice{values: []int{5}}); err != nil || attack.Damage != 0 {
		t.Fatalf("floor: %v %+v", err, attack)
	}
}

func TestCuttingWordsRefusals(t *testing.T) {
	hit := &AttackReceipt{Die: 15, Total: 17, Outcome: "hit", Damage: 7}
	f, sheet := loreBard(t, 0)
	if !CanCuttingWords(sheet, hit) || CanCuttingWords(sheet, &AttackReceipt{Outcome: "miss"}) || CanCuttingWords(sheet, nil) {
		t.Error("the trigger is a hit")
	}
	for name, roll := range map[string]string{"save": "save", "empty": "", "check": "check"} {
		if _, err := ResolveCuttingWords(&f.build, sheet, hit, 15, roll, &attackDice{values: []int{0}}); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if _, err := ResolveCuttingWords(&f.build, sheet, &AttackReceipt{Outcome: "miss"}, 15, CuttingWordsAttack, &attackDice{values: []int{0}}); err == nil {
		t.Error("answered a miss")
	}
	// No use left, no College of Lore, and the wrong class.
	empty, emptySheet := loreBard(t, 3)
	if CanCuttingWords(emptySheet, hit) {
		t.Error("offered with no use")
	}
	if _, err := ResolveCuttingWords(&empty.build, emptySheet, hit, 15, CuttingWordsAttack, &attackDice{values: []int{0}}); err == nil {
		t.Error("spent a use that was not there")
	}
	plain := resourceBuild(t, "bard", 3, 16)
	if CanCuttingWords(plain.sheet(), hit) {
		t.Error("offered without the College of Lore")
	}
	for _, class := range []string{"fighter", "cleric"} {
		b := resourceBuild(t, class, 3, 16)
		b.build.Features.Subclass = CollegeOfLore
		if _, err := b.project(); err == nil {
			t.Errorf("a %s projected with the College of Lore", class)
		}
	}
	early := resourceBuild(t, "bard", 2, 16)
	early.build.Features.Subclass = CollegeOfLore
	if _, err := early.project(); err == nil {
		t.Error("a level 2 Bard has a subclass")
	}
}
