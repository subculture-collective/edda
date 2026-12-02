package combat

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

func hideEncounter(t *testing.T, cover string, sight bool) *Encounter {
	t.Helper()
	e, _, _ := monkEncounter(t, true)
	e.Space = &Space{DistanceFeet: new(int), LineOfSight: &sight, Cover: cover}
	return e
}

func TestHideNeedsTheSceneAndLastsUntilOneEndEvent(t *testing.T) {
	e := hideEncounter(t, "half", false)
	if e.HideReason() == "" {
		t.Fatal("Half Cover hid")
	}
	e.Space = nil
	if e.HideReason() == "" {
		t.Fatal("hid with no scene facts")
	}
	for _, reason := range srd521.HideEndReasons {
		e = hideEncounter(t, "three-quarters", false)
		if e.HideReason() != "" || !e.StartHide(17) {
			t.Fatalf("could not hide: %q", e.HideReason())
		}
		if p := e.player(); p.Hidden == nil || p.Hidden.DiscoveryDC != 17 || !p.Conditions.HasFromSource(srd521.ConditionInvisible, srd521.HideSource) {
			t.Fatalf("not hidden: %+v", p)
		}
		// Hiding twice is refused, and a turn passing ends nothing.
		if e.HideReason() == "" || e.StartHide(20) {
			t.Fatal("hid twice")
		}
		e.Advance()
		e.Advance()
		if e.player().Hidden == nil {
			t.Fatal("a turn ended Hide")
		}
		if !e.EndHide(reason) || e.player().Hidden != nil || e.player().Conditions.Has(srd521.ConditionInvisible) {
			t.Fatalf("%q did not end it", reason)
		}
		if e.EndHide(reason) {
			t.Fatal("ended twice")
		}
	}
	// An unlisted reason ends nothing.
	e = hideEncounter(t, "total", true)
	e.StartHide(15)
	if e.EndHide("a whim") || e.player().Hidden == nil {
		t.Fatal("an unknown reason ended Hide")
	}
}

// Hide's condition is its own instance: another source's Invisible stays.
func TestEndHideKeepsOtherInvisibleSources(t *testing.T) {
	e := hideEncounter(t, "total", false)
	other := srd521.ConditionInstance{ID: "spell", Condition: srd521.ConditionInvisible, Source: "srd-5.2.1:content/spells/invisibility"}
	var err error
	if e.player().Conditions, err = e.player().Conditions.WithInstance(other); err != nil {
		t.Fatal(err)
	}
	e.StartHide(15)
	e.EndHide(srd521.HideEndAttack)
	if !e.player().Conditions.HasFromSource(srd521.ConditionInvisible, other.Source) {
		t.Fatal("Hide ended another source's Invisible")
	}
}
