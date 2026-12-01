package srd521

import (
	"slices"
	"testing"
)

const (
	testSpell   = "srd-5.2.1:content/spells/test-source"
	testHeal    = "srd-5.2.1:content/spells/power-word-heal"
	foe, player = "foe", "player"
)

func inst(id, condition, creator string) ConditionInstance {
	i := ConditionInstance{ID: id, Condition: condition, Source: testSpell, Creator: creator}
	if condition == ConditionGrappled {
		i.Hand, i.ReachFeet, i.EscapeDC = GrappleHandMain, 5, 13
	}
	return i
}

func with(t *testing.T, instances ...ConditionInstance) Conditions {
	t.Helper()
	c := Conditions{Instances: instances}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	return c
}

func seesAll(string, string) (bool, bool) { return true, true }

func TestConditionInstanceValidation(t *testing.T) {
	ok := inst("a", ConditionGrappled, foe)
	for name, bad := range map[string]ConditionInstance{
		"no id":             {Condition: ConditionBlinded, Source: testSpell},
		"unknown condition": {ID: "a", Condition: "petrified", Source: testSpell},
		"client source":     {ID: "a", Condition: ConditionBlinded, Source: "client:declared"},
		"source-free flag":  {ID: "a", Condition: ConditionBlinded},
		"charm no creator":  {ID: "a", Condition: ConditionCharmed, Source: testSpell},
		"blind creator":     {ID: "a", Condition: ConditionBlinded, Source: testSpell, Creator: foe},
		"grapple no hand":   {ID: "a", Condition: ConditionGrappled, Source: testSpell, Creator: foe, ReachFeet: 5, EscapeDC: 13},
		"grapple no dc":     {ID: "a", Condition: ConditionGrappled, Source: testSpell, Creator: foe, Hand: GrappleHandMain, ReachFeet: 5},
		"dc on poison":      {ID: "a", Condition: ConditionPoisoned, Source: testSpell, EscapeDC: 10},
	} {
		if bad.Validate() == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if ok.Validate() != nil {
		t.Fatal("grapple refused")
	}
	// One hand cannot hold two grapples; another hand or grappler can.
	second := ok
	second.ID = "b"
	if (Conditions{Instances: []ConditionInstance{ok, second}}).Validate() == nil {
		t.Fatal("same hand held two grapples")
	}
	second.Hand = GrappleHandOff
	if (Conditions{Instances: []ConditionInstance{ok, second}}).Validate() != nil {
		t.Fatal("other hand refused")
	}
	if (Conditions{Instances: []ConditionInstance{ok, ok}}).Validate() == nil {
		t.Fatal("duplicate ID accepted")
	}
	// The strict decoder accepts instances and refuses invalid ones.
	if _, err := DecodeConditions([]byte(`{"srd521_conditions":{"instances":[{"id":"a","condition":"blinded","source":"srd-5.2.1:content/spells/blindness-deafness"}]}}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := DecodeConditions([]byte(`{"srd521_conditions":{"instances":[{"id":"a","condition":"blinded"}]}}`)); err == nil {
		t.Fatal("source-free instance decoded")
	}
}

func TestBlindedAttacksAndChecks(t *testing.T) {
	blind := Combatant{ID: player, Conditions: with(t, inst("b", ConditionBlinded, ""))}
	other := Combatant{ID: foe}
	f, err := ConditionAttack(blind, other, true, seesAll)
	if err != nil || !slices.Equal(f.Disadvantage, []string{AttackerBlinded}) || len(f.Advantage) != 0 {
		t.Fatalf("blinded attacker %+v %v", f, err)
	}
	f, _ = ConditionAttack(other, blind, true, seesAll)
	if !slices.Equal(f.Advantage, []string{TargetBlinded}) || len(f.Disadvantage) != 0 {
		t.Fatalf("attack on blinded target %+v", f)
	}
	// Two Blinded sources still give one Advantage label.
	both := Combatant{ID: player, Conditions: with(t, inst("b", ConditionBlinded, ""), inst("c", ConditionBlinded, ""))}
	if f, _ = ConditionAttack(other, both, true, seesAll); len(f.Advantage) != 1 {
		t.Fatalf("stacked Advantage %+v", f)
	}
	fail, dis, _, err := ConditionCheck(blind, CheckSenses{Sight: true}, nil)
	if err != nil || fail == "" || dis != nil {
		t.Fatalf("sight check %q %v %v", fail, dis, err)
	}
	if fail, _, _, _ = ConditionCheck(blind, CheckSenses{Hearing: true}, nil); fail != "" {
		t.Fatal("hearing-only check failed while Blinded")
	}
}

func TestDeafenedChecks(t *testing.T) {
	deaf := Combatant{ID: player, Conditions: with(t, inst("d", ConditionDeafened, ""))}
	if fail, _, _, _ := ConditionCheck(deaf, CheckSenses{Hearing: true}, nil); fail == "" {
		t.Fatal("hearing check did not fail")
	}
	for _, senses := range []CheckSenses{{}, {Sight: true}} {
		if fail, _, _, _ := ConditionCheck(deaf, senses, nil); fail != "" {
			t.Fatalf("%+v failed while only Deafened", senses)
		}
	}
	// Deafened has no saving throw penalty.
	if deaf.Conditions.AutoFailsSave("wisdom") || deaf.Conditions.AutoFailsSave("dexterity") {
		t.Fatal("Deafened failed a save")
	}
	// Ending an unrelated source leaves hearing lost.
	two := with(t, inst("d", ConditionDeafened, ""), inst("p", ConditionPoisoned, ""))
	after, _ := two.Without(func(i ConditionInstance) bool { return i.ID == "p" })
	if !after.Has(ConditionDeafened) {
		t.Fatal("ending another source restored hearing")
	}
}

func TestInvisibleIsObserverSpecific(t *testing.T) {
	hidden := Combatant{ID: player, Conditions: with(t, inst("i", ConditionInvisible, ""))}
	plain := Combatant{ID: foe}
	f, _ := ConditionAttack(hidden, plain, true, seesAll)
	if !slices.Equal(f.Advantage, []string{AttackerInvisible}) {
		t.Fatalf("invisible attacker %+v", f)
	}
	f, _ = ConditionAttack(plain, hidden, true, seesAll)
	if !slices.Equal(f.Disadvantage, []string{TargetInvisible}) {
		t.Fatalf("attack on invisible target %+v", f)
	}
	// An observer that can see Invisible creatures negates both benefits.
	seer := Combatant{ID: foe, SeesInvisible: true}
	if f, _ = ConditionAttack(hidden, seer, true, seesAll); len(f.Advantage)+len(f.Disadvantage) != 0 {
		t.Fatalf("seer attacked at a disadvantage %+v", f)
	}
	if f, _ = ConditionAttack(seer, hidden, true, seesAll); len(f.Advantage)+len(f.Disadvantage) != 0 {
		t.Fatalf("seer's attack affected %+v", f)
	}
	if !CanSee(seer, hidden) || CanSee(plain, hidden) {
		t.Fatal("sight is not observer-specific")
	}
	adv, _ := InitiativeCircumstances(&CharacterSheet{}, hidden.Conditions)
	if !slices.Equal(adv, []string{InvisibleInitiative}) {
		t.Fatalf("initiative %v", adv)
	}
}

func TestFrightenedAndCharmed(t *testing.T) {
	scared := Combatant{ID: player, Conditions: with(t, inst("f", ConditionFrightened, foe))}
	f, err := ConditionAttack(scared, Combatant{ID: foe}, true, seesAll)
	if err != nil || !slices.Equal(f.Disadvantage, []string{AttackerFrightened}) {
		t.Fatalf("frightened attack %+v %v", f, err)
	}
	unseen := func(string, string) (bool, bool) { return false, true }
	if f, _ = ConditionAttack(scared, Combatant{ID: foe}, true, unseen); len(f.Disadvantage) != 0 {
		t.Fatal("fear applied with its source out of sight")
	}
	if _, err = ConditionAttack(scared, Combatant{ID: foe}, true, func(string, string) (bool, bool) { return false, false }); err == nil {
		t.Fatal("unknown sight of the fear source did not fail closed")
	}
	_, dis, _, err := ConditionCheck(scared, CheckSenses{}, seesAll)
	if err != nil || !slices.Equal(dis, []string{CheckerFrightened}) {
		t.Fatalf("frightened check %v %v", dis, err)
	}
	if scared.Conditions.CanApproach(foe) == "" || scared.Conditions.CanApproach("other") != "" {
		t.Fatal("approach rule not tied to the source")
	}
	charmed := Combatant{ID: player, Conditions: with(t, inst("c", ConditionCharmed, foe))}
	if _, err := ConditionAttack(charmed, Combatant{ID: foe}, true, seesAll); err == nil {
		t.Fatal("charmed creature attacked its charmer")
	}
	if _, err := ConditionAttack(charmed, Combatant{ID: "third"}, true, seesAll); err != nil {
		t.Fatal("charm blocked an attack on another creature")
	}
	if !CharmerSocialAdvantage(foe, charmed.Conditions) || CharmerSocialAdvantage("third", charmed.Conditions) {
		t.Fatal("social Advantage not tied to the charmer")
	}
}

func TestProneConsumers(t *testing.T) {
	prone := Combatant{ID: player, Conditions: Conditions{Prone: true}}
	f, _ := ConditionAttack(Combatant{ID: foe}, prone, true, seesAll)
	if !slices.Equal(f.Advantage, []string{TargetProneWithin}) {
		t.Fatalf("within %+v", f)
	}
	f, _ = ConditionAttack(Combatant{ID: foe}, prone, false, seesAll)
	if !slices.Equal(f.Disadvantage, []string{TargetProneBeyond}) {
		t.Fatalf("beyond %+v", f)
	}
	f, _ = ConditionAttack(prone, Combatant{ID: foe}, true, seesAll)
	if !slices.Equal(f.Disadvantage, []string{AttackerProne}) {
		t.Fatalf("prone attacker %+v", f)
	}
}

func TestGrappledRules(t *testing.T) {
	held := with(t, inst("g", ConditionGrappled, foe))
	if !held.Effects().SpeedZero {
		t.Fatal("grappled Speed is not 0")
	}
	f, _ := ConditionAttack(Combatant{ID: player, Conditions: held}, Combatant{ID: foe}, true, seesAll)
	if len(f.Disadvantage) != 0 {
		t.Fatalf("attack on the grappler %+v", f)
	}
	f, _ = ConditionAttack(Combatant{ID: player, Conditions: held}, Combatant{ID: "third"}, true, seesAll)
	if !slices.Equal(f.Disadvantage, []string{AttackerGrappled}) {
		t.Fatalf("attack on another creature %+v", f)
	}
	if held.IsIncapacitated() || held.Prone {
		t.Fatal("grapple applied an invented condition")
	}
	for _, c := range []struct {
		grappler, grappled string
		extra              int
	}{{"medium", "medium", 1}, {"medium", "small", 1}, {"large", "small", 0}, {"medium", "tiny", 0}} {
		if got, err := GrappleDragExtra(c.grappler, c.grappled); err != nil || got != c.extra {
			t.Errorf("%+v: %d %v", c, got, err)
		}
	}
	if _, err := GrappleDragExtra("", "medium"); err == nil {
		t.Fatal("unknown size accepted")
	}
	grappler := func(c Conditions, distance int) func(string) (Conditions, int, bool) {
		return func(id string) (Conditions, int, bool) { return c, distance, id == foe }
	}
	if ended := GrappleEndings(held, grappler(Conditions{}, 5)); len(ended) != 0 {
		t.Fatal("grapple ended in reach")
	}
	for name, g := range map[string]func(string) (Conditions, int, bool){
		"incapacitated": grappler(Conditions{Incapacitated: true}, 5),
		"stunned":       grappler(with(t, inst("s", ConditionStunned, "")), 5),
		"out of reach":  grappler(Conditions{}, 10),
		"unknown":       func(string) (Conditions, int, bool) { return Conditions{}, 0, false },
	} {
		if ended := GrappleEndings(held, g); !slices.Equal(ended, []string{"g"}) {
			t.Errorf("%s: %v", name, ended)
		}
	}
	// One creator-bound instance ending leaves another grapple.
	two := with(t, inst("g", ConditionGrappled, foe), inst("h", ConditionGrappled, "other"))
	ended := GrappleEndings(two, func(id string) (Conditions, int, bool) {
		return Conditions{}, map[string]int{foe: 10, "other": 5}[id], true
	})
	if !slices.Equal(ended, []string{"g"}) {
		t.Fatalf("ended %v", ended)
	}
}

func TestParalyzedAndStunnedConsequences(t *testing.T) {
	for _, name := range []string{ConditionParalyzed, ConditionStunned} {
		c := with(t, inst("x", name, ""))
		if !c.IsIncapacitated() || !c.AutoFailsSave("strength") || !c.AutoFailsSave("dexterity") || c.AutoFailsSave("wisdom") {
			t.Fatalf("%s consequences %+v", name, c.Effects())
		}
		f, _ := ConditionAttack(Combatant{ID: foe}, Combatant{ID: player, Conditions: c}, true, seesAll)
		if len(f.Advantage) != 1 || (name == ConditionParalyzed) != (f.CriticalOnHit != "") {
			t.Fatalf("%s attack %+v", name, f)
		}
	}
}

func TestTrustedEffectEndsNamedConditions(t *testing.T) {
	before := with(t, inst("p", ConditionParalyzed, ""), inst("s", ConditionStunned, ""), inst("q", ConditionPoisoned, ""), inst("b", ConditionBlinded, ""))
	before.Incapacitated = true
	r, err := ResolveConditionEnd(before, ConditionEndEvent{Source: testHeal, Conditions: []string{ConditionParalyzed, ConditionPoisoned, ConditionStunned}})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Ended) != 3 || r.After.Has(ConditionParalyzed) || r.After.Has(ConditionStunned) || r.After.Has(ConditionPoisoned) {
		t.Fatalf("ended %+v", r)
	}
	// The unrelated Incapacitated source and the Blinded instance remain.
	if !r.After.IsIncapacitated() || !r.After.Has(ConditionBlinded) {
		t.Fatalf("unrelated sources cleared: %+v", r.After)
	}
	r, _ = ResolveConditionEnd(with(t, inst("s", ConditionStunned, "")), ConditionEndEvent{Source: testHeal, Conditions: []string{ConditionStunned}})
	if r.After.IsIncapacitated() {
		t.Fatal("Incapacitated outlived the Stunned instance that caused it")
	}
	for name, event := range map[string]ConditionEndEvent{
		"client cure":           {Source: "client:cure", Conditions: []string{ConditionStunned}},
		"unsupported condition": {Source: testHeal, Conditions: []string{ConditionBlinded}},
		"nothing named":         {Source: testHeal},
	} {
		if _, err := ResolveConditionEnd(before, event); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestResolveCheckAppliesConditions(t *testing.T) {
	sheet := checkSheet(t)
	blind := with(t, inst("b", ConditionBlinded, ""))
	r, err := ResolveCheck(sheet, Check{Kind: AbilityCheck, Ability: "wisdom", Skill: "perception", Conditions: &blind, Senses: CheckSenses{Sight: true}}, Difficulty{Value: 10, OutcomeKnown: true}, &sequenceDice{values: []int{18}})
	if err != nil || r.Success() || r.PlayerReceipt().AutomaticFailure == "" || len(r.PlayerReceipt().Dice) != 0 {
		t.Fatalf("blinded sight check %+v %v", r.PlayerReceipt(), err)
	}
	poisoned := with(t, inst("p", ConditionPoisoned, ""))
	r, err = ResolveCheck(sheet, Check{Kind: AbilityCheck, Ability: "strength", Conditions: &poisoned}, Difficulty{Value: 10}, &sequenceDice{values: []int{9, 9}})
	if err != nil || r.PlayerReceipt().Mode != "disadvantage" || !slices.Equal(r.PlayerReceipt().DisadvantageFrom, []string{CheckerPoisoned}) {
		t.Fatalf("poisoned check %+v %v", r.PlayerReceipt(), err)
	}
	// Saving throws are not ability checks.
	r, _ = ResolveCheck(sheet, Check{Kind: SavingThrow, Ability: "strength", Conditions: &poisoned}, Difficulty{Value: 10}, &sequenceDice{values: []int{9, 9}})
	if r.PlayerReceipt().Mode != "ordinary" {
		t.Fatal("Poisoned changed a saving throw")
	}
}
