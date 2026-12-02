package srd521

import "testing"

func TestEvilWardTypes(t *testing.T) {
	for _, c := range []struct {
		spell, attacker string
		want            bool
	}{
		{ProtectionFromEvilAndGoodSpell, "fiend", true},
		{ProtectionFromEvilAndGoodSpell, "aberration", true},
		{ProtectionFromEvilAndGoodSpell, "undead", true},
		{ProtectionFromEvilAndGoodSpell, "humanoid", false},
		{ProtectionFromEvilAndGoodSpell, "beast", false},
		{ProtectionFromEvilAndGoodSpell, "", false},
		// Dispel Evil and Good doesn't list Aberrations.
		{DispelEvilAndGoodSpell, "aberration", false},
		{DispelEvilAndGoodSpell, "fiend", true},
		{DispelEvilAndGoodSpell, "fey", true},
		{DispelEvilAndGoodSpell, "humanoid", false},
		{"bless", "fiend", false},
	} {
		if got := EvilWardApplies(c.spell, c.attacker); got != c.want {
			t.Errorf("%s vs %q: %v", c.spell, c.attacker, got)
		}
	}
	if !ProtectionBlocksCondition("fiend", ConditionCharmed) || !ProtectionBlocksCondition("undead", ConditionFrightened) || ProtectionBlocksCondition("fiend", ConditionPoisoned) || ProtectionBlocksCondition("humanoid", ConditionCharmed) {
		t.Fatal("conditions")
	}
}

func TestThaumaturgyAndCommuneRules(t *testing.T) {
	var effects []PrestidigitationEffect
	for i, kind := range []string{ThaumaturgyEyes, ThaumaturgyVoice, ThaumaturgyTremors} {
		if room := ThaumaturgyRoom(effects, kind, 100); room != "" {
			t.Fatalf("%s: %s", kind, room)
		}
		effects = AddPrestidigitation(effects, PrestidigitationEffect{CastID: string(rune('a' + i)), Kind: kind, StartedAt: 100, ExpiresAt: 160}, 100)
	}
	if ThaumaturgyRoom(effects, ThaumaturgyFire, 100) == "" || ThaumaturgyRoom(effects, ThaumaturgyHand, 100) != "" || ThaumaturgyRoom(effects, ThaumaturgyFire, 160) != "" || ThaumaturgyRoom(effects, "lightning", 100) == "" {
		t.Fatal("cap")
	}
	// Prestidigitation has its own cap of three.
	if PrestidigitationRoom(effects, PrestiChill, 100) != "" {
		t.Fatal("Thaumaturgy effects counted against Prestidigitation")
	}
	if !BoomingVoiceLive(effects, 100) || BoomingVoiceLive(effects, 160) {
		t.Fatal("voice")
	}
	if !BoomingVoiceApplies(true, Check{Kind: AbilityCheck, Ability: "charisma", Skill: "intimidation"}) || BoomingVoiceApplies(true, Check{Kind: AbilityCheck, Ability: "charisma", Skill: "persuasion"}) || BoomingVoiceApplies(true, Check{Kind: SavingThrow, Ability: "charisma", Skill: "intimidation"}) || BoomingVoiceApplies(false, Check{Kind: AbilityCheck, Ability: "charisma", Skill: "intimidation"}) {
		t.Fatal("voice scope")
	}
	if !CommuneAnswers([]string{"Yes"}) || CommuneAnswers(nil) || CommuneAnswers([]string{"a", "b", "c", "d"}) || CommuneAnswers([]string{""}) {
		t.Fatal("answers")
	}
}

func TestPrayerOfHealingRoll(t *testing.T) {
	d := fixedDice(3)
	if rolls, total, err := PrayerOfHealingRoll(3, 4, d); err != nil || len(rolls) != 3 || total != 16 {
		t.Fatalf("%v %d %v", rolls, total, err)
	}
	if _, _, err := PrayerOfHealingRoll(1, 0, d); err == nil {
		t.Fatal("level 1 slot")
	}
}
