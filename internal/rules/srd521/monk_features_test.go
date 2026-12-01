package srd521

import "testing"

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
	if FlurryReason(one, 0) == "" || StunReason(four, 0) == "" || SuperiorDefenseReason(four) == "" || SurvivorReason(four, true) == "" {
		t.Fatal("a feature before its level was offered")
	}
	// Superior Defense needs 3 Focus Points at level 18.
	_, spent := mustMonk(t, 18, 14, MonkFixture{FocusSpent: 16})
	_, ready := mustMonk(t, 18, 14, MonkFixture{FocusSpent: 15})
	if SuperiorDefenseReason(spent) == "" || SuperiorDefenseReason(ready) != "" {
		t.Fatalf("Superior Defense: %q %q", SuperiorDefenseReason(spent), SuperiorDefenseReason(ready))
	}
	// A hidden DC refuses Disciplined Survivor.
	_, fourteen := mustMonk(t, 14, 14, MonkFixture{})
	if SurvivorReason(fourteen, false) == "" || SurvivorReason(fourteen, true) != "" {
		t.Fatalf("Survivor: %q", SurvivorReason(fourteen, false))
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
