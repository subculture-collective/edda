//go:build integration

package handlers_test

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/jackc/pgx/v5"
)

// Whoever fails Mind Spike's save is tracked while the Concentration lasts: the sheet and
// the storyteller name the place it is in, wherever it goes (#1625).
func TestIntegrationMindSpikeTracksItsTarget(t *testing.T) {
	s := storyMagicTable(t, "wizard")
	s.hold(srd521.MindSpikeSpell)
	s.hold(srd521.DispelMagicLow)
	s.meets("Bram", "Hild")
	s.near(60, "Bram", "Hild")

	// A creature that saves isn't tracked.
	has(t, s.at(srd521.MindSpikeSpell, 2, "Bram", 20), "succeeds")
	if s.shownMagic(srd521.MindSpikeSpell) != "" || strings.Contains(s.tells(), "Mind Spike") {
		t.Fatalf("tracked after its save: %q %q", s.shownMagic(srd521.MindSpikeSpell), s.tells())
	}
	s.refill()
	has(t, s.at(srd521.MindSpikeSpell, 2, "Bram", 2), "you always know its location")
	mill := s.place("The Old Mill", "building")
	s.exec(`UPDATE npcs SET location_id=$2 WHERE id=$1`, s.names["Bram"], mill)
	if got := s.shownMagic(srd521.MindSpikeSpell); got != "Mind Spike: Bram is in The Old Mill" {
		t.Fatalf("the sheet: %q", got)
	}
	s.mustTell("always knows where Bram is (Mind Spike), now in The Old Mill: Bram can't hide")

	// On another plane it is lost, and found again when it comes back.
	s.exec(`UPDATE npcs SET location_id=NULL WHERE id=$1`, s.names["Bram"])
	if got := s.shownMagic(srd521.MindSpikeSpell); got != "" {
		t.Fatalf("known on another plane: %s", got)
	}
	s.exec(`UPDATE npcs n SET location_id=(SELECT current_location_id FROM player_characters WHERE id=$2) WHERE n.id=$1`, s.names["Bram"], s.actor)
	s.mustTell("always knows where Bram is")

	// Dispel Magic on the creature ends the spell, and so does the end of its hour.
	has(t, s.dispels(3, "Bram", 2), "1 spell effects ended")
	if s.concentrationOf() != nil || s.shownMagic(srd521.MindSpikeSpell) != "" {
		t.Fatalf("after Dispel Magic: %s", s.shownMagic(srd521.MindSpikeSpell))
	}
	s.refill()
	has(t, s.at(srd521.MindSpikeSpell, 2, "Hild", 2), "you always know its location")
	s.mustTell("always knows where Hild is")
	s.passes(3600)
	if strings.Contains(s.tells(), "Mind Spike") {
		t.Fatalf("after an hour: %s", s.tells())
	}
}

// In a fight the Invisible condition gives a tracked foe no benefit against the caster.
func TestIntegrationMindSpikeSeesAnInvisibleFoe(t *testing.T) {
	s := storyMagicTable(t, "wizard")
	s.hold(srd521.MindSpikeSpell)
	s.hold(srd521.FireBoltSpell)
	s.meets("Bones")
	s.against(60, map[string]string{"Bones": "violet-fungus"})
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		foe := e.Active()
		if foe.Player {
			foe = e.FocusFoe()
		}
		after, err := foe.WithInstance(srd521.ConditionInstance{ID: "invisibility-test", Condition: srd521.ConditionInvisible, Source: unarmedTestSource})
		foe.Conditions = after
		return err
	})
	// Unseen, it is hard to hit: the lower of two d20s counts.
	has(t, outcomes(s.trip(srd521.FireBoltSpell, 0, nil, 15, 1, 1, 1, 1, 1)), "miss (d20 1", "target is Invisible")
	s.ends()
	has(t, outcomes(s.trip(srd521.MindSpikeSpell, 2, nil, 1, 1, 1, 2)), "can't become hidden from you")
	s.ends()
	// Tracked, it is hit with one d20.
	has(t, outcomes(s.trip(srd521.FireBoltSpell, 0, nil, 15, 1, 1, 1, 1)), "hit")
}
