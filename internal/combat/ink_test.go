package combat

import (
	"encoding/json"
	"slices"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// condition is one condition that a creature, or nobody, gave.
func condition(t *testing.T, name, creator string) srd521.Conditions {
	t.Helper()
	c, err := srd521.Conditions{}.WithInstance(srd521.ConditionInstance{ID: "x", Condition: name, Source: "srd-5.2.1:x", Creator: creator})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestAnOctopusInksAndSwimsAway(t *testing.T) {
	e, player, octopus := sunken(t, "octopus", 5)
	if due := e.InkDue(); !slices.Equal(due, []uuid.UUID{octopus.ID}) || len(e.Ink) != 0 || octopus.ReactionSpent {
		t.Fatalf("due %v, and asking changes nothing: %+v", due, octopus)
	}
	if feet := e.ReleaseInk(octopus.ID); feet != 30 || e.DistanceTo(octopus.ID) != 35 {
		t.Fatalf("it swims %d feet, to %d", feet, e.DistanceTo(octopus.ID))
	}
	if !octopus.ReactionSpent || !octopus.UseSpent(srd521.InkCloud) || len(e.InkDue()) != 0 {
		t.Errorf("its Reaction and its use are spent: %+v", octopus)
	}
	hidden := func(want bool) {
		t.Helper()
		heavy := srd521.ObscurementHeavy
		if (e.obscurementSeenBy(octopus.ID, player.ID) == heavy) != want || (e.obscurementSeenBy(player.ID, octopus.ID) == heavy) != want {
			t.Fatalf("hidden isn't %v", want)
		}
	}
	hidden(true)
	// The ink is saved with the fight.
	saved, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	var read Encounter
	if err := json.Unmarshal(saved, &read); err != nil || !read.inkHides(player.ID, octopus.ID) {
		t.Fatalf("read back: %+v, %v", read.Ink, err)
	}

	// On its turn the Octopus stays where it is.
	e.Advance()
	hidden(true)
	if feet, reach, err := e.Approach(5); feet != 0 || reach || err != nil {
		t.Errorf("it comes back %d feet: %v", feet, err)
	}
	// The player sees it after moving.
	e.Advance()
	hidden(true)
	if err := e.Spend(player.ID, EncounterApproach); err != nil {
		t.Fatal(err)
	}
	hidden(false)
	// It keeps away for a minute, and its ink isn't back when its Reaction is.
	e.Place(octopus.ID, 5)
	e.Advance()
	e.Advance()
	if octopus.ReactionSpent || len(e.InkDue()) != 0 || !e.KeepsAway(octopus.ID) {
		t.Errorf("a second use: %+v", octopus)
	}
	e.Round += srd521.InkRounds
	if e.KeepsAway(octopus.ID) {
		t.Error("after a minute the ink is gone")
	}
}

func TestWhenAnOctopusKeepsItsInk(t *testing.T) {
	for name, tc := range map[string]struct {
		slug   string
		feet   int
		change func(*Encounter, *EncounterActor, *EncounterActor)
	}{
		"its enemy is 10 feet away": {"octopus", 10, nil},
		"on land":                   {"octopus", 5, func(e *Encounter, _, _ *EncounterActor) { e.Water = "" }},
		"in a strong current":       {"octopus", 5, func(e *Encounter, _, _ *EncounterActor) { e.Water = srd521.StrongCurrent }},
		"its Reaction is spent":     {"octopus", 5, func(_ *Encounter, _, o *EncounterActor) { o.ReactionSpent = true }},
		"its use is spent":          {"octopus", 5, func(_ *Encounter, _, o *EncounterActor) { o.SpentUses = []string{srd521.InkCloud} }},
		"it has 0 Hit Points":       {"octopus", 5, func(_ *Encounter, _, o *EncounterActor) { o.HP = 0 }},
		"it is Incapacitated": {"octopus", 5, func(_ *Encounter, _, o *EncounterActor) {
			o.Conditions = condition(t, srd521.ConditionIncapacitated, "")
		}},
		"it is held in place": {"octopus", 5, func(_ *Encounter, _, o *EncounterActor) {
			o.Conditions = condition(t, srd521.ConditionRestrained, "")
		}},
		"it is charmed by its enemy": {"octopus", 5, func(_ *Encounter, p, o *EncounterActor) {
			o.Conditions = condition(t, srd521.ConditionCharmed, p.ID.String())
		}},
		"a creature in its shape": {"octopus", 5, func(_ *Encounter, _, o *EncounterActor) { o.Shape = &Shape{} }},
		"the turn of the Octopus": {"octopus", 5, func(e *Encounter, _, _ *EncounterActor) { e.Advance() }},
		"the Giant Octopus":       {"giant-octopus", 5, nil},
		"the fight is over":       {"octopus", 5, func(e *Encounter, _, _ *EncounterActor) { e.Status = "completed" }},
	} {
		t.Run(name, func(t *testing.T) {
			e, player, octopus := sunken(t, tc.slug, tc.feet)
			if tc.change != nil {
				tc.change(e, player, octopus)
			}
			if due := e.InkDue(); len(due) != 0 {
				t.Errorf("it releases its ink")
			}
		})
	}
}

// An Octopus on the player's side flees from the foe that ends its turn beside it.
func TestAnAllysInk(t *testing.T) {
	e, ally, foes := closingFight(t, 5)
	octopus := e.actor(ally)
	octopus.Foe.Foe = roster(t, "octopus")
	e.Submerge(srd521.CalmWater)
	if octopus.Swims != 30 {
		t.Fatalf("it swims %d feet", octopus.Swims)
	}
	e.to(e.player().ID)
	if len(e.InkDue()) != 0 {
		t.Error("the player is no enemy of it")
	}
	e.to(foes[0])
	if due := e.InkDue(); !slices.Equal(due, []uuid.UUID{ally}) {
		t.Fatalf("due %v", due)
	}
	if feet := e.ReleaseInk(ally); feet != 30 || e.CanSee(foes[0], ally) || e.CanSee(ally, foes[0]) || !e.KeepsAway(ally) {
		t.Fatalf("it swims %d feet: %+v", feet, e.Ink)
	}
	if foe, _ := e.Quarry(ally); foe != nil {
		t.Error("it goes back to its foe")
	}
	// The foe swims round the ink when its next turn starts.
	e.Advance()
	if e.CanSee(foes[0], ally) {
		t.Error("nobody moved yet")
	}
	e.to(foes[0])
	if !e.CanSee(foes[0], ally) || !e.inkHides(e.player().ID, ally) {
		t.Errorf("the foe sees it, and the player doesn't: %+v", e.Ink)
	}
}

// Among several foes only the Octopus beside the player releases its ink.
func TestAnOctopusAmongOthers(t *testing.T) {
	e, _, foes := closingFight(t, 5, 5, 10)
	for _, id := range foes[1:] {
		e.actor(id).Foe.Foe = roster(t, "octopus")
	}
	e.Submerge(srd521.CalmWater)
	e.to(e.player().ID)
	if due := e.InkDue(); !slices.Equal(due, foes[1:2]) {
		t.Errorf("due %v of %v", due, foes)
	}
}
