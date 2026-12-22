package srd521

import (
	"slices"
	"testing"
)

// Burst of Ingenuity's two daily uses (#1688) come back only when the sphinx
// itself completes a Long Rest after them.
func TestBurstOfIngenuityUses(t *testing.T) {
	now := 10 * longRestSeconds
	spent, err := SpendBurst(nil, now)
	if err != nil {
		t.Fatal(err)
	}
	left, err := BurstOutstanding(spent, nil, now)
	if err != nil || len(left) != 1 {
		t.Fatalf("one use: %v %v", left, err)
	}
	spent, err = SpendBurst(left, now)
	if err != nil {
		t.Fatal(err)
	}
	// A day passing returns nothing, and neither does a rest too soon after.
	for _, rest := range []string{``, `{"completed_at":100}`} {
		left, err = BurstOutstanding(spent, []byte(rest), now+10*longRestSeconds)
		if err != nil || len(left) != 2 {
			t.Fatalf("rest %q: %v %v", rest, left, err)
		}
		if _, err := SpendBurst(left, now); err == nil {
			t.Fatal("third daily use accepted")
		}
	}
	rest := []byte(`{"completed_at":` + itoa(now+longRestSeconds) + `}`)
	left, err = BurstOutstanding(spent, rest, now+longRestSeconds)
	if err != nil || len(left) != 0 {
		t.Fatalf("after the sphinx's rest: %v %v", left, err)
	}
	if _, err := BurstOutstanding([]byte(`[`), nil, now); err == nil {
		t.Fatal("unreadable record accepted")
	}
}

func TestBurstOfIngenuityCheck(t *testing.T) {
	sheet := &CharacterSheet{RulesVersion: "srd-5.2.1", Abilities: map[string]Ability{"wisdom": {Score: 12}}, Saves: map[string]Value{"wisdom": {Value: 1}}}
	resolved, err := ResolveCheck(sheet, Check{Kind: SavingThrow, Ability: "wisdom", Burst: true}, Difficulty{Value: 13, OutcomeKnown: true}, fixedDice(9))
	if err != nil {
		t.Fatal(err)
	}
	r := resolved.PlayerReceipt()
	if r.Total != 13 || r.Burst != 2 || !resolved.Success() || !slices.Contains(r.SourceIDs, burstSource) {
		t.Fatalf("burst: %+v", r)
	}
	resolved, err = ResolveCheck(sheet, Check{Kind: SavingThrow, Ability: "wisdom"}, Difficulty{Value: 13, OutcomeKnown: true}, fixedDice(9))
	if err != nil || resolved.PlayerReceipt().Total != 11 || resolved.PlayerReceipt().Burst != 0 || resolved.Success() {
		t.Fatalf("plain: %v %+v", err, resolved.PlayerReceipt())
	}
}
