package srd521

import (
	"encoding/json"
	"testing"
)

func TestRevivable(t *testing.T) {
	record := func(death any, reposes ...ReposeInterval) []byte {
		raw, err := json.Marshal(map[string]any{DeathRecordKey: death, "srd521_gentle_repose": reposes})
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	for name, test := range map[string]struct {
		data []byte
		now  int
		want bool
	}{
		"just died":         {record(NewDeathRecord(100, DeathByDamage)), 100, true},
		"one minute":        {record(NewDeathRecord(100, DeathBySaves)), 160, true},
		"after it":          {record(NewDeathRecord(100, DeathBySaves)), 161, false},
		"reposed":           {record(NewDeathRecord(100, DeathByInstantEffect), ReposeInterval{"a", 130, 5000}), 5030, true},
		"repose ran out":    {record(NewDeathRecord(100, DeathByInstantEffect), ReposeInterval{"a", 130, 5000}), 5031, false},
		"old age":           {record(NewDeathRecord(100, DeathByOldAge)), 100, false},
		"unknown cause":     {record(NewDeathRecord(100, "")), 100, false},
		"future":            {record(NewDeathRecord(101, DeathByDamage)), 100, false},
		"no profile":        {record(map[string]any{"died_at": 100, "cause": DeathByDamage}), 100, false},
		"unknown field":     {record(map[string]any{"profile": "death-v1", "died_at": 100, "cause": DeathByDamage, "extra": 1}), 100, false},
		"missing":           {[]byte(`{}`), 100, false},
		"bad repose record": {[]byte(`{"srd521_death":{"profile":"death-v1","died_at":100,"cause":"damage"},"srd521_gentle_repose":"all"}`), 100, false},
	} {
		if got := Revivable(test.data, test.now); got != test.want {
			t.Errorf("%s: revivable %v, want %v", name, got, test.want)
		}
	}
}

func TestResolveHPMaxReduction(t *testing.T) {
	r := HPMaxReduction{ID: "b", Source: "srd-5.2.1:monsters/drain", Amount: 6}
	got, err := ResolveHPMaxReduction(10, 17, 5, nil, r, "")
	if err != nil || got.MaxHPAfter != 11 || got.HPAfter != 10 || got.Prevented {
		t.Fatalf("reduction: %+v %v", got, err)
	}
	held, err := ResolveHPMaxReduction(10, 12, 0, nil, r, "aura")
	if err != nil || !held.Prevented || held.MaxHPAfter != 12 || held.HPAfter != 10 {
		t.Fatalf("prevented: %+v %v", held, err)
	}
	for name, bad := range map[string]func() error{
		"zero without Aid": func() error { _, err := ResolveHPMaxReduction(11, 11, 5, nil, r, ""); return err },
		"repeat": func() error {
			_, err := ResolveHPMaxReduction(10, 20, 0, []HPMaxReduction{r}, r, "")
			return err
		},
		"untrusted source": func() error {
			_, err := ResolveHPMaxReduction(10, 20, 0, nil, HPMaxReduction{ID: "c", Source: "model", Amount: 1}, "")
			return err
		},
		"no amount": func() error {
			_, err := ResolveHPMaxReduction(10, 20, 0, nil, HPMaxReduction{ID: "c", Source: r.Source}, "")
			return err
		},
	} {
		if bad() == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestHealingRolls(t *testing.T) {
	for name, test := range map[string]struct {
		roll        func(int, int, Dice) ([]int, int, error)
		slot, dice  int
		lowest, top int
	}{
		"Cure Wounds":      {CureWoundsRoll, 1, 2, 1, 9},
		"Mass Cure Wounds": {MassCureWoundsRoll, 5, 5, 5, 9},
	} {
		for slot := test.lowest; slot <= test.top; slot++ {
			want := test.dice + (slot - test.slot)
			if name == "Cure Wounds" {
				want = 2 * slot
			}
			values := make([]int, want)
			rolls, total, err := test.roll(slot, 3, &queueDice{values: values})
			if err != nil || len(rolls) != want || total != want+3 {
				t.Errorf("%s slot %d: %v %d %v", name, slot, rolls, total, err)
			}
		}
		if _, _, err := test.roll(test.lowest-1, 3, &queueDice{}); err == nil {
			t.Errorf("%s accepted a low slot", name)
		}
	}
}

// #2071: a reduction of at least the maximum stores 0, never a negative one.
func TestHPMaxReductionReachesZero(t *testing.T) {
	r := HPMaxReduction{ID: "a", Source: WightSource, Amount: 9}
	for _, tc := range []struct{ max, after, amount int }{{9, 0, 9}, {7, 0, 7}, {10, 1, 9}} {
		got, err := ResolveHPMaxReduction(tc.max, tc.max, 0, nil, r, "")
		if err != nil || got.MaxHPAfter != tc.after || got.HPAfter != tc.after || got.Reduction.Amount != tc.amount {
			t.Fatalf("maximum %d: %+v %v", tc.max, got, err)
		}
	}
	// A maximum only Aid would hold above 0 is left to adjudication.
	if _, err := ResolveHPMaxReduction(12, 12, 5, nil, r, ""); err == nil {
		t.Fatal("held up only by Aid")
	}
	if got, err := ResolveHPMaxReduction(7, 7, 0, nil, r, "aura"); err != nil || !got.Prevented || got.MaxHPAfter != 7 {
		t.Fatalf("aura: %+v %v", got, err)
	}
}
