package srd521

import "testing"

func heroicCheck() CheckReceipt {
	return CheckReceipt{RulesVersion: "srd-5.2.1", Kind: AbilityCheck, Ability: "strength", Mode: "ordinary", Dice: []CheckDie{{Sides: 20, Value: 17, Kept: true}}, Modifier: Value{Value: 3}, Total: 20, Outcome: "unknown"}
}

func TestHeroicInspirationRerollKeepsTheWorseFaceAndBless(t *testing.T) {
	check := heroicCheck()
	check.Total += 2
	w, ok := OpenHeroicWindow(true, "a", 5, HeroicAbilityCheck, check)
	if !ok {
		t.Fatal("window did not open")
	}
	r, err := ResolveHeroicInspiration(*w, true, false, HeroicUse, &zeroFaces{4})
	if err != nil || r.HeldAfter || r.ReplacementDie != 4 || r.OriginalDie != 17 || r.Final.Total != 9 || r.Original.Total != 22 || r.Final.Dice[0].Value != 4 || r.Original.Dice[0].Value != 17 {
		t.Fatalf("use: %+v %v", r, err)
	}
	if r.Final.DC != nil || r.Final.Outcome != "unknown" {
		t.Errorf("the reroll disclosed an outcome: %+v", r.Final)
	}
	// Declining rolls nothing, spends nothing and keeps the original.
	d, err := ResolveHeroicInspiration(*w, true, false, HeroicDecline, nil)
	if err != nil || !d.HeldAfter || d.Final.Total != 22 || d.ReplacementDie != 0 {
		t.Fatalf("decline: %+v %v", d, err)
	}
}

func TestHeroicInspirationWindowNeedsAHeldFlagAndOneReplaceableDie(t *testing.T) {
	check := heroicCheck()
	if _, ok := OpenHeroicWindow(false, "a", 5, HeroicAbilityCheck, check); ok {
		t.Error("opened without Heroic Inspiration")
	}
	for name, mutate := range map[string]func(*CheckReceipt){
		"advantage":         func(r *CheckReceipt) { r.Mode = "advantage"; r.Dice = append(r.Dice, CheckDie{Sides: 20, Value: 3}) },
		"automatic failure": func(r *CheckReceipt) { r.AutomaticFailure = "the character is Paralyzed" },
		"replaced total":    func(r *CheckReceipt) { r.IndomitableMight = &ReplacedTotal{RolledTotal: 3, Score: 20} },
		"a d12":             func(r *CheckReceipt) { r.Dice[0].Sides = 12 },
	} {
		c := heroicCheck()
		mutate(&c)
		if _, ok := OpenHeroicWindow(true, "a", 5, HeroicSavingThrow, c); ok {
			t.Errorf("%s opened a window", name)
		}
	}
	for _, role := range []string{"weapon-attack-d20", "weapon-damage-d8", "healing-dice", "fighter-advancement-d10", ""} {
		if _, ok := OpenHeroicWindow(true, "a", 5, role, check); ok {
			t.Errorf("unregistered role %q opened a window", role)
		}
	}
	w, _ := OpenHeroicWindow(true, "a", 5, HeroicAbilityCheck, check)
	if _, err := ResolveHeroicInspiration(*w, false, false, HeroicUse, &zeroFaces{4}); err == nil {
		t.Error("used without holding it")
	}
	if _, err := ResolveHeroicInspiration(*w, true, false, "reroll-twice", &zeroFaces{4}); err == nil {
		t.Error("an unknown choice resolved")
	}
	if _, err := ResolveHeroicInspiration(*w, true, false, HeroicUse, &zeroFaces{4, 5}); err != nil {
		t.Error(err)
	}
}

func TestHeroicInspirationGainNeverStockpiles(t *testing.T) {
	yes, no := true, false
	for name, tc := range map[string]struct {
		held      bool
		recipient *bool
		want      HeroicGain
	}{
		"gained":                       {false, nil, HeroicGain{Held: true}},
		"gained, a transfer is moot":   {false, &no, HeroicGain{Held: true}},
		"lost when already held":       {true, nil, HeroicGain{Held: true, Lost: true}},
		"given to a character lacking": {true, &no, HeroicGain{Held: true, Transferred: true}},
		"lost to a character holding":  {true, &yes, HeroicGain{Held: true, Lost: true}},
	} {
		if got := GainHeroicInspiration(tc.held, tc.recipient); got != tc.want {
			t.Errorf("%s: %+v, want %+v", name, got, tc.want)
		}
	}
}

func TestHeroicInspirationStateDecodesStrictly(t *testing.T) {
	for stats, want := range map[string]bool{``: false, `{}`: false, `{"srd521_heroic_inspiration":null}`: false, `{"srd521_heroic_inspiration":false}`: false, `{"srd521_heroic_inspiration":true}`: true} {
		if got, err := DecodeHeroicInspiration([]byte(stats)); err != nil || got != want {
			t.Errorf("%q: %v %v", stats, got, err)
		}
	}
	for _, stats := range []string{`{"srd521_heroic_inspiration":2}`, `{"srd521_heroic_inspiration":"yes"}`, `{`} {
		if _, err := DecodeHeroicInspiration([]byte(stats)); err == nil {
			t.Errorf("%q decoded", stats)
		}
	}
	if w, err := DecodeHeroicWindow([]byte(`{"srd521_heroic_window":{"check_id":"a","role":"weapon-attack-d20","turn":3,"receipt":{"dice":[{"sides":20,"value":4,"kept":true}]}}}`)); err == nil || w != nil {
		t.Errorf("an unregistered role decoded: %v %v", w, err)
	}
}
