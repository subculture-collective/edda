package srd521

import (
	"slices"
	"testing"
)

func TestFocusChoicesParseOnlyOnAnAttackRoll(t *testing.T) {
	for entry, ok := range map[string]bool{
		"damage+flurry": true, "martial-arts+dex+flurry+stun": true, "damage+stun": true, "martial-arts+bonus+stun": true, "martial-arts+dex+palm": true,
		"damage+stun+flurry": false, "damage+flurry+bonus": false, "damage+bonus+flurry": false, "damage+palm+stun": false, "damage+flurry+palm": false,
		"damage+stun+stun": false, "damage+stun+dex": false, "grapple+flurry": false, "shove-push+stun": false, "damage-reckless+flurry": false,
		"damage-reckless+brutal-forceful-blow+stun": false,
	} {
		if _, got := ParseUnarmedEntry(entry); got != ok {
			t.Errorf("%s parsed %t, want %t", entry, got, ok)
		}
	}
	c, _ := ParseUnarmedEntry("martial-arts+dex+flurry+stun")
	if !c.Flurry || !c.Stun || c.Bonus || !c.Dexterity || !c.MartialArts {
		t.Fatalf("parsed %+v", c)
	}
}

func TestFocusFeatureReasons(t *testing.T) {
	// Level 5 with 4 of 5 points spent: Flurry or Stun alone fit, both do not.
	_, five := mustMonk(t, 5, 14, MonkFixture{FocusSpent: 4})
	if FlurryReason(five, 0) != "" || StunReason(five, 0) != "" || FlurryReason(five, StunFocus) == "" || StunReason(five, FlurryFocus) == "" {
		t.Fatalf("reasons: %q %q", FlurryReason(five, StunFocus), StunReason(five, FlurryFocus))
	}
	_, one := mustMonk(t, 1, 14, MonkFixture{})
	_, four := mustMonk(t, 4, 14, MonkFixture{})
	if FlurryReason(one, 0) == "" || StunReason(four, 0) == "" || SuperiorDefenseReason(four) == "" || SurvivorReason(four) == "" {
		t.Fatal("a feature before its level was offered")
	}
	// Superior Defense needs 3 Focus Points at level 18.
	_, spent := mustMonk(t, 18, 14, MonkFixture{FocusSpent: 16})
	_, ready := mustMonk(t, 18, 14, MonkFixture{FocusSpent: 15})
	if SuperiorDefenseReason(spent) == "" || SuperiorDefenseReason(ready) != "" {
		t.Fatalf("Superior Defense: %q %q", SuperiorDefenseReason(spent), SuperiorDefenseReason(ready))
	}
	// Disciplined Survivor needs a Focus Point.
	_, fourteen := mustMonk(t, 14, 14, MonkFixture{FocusSpent: 13})
	_, empty := mustMonk(t, 14, 14, MonkFixture{FocusSpent: 14})
	if SurvivorReason(fourteen) != "" || SurvivorReason(empty) == "" {
		t.Fatalf("Survivor: %q %q", SurvivorReason(fourteen), SurvivorReason(empty))
	}
	// Quivering Palm needs the Open Hand, level 17, 4 points and no live palm.
	_, plain := mustMonk(t, 17, 14, MonkFixture{})
	_, open := mustMonk(t, 17, 14, MonkFixture{Subclass: OpenHand})
	_, vibrating := mustMonk(t, 17, 14, MonkFixture{Subclass: OpenHand, QuiveringPalm: &QuiveringPalm{TargetID: "wolf", Target: "Wolf", StartedAt: 10, ExpiresAt: 100}})
	if PalmReason(plain, 0) == "" || PalmReason(open, 0) != "" || PalmReason(vibrating, 50) == "" || PalmReason(vibrating, 100) != "" {
		t.Fatalf("Palm: %q %q %q", PalmReason(plain, 0), PalmReason(vibrating, 50), PalmReason(vibrating, 100))
	}
	if PalmDays(17) != 17 {
		t.Fatal("the vibrations last one day per Monk level")
	}
	// A palm without the Open Hand, or ending before it started, is forged.
	for _, f := range []MonkFixture{{QuiveringPalm: &QuiveringPalm{TargetID: "x", ExpiresAt: 5}}, {Subclass: OpenHand, QuiveringPalm: &QuiveringPalm{TargetID: "x", StartedAt: 5, ExpiresAt: 5}}} {
		if _, _, err := focusMonk(t, 17, 14, f); err == nil {
			t.Errorf("forged palm accepted: %+v", f.QuiveringPalm)
		}
	}
}

func TestUncannyMetabolism(t *testing.T) {
	// Level 5, 3 of 5 points spent: a d8 face 4 plus level 5 heals 9, and every
	// point comes back.
	b, sheet := mustMonk(t, 5, 14, MonkFixture{FocusSpent: 3})
	r, err := ResolveMetabolism(b, sheet, &zeroFaces{4})
	if err != nil || r.Healing != 9 || r.HPAfter != min(sheet.MaxHP.Value, sheet.HP.Value+9) || r.FocusBefore != 2 || r.FocusAfter != 5 || b.Monk.FocusSpent != 0 || !b.Monk.MetabolismSpent {
		t.Fatalf("metabolism: %+v %v %+v", r, err, b.Monk)
	}
	// It heals only up to the maximum, and once until a completed Long Rest.
	b, sheet = mustMonk(t, 5, 14, MonkFixture{})
	if r, err = ResolveMetabolism(b, sheet, &zeroFaces{7}); err != nil || r.HPAfter != sheet.MaxHP.Value {
		t.Fatalf("bounded: %+v %v", r, err)
	}
	sheet = mustProject(t, b, 5)
	if MetabolismReason(sheet) == "" {
		t.Fatal("a second use before a Long Rest was offered")
	}
	if _, err := ResolveMetabolism(b, sheet, &zeroFaces{1}); err == nil {
		t.Fatal("a second use resolved")
	}
	// A Short Rest does not give it back; a completed Long Rest does.
	if change := recoverMetabolism(b, sheet, &RechargeEvent{Event: RestCompleted}); change != nil || !b.Monk.MetabolismSpent {
		t.Fatal("a Short Rest recovered Uncanny Metabolism")
	}
	if change := recoverMetabolism(b, sheet, &RechargeEvent{Event: LongRestCompleted}); change == nil || *change != (ResourceChange{ID: FeatureUncannyMetabolism, Label: "Uncanny Metabolism", Before: 0, After: 1}) || b.Monk.MetabolismSpent {
		t.Fatalf("Long Rest: %+v", change)
	}
	// Level 1 has none.
	_, one := mustMonk(t, 1, 14, MonkFixture{})
	if MetabolismReason(one) == "" {
		t.Fatal("level 1 Monk has Uncanny Metabolism")
	}
}

func TestSuperiorDefenseResistsEverythingButForce(t *testing.T) {
	sources := SuperiorResistances(3)
	if len(sources) != 12 {
		t.Fatalf("%d sources", len(sources))
	}
	for _, s := range sources {
		if s.DamageType == "force" || s.Validate() != nil {
			t.Fatalf("bad source %+v", s)
		}
	}
	// Slashing 11 becomes 5 and Force 11 stays 11; Resistance applies once.
	for damageType, want := range map[string]int{"slashing": 5, "fire": 5, "psychic": 5, "force": 11} {
		got, _, err := ApplyResistance(sources, DamagePart{Type: damageType, Amount: 11})
		if err != nil || got != want {
			t.Errorf("%s: %d %v, want %d", damageType, got, err, want)
		}
	}
}

func TestRedirectDamageAndSave(t *testing.T) {
	// Level 5 Monk, Dexterity 16: two d8 faces 3 and 4 plus Dexterity 3 deal 10;
	// the foe's Dexterity save d20 5 + 2 fails against DC 13.
	_, sheet := mustMonk(t, 5, 14, MonkFixture{})
	attack := &AttackReceipt{DamageType: "piercing"}
	r, err := ResolveRedirect(sheet, attack, 2, Conditions{}, "", &zeroFaces{3, 4, 5})
	if err != nil || r.Damage != 10 || r.DamageType != "piercing" || r.DC != 13 || r.Save.Outcome != "failure" || len(r.Dice) != 2 {
		t.Fatalf("redirect: %+v %v", r, err)
	}
	// A success takes no damage from the rolled amount.
	if r, err = ResolveRedirect(sheet, attack, 2, Conditions{}, "", &zeroFaces{1, 1, 14}); err != nil || r.Save.Outcome != "success" {
		t.Fatalf("saved: %+v %v", r, err)
	}
	if RedirectReason(sheet, 5) != "" || RedirectReason(sheet, 60) != "" || RedirectReason(sheet, 61) == "" {
		t.Fatalf("range: %q", RedirectReason(sheet, 61))
	}
	_, spent := mustMonk(t, 5, 14, MonkFixture{FocusSpent: 5})
	if RedirectReason(spent, 5) == "" {
		t.Fatal("redirected without Focus")
	}
}

func TestStunningStrikeUsesTheFocusSaveDC(t *testing.T) {
	// Level 5, Wisdom 14 (+2), Proficiency Bonus 3: DC 13. A Constitution
	// save of d20 5 + 1 fails; 14 + 1 succeeds.
	_, sheet := mustMonk(t, 5, 14, MonkFixture{})
	failed, err := ResolveStunningStrike(sheet, 1, Conditions{}, "", &zeroFaces{5})
	if err != nil || failed.DC != 13 || !failed.Stunned || failed.Save.Ability != "constitution" {
		t.Fatalf("failed: %+v %v", failed, err)
	}
	if passed, err := ResolveStunningStrike(sheet, 1, Conditions{}, "", &zeroFaces{14}); err != nil || passed.Stunned {
		t.Fatalf("passed: %+v %v", passed, err)
	}
}

func TestDisciplinedSurvivorGivesEverySavingThrowProficiencyOnce(t *testing.T) {
	// Proficiency Bonus 5 at level 14. Strength and Dexterity already have it
	// from the Monk class: one Proficiency Bonus each, never two.
	sheet := monkSheet(t, monkCase{14, 165000, "none", false})
	for _, name := range abilityNames {
		save := sheet.Saves[name]
		modifier := sheet.Abilities[name].Modifier.Value
		if save.Value != modifier+5 {
			t.Errorf("%s save %d, want %d: %+v", name, save.Value, modifier+5, save.Derivation)
		}
		fromSurvivor := hasTerm(save, survivorSource)
		classSave := name == "strength" || name == "dexterity"
		if fromSurvivor == classSave {
			t.Errorf("%s: survivor term %v with class proficiency %v", name, fromSurvivor, classSave)
		}
	}
	// A level 13 Monk has only the two class saves.
	earlier := monkSheet(t, monkCase{13, 140000, "none", false})
	if got := earlier.Saves["intelligence"].Value; got != earlier.Abilities["intelligence"].Modifier.Value {
		t.Errorf("level 13 intelligence save %d", got)
	}
}

func TestBodyAndMindRaisesDexterityAndWisdomOnce(t *testing.T) {
	for score, want := range map[int]int{18: 22, 20: 24, 22: 25, 25: 25, 26: 26} {
		if got := BodyAndMindScore(score); got != want {
			t.Errorf("score %d became %d, want %d", score, got, want)
		}
	}
	// Dexterity 16 and Wisdom 14 become 20 and 18; Strength is unchanged.
	level19 := monkSheet(t, monkCase{19, 305000, "none", false})
	level20 := monkSheet(t, monkCase{20, 355000, "none", false})
	if level19.Abilities["dexterity"].Score != 16 || level19.Abilities["wisdom"].Score != 14 {
		t.Fatalf("level 19 scores %+v", level19.Abilities)
	}
	for name, want := range map[string]int{"strength": 13, "dexterity": 20, "constitution": 14, "wisdom": 18} {
		if got := level20.Abilities[name].Score; got != want {
			t.Errorf("level 20 %s %d, want %d", name, got, want)
		}
	}
	if got := level20.Defenses["armor-class"].Value; got != 10+5+4 {
		t.Errorf("Armor Class %d, want the new Dexterity and Wisdom modifiers", got)
	}
	if got := level20.Defenses["initiative"].Value; got != 5 {
		t.Errorf("Initiative %d", got)
	}
	if !slices.Contains(playable(level20), FeatureBodyAndMind) || slices.Contains(playable(level19), FeatureBodyAndMind) {
		t.Error("Body and Mind belongs to level 20 only")
	}
	again := monkSheet(t, monkCase{20, 355000, "none", false})
	if again.Abilities["dexterity"].Score != 20 {
		t.Error("projecting twice must not add the increase twice")
	}
}

func TestDeflectAttacksTakesAnyDamageTypeFromLevelThirteen(t *testing.T) {
	fire := &AttackReceipt{Outcome: "hit", Damage: 9, DamageType: "fire"}
	for level, want := range map[int]bool{12: false, 13: true} {
		sheet := monkSheet(t, monkCase{level, experienceByLevel[level-1], "none", false})
		if got := CanDeflect(sheet, fire); got != want {
			t.Errorf("level %d fire: %v, want %v", level, got, want)
		}
		if !CanDeflect(sheet, &AttackReceipt{Outcome: "hit", Damage: 4, DamageType: "slashing"}) {
			t.Errorf("level %d slashing", level)
		}
		if CanDeflect(sheet, &AttackReceipt{Outcome: "miss", Damage: 9, DamageType: "fire"}) || CanDeflect(sheet, &AttackReceipt{Outcome: "hit", Damage: 0, DamageType: "fire"}) {
			t.Errorf("level %d: a miss or no damage is not deflected", level)
		}
	}
}

func TestPerfectFocusBringsFocusUpToFourOnInitiative(t *testing.T) {
	set := func(level, spent int) *CharacterSheet {
		sheet := monkSheet(t, monkCase{level, experienceByLevel[level-1], "none", false})
		sheet.Resources = slices.Clone(sheet.Resources)
		for i := range sheet.Resources {
			if sheet.Resources[i].ID == FeatureMonksFocus {
				sheet.Resources[i].Current = sheet.Resources[i].Maximum - spent
			}
		}
		return sheet
	}
	// Level 15 has 15 Focus Points.
	for name, tc := range map[string]struct {
		left       int
		metabolism bool
		want       *UsesChange
	}{
		"none left gains four":        {0, false, &UsesChange{0, 4}},
		"three gains one":             {3, false, &UsesChange{3, 4}},
		"four is unchanged":           {4, false, nil},
		"five is not lowered":         {5, false, nil},
		"metabolism on the same roll": {3, true, nil},
	} {
		got := PerfectFocus(set(15, 15-tc.left), tc.metabolism)
		if (got == nil) != (tc.want == nil) || got != nil && *got != *tc.want {
			t.Errorf("%s: %+v, want %+v", name, got, tc.want)
		}
	}
	if PerfectFocus(set(14, 14), false) != nil {
		t.Error("Perfect Focus belongs to level 15")
	}
}

func TestPalmDetonationRollsTenD12AndHalvesOnASave(t *testing.T) {
	// Level 17, Wisdom 14 (+2), Proficiency Bonus 6: Focus save DC 16. The ten
	// faces 2 to 11 add up to 65.
	_, sheet := mustMonk(t, 17, 14, MonkFixture{Subclass: OpenHand, QuiveringPalm: &QuiveringPalm{TargetID: "wolf", Target: "Wolf", StartedAt: 10, ExpiresAt: 100}})
	faces := func(save int) *zeroFaces { return &zeroFaces{save, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11} }
	failed, err := ResolvePalmDetonation(sheet, 1, Conditions{}, "", faces(5))
	if err != nil || failed.Rolled != 65 || failed.Damage != 65 || failed.Half || failed.DC != 16 || failed.Save.Ability != "constitution" || len(failed.Dice) != 10 {
		t.Fatalf("failed: %+v %v", failed, err)
	}
	saved, err := ResolvePalmDetonation(sheet, 1, Conditions{}, "", faces(20))
	if err != nil || saved.Rolled != 65 || saved.Damage != 32 || !saved.Half {
		t.Fatalf("saved: %+v %v", saved, err)
	}
	if PalmDetonateReason(sheet, 50) != "" || PalmDetonateReason(sheet, 100) == "" {
		t.Error("the vibrations end when they expire")
	}
	_, none := mustMonk(t, 17, 14, MonkFixture{Subclass: OpenHand})
	_, young := mustMonk(t, 16, 14, MonkFixture{Subclass: OpenHand})
	if PalmDetonateReason(none, 50) == "" || PalmDetonateReason(young, 50) == "" {
		t.Error("detonated without vibrations or at level 16")
	}
}

func TestOpenHandTechniqueChoicesAndSaves(t *testing.T) {
	for part, want := range map[string]Technique{
		"hand-addle": {Effect: TechniqueAddle}, "hand-topple": {Effect: TechniqueTopple}, "hand-none": {Effect: TechniqueNone},
		"hand-push": {Effect: TechniquePush, Feet: 15}, "hand-push5": {Effect: TechniquePush, Feet: 5}, "hand-push10": {Effect: TechniquePush, Feet: 10},
	} {
		if got, ok := ParseTechnique(part); !ok || got != want {
			t.Errorf("%s: %+v %v", part, got, ok)
		}
	}
	for _, part := range []string{"hand-", "hand-push20", "hand-push0", "hand-pushx", "hand-stun", "push", "hand-addle2"} {
		if _, ok := ParseTechnique(part); ok {
			t.Errorf("%s parsed", part)
		}
	}
	// A technique belongs to a Flurry, one per strike, up to three.
	if c, ok := ParseUnarmedEntry("martial-arts+flurry+hand-push+hand-topple"); !ok || len(c.Techniques) != 2 || c.Techniques[1].Effect != TechniqueTopple {
		t.Errorf("flurry entry: %+v %v", c, ok)
	}
	for _, entry := range []string{"martial-arts+hand-push", "martial-arts+flurry+hand-push+hand-push+hand-push+hand-push", "grapple+flurry+hand-push", "martial-arts+flurry+hand-bad"} {
		if _, ok := ParseUnarmedEntry(entry); ok {
			t.Errorf("%s parsed", entry)
		}
	}
	// Level 3 Open Hand, Wisdom 14, Proficiency Bonus 2: DC 12. Push uses a
	// Strength save, so d20 5 + 3 fails and d20 10 + 3 succeeds; Topple uses
	// Dexterity; Addle needs none.
	_, sheet := mustMonk(t, 3, 14, MonkFixture{Subclass: OpenHand})
	push, err := ResolveTechnique(sheet, Technique{Effect: TechniquePush, Feet: 10}, 1, 3, Conditions{}, "", &zeroFaces{5})
	if err != nil || !push.Applied || push.PushedFeet != 10 || push.DC != 12 || push.Save.Ability != "strength" {
		t.Fatalf("push: %+v %v", push, err)
	}
	if held, err := ResolveTechnique(sheet, Technique{Effect: TechniquePush, Feet: 15}, 1, 3, Conditions{}, "", &zeroFaces{10}); err != nil || held.Applied || held.PushedFeet != 0 {
		t.Fatalf("held: %+v %v", held, err)
	}
	if topple, err := ResolveTechnique(sheet, Technique{Effect: TechniqueTopple}, 2, 0, Conditions{}, "", &zeroFaces{5}); err != nil || !topple.Applied || topple.Save.Ability != "dexterity" {
		t.Fatalf("topple: %+v %v", topple, err)
	}
	if addle, err := ResolveTechnique(sheet, Technique{Effect: TechniqueAddle}, 1, 0, Conditions{}, "", &zeroFaces{}); err != nil || !addle.Applied || addle.Save != nil {
		t.Fatalf("addle: %+v %v", addle, err)
	}
	// Level 3 Flurry makes two strikes; level 10 three. A non-Open Hand Monk has none.
	if TechniqueReason(sheet, 2) != "" || TechniqueReason(sheet, 3) == "" {
		t.Errorf("strike limit: %q", TechniqueReason(sheet, 3))
	}
	_, other := mustMonk(t, 3, 14, MonkFixture{})
	if TechniqueReason(other, 1) == "" {
		t.Error("a Monk without the subclass has Open Hand Technique")
	}
	if FlurryStrikes(9) != 2 || FlurryStrikes(10) != 3 {
		t.Error("Flurry of Blows makes three strikes from level 10")
	}
}

// Heightened Focus gives a paid Patient Defense two Martial Arts dice of
// Temporary Hit Points from level 10 (#807).
func TestPatientDefenseRollsTwoMartialArtsDice(t *testing.T) {
	for _, tc := range []struct {
		level, sides int
		gives        bool
	}{{9, 8, false}, {10, 8, true}, {11, 10, true}, {17, 12, true}} {
		sheet := monkSheet(t, monkCase{tc.level, experienceByLevel[tc.level-1], "none", false})
		if got := PatientDefenseGivesTempHP(sheet); got != tc.gives {
			t.Errorf("level %d gives Temporary Hit Points: %v", tc.level, got)
		}
		dice := zeroFaces{3, tc.sides}
		if sides, rolls, total := RollPatientDefenseDice(sheet, &dice); sides != tc.sides || !slices.Equal(rolls, []int{3, tc.sides}) || total != 3+tc.sides || len(dice) != 0 {
			t.Errorf("level %d rolled d%d %v = %d", tc.level, sides, rolls, total)
		}
	}
}

// Self-Restoration ends one of three conditions, and from level 10 going without
// food and drink gives no Exhaustion (#809).
func TestSelfRestoration(t *testing.T) {
	monk := monkSheet(t, monkCase{10, experienceByLevel[9], "none", false})
	young := monkSheet(t, monkCase{9, experienceByLevel[8], "none", false})
	before := Conditions{}
	for _, i := range []ConditionInstance{
		{ID: "a", Condition: ConditionPoisoned, Source: "srd-5.2.1:content/test/a"},
		{ID: "b", Condition: ConditionPoisoned, Source: "srd-5.2.1:content/test/b"},
		{ID: "c", Condition: ConditionBlinded, Source: "srd-5.2.1:content/test/c"},
	} {
		var err error
		if before, err = before.WithInstance(i); err != nil {
			t.Fatal(err)
		}
	}
	r, err := ResolveSelfRestoration(monk, before, ConditionPoisoned)
	if err != nil || r.After.Has(ConditionPoisoned) || !r.After.Has(ConditionBlinded) || len(r.Ended) != 2 {
		t.Fatalf("removed: %+v %v", r, err)
	}
	for name, try := range map[string]func() (*ConditionEndReceipt, error){
		"a condition it can't end":   func() (*ConditionEndReceipt, error) { return ResolveSelfRestoration(monk, before, ConditionBlinded) },
		"one the Monk doesn't have":  func() (*ConditionEndReceipt, error) { return ResolveSelfRestoration(monk, before, ConditionCharmed) },
		"a Monk without the feature": func() (*ConditionEndReceipt, error) { return ResolveSelfRestoration(young, before, ConditionPoisoned) },
	} {
		if r, err := try(); err == nil {
			t.Errorf("%s: %+v", name, r)
		}
	}
	if ForgoingFoodAndDrinkCausesExhaustion(monk) || !ForgoingFoodAndDrinkCausesExhaustion(young) {
		t.Error("the food and drink exemption belongs to level 10")
	}
}
