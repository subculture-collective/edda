package srd521

import (
	"slices"
	"testing"
)

func TestPrimalKnowledgeStrengthSubstitution(t *testing.T) {
	sheet := newFeatureBuild(t, "barbarian7").sheet()
	// Strength 16 (+3), Proficiency Bonus 3: Survival keeps its proficiency.
	check := Check{Kind: AbilityCheck, Ability: "strength", Skill: "survival", Raging: true}
	modifier, sources, err := CheckModifier(sheet, check)
	if err != nil || modifier.Value != 6 || modifier.Derivation[0].Label != PrimalKnowledgeStrength || !slices.Contains(sources, primalKnowledgeSource) {
		t.Fatalf("survival: %+v %v %v", modifier, sources, err)
	}
	check.Skill = "acrobatics"
	if modifier, _, err := CheckModifier(sheet, check); err != nil || modifier.Value != 3 {
		t.Fatalf("acrobatics: %+v %v", modifier, err)
	}
	// The Strength check also has Rage's Advantage.
	resolution, err := ResolveCheck(sheet, check, Difficulty{Value: 10, OutcomeKnown: true}, &zeroFaces{4, 9})
	if err != nil || resolution.PlayerReceipt().Mode != "advantage" || resolution.PlayerReceipt().Total != 12 {
		t.Fatalf("advantage: %+v %v", resolution, err)
	}
	// Not raging, a skill outside the five, a Dexterity check and level 2 refuse.
	for name, tc := range map[string]struct {
		sheet *CharacterSheet
		check Check
	}{
		"not raging":    {sheet, Check{Kind: AbilityCheck, Ability: "strength", Skill: "stealth"}},
		"nature":        {sheet, Check{Kind: AbilityCheck, Ability: "strength", Skill: "nature", Raging: true}},
		"saving throw":  {sheet, Check{Kind: SavingThrow, Ability: "strength", Skill: "stealth", Raging: true}},
		"level 2":       {newFeatureBuild(t, "barbarian2").sheet(), Check{Kind: AbilityCheck, Ability: "strength", Skill: "stealth", Raging: true}},
		"wisdom to str": {sheet, Check{Kind: AbilityCheck, Ability: "charisma", Skill: "perception", Raging: true}},
	} {
		if _, _, err := CheckModifier(tc.sheet, tc.check); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	// The ordinary pairing is unchanged.
	if modifier, _, err := CheckModifier(sheet, Check{Kind: AbilityCheck, Ability: "dexterity", Skill: "acrobatics", Raging: true}); err != nil || modifier.Value != 2 {
		t.Fatalf("dexterity: %+v %v", modifier, err)
	}
}

func TestBrutalStrike(t *testing.T) {
	sheet := newFeatureBuild(t, "barbarian18").sheet()
	if !HasFeature(sheet, FeatureBrutalStrike) || HasFeature(newFeatureBuild(t, "barbarian7").sheet(), FeatureBrutalStrike) {
		t.Fatal("Brutal Strike starts at level 9")
	}
	for name, tc := range map[string]struct {
		reckless     bool
		disadvantage []string
		want         string
	}{"ok": {true, nil, ""}, "not reckless": {false, nil, "Reckless"}, "disadvantage": {true, []string{"Prone"}, "Disadvantage"}} {
		if got := BrutalStrikeReason(sheet, BrutalForcefulBlow, tc.reckless, tc.disadvantage); (got == "") != (tc.want == "") {
			t.Errorf("%s: %q", name, got)
		}
	}
	// Strength 20 (+5) with Proficiency Bonus 6: a hit adds 1d10, a Critical
	// Hit 2d10, a miss nothing.
	hit, err := ResolveUnarmedStrike(sheet, 15, IncomingAttack{}, "damage-reckless+brutal-hamstring-blow", &zeroFaces{10})
	if err != nil {
		t.Fatal(err)
	}
	before := hit.Damage
	if err := ApplyBrutalStrike(hit, BrutalHamstringBlow, &zeroFaces{7}); err != nil || hit.Damage != before+7 || hit.BrutalStrike.Effect != BrutalHamstringBlow || !slices.Equal(hit.BrutalStrike.Dice, []int{7}) {
		t.Fatalf("hit: %+v %v", hit.BrutalStrike, err)
	}
	crit, _ := ResolveUnarmedStrike(sheet, 15, IncomingAttack{}, "damage+brutal-forceful-blow", &zeroFaces{20})
	if err := ApplyBrutalStrike(crit, BrutalForcefulBlow, &zeroFaces{3, 4}); err != nil || crit.BrutalStrike.Damage != 7 || len(crit.BrutalStrike.Dice) != 2 {
		t.Fatalf("critical: %+v %v", crit.BrutalStrike, err)
	}
	miss, _ := ResolveUnarmedStrike(sheet, 30, IncomingAttack{}, "damage+brutal-forceful-blow", &zeroFaces{2})
	if err := ApplyBrutalStrike(miss, BrutalForcefulBlow, &zeroFaces{}); err != nil || miss.BrutalStrike != nil || miss.Damage != 0 {
		t.Fatalf("miss: %+v %v", miss, err)
	}
	if err := ApplyBrutalStrike(hit, "unknown-blow", &zeroFaces{1}); err == nil {
		t.Fatal("unknown effect accepted")
	}
	// A level 7 Barbarian can't resolve a Brutal Strike entry.
	if _, err := ResolveUnarmedStrike(newFeatureBuild(t, "barbarian7").sheet(), 15, IncomingAttack{}, "damage+brutal-forceful-blow", &zeroFaces{10}); err == nil {
		t.Fatal("level 7 Brutal Strike")
	}
}

func TestBerserkerFrenzy(t *testing.T) {
	f := newFeatureBuild(t, "barbarian7")
	if HasFeature(f.sheet(), FeatureFrenzy) {
		t.Fatal("Frenzy without the Berserker subclass")
	}
	f.build.Features.Subclass = Berserker
	sheet := f.sheet()
	hit := &AttackReceipt{Outcome: "hit", Damage: 6}
	if !FrenzyApplies(sheet, hit, true, true, true, true, "strength") {
		t.Fatal("Frenzy did not apply")
	}
	for name, args := range map[string][5]bool{"not raging": {false, true, true, true}, "not reckless": {true, false, true, true}, "other turn": {true, true, false, true}, "later hit": {true, true, true, false}} {
		if FrenzyApplies(sheet, hit, args[0], args[1], args[2], args[3], "strength") {
			t.Errorf("%s applied", name)
		}
	}
	if FrenzyApplies(sheet, hit, true, true, true, true, "dexterity") || FrenzyApplies(sheet, &AttackReceipt{Outcome: "miss"}, true, true, true, true, "strength") {
		t.Fatal("Frenzy on Dexterity or a miss")
	}
	// Level 7 Rage Damage 2: 2d6; a Critical Hit rolls 4d6.
	if err := ApplyFrenzy(sheet, hit, &zeroFaces{3, 5}); err != nil || hit.Damage != 14 || hit.Frenzy.Damage != 8 {
		t.Fatalf("frenzy: %+v %v", hit.Frenzy, err)
	}
	crit := &AttackReceipt{Outcome: "critical-hit"}
	if err := ApplyFrenzy(sheet, crit, &zeroFaces{1, 1, 1, 1}); err != nil || len(crit.Frenzy.Dice) != 4 {
		t.Fatalf("critical: %+v %v", crit.Frenzy, err)
	}
	// Level 18 Rage Damage 4: 4d6.
	g := newFeatureBuild(t, "barbarian18")
	g.build.Features.Subclass = Berserker
	high := &AttackReceipt{Outcome: "hit"}
	if err := ApplyFrenzy(g.sheet(), high, &zeroFaces{1, 2, 3, 4}); err != nil || high.Frenzy.Damage != 10 {
		t.Fatalf("level 18: %+v %v", high.Frenzy, err)
	}
	// A subclass needs a level 3 Barbarian and the Berserker.
	for name, build := range map[string]func(*featureBuild){
		"level 2": func(b *featureBuild) { b.build.Features.Subclass = Berserker },
		"unknown": func(b *featureBuild) { b.build.Features.Subclass = "wild-heart" },
	} {
		b := newFeatureBuild(t, "barbarian2")
		if name == "unknown" {
			b = newFeatureBuild(t, "barbarian7")
		}
		build(b)
		if _, err := b.project(); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	monk := newFeatureBuild(t, "monk7")
	monk.build.Features.Subclass = Berserker
	if _, err := monk.project(); err == nil {
		t.Error("a Monk Berserker accepted")
	}
}
