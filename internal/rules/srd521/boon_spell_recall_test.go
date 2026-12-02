package srd521

import (
	"fmt"
	"strings"
	"testing"
)

// recallCaster is a level 19 Wizard of the feat selection fixture that took
// Boon of Spell Recall with Intelligence +1, holding the cast entitlement and
// every slot its table gives (4, 3, 3, 3, 3, 2, 1, 1, 1).
func recallCaster(t *testing.T, class, boon string) (*Build, *CharacterSheet) {
	t.Helper()
	b := featBuild(t, class, func(b *Build) { b.FeatSelection.Background, b.FeatSelection.Species = "", "" })
	for _, level := range []int{4, 8, 12, 16} {
		selectFeat(t, b, 19, fmt.Sprintf("level-%d/ability-score-improvement/constitution+1,intelligence+1", level))
	}
	selectFeat(t, b, 19, "level-19/"+boon+"/intelligence+1")
	b.Casting = &CastingBuild{SpellCohort: &SpellCohortFixture{Profile: InitiateCastProfile, Entitled: true, Spells: []string{}, Slots: FullCasterSlots(19)}}
	return b, mustFeatSheet(t, b, 19)
}

// castWith is a receipt after BeginCohortCast spent one slot of a level.
func castWith(b *Build, sheet *CharacterSheet, slot int) *CohortCastReceipt {
	before := totalCastSlots(sheet)
	b.Casting.SpellCohort.Slots[slot-1]--
	return &CohortCastReceipt{SlotLevel: slot, SlotsBefore: before, SlotsAfter: before - 1, SourceIDs: []string{}}
}

func TestSpellRecallRollsOnEverySlotOfLevelOneToFour(t *testing.T) {
	for slot := 1; slot <= 4; slot++ {
		for face := 1; face <= 4; face++ {
			b, sheet := recallCaster(t, "wizard", FeatBoonOfSpellRecall)
			owned := b.Casting.SpellCohort.Slots[slot-1]
			r := castWith(b, sheet, slot)
			dice := &constDice{face: face}
			if err := RecallSpellSlot(b, sheet, r, dice); err != nil {
				t.Fatal(err)
			}
			retained := face == slot
			want := owned - 1
			if retained {
				want = owned
			}
			if r.Recall == nil || *r.Recall != (SpellRecallRoll{Die: face, SlotLevel: slot, Retained: retained}) || b.Casting.SpellCohort.Slots[slot-1] != want || (r.SlotsAfter == r.SlotsBefore) != retained {
				t.Errorf("slot %d die %d: %+v slots %d (owned %d)", slot, face, r.Recall, b.Casting.SpellCohort.Slots[slot-1], owned)
			}
			if !strings.Contains(r.Reason, fmt.Sprintf("the d4 showed %d", face)) || !containsID(r.SourceIDs, spellRecallSource) {
				t.Errorf("slot %d die %d: reason %q sources %v", slot, face, r.Reason, r.SourceIDs)
			}
		}
	}
}

func containsID(ids []string, id string) bool {
	for _, s := range ids {
		if s == id {
			return true
		}
	}
	return false
}

// Slots of level 5 and higher, cantrips and free castings roll nothing, and
// neither does a caster without the boon.
func TestSpellRecallRollsNothingElsewhere(t *testing.T) {
	dice := &sequenceDice{}
	b, sheet := recallCaster(t, "wizard", FeatBoonOfSpellRecall)
	for _, slot := range []int{5, 6, 9} {
		r := castWith(b, sheet, slot)
		if err := RecallSpellSlot(b, sheet, r, dice); err != nil || r.Recall != nil || r.SlotsAfter != r.SlotsBefore-1 {
			t.Errorf("slot %d: %+v %v", slot, r.Recall, err)
		}
	}
	// A cantrip or free casting spends no slot; a follow-up has no slot level.
	for name, r := range map[string]*CohortCastReceipt{
		"cantrip":   {SlotLevel: 0, SlotsBefore: 20, SlotsAfter: 20},
		"free":      {SlotLevel: 1, SlotsBefore: 20, SlotsAfter: 20},
		"follow-up": {SlotLevel: 0, SlotsBefore: 20, SlotsAfter: 20},
	} {
		before := b.Casting.SpellCohort.Slots
		if err := RecallSpellSlot(b, sheet, r, dice); err != nil || r.Recall != nil || b.Casting.SpellCohort.Slots != before {
			t.Errorf("%s: %+v %v", name, r.Recall, err)
		}
	}
	// Another Epic Boon does not recall.
	b, sheet = recallCaster(t, "wizard", "boon-of-truesight")
	r := castWith(b, sheet, 2)
	if err := RecallSpellSlot(b, sheet, r, dice); err != nil || r.Recall != nil {
		t.Errorf("Truesight: %+v %v", r.Recall, err)
	}
	if dice.calls != 0 {
		t.Fatalf("%d dice rolled", dice.calls)
	}
}

// A fixture without the cast entitlement owns no slot to give back.
func TestSpellRecallNeedsTheCastEntitlement(t *testing.T) {
	b, sheet := recallCaster(t, "wizard", FeatBoonOfSpellRecall)
	b.Casting = nil
	r := &CohortCastReceipt{SlotLevel: 2, SlotsBefore: 5, SlotsAfter: 4}
	if err := RecallSpellSlot(b, sheet, r, &constDice{face: 2}); err != nil || r.Recall != nil {
		t.Fatalf("%+v %v", r.Recall, err)
	}
}

// The feat needs the Spellcasting feature itself: Magic Initiate, Pact Magic
// and a class without Spellcasting don't supply it.
func TestSpellRecallNeedsTheSpellcastingFeature(t *testing.T) {
	scores := map[string]int{"strength": 10, "dexterity": 10, "constitution": 10, "intelligence": 10, "wisdom": 10, "charisma": 10}
	grants := []FeatGrant{{ID: "level-19"}}
	for _, class := range []string{"fighter", "barbarian", "monk", "rogue", "warlock"} {
		s := featState{class: class, level: 19, scores: scores}
		// Magic Initiate is held, and still does not stand in for it.
		s.apply(SelectedFeat{Grant: "background", Feat: "magic-initiate", Spells: &MagicInitiateChoice{List: "cleric", Ability: "wisdom", Cantrips: []string{"guidance", "sacred-flame"}, Spell: "bless"}})
		for _, ability := range []string{"intelligence", "wisdom", "charisma"} {
			if _, _, err := s.choose(grants, SelectedFeat{Grant: "level-19", Feat: "boon-of-spell-recall", Increases: map[string]int{ability: 1}}); err == nil || !strings.Contains(err.Error(), "Spellcasting") {
				t.Errorf("%s %s: %v", class, ability, err)
			}
		}
	}
	for _, class := range spellcastingClasses {
		s := featState{class: class, level: 19, scores: scores}
		if _, _, err := s.choose(grants, SelectedFeat{Grant: "level-19", Feat: "boon-of-spell-recall", Increases: map[string]int{"charisma": 1}}); err != nil {
			t.Errorf("%s: %v", class, err)
		}
	}
	// A Wizard is offered it.
	_, sheet := recallCaster(t, "wizard", FeatBoonOfSpellRecall)
	if !HasFeat(sheet, FeatBoonOfSpellRecall) || sheet.Abilities["intelligence"].Score != 10+4+1 {
		t.Fatalf("sheet: %+v", sheet.Abilities["intelligence"])
	}
}
