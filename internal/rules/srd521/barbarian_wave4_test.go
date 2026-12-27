package srd521

import (
	"slices"
	"testing"
)

func TestRelentlessRage(t *testing.T) {
	sheet := newFeatureBuild(t, "barbarian18").sheet()
	if !HasFeature(sheet, FeatureRelentlessRage) || HasFeature(newFeatureBuild(t, "barbarian7").sheet(), FeatureRelentlessRage) {
		t.Fatal("Relentless Rage starts at level 11")
	}
	// Constitution 16 (+3) and save proficiency +6: a 1 totals 10, a 5 totals 14.
	r, err := ResolveRelentlessRage(sheet, 0, Conditions{}, "", &zeroFaces{1})
	if err != nil || r.DC != 10 || !r.Success || r.HPAfter != 36 || r.UsesAfter != 1 || r.Check.Total != 10 || r.Check.Ability != "constitution" || r.Check.Kind != SavingThrow {
		t.Fatalf("first: %+v %v", r, err)
	}
	// Each later save adds 5 to the DC; a failure still counts.
	r, err = ResolveRelentlessRage(sheet, 1, Conditions{}, "", &zeroFaces{5})
	if err != nil || r.DC != 15 || r.Success || r.HPAfter != 0 || r.UsesAfter != 2 {
		t.Fatalf("second: %+v %v", r, err)
	}
	if r, _ := ResolveRelentlessRage(sheet, 2, Conditions{}, "", &zeroFaces{19}); r.DC != 20 || !r.Success {
		t.Fatalf("third: %+v", r)
	}
	if _, err := ResolveRelentlessRage(newFeatureBuild(t, "barbarian7").sheet(), 0, Conditions{}, "", &zeroFaces{19}); err == nil {
		t.Fatal("level 7 made the save")
	}
	if _, err := ResolveRelentlessRage(sheet, -1, Conditions{}, "", &zeroFaces{19}); err == nil {
		t.Fatal("negative uses")
	}
	zero := &ZeroHPReceipt{RulesVersion: "srd-5.2.1", Event: ZeroHPDropped, HPBefore: 4, Damage: 9, MaxHP: 185, SourceIDs: []string{"x"}}
	success, _ := ResolveRelentlessRage(sheet, 0, Conditions{}, "", &zeroFaces{9})
	out := RelentlessDrop(zero, success)
	if out.Event != ZeroHPRelentlessRage || out.HPAfter != 36 || out.Regained() || !slices.Contains(out.SourceIDs, relentlessRageSource) || len(zero.SourceIDs) != 1 {
		t.Fatalf("drop: %+v", out)
	}
}

func TestBarbarianRestsResetRelentlessAndPersistentRage(t *testing.T) {
	b := newFeatureBuild(t, "barbarian18")
	b.build.Features.RelentlessUses, b.build.Features.PersistentRageUsed = 2, true
	sheet := b.sheet()
	dc, restored := RecoverBarbarian(&b.build, &RechargeEvent{Event: RestCompleted})
	if dc == nil || *dc != (UsesChange{Before: 20, After: 10}) || restored || b.build.Features.RelentlessUses != 0 || !b.build.Features.PersistentRageUsed {
		t.Fatalf("short: %+v %v %+v", dc, restored, b.build.Features)
	}
	if dc, restored := RecoverBarbarian(&b.build, &RechargeEvent{Event: LongRestCompleted}); dc != nil || !restored || b.build.Features.PersistentRageUsed {
		t.Fatalf("long: %+v %v", dc, restored)
	}
	b.build.Features.RelentlessUses = 1
	if dc, restored := RecoverBarbarian(&b.build, &RechargeEvent{Event: "other"}); dc != nil || restored || b.build.Features.RelentlessUses != 1 {
		t.Fatal("unknown event recovered")
	}
	// A completed rest records both in its receipt.
	b.build.Features.PersistentRageUsed = true
	r, err := FeatureLongRest(&b.build, sheet, "", "rest", 100)
	if err != nil || r.RelentlessDC == nil || r.RelentlessDC.Before != 15 || !r.PersistentRage || !slices.Contains(r.SourceIDs, persistentRageSource) {
		t.Fatalf("long rest: %+v %v", r, err)
	}
	// The ledger fields are refused below their levels and negative.
	low := newFeatureBuild(t, "barbarian7")
	low.build.Features.RelentlessUses = 1
	if _, err := low.project(); err == nil {
		t.Fatal("level 7 Relentless Rage ledger")
	}
	low = newFeatureBuild(t, "barbarian7")
	low.build.Features.PersistentRageUsed = true
	if _, err := low.project(); err == nil {
		t.Fatal("level 7 Persistent Rage ledger")
	}
	b.build.Features.RelentlessUses = -1
	if _, err := b.project(); err == nil {
		t.Fatal("negative Relentless Rage ledger")
	}
}

func TestPersistentRage(t *testing.T) {
	b := newFeatureBuild(t, "barbarian18")
	sheet := b.sheet()
	if !HasFeature(sheet, FeaturePersistentRage) {
		t.Fatal("level 18 lacks Persistent Rage")
	}
	// It lasts 10 minutes without extension and can't be extended.
	state, receipt, err := EnterRage(&b.build, sheet, "a", 3)
	if err != nil || !state.Persistent || receipt.LastsUntil != 102 || state.EndsAfterTurn(4) || state.EndsAfterTurn(101) || !state.EndsAfterTurn(102) {
		t.Fatalf("persistent: %+v %+v %v", state, receipt, err)
	}
	if _, err := ExtendRage(state, sheet, 4); err == nil {
		t.Fatal("extended a Persistent Rage")
	}
	if seven := newFeatureBuild(t, "barbarian7"); true {
		state, _, _ := EnterRage(&seven.build, seven.sheet(), "b", 3)
		if state.Persistent || !state.EndsAfterTurn(4) {
			t.Fatal("level 7 Rage is persistent")
		}
	}
	// Initiative recovery: only with a spent use, once per Long Rest.
	fresh := newFeatureBuild(t, "barbarian18")
	if reason := PersistentRageReason(&fresh.build, fresh.sheet()); reason == "" {
		t.Fatal("recovered with no use spent")
	}
	fresh.build.Features.RageSpent = 4
	change, err := ApplyPersistentRage(&fresh.build, fresh.sheet())
	if err != nil || *change != (UsesChange{Before: 2, After: 6}) || fresh.build.Features.RageSpent != 0 || !fresh.build.Features.PersistentRageUsed {
		t.Fatalf("recover: %+v %v", change, err)
	}
	fresh.build.Features.RageSpent = 1
	if _, err := ApplyPersistentRage(&fresh.build, fresh.sheet()); err == nil {
		t.Fatal("recovered twice")
	}
	seven := newFeatureBuild(t, "barbarian7")
	seven.build.Features.RageSpent = 1
	if _, err := ApplyPersistentRage(&seven.build, seven.sheet()); err == nil {
		t.Fatal("level 7 recovered")
	}
}

func TestBrutalStrikeEffectDomain(t *testing.T) {
	eighteen := newFeatureBuild(t, "barbarian18").sheet()
	for _, effect := range BrutalStrikeEffects {
		if reason := BrutalStrikeReason(eighteen, effect, true, nil); reason != "" {
			t.Errorf("%s: %s", effect, reason)
		}
	}
	if !HasFeature(eighteen, FeatureImprovedBrutalStrike) {
		t.Fatal("level 18 lacks Improved Brutal Strike")
	}
	if BrutalStrikeReason(eighteen, "unknown", true, nil) == "" {
		t.Fatal("unknown effect")
	}
	// The level 13 effects record their source and only one effect applies.
	r := &AttackReceipt{Outcome: "hit", DamageType: "bludgeoning"}
	if err := ApplyBrutalStrike(r, BrutalSunderingBlow, &zeroFaces{2}); err != nil || r.BrutalStrike.Effect != BrutalSunderingBlow || !slices.Contains(r.SourceIDs, improvedBrutalStrikeSource) {
		t.Fatalf("sundering: %+v %v", r, err)
	}
	// Entries: one effect, follow only after Forceful Blow.
	for entry, want := range map[string]UnarmedChoice{
		"damage-reckless+brutal-staggering-blow":                                    {Brutal: BrutalStaggeringBlow},
		"damage-reckless+brutal-forceful-blow+follow-10":                            {Brutal: BrutalForcefulBlow, Follow: 10},
		"damage+brutal-forceful-blow":                                               {Brutal: BrutalForcefulBlow},
		"damage+brutal-hamstring-blow":                                              {Brutal: BrutalHamstringBlow},
		"damage+brutal-sundering-blow":                                              {Brutal: BrutalSunderingBlow},
		"damage-reckless+brutal-forceful-blow+follow-15":                            {Brutal: BrutalForcefulBlow, Follow: 15},
		"damage-reckless+brutal-hamstring-blow+follow-10":                           {},
		"damage+brutal-forceful-blow+follow-7":                                      {},
		"damage+brutal-forceful-blow+follow-0":                                      {},
		"damage+brutal-forceful-blow+brutal-forceful-blow":                          {},
		"damage+brutal-hamstring-blow+brutal-staggering-blow+brutal-sundering-blow": {},
		"damage+follow-10":                                                          {},
	} {
		got, ok := ParseUnarmedEntry(entry)
		if ok != (want.Brutal != "") || got.Brutal != want.Brutal || got.Follow != want.Follow {
			t.Errorf("%s: %+v %v", entry, got, ok)
		}
	}
}

func TestLevel13EffectsNeedImprovedBrutalStrike(t *testing.T) {
	// A sheet with Brutal Strike but not Improved Brutal Strike: drop the
	// capability from the level 18 projection.
	sheet := newFeatureBuild(t, "barbarian18").sheet()
	sheet.Capabilities = slices.DeleteFunc(sheet.Capabilities, func(c Capability) bool { return c.ID == FeatureImprovedBrutalStrike })
	if BrutalStrikeReason(sheet, BrutalStaggeringBlow, true, nil) == "" || BrutalStrikeReason(sheet, BrutalSunderingBlow, true, nil) == "" || BrutalStrikeReason(sheet, BrutalHamstringBlow, true, nil) != "" {
		t.Fatal("level 13 effects without Improved Brutal Strike")
	}
}

func TestTacticalShiftEntries(t *testing.T) {
	for entry, want := range map[string]struct {
		direction string
		feet      int
		ok        bool
	}{
		"": {"", 0, true}, "shift-toward-10": {"toward", 10, true}, "shift-away-15": {"away", 15, true},
		"shift-away-7": {}, "shift-sideways-10": {}, "shift-toward-0": {}, "shift-toward-010": {},
	} {
		d, n, ok := ParseTacticalShiftEntry(entry)
		if d != want.direction || n != want.feet || ok != want.ok {
			t.Errorf("%q: %s %d %v", entry, d, n, ok)
		}
	}
	if !HasFeature(resourceBuild(t, "fighter", 5, 10).sheet(), FeatureTacticalShift) || HasFeature(resourceBuild(t, "fighter", 4, 10).sheet(), FeatureTacticalShift) {
		t.Fatal("Tactical Shift starts at Fighter level 5")
	}
}

func TestArchdruidRegainsOneWildShapeUse(t *testing.T) {
	b := resourceBuild(t, "druid", 20, 10)
	if change := ApplyArchdruid(&b.build, b.sheet()); change != nil {
		t.Fatal("recovered with uses left")
	}
	b.build.Features.WildShapeSpent = 4
	change := ApplyArchdruid(&b.build, b.sheet())
	if change == nil || *change != (UsesChange{Before: 0, After: 1}) || b.build.Features.WildShapeSpent != 3 {
		t.Fatalf("recover: %+v", change)
	}
	// Once a use remains, a second Initiative regains nothing.
	if ApplyArchdruid(&b.build, b.sheet()) != nil {
		t.Fatal("recovered with a use left")
	}
	low := resourceBuild(t, "druid", 19, 10)
	low.build.Features.WildShapeSpent = 4
	if ApplyArchdruid(&low.build, low.sheet()) != nil || HasFeature(low.sheet(), FeatureArchdruid) {
		t.Fatal("level 19 recovered")
	}
}

// #458: from level 17 Brutal Strike deals 2d10 (not 1d10 plus 2d10), 4d10 on a
// Critical Hit, and one attack may apply two different effects. Entries name
// at most two, never the same one twice.
func TestImprovedBrutalStrikeLevel17(t *testing.T) {
	eighteen := newFeatureBuild(t, "barbarian18").sheet()
	seven := newFeatureBuild(t, "barbarian7").sheet()
	if BrutalStrikeDice(eighteen) != 2 || BrutalStrikeDice(seven) != 1 || !HasFeature(eighteen, FeatureImprovedBrutalStrike17) || HasFeature(seven, FeatureImprovedBrutalStrike17) {
		t.Fatal("level 17 gives 2d10 and level 7 gives 1d10")
	}
	for entry, want := range map[string][2]string{
		"damage-reckless+brutal-forceful-blow+brutal-hamstring-blow":                         {BrutalForcefulBlow, BrutalHamstringBlow},
		"damage+brutal-sundering-blow+brutal-staggering-blow":                                {BrutalSunderingBlow, BrutalStaggeringBlow},
		"damage-reckless+brutal-hamstring-blow+brutal-forceful-blow+follow-10":               {BrutalHamstringBlow, BrutalForcefulBlow},
		"damage-reckless+brutal-forceful-blow+follow-10+brutal-hamstring-blow":               {},
		"damage-reckless+brutal-hamstring-blow+brutal-staggering-blow+follow-10":             {},
		"damage-reckless+brutal-forceful-blow+brutal-forceful-blow":                          {},
		"damage-reckless+brutal-hamstring-blow+brutal-staggering-blow+brutal-sundering-blow": {},
	} {
		c, ok := ParseUnarmedEntry(entry)
		if ok != (want[0] != "") || c.Brutal != want[0] || c.Brutal2 != want[1] {
			t.Errorf("%s: %+v %v", entry, c, ok)
		}
	}
	// A second effect needs level 17 and must differ from the first.
	if BrutalSecondReason(seven, BrutalForcefulBlow, BrutalHamstringBlow) == "" || BrutalSecondReason(eighteen, BrutalForcefulBlow, BrutalForcefulBlow) == "" || BrutalSecondReason(eighteen, BrutalForcefulBlow, "unknown") == "" || BrutalSecondReason(eighteen, BrutalForcefulBlow, BrutalSunderingBlow) != "" {
		t.Fatal("second effect conditions")
	}
	// One attack's dice: 2d10 on a hit, 4d10 on a Critical Hit, none on a miss.
	hit := &AttackReceipt{Outcome: "hit", DamageType: "bludgeoning", Damage: 10}
	if err := ApplyBrutalStrikes(eighteen, hit, []string{BrutalForcefulBlow, BrutalHamstringBlow}, &zeroFaces{3, 4}); err != nil || hit.Damage != 17 || !slices.Equal(hit.BrutalStrike.Dice, []int{3, 4}) || !slices.Equal(hit.BrutalStrike.Effects, []string{BrutalForcefulBlow, BrutalHamstringBlow}) || hit.BrutalStrike.Effect != BrutalForcefulBlow || !slices.Contains(hit.SourceIDs, improvedBrutalStrike17Source) {
		t.Fatalf("hit: %+v %v", hit, err)
	}
	one := &AttackReceipt{Outcome: "hit", DamageType: "bludgeoning", Damage: 10}
	if err := ApplyBrutalStrikes(eighteen, one, []string{BrutalHamstringBlow}, &zeroFaces{3, 4}); err != nil || len(one.BrutalStrike.Dice) != 2 || one.BrutalStrike.Effects != nil {
		t.Fatalf("one effect still deals 2d10: %+v %v", one, err)
	}
	crit := &AttackReceipt{Outcome: "critical-hit", DamageType: "bludgeoning", Damage: 10}
	if err := ApplyBrutalStrikes(eighteen, crit, []string{BrutalForcefulBlow, BrutalHamstringBlow}, &zeroFaces{1, 2, 3, 4}); err != nil || len(crit.BrutalStrike.Dice) != 4 || crit.BrutalStrike.Damage != 10 {
		t.Fatalf("critical: %+v %v", crit, err)
	}
	miss := &AttackReceipt{Outcome: "miss"}
	if err := ApplyBrutalStrikes(eighteen, miss, []string{BrutalForcefulBlow, BrutalHamstringBlow}, &zeroFaces{}); err != nil || miss.BrutalStrike != nil || miss.Damage != 0 {
		t.Fatalf("miss: %+v %v", miss, err)
	}
	// Level 7 deals one die and refuses two effects.
	low := &AttackReceipt{Outcome: "hit", DamageType: "bludgeoning", Damage: 10}
	if err := ApplyBrutalStrikes(seven, low, []string{BrutalForcefulBlow, BrutalHamstringBlow}, &zeroFaces{3, 4}); err == nil {
		t.Fatal("two effects below level 17")
	}
	if err := ApplyBrutalStrikes(seven, low, []string{BrutalForcefulBlow}, &zeroFaces{3}); err != nil || len(low.BrutalStrike.Dice) != 1 {
		t.Fatalf("level 7: %+v %v", low, err)
	}
	for _, bad := range [][]string{nil, {BrutalForcefulBlow, BrutalForcefulBlow}, {BrutalForcefulBlow, BrutalHamstringBlow, BrutalSunderingBlow}, {"unknown"}} {
		if err := ApplyBrutalStrikes(eighteen, &AttackReceipt{Outcome: "hit"}, bad, &zeroFaces{1, 1}); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
}
