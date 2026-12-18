package srd521

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// blessDice returns queued values and fails when a die has the wrong size or
// an unqueued die is rolled.
type blessDice struct {
	t             *testing.T
	values, sides []int
}

func (d *blessDice) Intn(n int) int {
	d.t.Helper()
	if len(d.values) == 0 || d.sides[0] != n {
		d.t.Fatalf("unexpected d%d; queued %v of %v", n, d.values, d.sides)
	}
	v := d.values[0]
	d.values, d.sides = d.values[1:], d.sides[1:]
	return v
}

func blessBuild(t *testing.T) (*Build, func() *CharacterSheet) {
	t.Helper()
	creation, err := SupportedBuildForConcept("Human Cleric", "Acolyte")
	if err != nil {
		t.Fatal(err)
	}
	stats, err := creation.Stats()
	if err != nil {
		t.Fatal(err)
	}
	var envelope struct {
		Build Build `json:"srd521"`
	}
	if err := json.Unmarshal(stats, &envelope); err != nil {
		t.Fatal(err)
	}
	b := &envelope.Build
	b.Casting.IsolatedBless = true
	return b, func() *CharacterSheet {
		t.Helper()
		raw, err := json.Marshal(map[string]any{"srd521": b})
		if err != nil {
			t.Fatal(err)
		}
		sheet, err := Project(raw, 1, 10, 10, 0)
		if err != nil {
			t.Fatal(err)
		}
		return sheet
	}
}

func TestBlessNeedsExplicitEntitlement(t *testing.T) {
	b, project := blessBuild(t)
	spell := func() Spell {
		for _, s := range project().Spellcasting.Spells {
			if s.ID == BlessSpell {
				return s
			}
		}
		t.Fatal("recorded Bless missing")
		return Spell{}
	}
	if s := spell(); !s.Playable || !s.ComponentsAvailable || !reflect.DeepEqual(s.SlotLevels, []int{1}) {
		t.Fatalf("entitled spell: %+v", s)
	}
	b.Casting.IsolatedBless = false
	if s := spell(); s.Playable || BlessEligible(b) {
		t.Fatalf("recorded preparation granted Bless: %+v", s)
	}
	if _, err := CastBless(b, project(), BlessCast{ActionID: "cast", RecipientIDs: []string{"a"}, Recipients: []string{"A"}, HolySymbol: true, Now: 100}); err == nil {
		t.Fatal("unentitled cast accepted")
	}
}

func TestCastBless(t *testing.T) {
	base := BlessCast{ActionID: "cast-1", RecipientIDs: []string{"self", "bram", "guard"}, Recipients: []string{"Mira", "Bram", "Guard"}, HolySymbol: true, Now: 100}
	for name, change := range map[string]func(*Build, *BlessCast){
		"no recipient": func(_ *Build, c *BlessCast) { c.RecipientIDs, c.Recipients = nil, nil },
		"four": func(_ *Build, c *BlessCast) {
			c.RecipientIDs, c.Recipients = []string{"a", "b", "c", "d"}, []string{"a", "b", "c", "d"}
		},
		"duplicate":      func(_ *Build, c *BlessCast) { c.RecipientIDs = []string{"a", "b", "a"} },
		"empty":          func(_ *Build, c *BlessCast) { c.RecipientIDs = []string{"a", "", "b"} },
		"unnamed":        func(_ *Build, c *BlessCast) { c.Recipients = c.Recipients[:1] },
		"no symbol":      func(_ *Build, c *BlessCast) { c.HolySymbol = false },
		"focus only":     func(b *Build, c *BlessCast) { b.Casting.Focus, c.HolySymbol = true, false },
		"no verbal":      func(b *Build, _ *BlessCast) { b.Casting.Verbal = false },
		"no somatic":     func(b *Build, _ *BlessCast) { b.Casting.Somatic = false },
		"no slot":        func(b *Build, _ *BlessCast) { b.Casting.Slots = 0 },
		"no action id":   func(_ *Build, c *BlessCast) { c.ActionID = "" },
		"not prepared":   func(b *Build, _ *BlessCast) { b.Casting.Choices.PreparedSpells = []string{"Cure Wounds"} },
		"negative clock": func(_ *Build, c *BlessCast) { c.Now = -1 },
	} {
		b, project := blessBuild(t)
		sheet := project()
		cast := base
		change(b, &cast)
		slots := b.Casting.Slots
		if _, err := CastBless(b, sheet, cast); err == nil || b.Casting.Slots != slots || b.Casting.Concentration != nil {
			t.Fatalf("%s: err=%v build=%+v", name, err, b.Casting)
		}
	}

	b, project := blessBuild(t)
	if _, err := Lifecycle(b, project(), SpellCast, "shield-of-faith", "faith", 90, &spellDice{}); err != nil {
		t.Fatal(err)
	}
	r, err := CastBless(b, project(), base)
	if err != nil {
		t.Fatal(err)
	}
	want := &Concentration{ID: "cast-1", Spell: BlessSpell, CastSlotLevel: 1, RecipientIDs: []string{"self", "bram", "guard"}, StartedAt: 100, ExpiresAt: 160}
	if !reflect.DeepEqual(r.After, want) || r.Before == nil || r.Before.ID != "faith" || r.SlotsBefore != 1 || r.SlotsAfter != 0 || b.Casting.Slots != 0 || !strings.Contains(r.Reason, "Mira, Bram, Guard") {
		t.Fatalf("receipt: %+v", r)
	}
	// The saved cast reloads exactly; the caster's own AC is unchanged.
	sheet := project()
	if !reflect.DeepEqual(sheet.Concentration, want) || sheet.Defenses["armor-class"].Value != 11 {
		t.Fatalf("reload: %+v %+v", sheet.Concentration, sheet.Defenses["armor-class"])
	}
	// Waiting past the expiry removes it.
	waited, err := Lifecycle(b, sheet, WaitMinute, "", "wait", 100, &spellDice{})
	if err != nil || waited.After != nil || !strings.Contains(waited.Reason, "Bless expired.") {
		t.Fatalf("expiry: %+v %v", waited, err)
	}
}

func TestSavedBlessShape(t *testing.T) {
	for name, c := range map[string]Concentration{
		"duration":   {ID: "c", Spell: BlessSpell, CastSlotLevel: 1, RecipientIDs: []string{"a"}, StartedAt: 0, ExpiresAt: 600},
		"recipients": {ID: "c", Spell: BlessSpell, StartedAt: 0, ExpiresAt: 60},
		"faith link": {ID: "c", Spell: BlessSpell, RecipientID: "a", RecipientIDs: []string{"a"}, StartedAt: 0, ExpiresAt: 60},
		"faith list": {ID: "c", Spell: "shield-of-faith", RecipientIDs: []string{"a"}, StartedAt: 0, ExpiresAt: 600},
	} {
		b, _ := blessBuild(t)
		b.Casting.Concentration = &c
		if validConcentration(&c, b.Casting) {
			t.Fatalf("%s accepted", name)
		}
	}
}

func TestBlessChangesOnlyAttacksAndSaves(t *testing.T) {
	_, project := blessBuild(t)
	sheet := project()
	known := Difficulty{Value: 12, PlayerKnown: true, OutcomeKnown: true}

	dice := &blessDice{t: t, values: []int{7, 2}, sides: []int{20, 4}}
	save, err := ResolveCheck(sheet, Check{Kind: SavingThrow, Ability: "constitution", Bless: "cast-1"}, known, dice)
	if err != nil {
		t.Fatal(err)
	}
	r := save.PlayerReceipt()
	if r.Bless == nil || *r.Bless != (BlessRoll{CastID: "cast-1", Die: 3}) || r.Total != 8+r.Modifier.Value+3 || !save.Success() {
		t.Fatalf("save: %+v", r)
	}
	r.Bless.Die = 4
	if save.PlayerReceipt().Bless.Die != 3 {
		t.Fatal("receipt shares the saved d4")
	}

	dice = &blessDice{t: t, values: []int{7}, sides: []int{20}}
	check, err := ResolveCheck(sheet, Check{Kind: AbilityCheck, Ability: "wisdom", Bless: "cast-1"}, known, dice)
	if err != nil || check.PlayerReceipt().Bless != nil {
		t.Fatalf("ability check used Bless: %+v %v", check, err)
	}

	// An attack adds the d4 before it compares with AC; damage never does.
	dice = &blessDice{t: t, values: []int{9, 3}, sides: []int{20, 4}}
	attack, err := ResolveFixtureUnarmedAgainst(16, IncomingAttack{AttackerBless: "cast-1"}, dice)
	if err != nil || attack.Outcome != "hit" || attack.Total != 16 || attack.Bless.Die != 4 || attack.Damage != 1 || !strings.Contains(attack.RollNote(), "Bless added 4 (1d4).") {
		t.Fatalf("attack: %+v %v", attack, err)
	}
	// A natural 1 still misses with the d4.
	dice = &blessDice{t: t, values: []int{0, 3}, sides: []int{20, 4}}
	attack, err = ResolveFixtureUnarmedAgainst(1, IncomingAttack{AttackerBless: "cast-1"}, dice)
	if err != nil || attack.Outcome != "miss" {
		t.Fatalf("natural 1: %+v %v", attack, err)
	}
}

func TestBlessedDeathSave(t *testing.T) {
	for _, tc := range []struct {
		d20, d4 int
		outcome string
	}{
		{6, 2, "success"},      // 7 + 3 = 10
		{5, 2, "failure"},      // 6 + 3 = 9
		{0, 3, "two-failures"}, // a natural 1 keeps its effect
		{19, 0, "regain-1-hp"},
	} {
		dice := &blessDice{t: t, values: []int{tc.d20, tc.d4}, sides: []int{20, 4}}
		r, err := ResolveBlessedDeathSave(DeathSaves{}, 10, "cast-1", dice)
		if err != nil || r.Outcome != tc.outcome || r.Bless == nil || r.Total != tc.d20+1+tc.d4+1 {
			t.Fatalf("%+v: %+v %v", tc, r, err)
		}
	}
	dice := &blessDice{t: t, values: []int{6}, sides: []int{20}}
	if r, err := ResolveDeathSave(DeathSaves{}, 10, dice); err != nil || r.Bless != nil || r.Outcome != "failure" {
		t.Fatalf("unblessed: %+v %v", r, err)
	}
}
