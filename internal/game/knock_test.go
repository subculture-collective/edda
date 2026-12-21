package game

import "testing"

func TestApplyKnock(t *testing.T) {
	t.Run("one mundane barrier", func(t *testing.T) {
		o := &ObjectFacts{Access: []string{"locked", "barred"}}
		got, ok := ApplyKnock(o, 40)
		if !ok || got != "one mundane lock is unlocked" || o.Access[0] != "unlocked" || o.Access[1] != "barred" {
			t.Fatalf("result=%q object=%+v", got, o)
		}
	})
	t.Run("arcane lock is suppressed", func(t *testing.T) {
		locked := true
		o := &ObjectFacts{ArcaneLock: &locked}
		got, ok := ApplyKnock(o, 40)
		if !ok || got == "" || o.ArcaneLockSuppressedUntil == nil || *o.ArcaneLockSuppressedUntil != 40+KnockSuppressionSeconds {
			t.Fatalf("result=%q object=%+v", got, o)
		}
		if knockable(o, 41) {
			t.Fatal("suppressed Arcane Lock remained a valid Knock target")
		}
		if !knockable(o, 40+KnockSuppressionSeconds) {
			t.Fatal("Arcane Lock did not recover when its ten-minute suppression ended")
		}
	})
	for _, o := range []*ObjectFacts{nil, {}, {Access: []string{"unlocked"}}} {
		if got, ok := ApplyKnock(o, 40); ok || got != "" {
			t.Fatalf("accepted invalid object: %q %+v", got, o)
		}
	}
}
