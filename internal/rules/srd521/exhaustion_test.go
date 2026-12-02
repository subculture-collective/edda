package srd521

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
)

func exhaustionLevels(n int) Exhaustion {
	var e Exhaustion
	for i := range n {
		e.Levels = append(e.Levels, ExhaustionLevel{ID: string(rune('a' + i)), Source: prefix + "test/source"})
	}
	return e
}

// #2063: one trusted gain is one level with its provenance; level 6 is death.
func TestExhaustionLedger(t *testing.T) {
	var e Exhaustion
	e, r, err := GainExhaustion(e, ExhaustionLevel{ID: "g1", Source: prefix + "test/heat"}, false)
	if err != nil || r.Before != 0 || r.After != 1 || r.Died {
		t.Fatalf("%+v %v", r, err)
	}
	e, _, _ = GainExhaustion(e, ExhaustionLevel{ID: "g2", Source: prefix + "test/cold"}, false)
	if e.Level() != 2 || e.Levels[0].Source == e.Levels[1].Source {
		t.Fatalf("two sources give two rows: %+v", e)
	}
	e, _, _ = GainExhaustion(e, ExhaustionLevel{ID: "g3", Source: prefix + "test/cold"}, false)
	if e.Level() != 3 {
		t.Fatal(e)
	}
	// A replayed gain changes nothing.
	if again, r, err := GainExhaustion(e, ExhaustionLevel{ID: "g3", Source: prefix + "test/cold"}, false); err != nil || !r.Replay || again.Level() != 3 {
		t.Fatalf("%+v %v", r, err)
	}
	// Immune, untrusted or unnamed gains are refused without change.
	for _, tc := range []struct {
		gain   ExhaustionLevel
		immune bool
	}{
		{ExhaustionLevel{ID: "x", Source: prefix + "test/heat"}, true},
		{ExhaustionLevel{ID: "x", Source: "client:declared"}, false},
		{ExhaustionLevel{Source: prefix + "test/heat"}, false},
	} {
		if after, _, err := GainExhaustion(e, tc.gain, tc.immune); err == nil || after.Level() != 3 {
			t.Fatalf("%+v accepted", tc)
		}
	}
	five := exhaustionLevels(5)
	six, r, err := GainExhaustion(five, ExhaustionLevel{ID: "sixth", Source: prefix + "test/heat"}, false)
	if err != nil || !r.Died || six.Level() != 6 {
		t.Fatalf("%+v %v", r, err)
	}
	if _, _, err := GainExhaustion(six, ExhaustionLevel{ID: "seventh", Source: prefix + "test/heat"}, false); err == nil {
		t.Fatal("seventh level added")
	}
	if (Exhaustion{Levels: append(exhaustionLevels(6).Levels, ExhaustionLevel{ID: "z", Source: prefix + "x"})}).Validate() == nil {
		t.Fatal("a seventh stored level validated")
	}
}

func TestExhaustionReduction(t *testing.T) {
	one := exhaustionLevels(1)
	if after, r, ok := ReduceExhaustion(one, LongRestExhaustionSource); !ok || after.Level() != 0 || r.After != 0 {
		t.Fatalf("%+v", r)
	}
	if after, _, ok := ReduceExhaustion(Exhaustion{}, LongRestExhaustionSource); ok || after.Level() != 0 {
		t.Fatal("reduced level 0")
	}
	// The most recent removable level goes; a non-removable one stays.
	mixed := Exhaustion{Levels: []ExhaustionLevel{{ID: "thirst", Source: prefix + "test/dehydration", NonRemovable: true}, {ID: "heat", Source: prefix + "test/heat"}}}
	after, r, ok := ReduceExhaustion(mixed, LongRestExhaustionSource)
	if !ok || !slices.Equal(r.Removed, []string{"heat"}) || after.Level() != 1 {
		t.Fatalf("%+v", r)
	}
	if _, _, ok := ReduceExhaustion(after, LongRestExhaustionSource); ok {
		t.Fatal("a non-removable level was removed")
	}
	cleared, r := RemoveExhaustionSource(mixed, prefix+"test/dehydration")
	if cleared.Level() != 1 || cleared.Levels[0].ID != "heat" || !slices.Equal(r.Removed, []string{"thirst"}) {
		t.Fatalf("%+v", cleared)
	}
}

func TestExhaustionDecodeAndProject(t *testing.T) {
	raw, err := os.ReadFile("testdata/fighter1.json")
	if err != nil {
		t.Fatal(err)
	}
	var stats map[string]json.RawMessage
	if err := json.Unmarshal(raw, &stats); err != nil {
		t.Fatal(err)
	}
	// A stored character without Exhaustion loads at level 0.
	plain, err := Project(raw, 1, 9, 12, 125)
	if err != nil || plain.Exhaustion != 0 {
		t.Fatalf("%v %v", plain, err)
	}
	stats[ExhaustionKey], _ = json.Marshal(exhaustionLevels(2))
	with, _ := json.Marshal(stats)
	sheet, err := Project(with, 1, 9, 12, 125)
	if err != nil || sheet.Exhaustion != 2 {
		t.Fatalf("%v %v", sheet, err)
	}
	if got, want := sheet.Defenses["initiative"].Value, plain.Defenses["initiative"].Value-4; got != want {
		t.Fatalf("initiative %d, want %d", got, want)
	}
	stats[ExhaustionKey] = json.RawMessage(`{"levels":[],"extra":1}`)
	bad, _ := json.Marshal(stats)
	if _, err := Project(bad, 1, 9, 12, 125); err == nil {
		t.Fatal("unknown Exhaustion field loaded")
	}
}

// #2064: each level takes 2 from checks, saves and attack rolls as a term,
// not Disadvantage, and 5 feet from Speed.
func TestExhaustionPenalties(t *testing.T) {
	sheet := checkSheet(t)
	base, err := ResolveCheck(sheet, Check{Kind: AbilityCheck, Ability: "strength"}, Difficulty{Value: 10, PlayerKnown: true, OutcomeKnown: true}, &sequenceDice{values: []int{13}})
	if err != nil {
		t.Fatal(err)
	}
	sheet.Exhaustion = 2
	for _, kind := range []string{AbilityCheck, SavingThrow} {
		got, err := ResolveCheck(sheet, Check{Kind: kind, Ability: "strength"}, Difficulty{Value: 10, PlayerKnown: true, OutcomeKnown: true}, &sequenceDice{values: []int{13}})
		if err != nil {
			t.Fatal(err)
		}
		r := got.PlayerReceipt()
		if r.Mode != "ordinary" || r.Dice[0].Value != 14 || !hasTerm(r.Modifier, exhaustionSource) || !slices.Contains(r.SourceIDs, exhaustionSource) {
			t.Fatalf("%s: %+v", kind, r)
		}
		if kind == AbilityCheck && r.Total != base.PlayerReceipt().Total-4 {
			t.Fatalf("check total %d", r.Total)
		}
	}
	// With Advantage the term applies once, to the kept die.
	got, _ := ResolveCheck(sheet, Check{Kind: AbilityCheck, Ability: "strength", Advantage: true}, Difficulty{Value: 10}, &sequenceDice{values: []int{2, 13}})
	if r := got.PlayerReceipt(); r.Total != 14+3-4 {
		t.Fatalf("%+v", r)
	}
	// A natural 20 still hits and a natural 1 still misses.
	sheet.Exhaustion = 1
	w := mustWeapon(t, "longsword")
	r, err := ResolveWeaponAttack(sheet, w, 30, IncomingAttack{}, &zeroFaces{20, 5, 5})
	if err != nil || r.Outcome != "critical-hit" || !hasTerm(r.Modifier, exhaustionSource) {
		t.Fatalf("%+v %v", r, err)
	}
	r, err = ResolveWeaponAttack(sheet, w, 2, IncomingAttack{}, &zeroFaces{1, 1})
	if err != nil || r.Outcome != "miss" {
		t.Fatalf("%+v %v", r, err)
	}
	if ExhaustionSpeedFeet(3) != 15 || ExhaustionSpeedFeet(0) != 0 {
		t.Fatal("speed reduction")
	}
	if _, ok := ExhaustionTerm(0); ok {
		t.Fatal("level 0 adds a term")
	}
}

// #1444: Petrified's consequences.
func TestPetrifiedCondition(t *testing.T) {
	stone := Conditions{Instances: []ConditionInstance{FleshToStonePetrified("cast")}}
	e := stone.Effects()
	if !stone.IsIncapacitated() || !e.SpeedZero || !e.AttackedAdvantage || !slices.Equal(e.AutoFailSaves, []string{"strength", "dexterity"}) || e.CriticalWithinFeet != 0 {
		t.Fatalf("%+v", e)
	}
	if !stone.AutoFailsSave("dexterity") || stone.AutoFailsSave("constitution") || stone.AutoFailCondition("strength") != "Petrified" {
		t.Fatal("saves")
	}
	f, err := ConditionAttack(Combatant{ID: "a"}, Combatant{ID: "b", Conditions: stone}, true, nil)
	if err != nil || !slices.Contains(f.Advantage, TargetPetrified) || f.CriticalOnHit != "" {
		t.Fatalf("%+v %v", f, err)
	}
	// Resistance to all damage, halved once.
	dealt, resisted, err := ApplyResistance(PetrifiedResistances(stone), DamagePart{"fire", 10})
	if err != nil || dealt != 5 || resisted == nil {
		t.Fatalf("%d %v", dealt, err)
	}
	if dealt, _, _ := ApplyResistance(append(PetrifiedResistances(stone), StoneskinResistances("s")...), DamagePart{"slashing", 10}); dealt != 5 {
		t.Fatalf("double halving: %d", dealt)
	}
	if PetrifiedResistances(Conditions{}) != nil {
		t.Fatal("resistance without Petrified")
	}
	// Immune to Poisoned, not to Poison damage.
	r, _, err := ResolveInstanceApply(stone, ConditionInstance{ID: "p", Condition: ConditionPoisoned, Source: StinkingCloudSource}, nil)
	if err != nil || r.Applied || !r.Immune {
		t.Fatalf("%+v %v", r, err)
	}
	if dealt, _, _ := ApplyResistance(PetrifiedResistances(stone), DamagePart{"poison", 9}); dealt != 4 {
		t.Fatalf("poison damage %d", dealt)
	}
	// #624: Greater Restoration ends Petrified and leaves another condition.
	held := Conditions{Instances: append(slices.Clone(stone.Instances), ConditionInstance{ID: "i", Condition: ConditionIncapacitated, Source: prefix + "test/other"})}
	end, err := ResolveConditionEnd(held, ConditionEndEvent{Source: prefix + "spells/greater-restoration", Conditions: []string{ConditionPetrified}})
	if err != nil || len(end.Ended) != 1 || end.After.Has(ConditionPetrified) || !end.After.IsIncapacitated() {
		t.Fatalf("%+v %v", end, err)
	}
	if _, err := ResolveConditionEnd(held, ConditionEndEvent{Source: prefix + "spells/lesser-restoration", Conditions: []string{ConditionPetrified}, InstanceID: "flesh-to-stone:petrified:cast"}); err == nil {
		t.Fatal("Lesser Restoration ended Petrified")
	}
}

// #1333: the saves count without needing to be consecutive.
func TestFleshToStoneTally(t *testing.T) {
	s, f, outcome := 0, 0, ""
	for _, ok := range []bool{false, true, false, true} {
		if s, f, outcome = FleshToStoneTally(s, f, ok); outcome != "" {
			t.Fatalf("ended early at %d/%d", s, f)
		}
	}
	if _, _, outcome = FleshToStoneTally(s, f, false); outcome != StonePetrifies {
		t.Fatal(outcome)
	}
	if _, _, outcome = FleshToStoneTally(2, 2, true); outcome != StoneEnds {
		t.Fatal(outcome)
	}
}
