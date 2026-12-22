package srd521

import "testing"

func TestMeldStoneExpulsion(t *testing.T) {
	for _, c := range []struct {
		state      string
		fits       bool
		admits     bool
		dice, flat int
	}{
		{StoneIntact, true, true, 0, 0},
		{StoneDamaged, true, true, 0, 0}, // minor damage harms no one
		{StoneDamaged, false, false, 6, 0},
		{StoneIntact, false, false, 6, 0},
		{StoneDestroyed, true, false, 0, 50},
		{StoneTransmuted, false, false, 0, 50},
	} {
		dice, flat := StoneExpulsion(c.state, c.fits)
		if StoneAdmits(c.state, c.fits) != c.admits || dice != c.dice || flat != c.flat {
			t.Errorf("%s fits=%v: %d dice, %d flat", c.state, c.fits, dice, flat)
		}
	}
}

func TestMeldStoneSpellModes(t *testing.T) {
	spell, ok := CohortSpellByID(MeldStoneSpell)
	if !ok || !IsRangerSpell(MeldStoneSpell) || spell.Level != 3 || !spell.Ritual {
		t.Fatalf("spell: %+v", spell)
	}
	for _, choice := range []string{"", CohortRitual, MeldLeave, MeldExpelled} {
		entry := MeldStoneSpell
		if choice != "" {
			entry += ":" + choice
		}
		if _, got, ok := ParseCohortEntry(entry); !ok || got != choice || FollowUp(choice) != MeldChoice(choice) && choice != "" {
			t.Errorf("%s", entry)
		}
	}
	live := []byte(`{"srd521_melded":{"started_at":100,"expires_at":200}}`)
	if DecodeMelded(live, 100) == nil || DecodeMelded(live, 200) != nil || DecodeMelded(live, 99) != nil || DecodeMelded([]byte(`{}`), 100) != nil {
		t.Fatal("the merge lasts from its start until it expires")
	}
}
