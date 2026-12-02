package srd521

import (
	"slices"
	"strings"
	"testing"
)

func savageSheet(t *testing.T) *CharacterSheet {
	t.Helper()
	b := featBuild(t, "fighter", func(b *Build) {
		b.FeatSelection.Background = "soldier"
		b.FeatSelection.Feats = []SelectedFeat{{Grant: "background", Feat: FeatSavageAttacker}, {Grant: "fighting-style", Feat: FeatGreatWeaponFighting}}
	})
	return mustFeatSheet(t, b, 4)
}

func TestGreatWeaponFightingCountsOnesAndTwosAsThreesOnTwoHandedMeleeWeapons(t *testing.T) {
	sheet := savageSheet(t)
	for _, c := range []struct {
		weapon  string
		applies bool
	}{{"greatsword", true}, {"greataxe", true}, {"maul", true}, {"longsword", false}, {"dagger", false}, {"longbow", false}, {"shortbow", false}} {
		w, ok := LookupWeapon(c.weapon)
		if !ok {
			t.Fatal(c.weapon)
		}
		if GreatWeaponFightingApplies(sheet, w) != c.applies {
			t.Fatalf("%s: applies %v", c.weapon, !c.applies)
		}
	}
	// 2d6 of 1, 2: both count as 3, the modifier is unchanged, and nothing is
	// rerolled or converted twice.
	w, _ := LookupWeapon("greatsword")
	r, err := ResolveWeaponAttack(sheet, w, 12, IncomingAttack{}, &attackDice{values: []int{14, 0, 1}})
	if err != nil {
		t.Fatal(err)
	}
	modifier := r.DamageModifier
	ApplyGreatWeaponFighting(sheet, w, r)
	if !slices.Equal(r.DamageDice, []int{3, 3}) || r.GreatWeaponFighting == nil || !slices.Equal(r.GreatWeaponFighting.Raw, []int{1, 2}) || r.Damage != 6+modifier || r.DamageModifier != modifier {
		t.Fatalf("treated: %+v", r)
	}
	ApplyGreatWeaponFighting(sheet, w, r)
	if !slices.Equal(r.DamageDice, []int{3, 3}) || !slices.Equal(r.GreatWeaponFighting.Raw, []int{1, 2}) {
		t.Fatalf("converted twice: %+v", r)
	}
	// 4 and 6 stay as they are and record nothing; a die of 3 does not change.
	r2, _ := ResolveWeaponAttack(sheet, w, 12, IncomingAttack{}, &attackDice{values: []int{14, 3, 5}})
	ApplyGreatWeaponFighting(sheet, w, r2)
	if !slices.Equal(r2.DamageDice, []int{4, 6}) || r2.GreatWeaponFighting != nil {
		t.Fatalf("untouched: %+v", r2)
	}
	// A Ranged weapon, a one-handed weapon and a sheet without the feat are left alone.
	bow, _ := LookupWeapon("longbow")
	r3, _ := ResolveWeaponAttack(sheet, bow, 12, IncomingAttack{}, &attackDice{values: []int{14, 0}})
	ApplyGreatWeaponFighting(sheet, bow, r3)
	sword, _ := LookupWeapon("longsword")
	r4, _ := ResolveWeaponAttack(sheet, sword, 12, IncomingAttack{}, &attackDice{values: []int{14, 0}})
	ApplyGreatWeaponFighting(sheet, sword, r4)
	plain := mustFeatSheet(t, featBuild(t, "fighter", nil), 4)
	r5, _ := ResolveWeaponAttack(plain, w, 12, IncomingAttack{}, &attackDice{values: []int{14, 0, 1}})
	ApplyGreatWeaponFighting(plain, w, r5)
	for name, c := range map[string]struct {
		got  *AttackReceipt
		dice []int
	}{"bow": {r3, []int{1}}, "longsword": {r4, []int{1}}, "no feat": {r5, []int{1, 2}}} {
		if c.got.GreatWeaponFighting != nil || !slices.Equal(c.got.DamageDice, c.dice) {
			t.Fatalf("%s: %+v", name, c.got)
		}
	}
	// A miss has no dice to treat.
	miss, _ := ResolveWeaponAttack(sheet, w, 30, IncomingAttack{}, &attackDice{values: []int{1}})
	ApplyGreatWeaponFighting(sheet, w, miss)
	if miss.GreatWeaponFighting != nil || len(miss.DamageDice) != 0 {
		t.Fatalf("miss: %+v", miss)
	}
}

func TestSavageAttackerRollsTheWeaponDiceTwiceAndUsesEither(t *testing.T) {
	sheet := savageSheet(t)
	w, _ := LookupWeapon("greatsword")
	roll := func(faces ...int) *AttackReceipt {
		r, err := ResolveWeaponAttack(sheet, w, 12, IncomingAttack{}, &attackDice{values: faces})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	// The first roll is 2 and 6 (2 counts as 3 with Great Weapon Fighting), the
	// second 4 and 1 (the 1 counts as 3).
	r := roll(14, 1, 5)
	modifier := r.DamageModifier
	ApplyGreatWeaponFighting(sheet, w, r)
	if reason := SavageAttackerReason(sheet, r, true, false); reason != "" {
		t.Fatal(reason)
	}
	if err := OpenSavageAttacker(sheet, w, r, &attackDice{values: []int{3, 0}}); err != nil {
		t.Fatal(err)
	}
	s := r.SavageAttacker
	if s == nil || s.Chosen != 0 || len(s.Rolls) != 2 || !slices.Equal(s.Rolls[0].Dice, []int{3, 6}) || !slices.Equal(s.Rolls[0].Raw, []int{2, 6}) || !slices.Equal(s.Rolls[1].Dice, []int{4, 3}) || !slices.Equal(s.Rolls[1].Raw, []int{4, 1}) {
		t.Fatalf("rolls: %+v", s)
	}
	// Until the player chooses, the damage is the first roll's.
	if r.Damage != 9+modifier || OpenSavageAttacker(sheet, w, r, &attackDice{values: []int{0, 0}}) == nil {
		t.Fatalf("waiting: %+v", r)
	}
	if err := ChooseSavageAttacker(r, 2); err != nil {
		t.Fatal(err)
	}
	if r.Damage != 7+modifier || !slices.Equal(r.DamageDice, []int{4, 3}) || r.DamageModifier != modifier || s.Chosen != 2 || !slices.Equal(r.GreatWeaponFighting.Raw, []int{4, 1}) {
		t.Fatalf("second: %+v", r)
	}
	// A settled window can't be chosen again; nor can a roll that isn't there.
	if ChooseSavageAttacker(r, 1) == nil || ChooseSavageAttacker(roll(14, 1, 5), 1) == nil {
		t.Fatal("chose twice or without a window")
	}
	again := roll(14, 1, 5)
	ApplyGreatWeaponFighting(sheet, w, again)
	_ = OpenSavageAttacker(sheet, w, again, &attackDice{values: []int{3, 0}})
	if ChooseSavageAttacker(again, 3) == nil || ChooseSavageAttacker(again, 0) == nil {
		t.Fatal("out-of-range choice")
	}
	if err := ChooseSavageAttacker(again, 1); err != nil || again.Damage != 9+modifier {
		t.Fatalf("first: %+v %v", again, err)
	}
}

func TestSavageAttackerEligibility(t *testing.T) {
	sheet := savageSheet(t)
	w, _ := LookupWeapon("longsword")
	hit, _ := ResolveWeaponAttack(sheet, w, 12, IncomingAttack{}, &attackDice{values: []int{14, 4}})
	miss, _ := ResolveWeaponAttack(sheet, w, 30, IncomingAttack{}, &attackDice{values: []int{1}})
	plain := mustFeatSheet(t, featBuild(t, "fighter", nil), 4)
	for name, c := range map[string]struct {
		sheet      *CharacterSheet
		r          *AttackReceipt
		own, used  bool
		reasonPart string
	}{
		"hit on the own turn": {sheet, hit, true, false, ""},
		"miss":                {sheet, miss, true, false, "needs a weapon hit"},
		"second this turn":    {sheet, hit, true, true, "already used this turn"},
		"another turn":        {sheet, hit, false, false, "own turn"},
		"no feat":             {plain, hit, true, false, "needs the feat"},
	} {
		reason := SavageAttackerReason(c.sheet, c.r, c.own, c.used)
		if (reason == "") != (c.reasonPart == "") || c.reasonPart != "" && !strings.Contains(reason, c.reasonPart) {
			t.Fatalf("%s: %q", name, reason)
		}
	}
	// Without Great Weapon Fighting's weapon nothing is treated: a longsword's
	// 1 stays a 1 in both rolls.
	if err := OpenSavageAttacker(sheet, w, hit, &attackDice{values: []int{0}}); err != nil {
		t.Fatal(err)
	}
	if got := hit.SavageAttacker.Rolls[1]; !slices.Equal(got.Dice, []int{1}) || got.Raw != nil {
		t.Fatalf("untreated: %+v", got)
	}
	// A Critical Hit's doubled dice are rolled again as many times.
	crit, _ := ResolveWeaponAttack(sheet, w, 12, IncomingAttack{}, &attackDice{values: []int{19, 4, 5}})
	if err := OpenSavageAttacker(sheet, w, crit, &attackDice{values: []int{1, 2}}); err != nil || len(crit.SavageAttacker.Rolls[1].Dice) != 2 {
		t.Fatalf("critical: %+v %v", crit.SavageAttacker, err)
	}
	if SavageChoiceNumber(SavageFirst) != 1 || SavageChoiceNumber(SavageSecond) != 2 || SavageChoiceNumber("third") != 0 {
		t.Fatal("choice numbers")
	}
}
