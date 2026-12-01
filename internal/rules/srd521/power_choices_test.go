package srd521

import (
	"slices"
	"testing"
)

// powerVitals are the fixed Hit Points and Experience of a level 7 or 15
// character with Constitution 14 (+2).
func powerVitals(class string, level int) creationVitals {
	c := creationChoiceClasses[class]
	return creationVitals{level, c.hitDie + 2 + (level-1)*(c.perLevel+2), experienceByLevel[level-1]}
}

func powerOptions(t *testing.T, class string) []string {
	t.Helper()
	sheet, err := projectCreation(creationBuild(class), powerVitals(class, 7))
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{}
	for _, c := range sheet.CreationChoices {
		ids = append(ids, c.EntryID)
	}
	return ids
}

func TestBlessedStrikesAndElementalFuryOfferExactlyTheirTwoOptions(t *testing.T) {
	if got := powerOptions(t, "cleric"); !slices.Equal(got, []string{"divine-strike", "potent-spellcasting"}) {
		t.Fatalf("cleric: %v", got)
	}
	if got := powerOptions(t, "druid"); !slices.Equal(got, []string{"potent-spellcasting", "primal-strike"}) {
		t.Fatalf("druid: %v", got)
	}
	// No other class has a level 7 choice, and level 6 or 8 has none.
	for _, class := range []string{"barbarian", "bard", "monk", "ranger", "sorcerer", "wizard"} {
		if _, err := projectCreation(creationBuild(class), powerVitals(class, 7)); err == nil {
			t.Errorf("%s level 7 projected", class)
		}
	}
	for _, level := range []int{6, 8} {
		if _, err := projectCreation(creationBuild("cleric"), powerVitals("cleric", level)); err == nil {
			t.Errorf("cleric level %d projected", level)
		}
	}
}

func TestBlessedStrikesKeepsOnlyTheChosenOptionAndNeverStacks(t *testing.T) {
	b := creationBuild("cleric")
	v := powerVitals("cleric", 7)
	sheet, err := projectCreation(b, v)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][2]string{{ChooseBlessedStrikes, "primal-strike"}, {ChooseBlessedStrikes, ""}, {ChooseElementalFury, "potent-spellcasting"}, {ChooseSubclass, "life-domain"}, {ChooseBlessedStrikes, "divine-strike,potent-spellcasting"}} {
		if _, err := ResolveCreationChoice(sheet, "cleric", 7, bad[0], bad[1]); err == nil {
			t.Errorf("resolved %v", bad)
		}
	}
	// The choice does not resolve at another class level.
	if _, err := ResolveCreationChoice(sheet, "cleric", 6, ChooseBlessedStrikes, "divine-strike"); err == nil {
		t.Error("resolved at level 6")
	}
	receipt, err := ResolveCreationChoice(sheet, "cleric", 7, ChooseBlessedStrikes, "divine-strike")
	if err != nil || receipt.Name != "Blessed Strikes: Divine Strike" || b.CreationChoices.BlessedStrikes != "" {
		t.Fatalf("receipt: %+v %v", receipt, err)
	}
	receipt.Apply(b.CreationChoices)
	after, err := projectCreation(b, v)
	if err != nil || len(after.CreationChoices) != 0 {
		t.Fatalf("after: %+v %v", after, err)
	}
	// One capability for the chosen option; the other is nowhere, and none plays.
	if len(after.Capabilities) != 1 || after.Capabilities[0].Label != "Blessed Strikes: Divine Strike" || after.Capabilities[0].Playable {
		t.Fatalf("capabilities: %+v", after.Capabilities)
	}
	if _, err := ResolveCreationChoice(after, "cleric", 7, ChooseBlessedStrikes, "potent-spellcasting"); err == nil {
		t.Error("chose a second option")
	}
}

func TestPowerChoiceFixturesRejectForgedState(t *testing.T) {
	for name, edit := range map[string]func(*Build){
		"unknown option": func(b *Build) { b.CreationChoices.BlessedStrikes = "divine-smite" },
		"both options": func(b *Build) {
			b.CreationChoices.BlessedStrikes, b.CreationChoices.ElementalFury = "divine-strike", "primal-strike"
		},
		"a Druid's own option":   func(b *Build) { b.CreationChoices.BlessedStrikes = "primal-strike" },
		"not entitled":           func(b *Build) { b.CreationChoices.Entitled = false },
		"an equipment package":   func(b *Build) { b.CreationChoices.EquipmentPackage = "a" },
		"another class's choice": func(b *Build) { b.CreationChoices.ElementalFury = "primal-strike" },
	} {
		b := creationBuild("cleric")
		edit(&b)
		if _, err := projectCreation(b, powerVitals("cleric", 7)); err == nil {
			t.Errorf("%s projected", name)
		}
	}
	// A saved choice outside level 7 is not a Cleric fixture.
	b := creationBuild("cleric")
	b.CreationChoices.BlessedStrikes = "divine-strike"
	if _, err := projectCreation(b, powerVitals("cleric", 3)); err == nil {
		t.Error("a level 3 Cleric held a level 7 choice")
	}
}

func TestElementalFuryPersistsTheChosenOptionAndImprovesOnlyIt(t *testing.T) {
	b := creationBuild("druid")
	sheet, err := projectCreation(b, powerVitals("druid", 7))
	if err != nil {
		t.Fatal(err)
	}
	// A level 15 Druid with no choice is not a fixture: the choice is required.
	if _, err := projectCreation(b, powerVitals("druid", 15)); err == nil {
		t.Fatal("level 15 projected without the level 7 choice")
	}
	receipt, err := ResolveCreationChoice(sheet, "druid", 7, ChooseElementalFury, "primal-strike")
	if err != nil {
		t.Fatal(err)
	}
	receipt.Apply(b.CreationChoices)
	at7, err := projectCreation(b, powerVitals("druid", 7))
	if err != nil || len(at7.Capabilities) != 1 || at7.Capabilities[0].Label != "Elemental Fury: Primal Strike" {
		t.Fatalf("level 7: %+v %v", at7, err)
	}
	// At 15 the choice still stands, no second option appears and the
	// improvement names only the chosen one.
	at15, err := projectCreation(b, powerVitals("druid", 15))
	if err != nil || len(at15.CreationChoices) != 0 || len(at15.Capabilities) != 2 {
		t.Fatalf("level 15: %+v %v", at15, err)
	}
	labels := []string{at15.Capabilities[0].Label, at15.Capabilities[1].Label}
	if !slices.Equal(labels, []string{"Elemental Fury: Primal Strike", "Improved Elemental Fury: Primal Strike only"}) {
		t.Fatalf("labels: %v", labels)
	}
	if _, err := ResolveCreationChoice(at15, "druid", 15, ChooseElementalFury, "potent-spellcasting"); err == nil {
		t.Error("a second option opened at level 15")
	}
	// A Cleric has no level 15 fixture.
	if _, err := projectCreation(creationBuild("cleric"), powerVitals("cleric", 15)); err == nil {
		t.Error("cleric level 15 projected")
	}
}
