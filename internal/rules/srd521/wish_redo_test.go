package srd521

import (
	"slices"
	"strings"
	"testing"
)

func TestParseDicePool(t *testing.T) {
	for text, want := range map[string]string{
		"1d20+7": "1d20+7", "d20 - 1": "1d20-1", "8D6": "8d6", "2d8 + 1d6 + 3": "2d8+1d6+3", "12": "12", "2d4−1": "2d4-1", "1d100": "1d100", "1d6+2+3": "1d6+5",
	} {
		p, err := ParseDicePool(text)
		if err != nil || p.String() != want {
			t.Errorf("%q: %q, %v; want %q", text, p, err, want)
		}
	}
	for _, text := range []string{"", "a lot", "1d7", "-2d6", "0d6", "d", "1d20+", "1d20++2", "61d6", "1+1+1+1+1+1+1", "1d20+7 slashing"} {
		if p, err := ParseDicePool(text); err == nil {
			t.Errorf("%q is %s", text, p)
		}
	}
	p, _ := ParseDicePool("2d8+1d6+3")
	if least, most := p.Range(); least != 6 || most != 25 || p.D20() || p.Doubled().String() != "4d8+2d6+3" || p.String() != "2d8+1d6+3" {
		t.Errorf("%d to %d, doubled %s", least, most, p.Doubled())
	}
}

func TestAgain(t *testing.T) {
	d20 := DicePool{Dice: []MonsterHP{{Dice: 1, Sides: 20}}, Modifier: 5}
	for _, tc := range []struct {
		was       int
		higher    bool
		faces     []int
		die, now  int
		wantInOut string
	}{
		{25, false, []int{12, 9}, 9, 14, "rolled again with Disadvantage: 12, 9. It is 14 now, not 25"},
		{8, false, []int{12, 9}, 3, 8, "The original 8 stays"},
		{8, true, []int{12, 9}, 12, 17, "rolled again with Advantage: 12, 9. It is 17 now, not 8"},
		{22, true, []int{12, 9}, 17, 22, "The original 22 stays"},
	} {
		r, err := d20.Again(tc.was, tc.higher, &zeroFaces{tc.faces[0], tc.faces[1]})
		if err != nil || r.Die != tc.die || r.Total != tc.now || !strings.Contains(r.Text(), tc.wantInOut) {
			t.Errorf("%+v: %+v, %q, %v", tc, r, r.Text(), err)
		}
	}
	// Other dice are rolled once, without Advantage.
	r, err := DicePool{Dice: []MonsterHP{{Dice: 3, Sides: 6}}}.Again(16, false, &zeroFaces{2, 3, 4})
	if err != nil || r.Die != 0 || r.Total != 9 || r.Text() != "rolled again: 2, 3, 4. It is 9 now, not 16" {
		t.Errorf("%+v, %v", r, err)
	}
}

func TestHits(t *testing.T) {
	for _, tc := range []struct {
		die, total, ac int
		hit, critical  bool
	}{{20, 20, 30, true, true}, {1, 31, 10, false, false}, {10, 15, 15, true, false}, {10, 14, 15, false, false}} {
		if hit, critical := Hits(tc.die, tc.total, tc.ac); hit != tc.hit || critical != tc.critical {
			t.Errorf("%+v: %v, %v", tc, hit, critical)
		}
	}
}

func TestCriticalDice(t *testing.T) {
	attack := &AttackReceipt{Outcome: "critical-hit", DamageDice: []int{3, 4, 5, 6}, FoeExtra: []FoeDamage{{Dice: []int{1, 2}}}}
	if n := CriticalDice(attack); n != 13 {
		t.Errorf("%d", n)
	}
	attack.Outcome = "hit"
	if n := CriticalDice(attack); n != 0 {
		t.Errorf("%d for a normal hit", n)
	}
}

func TestRedoneRollCheck(t *testing.T) {
	test := RedoneRoll{Kind: RedoTest, Dice: "1d20+3", Was: 9, Needs: 15}
	for name, tc := range map[string]struct {
		change func(*RedoneRoll)
		want   string
	}{
		"a test":             {func(*RedoneRoll) {}, ""},
		"with an effect":     {func(r *RedoneRoll) { r.Effect, r.Amount, r.Type = RedoHarms, "2d6", "fire" }, ""},
		"giving back":        {func(r *RedoneRoll) { r.Effect, r.Amount = RedoGivesBack, "12" }, ""},
		"damage":             {func(r *RedoneRoll) { *r = RedoneRoll{Kind: RedoDamage, Dice: "8d6", Was: 20, Type: "fire"} }, ""},
		"healing":            {func(r *RedoneRoll) { *r = RedoneRoll{Kind: RedoHealing, Dice: "2d4+2", Was: 4} }, ""},
		"something else":     {func(r *RedoneRoll) { *r = RedoneRoll{Kind: RedoOther, Dice: "1d100", Was: 40} }, ""},
		"no kind":            {func(r *RedoneRoll) { r.Kind = "" }, "what kind of roll"},
		"words for dice":     {func(r *RedoneRoll) { r.Dice = "a d20" }, "Write the dice"},
		"no dice":            {func(r *RedoneRoll) { r.Dice = "9" }, "which dice"},
		"out of reach":       {func(r *RedoneRoll) { r.Was = 24 }, "1d20+3 comes to 4 at least and 23 at most, not to 24."},
		"two d20s":           {func(r *RedoneRoll) { r.Dice = "2d20" }, "a single d20"},
		"no DC":              {func(r *RedoneRoll) { r.Needs = 0 }, "the DC"},
		"a DC for damage":    {func(r *RedoneRoll) { *r = RedoneRoll{Kind: RedoDamage, Dice: "8d6", Was: 20, Type: "fire", Needs: 4} }, "Only an attack roll"},
		"effect of healing":  {func(r *RedoneRoll) { *r = RedoneRoll{Kind: RedoHealing, Dice: "2d4+2", Was: 4, Effect: RedoGivesBack} }, "another outcome"},
		"no amount":          {func(r *RedoneRoll) { r.Effect, r.Type = RedoHarms, "fire" }, "how many Hit Points"},
		"amount for nothing": {func(r *RedoneRoll) { r.Amount = "4" }, "how many Hit Points"},
		"harm without type":  {func(r *RedoneRoll) { r.Effect, r.Amount = RedoHarms, "2d6" }, "the type of the damage"},
		"type for nothing":   {func(r *RedoneRoll) { r.Type = "fire" }, "the type of the damage"},
		"an unknown type":    {func(r *RedoneRoll) { r.Effect, r.Amount, r.Type = RedoHarms, "2d6", "sound" }, "Choose a damage type."},
		"an unknown effect":  {func(r *RedoneRoll) { r.Effect, r.Amount = "wound", "2d6" }, "what the other outcome does"},
		"words for amount":   {func(r *RedoneRoll) { r.Effect, r.Amount = RedoGivesBack, "all" }, "Write the dice"},
		"nothing to give":    {func(r *RedoneRoll) { r.Effect, r.Amount = RedoGivesBack, "0" }, "1 or more"},
	} {
		r := test
		tc.change(&r)
		err := r.Check()
		if (err == nil) != (tc.want == "") || err != nil && !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v", name, err)
		}
		if _, redo := r.Redo(true, &zeroFaces{1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1}); (redo == nil) != (tc.want == "") {
			t.Errorf("%s: rolled again: %v", name, redo)
		}
	}
}

func TestRedo(t *testing.T) {
	attack := RedoneRoll{Kind: RedoAttack, Dice: "1d20+5", Was: 11, Needs: 15, Effect: RedoHarms, Amount: "1d8+3", Type: "slashing"}
	hit := attack
	hit.Was = 16
	struck := RedoneRoll{Kind: RedoAttack, Dice: "1d20+5", Was: 25, Needs: 15, Effect: RedoGivesBack, Amount: "14"}
	save := RedoneRoll{Kind: RedoTest, Dice: "1d20", Was: 20, Needs: 15, Effect: RedoHarms, Amount: "8d6", Type: "fire"}
	damage := RedoneRoll{Kind: RedoDamage, Dice: "2d6", Was: 7, Type: "fire"}
	healing := RedoneRoll{Kind: RedoHealing, Dice: "2d4+2", Was: 6}
	for name, tc := range map[string]struct {
		roll   RedoneRoll
		higher bool
		faces  []int
		want   Redone
	}{
		"a miss that hits":       {attack, true, []int{4, 12, 5}, Redone{Succeeds: true, Turned: true, Harm: 8}},
		"a miss that is a 20":    {attack, true, []int{4, 20, 5, 6}, Redone{Succeeds: true, Turned: true, Critical: true, Harm: 14}},
		"a miss that stays":      {attack, true, []int{4, 5}, Redone{}},
		"a hit that becomes one": {hit, true, []int{20, 5, 6}, Redone{Succeeds: true, Critical: true, Harm: 6}},
		"a hit that stays":       {hit, true, []int{18, 5}, Redone{Succeeds: true}},
		"a foe's hit undone":     {struck, false, []int{9, 12}, Redone{Turned: true, Back: 14}},
		"a foe's hit that stays": {struck, false, []int{10, 12}, Redone{Succeeds: true}},
		// Only an attack roll succeeds or fails by its d20 alone.
		"a foe's save undone": {save, false, []int{3, 20, 1, 1, 1, 1, 1, 1, 1, 2}, Redone{Turned: true, Harm: 9}},
		"more damage":         {damage, true, []int{6, 5}, Redone{Harm: 4}},
		"less damage":         {damage, false, []int{1, 2}, Redone{Back: 4}},
		"no more damage":      {damage, true, []int{1, 2}, Redone{}},
		"more healing":        {healing, true, []int{4, 4}, Redone{Heal: 4}},
		"less healing":        {healing, false, []int{1, 1}, Redone{Lose: 2}},
	} {
		faces := zeroFaces(slices.Clone(tc.faces))
		got, err := tc.roll.Redo(tc.higher, &faces)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		tc.want.Reroll = got.Reroll
		if got.Succeeds != tc.want.Succeeds || got.Turned != tc.want.Turned || got.Critical != tc.want.Critical || got.Harm != tc.want.Harm || got.Back != tc.want.Back || got.Heal != tc.want.Heal || got.Lose != tc.want.Lose || len(faces) != 0 {
			t.Errorf("%s: %+v, with %d faces left", name, got, len(faces))
		}
	}
}
