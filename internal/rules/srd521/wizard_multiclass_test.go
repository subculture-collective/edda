package srd521

import (
	"slices"
	"strings"
	"testing"
)

func TestWizardMulticlassEntryAndRaiseUseOwnWizardRows(t *testing.T) {
	entry := multiclassBuild("wizard", ClassLevel{"fighter", 4})
	entry.Abilities["intelligence"] = 16
	sheet, err := projectMulticlass(entry, 4, 36, clericLevelXP[5])
	if err != nil {
		t.Fatal(err)
	}
	transition, ok := SupportedTransition(&entry, sheet, 4)
	if !ok || !transition.Entry || transition.ClassLevel != 1 || transition.Die != 6 || transition.XP() != clericLevelXP[5] {
		t.Fatalf("Wizard 1 transition=%+v available=%v", transition, ok)
	}
	receipt, err := Advance(&entry, sheet, 4, "fixed", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(receipt.WizardChoices, "3 cantrips, 6 spellbook spells and 4 prepared spells") || strings.Contains(receipt.WizardChoices, "Fire Bolt") {
		t.Fatalf("Wizard 1 receipt leaked choices or missed counts: %q", receipt.WizardChoices)
	}
	after, err := projectMulticlass(entry, 5, 42, clericLevelXP[5])
	if err != nil {
		t.Fatal(err)
	}
	if after.Proficiency.Value != 3 || !slices.Equal(slotsOf(after), []int{2}) || resourceMax(after, "hit-dice-d6") != 1 {
		t.Fatalf("Wizard 1 after=%+v", after)
	}

	raise := multiclassBuild("wizard", ClassLevel{"fighter", 4}, ClassLevel{"wizard", 1})
	raise.Abilities["intelligence"] = 16
	sheet, err = projectMulticlass(raise, 5, 42, clericLevelXP[6])
	if err != nil {
		t.Fatal(err)
	}
	transition, ok = SupportedTransition(&raise, sheet, 5)
	if !ok || !transition.Raise || transition.ClassLevel != 2 || transition.XP() != clericLevelXP[6] {
		t.Fatalf("Wizard 2 transition=%+v available=%v", transition, ok)
	}
	receipt, err = Advance(&raise, sheet, 5, "fixed", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(receipt.WizardChoices, "8 spellbook spells and 5 prepared spells") || !strings.Contains(receipt.WizardChoices, "Scholar expertise selected") {
		t.Fatalf("Wizard 2 receipt=%q", receipt.WizardChoices)
	}
	after, err = projectMulticlass(raise, 6, 48, clericLevelXP[6])
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(slotsOf(after), []int{3}) || after.Skills["arcana"].Value != 9 {
		t.Fatalf("Wizard 2 after=%+v", after)
	}
	if _, ok := capability(after, FeatureScholar); !ok {
		t.Fatal("Wizard 2 Scholar capability missing")
	}

	// The casting entitlement is added only to the committed multiclass row.
	raise.Casting = &CastingBuild{Verbal: true, Somatic: true, SpellCohort: &SpellCohortFixture{Profile: ArcaneCastProfile, Entitled: true}}
	after, err = projectMulticlass(raise, 6, 48, clericLevelXP[6])
	if err != nil {
		t.Fatal(err)
	}
	if after.Spellcasting == nil || after.Spellcasting.Ability != "intelligence" || SpellSaveDC(after) != 14 || after.Proficiency.Value+after.Spellcasting.Modifier.Value != 6 {
		t.Fatalf("Wizard 2 casting=%+v", after.Spellcasting)
	}
	raise.Casting.Focus = true
	if _, err := projectMulticlass(raise, 6, 48, clericLevelXP[6]); err == nil {
		t.Fatal("saved focus flag bypassed a held Wizard focus")
	}
}

func TestWizardMulticlassLevelThreeRequiresEvokerSavant(t *testing.T) {
	b := multiclassBuild("wizard", ClassLevel{"fighter", 4}, ClassLevel{"wizard", 2})
	b.Abilities["intelligence"] = 16
	book := b.Multiclass.Enter.WizardSpellbook
	var savant []string
	for _, spell := range WizardSpellList() {
		if spell.School == "evocation" && spell.Level >= 1 && spell.Level <= 2 && !slices.Contains(book.Book, spell.ID) {
			savant = append(savant, spell.ID)
			if len(savant) == 2 {
				break
			}
		}
	}
	if len(savant) != 2 {
		t.Fatal("need two unlearned Evocation spells")
	}
	b.Multiclass.Enter.WizardSubclass = Evoker
	b.Multiclass.Enter.WizardSpellbook.Book = append(book.Book, savant...)
	b.Multiclass.Enter.WizardSpellbook.Savant = savant
	sheet, err := projectMulticlass(b, 6, 48, clericLevelXP[7])
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := SupportedTransition(&b, sheet, 6); !ok {
		t.Fatal("Wizard 3 unavailable")
	}
	if _, err := Advance(&b, sheet, 6, "fixed", nil); err != nil {
		t.Fatal(err)
	}
	after, err := projectMulticlass(b, 7, 54, clericLevelXP[7])
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{Evoker, "evocation-savant", "potent-cantrip", EvokerPotentAttack, EvokerPotentSave} {
		if _, ok := capability(after, id); !ok {
			t.Errorf("Wizard 3 missing %s", id)
		}
	}

	for name, change := range map[string]func(*Build){
		"missing Savant": func(b *Build) {
			b.Multiclass.Enter.WizardSpellbook.Savant = nil
			b.Multiclass.Enter.WizardSpellbook.Book = b.Multiclass.Enter.WizardSpellbook.Book[:10]
		},
		"above own slot": func(b *Build) { b.Multiclass.Enter.WizardSpellbook.Book[9] = "fireball" },
	} {
		t.Run(name, func(t *testing.T) {
			probe := multiclassBuild("wizard", ClassLevel{"fighter", 4}, ClassLevel{"wizard", 2})
			probe.Abilities["intelligence"] = 16
			probe.Multiclass.Enter.WizardSubclass = Evoker
			probe.Multiclass.Enter.WizardSpellbook.Book = append(probe.Multiclass.Enter.WizardSpellbook.Book, savant...)
			probe.Multiclass.Enter.WizardSpellbook.Savant = slices.Clone(savant)
			change(&probe)
			if _, err := projectMulticlass(probe, 6, 48, clericLevelXP[7]); err == nil {
				t.Fatal("invalid Wizard 3 choices projected")
			}
		})
	}

	tooFar := multiclassBuild("wizard", ClassLevel{"fighter", 4}, ClassLevel{"wizard", 3})
	tooFar.Abilities["intelligence"] = 16
	if _, err := projectMulticlass(tooFar, 7, 54, clericLevelXP[8]); err == nil {
		t.Fatal("unsupported Wizard 4 transition projected")
	}
}
