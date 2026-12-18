package srd521

import "testing"

func TestMagicAuraCadence(t *testing.T) {
	var saved *MagicAura
	for day := 0; day < 30; day++ {
		var err error
		saved, err = RenewMagicAura(saved, "cast", "mask", day*MagicAuraSeconds+100)
		if err != nil || saved.Days != day+1 || saved.Permanent != (day == 29) {
			t.Fatalf("day %d %+v %v", day, saved, err)
		}
	}
	if !saved.Live(100*MagicAuraSeconds) || saved.ExpiresAt != 0 {
		t.Fatalf("permanent %+v", saved)
	}
	a, _ := RenewMagicAura(nil, "first", "false-aura", 0)
	same, _ := RenewMagicAura(a, "same day", "false-aura", 4)
	if same.Days != 1 || same.ExpiresAt != 4+MagicAuraSeconds || same.Live(same.ExpiresAt) {
		t.Fatalf("same day %+v", same)
	}
	gap, _ := RenewMagicAura(same, "after gap", "false-aura", 2*MagicAuraSeconds)
	if gap.Days != 1 {
		t.Fatalf("gap %+v", gap)
	}
	if _, err := RenewMagicAura(gap, "past", "false-aura", 1); err == nil {
		t.Fatal("clock rewind accepted")
	}
	if _, err := RenewMagicAura(gap, "switch", "mask", 3*MagicAuraSeconds); err == nil {
		t.Fatal("target kind change accepted")
	}
}

func TestFalseAuraChangesOnlyApparentFacts(t *testing.T) {
	magic := DetectMagicFacts{Bearer: "object", Origin: "spell", School: "evocation", Barrier: "lead-thin-sheet"}
	mundane := DetectMagicFacts{Bearer: "object", Origin: "none"}
	for _, tt := range []struct {
		choice         string
		facts          DetectMagicFacts
		origin, school string
	}{
		{FalseAuraNonmagical, magic, "none", ""},
		{FalseAuraMagical, mundane, "other", ""},
		{"appear-transmutation", magic, "spell", "transmutation"},
		{"appear-conjuration", mundane, "none", ""},
		{"appear-force", magic, "spell", "evocation"},
		{FalseAuraNonmagical, DetectMagicFacts{Bearer: "creature", Origin: "spell", School: "illusion"}, "spell", "illusion"},
	} {
		a, err := RenewMagicAura(nil, "cast", "false-aura", 100)
		if err != nil {
			t.Fatal(err)
		}
		a.Order, a.FalseAura = 1, tt.choice
		got := ApplyFalseAura(tt.facts, *a, 100)
		if got.Origin != tt.origin || got.School != tt.school || got.Barrier != tt.facts.Barrier || got.Bearer != tt.facts.Bearer {
			t.Errorf("%s: %+v", tt.choice, got)
		}
		if got := ApplyFalseAura(tt.facts, *a, a.ExpiresAt); got.Origin != tt.facts.Origin || got.School != tt.facts.School {
			t.Errorf("%s persisted at expiry: %+v", tt.choice, got)
		}
	}
}
