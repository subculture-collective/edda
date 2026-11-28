package srd521

import (
	"strings"
	"testing"
)

func pendingFixture() PendingCast {
	return PendingCast{ID: "attempt", Spell: "cure-wounds", SlotLevel: 1, TargetID: "self", ReactorID: "reactor", Reactor: "Veiled adept", StartedAt: 100}
}

func TestBeginPendingCastSpendsNothing(t *testing.T) {
	_, sheet := casterBuild(t)
	r, err := BeginPendingCast(sheet, pendingFixture())
	if err != nil || r.Status != CounterspellPending || r.SlotsBefore != 2 || r.SlotsAfter != 2 || r.Spell != nil || r.Check != nil || sheet.Resources[0].Current != 2 || sheet.HP.Value != 2 {
		t.Fatalf("begin: %+v %v", r, err)
	}
	for name, change := range map[string]func(*CharacterSheet, *PendingCast){
		"unconscious":  func(s *CharacterSheet, _ *PendingCast) { s.HP.Value = 0 },
		"no slot":      func(s *CharacterSheet, _ *PendingCast) { s.Resources[0].Current = 0 },
		"unprepared":   func(s *CharacterSheet, _ *PendingCast) { s.Spellcasting.Spells[0].Prepared = false },
		"components":   func(s *CharacterSheet, _ *PendingCast) { s.Spellcasting.Spells[0].ComponentsAvailable = false },
		"second cast":  func(s *CharacterSheet, p *PendingCast) { s.PendingCast = p },
		"higher slot":  func(_ *CharacterSheet, p *PendingCast) { p.SlotLevel = 2 },
		"other spell":  func(_ *CharacterSheet, p *PendingCast) { p.Spell = "bless" },
		"unnamed":      func(_ *CharacterSheet, p *PendingCast) { p.Reactor = "" },
		"no attempt":   func(_ *CharacterSheet, p *PendingCast) { p.ID = "" },
		"no recipient": func(_ *CharacterSheet, p *PendingCast) { p.TargetID = "" },
	} {
		_, sheet := casterBuild(t)
		p := pendingFixture()
		change(sheet, &p)
		if _, err := BeginPendingCast(sheet, p); err == nil {
			t.Fatalf("%s accepted", name)
		}
	}
}

func TestResolvePendingCast(t *testing.T) {
	// The Cleric's Constitution save is d20 + 2 and Cure Wounds heals 2d8 + 3.
	for _, tc := range []struct {
		name          string
		reaction      *CounterspellReaction
		values, sides []int
		status        string
		hp, slots     int
		total         int
	}{
		{"decline", nil, []int{0, 0}, []int{8, 8}, CounterspellResolved, 7, 1, 0},
		{"failed save", &CounterspellReaction{SaveDC: 14}, []int{10}, []int{20}, CounterspellCountered, 2, 2, 13},
		{"met save", &CounterspellReaction{SaveDC: 14}, []int{11, 1, 2}, []int{20, 8, 8}, CounterspellResolved, 10, 1, 14},
		{"blessed save", &CounterspellReaction{SaveDC: 14, Bless: "bless-cast"}, []int{9, 1, 0, 0}, []int{20, 4, 8, 8}, CounterspellResolved, 7, 1, 14},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, sheet := casterBuild(t)
			p := pendingFixture()
			sheet.PendingCast = &p
			dice := &blessDice{t: t, values: tc.values, sides: tc.sides}
			r, err := ResolvePendingCast(sheet, tc.reaction, dice)
			if err != nil {
				t.Fatal(err)
			}
			hp := sheet.HP.Value
			if r.Spell != nil {
				hp = r.Spell.HPAfter
			}
			if r.Status != tc.status || hp != tc.hp || r.SlotsAfter != tc.slots || r.SlotsBefore != 2 || (r.Spell == nil) != (tc.status != CounterspellResolved) || len(dice.values) != 0 || r.Reacted != (tc.reaction != nil) {
				t.Fatalf("receipt: %+v hp=%d queued=%v", r, hp, dice.values)
			}
			if tc.reaction != nil && (r.Check == nil || r.Check.Total != tc.total || r.Check.DC != nil || r.Check.Kind != SavingThrow || r.Check.Ability != "constitution") {
				t.Fatalf("check: %+v", r.Check)
			}
		})
	}
}

func TestResolvePendingCastRefusals(t *testing.T) {
	_, sheet := casterBuild(t)
	if _, err := ResolvePendingCast(sheet, nil, &spellDice{}); err == nil {
		t.Fatal("resolved without an attempt")
	}
	p := pendingFixture()
	sheet.PendingCast = &p
	if _, err := ResolvePendingCast(sheet, &CounterspellReaction{}, &spellDice{}); err == nil {
		t.Fatal("reaction without a DC accepted")
	}
	sheet.HP.Value = 0
	if _, err := ResolvePendingCast(sheet, &CounterspellReaction{SaveDC: 14}, &spellDice{}); err == nil {
		t.Fatal("reaction against a caster who cannot finish accepted")
	}
	dice := &spellDice{}
	r, err := ResolvePendingCast(sheet, nil, dice)
	if err != nil || r.Status != CounterspellAbandoned || r.SlotsAfter != 2 || dice.calls != 0 || !strings.Contains(r.Reason, "not spent") {
		t.Fatalf("abandoned: %+v %v", r, err)
	}
}
