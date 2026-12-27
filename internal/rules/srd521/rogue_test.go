package srd521

import (
	"maps"
	"slices"
	"testing"
)

// rogueBuild is the entitled isolated Rogue at level with Dexterity 16
// (+3), Strength 10 and proficiency in Stealth and Athletics.
func rogueBuild(t *testing.T, level int) *featureBuild {
	t.Helper()
	f := resourceBuild(t, "rogue", level, 10)
	f.build.Abilities["strength"], f.build.Abilities["dexterity"] = 10, 16
	f.build.Skills = []string{"stealth", "athletics"}
	return f
}

func TestRogueFixtureFeaturesFollowTheClassTable(t *testing.T) {
	want := map[int][]string{
		1:  {FeatureRogueExpertise, FeatureSneakAttack, FeatureThievesCant, FeatureWeaponMastery},
		2:  {FeatureRogueExpertise, FeatureSneakAttack, FeatureThievesCant, FeatureWeaponMastery, FeatureCunningAction},
		3:  {FeatureRogueExpertise, FeatureSneakAttack, FeatureThievesCant, FeatureWeaponMastery, FeatureCunningAction, FeatureSteadyAim},
		5:  {FeatureRogueExpertise, FeatureSneakAttack, FeatureThievesCant, FeatureWeaponMastery, FeatureCunningAction, FeatureCunningStrike, FeatureSteadyAim, FeatureUncannyDodge},
		7:  {FeatureRogueExpertise, FeatureSneakAttack, FeatureThievesCant, FeatureWeaponMastery, FeatureCunningAction, FeatureCunningStrike, FeatureSteadyAim, FeatureUncannyDodge, FeatureEvasion, FeatureReliableTalent},
		11: {FeatureRogueExpertise, FeatureSneakAttack, FeatureThievesCant, FeatureWeaponMastery, FeatureCunningAction, FeatureCunningStrike, FeatureSteadyAim, FeatureUncannyDodge, FeatureEvasion, FeatureImprovedCunningStrike, FeatureReliableTalent},
		14: {FeatureRogueExpertise, FeatureSneakAttack, FeatureThievesCant, FeatureWeaponMastery, FeatureCunningAction, FeatureCunningStrike, FeatureSteadyAim, FeatureUncannyDodge, FeatureEvasion, FeatureImprovedCunningStrike, FeatureDeviousStrikes, FeatureReliableTalent},
		15: {FeatureRogueExpertise, FeatureSneakAttack, FeatureThievesCant, FeatureWeaponMastery, FeatureCunningAction, FeatureCunningStrike, FeatureSteadyAim, FeatureUncannyDodge, FeatureEvasion, FeatureImprovedCunningStrike, FeatureDeviousStrikes, FeatureReliableTalent, FeatureSlipperyMind},
		18: {FeatureRogueExpertise, FeatureSneakAttack, FeatureThievesCant, FeatureWeaponMastery, FeatureCunningAction, FeatureCunningStrike, FeatureSteadyAim, FeatureUncannyDodge, FeatureEvasion, FeatureImprovedCunningStrike, FeatureDeviousStrikes, FeatureReliableTalent, FeatureSlipperyMind, FeatureElusive},
		20: {FeatureRogueExpertise, FeatureSneakAttack, FeatureThievesCant, FeatureWeaponMastery, FeatureCunningAction, FeatureCunningStrike, FeatureSteadyAim, FeatureUncannyDodge, FeatureEvasion, FeatureImprovedCunningStrike, FeatureDeviousStrikes, FeatureReliableTalent, FeatureSlipperyMind, FeatureElusive, FeatureStrokeOfLuck},
	}
	for level, features := range want {
		sheet := rogueBuild(t, level).sheet()
		if got := capabilityIDs(sheet); !slices.Equal(got, features) || !IsRogueFixture(sheet) || RogueLevel(sheet) != level {
			t.Errorf("level %d: %v", level, got)
		}
		// d8 and fixed 5 per level, with Constitution +2.
		if sheet.MaxHP.Value != 10+(level-1)*7 {
			t.Errorf("level %d HP %d", level, sheet.MaxHP.Value)
		}
		for _, f := range features {
			// Expertise and Thieves’ Cant are choices on the build, not played.
			if f == FeatureRogueExpertise || f == FeatureThievesCant {
				continue
			}
			if !HasFeature(sheet, f) {
				t.Errorf("level %d: %s not playable", level, f)
			}
		}
	}
	for level, dice := range map[int]int{1: 1, 2: 1, 3: 2, 5: 3, 10: 5, 19: 10, 20: 10} {
		if SneakAttackDice(level) != dice {
			t.Errorf("level %d: %dd6", level, SneakAttackDice(level))
		}
	}
	// Evasion's source is the Rogue's own, not the Monk's.
	if EvasionSource(rogueBuild(t, 7).sheet()) != rogueEvasionSource || EvasionSource(newFeatureBuild(t, "monk7").sheet()) != evasionSource {
		t.Fatal("Evasion source")
	}
}

func TestRogueSavesAndSlipperyMind(t *testing.T) {
	// Dexterity and Intelligence from level 1; Wisdom and Charisma join at 15
	// with the live Proficiency Bonus, added once.
	sheet := rogueBuild(t, 1).sheet()
	if sheet.Saves["dexterity"].Value != 3+2 || sheet.Saves["intelligence"].Value != 0+2 || sheet.Saves["wisdom"].Value != 1 || sheet.Saves["strength"].Value != 0 {
		t.Fatalf("level 1 saves %+v", sheet.Saves)
	}
	if s := rogueBuild(t, 14).sheet(); s.Saves["wisdom"].Value != 1 || s.Saves["charisma"].Value != 0 {
		t.Fatalf("level 14 has Slippery Mind: %+v", s.Saves)
	}
	s := rogueBuild(t, 15).sheet()
	if s.Proficiency.Value != 5 || s.Saves["wisdom"].Value != 1+5 || s.Saves["charisma"].Value != 0+5 || !hasTerm(s.Saves["wisdom"], slipperyMindSource) || s.Saves["intelligence"].Value != 0+5 || hasTerm(s.Saves["intelligence"], slipperyMindSource) {
		t.Fatalf("level 15 saves %+v", s.Saves)
	}
}

func TestRogueStrokeOfLuckResourceAndRecovery(t *testing.T) {
	if got := resourceMap(rogueBuild(t, 19).sheet()); len(got) != 0 {
		t.Fatalf("level 19 resources %v", got)
	}
	f := rogueBuild(t, 19)
	f.build.Features.LuckSpent = 1
	if _, err := f.project(); err == nil {
		t.Fatal("level 19 ledger accepted")
	}
	f = rogueBuild(t, 20)
	if got := resourceMap(f.sheet()); !maps.Equal(got, map[string]string{FeatureStrokeOfLuck: "1/1"}) {
		t.Fatalf("level 20 resources %v", got)
	}
	f.build.Features.LuckSpent = 2
	if _, err := f.project(); err == nil {
		t.Fatal("two spent uses accepted")
	}
	for _, event := range []string{RestCompleted, LongRestCompleted} {
		f.build.Features.LuckSpent = 1
		changes := RecoverClassResources(&f.build, f.sheet(), &RechargeEvent{Event: event})
		if f.build.Features.LuckSpent != 0 || len(changes) != 1 || changes[0].After != 1 {
			t.Errorf("%s: %+v", event, changes)
		}
	}
	f.build.Features.LuckSpent = 1
	if changes := RecoverClassResources(&f.build, f.sheet(), &RechargeEvent{Event: "rest-started"}); changes != nil || f.build.Features.LuckSpent != 1 {
		t.Fatal("an unknown event recovered Stroke of Luck")
	}
}

func TestRogueTraitsAndWeaponTraining(t *testing.T) {
	o := ClassOrigin{Class: "rogue", Species: "human", Background: "sage", SpeciesSkill: "perception", ClassSkills: []string{"stealth", "acrobatics", "deception", "sleight-of-hand"}}
	p, err := PreviewClassOrigin(o)
	if err != nil {
		t.Fatal(err)
	}
	core := prefix + "rogue/core-traits"
	want := []Proficiency{
		{"save", "dexterity", SkillFromClass, core}, {"save", "intelligence", SkillFromClass, core},
		{"weapon", "simple", SkillFromClass, core}, {"weapon", "martial-finesse-or-light", SkillFromClass, core},
		{"armor", "light", SkillFromClass, core}, {"tool", "thieves-tools", SkillFromClass, core},
	}
	if p.HitDie != 8 || !slices.Equal(p.Proficiencies, want) || len(p.Skills) != 7 {
		t.Fatalf("%+v", p)
	}
	for name, skills := range map[string][]string{
		"three skills":        {"stealth", "acrobatics", "deception"},
		"five skills":         {"stealth", "acrobatics", "deception", "insight", "investigation"},
		"skill off the list":  {"stealth", "acrobatics", "deception", "arcana"},
		"repeats the species": {"stealth", "acrobatics", "deception", "perception"},
	} {
		bad := o
		bad.ClassSkills = skills
		if _, err := PreviewClassOrigin(bad); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	for name, tc := range map[string]struct {
		w    ItemWeapon
		want bool
	}{
		"dagger (simple)":       {ItemWeapon{ProficiencyCategory: "simple", AttackKind: "melee", Properties: []string{"finesse", "light", "thrown"}}, true},
		"shortbow (simple)":     {ItemWeapon{ProficiencyCategory: "simple", AttackKind: "ranged", Properties: []string{"ammunition", "two-handed"}}, true},
		"rapier (finesse)":      {ItemWeapon{ProficiencyCategory: "martial", AttackKind: "melee", Properties: []string{"finesse"}}, true},
		"hand crossbow (light)": {ItemWeapon{ProficiencyCategory: "martial", AttackKind: "ranged", Properties: []string{"ammunition", "light", "loading"}}, true},
		"longsword":             {ItemWeapon{ProficiencyCategory: "martial", AttackKind: "melee", Properties: []string{"versatile"}}, false},
		"greatsword (heavy)":    {ItemWeapon{ProficiencyCategory: "martial", AttackKind: "melee", Properties: []string{"heavy", "two-handed"}}, false},
	} {
		if RogueWeaponProficient(tc.w) != tc.want {
			t.Errorf("%s: want %v", name, tc.want)
		}
	}
}

func TestRogueStartingEquipment(t *testing.T) {
	a, ok := StartingEquipmentPackage("rogue", EquipmentPackageA)
	if !ok || a.Gold != 8 || a.Summary() != "Leather Armor, Dagger (2), Shortsword, Shortbow, Arrows (20), Quiver, Thieves' Tools, Burglar's Pack, 8 GP" {
		t.Fatalf("%+v %q", a, a.Summary())
	}
	b, ok := StartingEquipmentPackage("rogue", EquipmentPackageB)
	if !ok || b.Gold != 100 || len(b.Items) != 0 {
		t.Fatalf("%+v", b)
	}
	if _, ok := StartingEquipmentFor("rogue", EquipmentPackageA, "lute"); ok {
		t.Fatal("a tool choice accepted")
	}
}

func daggerHit(t *testing.T, level int, faces zeroFaces, facts IncomingAttack) (*CharacterSheet, *AttackReceipt) {
	t.Helper()
	sheet := rogueBuild(t, level).sheet()
	r, err := ResolveDaggerAgainst(sheet, 12, facts, &faces)
	if err != nil {
		t.Fatal(err)
	}
	return sheet, r
}

func TestRogueDaggerUsesFinesse(t *testing.T) {
	// d20 10 + Dexterity 3 + proficiency 3 hits AC 12; 1d4 rolls 2.
	sheet, r := daggerHit(t, 5, zeroFaces{10, 2}, IncomingAttack{})
	if r.Weapon != "Dagger" || r.Total != 16 || r.Damage != 5 || r.DamageType != "piercing" || !slices.Contains(r.SourceIDs, daggerSource) || slices.Contains(r.SourceIDs, prefix+"weapons/longsword") {
		t.Fatalf("%+v", r)
	}
	if !hasTerm(DaggerModifier(sheet), prefix+"character/ability-modifiers") || DaggerModifier(sheet).Derivation[0].Label != "Dexterity" {
		t.Fatalf("%+v", DaggerModifier(sheet))
	}
	if _, err := ResolveDaggerAgainst(newFeatureBuild(t, "monk7").sheet(), 12, IncomingAttack{}, &zeroFaces{10, 2}); err == nil {
		t.Fatal("a Monk attacked with the Rogue's Dagger")
	}
}

func TestSneakAttack(t *testing.T) {
	advantage := IncomingAttack{Advantage: []string{SteadyAimAdvantage}}
	eligible := SneakAttackFacts{FinesseOrRanged: true, Creature: true}
	// Rogue 5 with Advantage: d20s 10 and 3, d4 2, then 3d6 of 3, 4 and 5.
	sheet, r := daggerHit(t, 5, zeroFaces{10, 3, 2, 3, 4, 5}, advantage)
	faces := zeroFaces{3, 4, 5}
	applied, err := ApplySneakAttack(sheet, r, eligible, &faces)
	if err != nil || !applied || r.SneakAttack.Damage != 12 || len(r.SneakAttack.Dice) != 3 || r.Damage != 5+12 || r.DamageType != "piercing" || !slices.Contains(r.SourceIDs, sneakAttackSource) {
		t.Fatalf("%v %v %+v", applied, err, r)
	}
	// A different turn (off-turn) counts on its own.
	_, r = daggerHit(t, 5, zeroFaces{10, 3, 2}, advantage)
	faces = zeroFaces{1, 1, 1}
	if applied, _ := ApplySneakAttack(sheet, r, eligible, &faces); !applied || r.SneakAttack.Damage != 3 {
		t.Fatal("another turn's Sneak Attack refused")
	}
	// A Critical Hit rolls the dice twice.
	_, r = daggerHit(t, 1, zeroFaces{20, 1, 2, 2}, advantage)
	faces = zeroFaces{6, 6}
	if applied, _ := ApplySneakAttack(rogueBuild(t, 1).sheet(), r, eligible, &faces); !applied || r.Outcome != "critical-hit" || len(r.SneakAttack.Dice) != 2 {
		t.Fatalf("critical %+v", r)
	}
	// The ally alternative needs no Disadvantage.
	_, r = daggerHit(t, 5, zeroFaces{15, 2}, IncomingAttack{})
	faces = zeroFaces{1, 1, 1}
	if applied, _ := ApplySneakAttack(sheet, r, SneakAttackFacts{FinesseOrRanged: true, Creature: true, AllyWithinFive: true}, &faces); !applied {
		t.Fatal("ally within 5 feet refused")
	}
	for name, tc := range map[string]struct {
		faces zeroFaces
		facts IncomingAttack
		sneak SneakAttackFacts
	}{
		"same turn repeat":           {zeroFaces{10, 3, 2}, advantage, SneakAttackFacts{FinesseOrRanged: true, Creature: true, UsedThisTurn: true}},
		"no Advantage and no ally":   {zeroFaces{15, 2}, IncomingAttack{}, eligible},
		"ally 6 ft or Incapacitated": {zeroFaces{15, 2}, IncomingAttack{}, SneakAttackFacts{FinesseOrRanged: true, Creature: true, AllyWithinFive: false}},
		"ally with Disadvantage":     {zeroFaces{15, 15, 2}, IncomingAttack{Disadvantage: []string{"Prone"}}, SneakAttackFacts{FinesseOrRanged: true, Creature: true, AllyWithinFive: true}},
		"Advantage cancelled":        {zeroFaces{15, 2}, IncomingAttack{Advantage: []string{SteadyAimAdvantage}, Disadvantage: []string{"Prone"}}, eligible},
		"unarmed or other weapon":    {zeroFaces{10, 3, 2}, advantage, SneakAttackFacts{Creature: true}},
		"not a creature":             {zeroFaces{10, 3, 2}, advantage, SneakAttackFacts{FinesseOrRanged: true}},
		"miss":                       {zeroFaces{2, 1}, advantage, eligible},
	} {
		_, r := daggerHit(t, 5, tc.faces, tc.facts)
		before := r.Damage
		none := zeroFaces{}
		if applied, err := ApplySneakAttack(sheet, r, tc.sneak, &none); applied || err != nil || r.Damage != before || r.SneakAttack != nil {
			t.Errorf("%s: applied %+v", name, r)
		}
	}
	// A Fighter has no Sneak Attack.
	fighter := resourceBuild(t, "fighter", 5, 10).sheet()
	if SneakAttackReason(fighter, r, eligible) == "" {
		t.Fatal("Fighter Sneak Attack")
	}
}

func TestSteadyAimUncannyDodgeAndElusiveRules(t *testing.T) {
	rogue3 := rogueBuild(t, 3).sheet()
	if SteadyAimReason(rogue3, true, 0) != "" || SteadyAimReason(rogue3, true, 5) == "" || SteadyAimReason(rogue3, false, 0) == "" || SteadyAimReason(rogueBuild(t, 2).sheet(), true, 0) == "" {
		t.Fatal("Steady Aim reasons")
	}
	rogue5 := rogueBuild(t, 5).sheet()
	hit := &AttackReceipt{Outcome: "hit", Damage: 9}
	if !CanUncannyDodge(rogue5, hit, true) || CanUncannyDodge(rogue5, hit, false) || CanUncannyDodge(rogue5, &AttackReceipt{Outcome: "miss"}, true) || CanUncannyDodge(rogueBuild(t, 4).sheet(), hit, true) {
		t.Fatal("Uncanny Dodge eligibility")
	}
	if h := ApplyUncannyDodge(hit); h.Before != 9 || h.After != 4 || hit.Damage != 4 || hit.UncannyDodge != h {
		t.Fatalf("%+v", h)
	}
	rogue18 := rogueBuild(t, 18).sheet()
	incapacitated := Conditions{Incapacitated: true}
	if !ElusiveApplies(rogue18, &Conditions{}) || ElusiveApplies(rogue18, &incapacitated) || ElusiveApplies(rogue18, nil) || ElusiveApplies(rogueBuild(t, 17).sheet(), &Conditions{}) {
		t.Fatal("Elusive")
	}
}

func TestRogueEvasionAndReliableTalent(t *testing.T) {
	effect := SaveDamage{Ability: "dexterity", DC: 15, DCKnown: true, DamageType: "fire", DiceCount: 2, DieSides: 6}
	// 2d6 = 5 + 6 = 11; Dexterity save d20 15 + 6 succeeds, 2 + 6 fails.
	for _, tc := range []struct {
		level, die, want int
		ability          string
	}{{7, 15, 0, "dexterity"}, {7, 2, 5, "dexterity"}, {6, 15, 5, "dexterity"}, {6, 2, 11, "dexterity"}} {
		faces := zeroFaces{5, 6, tc.die}
		effect.Ability = tc.ability
		r, err := ResolveSaveDamage(rogueBuild(t, tc.level).sheet(), effect, &faces)
		if err != nil || r.SaveDamage != tc.want {
			t.Errorf("level %d die %d: %v %+v", tc.level, tc.die, err, r)
		}
	}
	// A Constitution save for half keeps the ordinary halving.
	faces := zeroFaces{5, 6, 20}
	effect.Ability = "constitution"
	if r, _ := ResolveSaveDamage(rogueBuild(t, 7).sheet(), effect, &faces); r.SaveDamage != 5 || r.Evasion {
		t.Fatalf("Constitution save: %+v", r)
	}
	// Incapacitated: no Evasion.
	faces = zeroFaces{5, 6, 15}
	effect.Ability, effect.Conditions = "dexterity", Conditions{Incapacitated: true}
	if r, _ := ResolveSaveDamage(rogueBuild(t, 7).sheet(), effect, &faces); r.Evasion {
		t.Fatalf("Incapacitated Evasion: %+v", r)
	}

	rogue7 := rogueBuild(t, 7).sheet()
	check := func(sheet *CharacterSheet, c Check, die int) CheckReceipt {
		t.Helper()
		r, err := ResolveCheck(sheet, c, Difficulty{Value: 15, PlayerKnown: true, OutcomeKnown: true}, &sequenceDice{values: []int{die - 1}})
		if err != nil {
			t.Fatal(err)
		}
		return r.PlayerReceipt()
	}
	stealth := Check{Kind: AbilityCheck, Ability: "dexterity", Skill: "stealth"}
	// Proficient Stealth: a 9 counts as 10, plus Dexterity 3 and proficiency 3.
	if r := check(rogue7, stealth, 9); r.ReliableTalent == nil || r.ReliableTalent.Rolled != 9 || r.Total != 16 || r.Dice[0].Value != 9 || r.Outcome != "success" {
		t.Fatalf("%+v", r)
	}
	if r := check(rogue7, stealth, 10); r.ReliableTalent != nil || r.Total != 16 {
		t.Fatalf("10 stays 10: %+v", r)
	}
	if r := check(rogue7, stealth, 11); r.ReliableTalent != nil || r.Total != 17 {
		t.Fatalf("11 unchanged: %+v", r)
	}
	for name, c := range map[string]Check{
		"unproficient skill": {Kind: AbilityCheck, Ability: "dexterity", Skill: "acrobatics"},
		"plain ability":      {Kind: AbilityCheck, Ability: "dexterity"},
		"saving throw":       {Kind: SavingThrow, Ability: "dexterity"},
	} {
		if r := check(rogue7, c, 3); r.ReliableTalent != nil {
			t.Errorf("%s: %+v", name, r)
		}
	}
	// Thieves' Tools without a skill: a 3 counts as 10, plus Dexterity 3 and proficiency 3.
	tools := Check{Kind: AbilityCheck, Ability: "dexterity", Tool: "thieves-tools", trainedTool: true}
	if r := check(rogue7, tools, 3); r.ReliableTalent == nil || r.ReliableTalent.Rolled != 3 || r.Total != 16 {
		t.Fatalf("a tool check: %+v", r)
	}
	tools.trainedTool = false
	if r := check(rogue7, tools, 3); r.ReliableTalent != nil || r.Total != 6 {
		t.Fatalf("a tool without proficiency: %+v", r)
	}
	if r := check(rogueBuild(t, 6).sheet(), stealth, 3); r.ReliableTalent != nil {
		t.Fatal("level 6 Reliable Talent")
	}
}

// Stroke of Luck turns the d20 of a known failed save into a 20.
func TestStrokeOfLuck(t *testing.T) {
	effect := SaveDamage{Ability: "wisdom", DC: 20, DCKnown: true, DamageType: "psychic", DiceCount: 1, DieSides: 6}
	sheet := rogueBuild(t, 20).sheet()
	// Wisdom +1 and Slippery Mind +6: a failed d20 2 becomes 20, total 27.
	_, w := failedSave(t, sheet, effect, nil, 4, 2)
	if w == nil {
		t.Fatal("no choice")
	}
	r, err := ResolveFailedSave(sheet, *w, FailedSaveLuck, Conditions{}, "", SaveFacts{}, nil)
	if err != nil || r.StrokeOfLuck == nil || r.StrokeOfLuck.Original.Total != 9 || r.Check.Total != 27 || r.Outcome != "success" || r.SaveDamage != 2 || r.Check.Dice[0].Value != 20 {
		t.Fatalf("%v %+v %+v", err, r, r.Check)
	}
	// A 20 is no automatic success: DC 30 still fails.
	effect.DC = 30
	if _, w = failedSave(t, sheet, effect, nil, 4, 2); w == nil {
		t.Fatal("no choice at DC 30")
	}
	if r, err = ResolveFailedSave(sheet, *w, FailedSaveLuck, Conditions{}, "", SaveFacts{}, nil); err != nil || r.Outcome != "failure" || r.Check.Total != 27 {
		t.Fatalf("%v %+v", err, r)
	}
	// A success, a spent use and level 19 leave nothing to choose.
	effect.DC = 10
	if r, w := failedSave(t, sheet, effect, nil, 4, 15); w != nil || r.Outcome != "success" {
		t.Fatalf("a success waits: %+v", w)
	}
	f := rogueBuild(t, 20)
	f.build.Features.LuckSpent = 1
	if StrokeOfLuckReason(sheet) != "" || StrokeOfLuckReason(f.sheet()) == "" || StrokeOfLuckReason(rogueBuild(t, 19).sheet()) == "" {
		t.Fatal("reasons")
	}
	effect.DC = 20
	if _, w := failedSave(t, f.sheet(), effect, nil, 4, 2); w != nil {
		t.Fatal("a spent Stroke of Luck was offered")
	}
}
