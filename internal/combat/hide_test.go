package combat

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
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

// #1130: a Thief's Stealth Attack holds Hide through the attack; the end of the
// turn keeps it only behind Three-Quarters or Total Cover.
func TestStealthAttackHoldsHideUntilTheTurnEnds(t *testing.T) {
	for _, tc := range []struct {
		cover string
		kept  bool
	}{{"three-quarters", true}, {"total", true}, {"half", false}, {"none", false}} {
		e := hideEncounter(t, "three-quarters", false)
		if !e.Active().Player || !e.StartHide(15) {
			t.Fatalf("%s: setup", tc.cover)
		}
		if !e.HoldHide() || !e.player().Hidden.StealthAttack {
			t.Fatalf("%s: no hold", tc.cover)
		}
		// Held, Hide is still there for the rest of the turn.
		if !e.player().Conditions.HasFromSource(srd521.ConditionInvisible, srd521.HideSource) {
			t.Fatalf("%s: the hold dropped Invisible", tc.cover)
		}
		e.Space.Cover = tc.cover
		e.Advance()
		held := e.player().Hidden != nil && e.player().Conditions.HasFromSource(srd521.ConditionInvisible, srd521.HideSource)
		if held != tc.kept || (held && e.player().Hidden.StealthAttack) {
			t.Errorf("%s: kept=%v, want %v (%+v)", tc.cover, held, tc.kept, e.player().Hidden)
		}
	}
	// An unknown scene keeps nothing.
	e := hideEncounter(t, "three-quarters", false)
	e.StartHide(15)
	e.HoldHide()
	e.Space = nil
	e.Advance()
	if e.player().Hidden != nil {
		t.Error("an unknown scene kept Hide")
	}
	// Without Hide there is nothing to hold or release, and a hold with no
	// Sneak Attack damage ends Hide after all.
	e = hideEncounter(t, "total", false)
	if e.HoldHide() || e.ReleaseHold() {
		t.Error("held a Hide that is not there")
	}
	e.StartHide(15)
	if e.ReleaseHold() || e.player().Hidden == nil {
		t.Error("released a hold that was never made")
	}
	e.HoldHide()
	if !e.ReleaseHold() || e.player().Hidden != nil || e.player().Conditions.Has(srd521.ConditionInvisible) {
		t.Error("the release did not end Hide")
	}
	// A hold passes an ordinary attack's end event too: the next attack roll
	// that is not a Stealth Attack ends Hide and the hold with it.
	e = hideEncounter(t, "total", false)
	e.StartHide(15)
	e.HoldHide()
	if !e.EndHide(srd521.HideEndAttack) || e.player().Hidden != nil {
		t.Error("a later attack roll did not end the held Hide")
	}
}

// #1137: an enemy finds the player at once where nothing hides them from it, and
// otherwise has to search.
func TestSeeksPlayer(t *testing.T) {
	invisible := srd521.ConditionInstance{ID: "spell", Condition: srd521.ConditionInvisible, Source: "srd-5.2.1:content/spells/invisibility"}
	for name, tc := range map[string]struct {
		cover        string
		sight        bool
		change       func(e *Encounter)
		found, seeks bool
	}{
		"behind Total Cover":          {cover: "total", sight: true, seeks: true},
		"behind Three-Quarters Cover": {cover: "three-quarters", sight: true, seeks: true},
		"out of sight":                {cover: "none", seeks: true},
		"in the open":                 {cover: "none", sight: true, found: true},
		"behind Half Cover":           {cover: "half", sight: true, found: true},
		"from a Blinded enemy": {cover: "none", sight: true, change: func(e *Encounter) {
			n := e.npc()
			n.Conditions, _ = n.Conditions.WithInstance(srd521.ConditionInstance{ID: "blind", Condition: srd521.ConditionBlinded, Source: "srd-5.2.1:content/spells/blindness-deafness"})
		}, seeks: true},
		"with a spell of Invisibility":  {cover: "none", sight: true, change: func(e *Encounter) { p := e.player(); p.Conditions, _ = p.Conditions.WithInstance(invisible) }, seeks: true},
		"from one with Blindsight":      {cover: "three-quarters", sight: true, change: func(e *Encounter) { e.Light = &SceneLight{Blindsight: map[uuid.UUID]int{e.npc().ID: 10}} }, found: true},
		"Blindsight behind Total Cover": {cover: "total", sight: true, change: func(e *Encounter) { e.Light = &SceneLight{Blindsight: map[uuid.UUID]int{e.npc().ID: 10}} }, seeks: true},
		"without an action":             {cover: "total", sight: true, change: func(e *Encounter) { e.Budget.Action = false }},
		"turned away":                   {cover: "total", sight: true, change: func(e *Encounter) { e.Budget.Turned = true }},
		"from an Incapacitated enemy":   {cover: "none", sight: true, change: func(e *Encounter) { e.npc().Conditions.Incapacitated = true }},
		"not hidden":                    {cover: "total", sight: true, change: func(e *Encounter) { e.EndHide(srd521.HideEndNoise) }},
	} {
		e := hideEncounter(t, "total", false)
		if !e.StartHide(15) {
			t.Fatalf("%s: setup", name)
		}
		if found, seeks := e.SeeksPlayer(); found || seeks {
			t.Errorf("%s: the player seeks themselves", name)
		}
		e.Advance()
		e.Space.Cover, e.Space.LineOfSight = tc.cover, &tc.sight
		if tc.change != nil {
			tc.change(e)
		}
		if found, seeks := e.SeeksPlayer(); found != tc.found || seeks != tc.seeks {
			t.Errorf("%s: found %v, seeks %v", name, found, seeks)
		}
	}
}
