package srd521

import (
	"reflect"
	"testing"
)

func TestEtherealnessCompany(t *testing.T) {
	spell := travelSpell(t, EtherealnessSpell)
	for slot, want := range map[int]Trip{
		7: {Stay: true, Alone: true},
		8: {Stay: true, Company: 2, Feet: 10},
		9: {Stay: true, Company: 5, Feet: 10},
	} {
		if got, goes := spell.Trip("", slot); !reflect.DeepEqual(got, want) || !goes {
			t.Errorf("slot %d: %+v %v", slot, got, goes)
		}
	}
	if _, goes := spell.Trip(StoryEnd, 7); goes {
		t.Error("ending the spell is another trip")
	}
	if spell.Seconds != 8*storyHour || spell.Span("", 7, false) != 8*storyHour {
		t.Errorf("lasts %d seconds", spell.Seconds)
	}
}

func TestBordersEthereal(t *testing.T) {
	for plane, want := range map[string]bool{
		"": true, MaterialPlane: true, "the Feywild": true, "Shadowfell": true, "Elemental Plane of Fire": true,
		"the Ethereal Plane": false, "the Astral Plane": false, "The Nine Hells": false, "Mount Celestia": false,
	} {
		if got := BordersEthereal(plane); got != want {
			t.Errorf("%q: %v", plane, got)
		}
	}
	for id, want := range map[string]bool{BlinkSpell: true, EtherealnessSpell: true, TimeStopSpell: false, TeleportSpell: false} {
		if GoesEthereal(id) != want {
			t.Errorf("%s goes to the Ethereal Plane: %v", id, !want)
		}
	}
}

func TestBlinkAndTimeStopDice(t *testing.T) {
	for face := 1; face <= 6; face++ {
		d6, away, err := RollBlink(&faceDice{faces: []int{face}})
		if err != nil || d6 != face || away != (face >= 4) {
			t.Errorf("Blink on %d: %d %v %v", face, d6, away, err)
		}
	}
	for face := 1; face <= 4; face++ {
		if turns, err := RollTimeStop(&faceDice{faces: []int{face}}); err != nil || turns != face+1 {
			t.Errorf("Time Stop on %d: %d turns, %v", face, turns, err)
		}
	}
	if ShuntDamage(15) != 30 {
		t.Errorf("15 feet away: %d damage", ShuntDamage(15))
	}
}

func TestBlinkUses(t *testing.T) {
	spell := travelSpell(t, BlinkSpell)
	if !StoryUse(StoryBlinkBack) || spell.Seconds != 60 || spell.Concentration != 0 {
		t.Errorf("%+v", spell)
	}
	if stop := travelSpell(t, TimeStopSpell); stop.Somatic || stop.MaterialText != "" || stop.Seconds != 0 || stop.Level != 9 {
		t.Errorf("%+v", stop)
	}
}

func TestMazeHoldsWithoutASave(t *testing.T) {
	spell, ok := CohortSpellByID(MazeSpell)
	if !ok || spell.Level != 8 || spell.RangeFeet != 60 || spell.Concentration != 600 || !spell.Somatic || spell.MaterialText != "" {
		t.Fatalf("%+v", spell)
	}
	a, ok := AfflictionByID(MazeSpell)
	if !ok || !a.NoSave || a.Seconds != 600 || !a.Concentration {
		t.Fatalf("%+v", a)
	}
	for id, want := range map[string]bool{MazeSpell: true, BanishmentSpell: true, HoldPersonSpell: false} {
		if SendsAway(id) != want {
			t.Errorf("%s sends a creature away: %v", id, !want)
		}
	}
}
