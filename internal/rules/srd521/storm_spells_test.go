package srd521

import (
	"slices"
	"testing"
)

func TestStormOfVengeance(t *testing.T) {
	spell := circle(t, StormOfVengeanceSpell)
	area, ok := spell.Area()
	if !ok || spell.Level != 9 || spell.Casting != CastingAction || spell.Concentration != 60 || spell.RangeFeet != 5280 || !spell.Somatic || spell.MaterialText != "" {
		t.Fatalf("%+v", spell)
	}
	if area.Shape != "circle" || area.SizeFeet != 300 || area.Ability != "constitution" || area.HalfOnSave || !slices.Equal(area.Damage, []DamageDice{{"thunder", 2, 6}}) || area.FromCaster {
		t.Fatalf("%+v", area)
	}
	want := map[int]StormTurn{
		2:  {Tells: "acidic rain falls", Damage: DamageDice{"acid", 4, 6}},
		3:  {Tells: "six bolts of lightning strike from the cloud", Damage: DamageDice{"lightning", 10, 6}, Bolts: true},
		4:  {Tells: "hailstones rain down", Damage: DamageDice{"bludgeoning", 2, 6}},
		5:  {Tells: "gusts and freezing rain sweep the area", Damage: DamageDice{"cold", 1, 6}},
		10: {Tells: "gusts and freezing rain sweep the area", Damage: DamageDice{"cold", 1, 6}},
	}
	for turn := range 12 {
		got, ok := StormTurnOf(turn)
		if known, later := want[turn]; ok != (turn >= 2 && turn <= 10) || later && got != known {
			t.Errorf("turn %d: %+v, %t", turn, got, ok)
		}
		rule, zone := ZoneRuleAt(StormOfVengeanceSpell, turn)
		if windy := turn >= 5; !zone || rule.Difficult != windy || (rule.Obscurement == ObscurementHeavy) != windy || len(rule.Triggers) != 0 {
			t.Errorf("turn %d: %+v", turn, rule)
		}
	}
	deaf := Thunderstruck("cast", 60)
	if after, err := (Conditions{}).WithInstance(deaf); err != nil || !after.Has(ConditionDeafened) || deaf.Until != 60 {
		t.Errorf("%+v: %v", deaf, err)
	}
}

func TestTsunami(t *testing.T) {
	spell := circle(t, TsunamiSpell)
	area, ok := spell.Area()
	if !ok || spell.Level != 8 || spell.Casting != CastingMinute || spell.Concentration != 36 || spell.RangeFeet != 5280 || !spell.Somatic || spell.MaterialText != "" {
		t.Fatalf("%+v", spell)
	}
	if area.Shape != "wall" || area.SizeFeet != 300 || !area.UpTo || area.Ability != "strength" || !area.HalfOnSave || !slices.Equal(area.Damage, []DamageDice{{"bludgeoning", 6, 10}}) {
		t.Fatalf("%+v", area)
	}
	// Turn 2 deals 5d10, and each turn that ends takes 50 feet and a die.
	for turn, want := range map[int][2]int{1: {5, 300}, 2: {5, 250}, 3: {4, 200}, 4: {3, 150}, 6: {1, 50}, 7: {0, 0}, 9: {0, 0}} {
		if dice, high := WaveDamage(turn).Count, WaveHeight(300, turn); dice != want[0] || high != want[1] {
			t.Errorf("turn %d: %d dice and %d feet high, want %v", turn, dice, high, want)
		}
	}
	if high := WaveHeight(80, 3); high != 0 {
		t.Errorf("a wave 80 feet high is still %d feet high", high)
	}
}

func TestTheNextTurnOfASpell(t *testing.T) {
	storm, wave := circle(t, StormOfVengeanceSpell), circle(t, TsunamiSpell)
	c := &Concentration{Spell: StormOfVengeanceSpell, StartedAt: 100, ExpiresAt: 160}
	for now, turn := range map[int]int{100: 1, 105: 1, 106: 2, 154: 10} {
		if got := SpellTurn(c, now); got != turn {
			t.Errorf("after %d seconds it is turn %d, want %d", now-100, got, turn)
		}
	}
	if after, err := passTurn(storm, c, 148); err != nil || after != 154 {
		t.Errorf("the last turn: %d, %v", after, err)
	}
	for name, err := range map[string]error{
		"no turn is left":                    second(passTurn(storm, c, 154)),
		"it hasn't started":                  second(passTurn(storm, c, 99)),
		"it is another spell":                second(passTurn(wave, c, 106)),
		"the caster concentrates on nothing": second(passTurn(storm, nil, 106)),
		"the spell has no turns":             second(passTurn(circle(t, EarthquakeSpell), &Concentration{Spell: EarthquakeSpell, StartedAt: 100, ExpiresAt: 160}, 106)),
	} {
		if err == nil {
			t.Errorf("a turn comes although %s", name)
		}
	}
	if SpellTurn(nil, 100) != 0 || !HasTurns(TsunamiSpell) || HasTurns(EarthquakeSpell) || !FollowUp(NextTurn) {
		t.Error("only the storm and the wave have turns of their own")
	}
}

func second[T any](_ T, err error) error { return err }

func TestLightningFromAStorm(t *testing.T) {
	spell := circle(t, CallLightningSpell)
	for extra, dice := range map[int]int{0: 4, StormBonusDice: 5} {
		got, err := RollAreaDamageWith(spell, 10, 4, extra, &waveDice{faces: []int{1, 1, 1, 1, 1}})
		if err != nil || len(got) != 1 || len(got[0].Dice) != dice || got[0].Total != dice {
			t.Errorf("%d more: %+v, %v", extra, got, err)
		}
	}
}

func TestWeaponDamage(t *testing.T) {
	for kind, want := range map[string]bool{"piercing": true, "Bludgeoning": true, "slashing": true, "force": false, "": false} {
		if WeaponDamage(kind) != want {
			t.Errorf("%q", kind)
		}
	}
}
