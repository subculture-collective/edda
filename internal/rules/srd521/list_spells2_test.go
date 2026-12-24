package srd521

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestLightIsAClassCantrip(t *testing.T) {
	for class, want := range map[string]bool{"bard": true, "cleric": true, "sorcerer": true, "wizard": true, "druid": false, "warlock": false} {
		cantrips, _ := startingSpells(class)
		if got := slices.ContainsFunc(cantrips, func(o CreationOption) bool { return o.ID == LightSpell }); got != want {
			t.Errorf("%s offers Light = %v, want %v", class, got, want)
		}
		b := &Build{Class: class, Features: &FeatureFixture{Spellbook: &WizardSpellbook{Cantrips: []string{LightSpell}}}, Casting: &CastingBuild{SpellCohort: &SpellCohortFixture{Spells: []string{LightSpell}}}}
		if got := LightSource(b, 1); want && got != prefix+class+"/spellcasting" {
			t.Errorf("%s Light source = %q", class, got)
		}
	}
	// A live Light may sit in a class caster's record; anything else may not.
	c := &CastingBuild{Verbal: true, Light: &LightEffect{ID: "cast", ItemID: "item", Color: "blue", ExpiresAt: LightDurationSeconds, BrightFeet: LightBrightFeet, DimFeet: LightDimFeet}}
	if otherCasting(c) != (CastingBuild{}) {
		t.Fatal("a live Light is refused")
	}
	c.Light.BrightFeet = 40
	if otherCasting(c) == (CastingBuild{}) {
		t.Fatal("an invalid Light is accepted")
	}
}

func TestWards(t *testing.T) {
	const day = 24 * 3600
	stats, err := json.Marshal(map[string]any{
		"srd521_ranger_effects": []RangerEffect{{Spell: ForesightSpell, CastID: "f", CasterID: "a", Potency: 1, StartedAt: 100, ExpiresAt: 100 + ForesightSeconds}, {Spell: MindBlankSpell, CastID: "m", CasterID: "a", Potency: 1, StartedAt: 100, ExpiresAt: 100 + MindBlankSeconds}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for now, want := range map[int]Wards{99: {}, 100: {Foresight: "f", MindBlank: "m"}, 100 + ForesightSeconds: {MindBlank: "m"}, 100 + day: {}} {
		if got, err := StoredWards(stats, "", now); err != nil || got != want {
			t.Errorf("wards at %d = %+v %v, want %+v", now, got, err, want)
		}
	}

	foresight, aura, both := Wards{Foresight: "f"}, Wards{HolyAura: "h"}, Wards{MindBlank: "m", Feast: "e"}
	for kind, want := range map[string][2]int{AbilityCheck: {1, 0}, SavingThrow: {1, 1}, DeathSavingThrow: {1, 1}, "": {1, 0}} {
		f, _ := foresight.Advantage(kind, "")
		h, _ := aura.Advantage(kind, "")
		if len(f) != want[0] || len(h) != want[1] {
			t.Errorf("Advantage on %q = %v and %v", kind, f, h)
		}
	}
	for _, label := range append(foresight.AttackDisadvantage(), aura.AttackDisadvantage()...) {
		if WardSource(label) == "" {
			t.Errorf("no source for %q", label)
		}
	}
	if len(both.AttackDisadvantage()) != 0 || both.Immune(ConditionCharmed) != MindBlankSpell || both.Immune(ConditionFrightened) != HeroesFeastSpell || both.Immune(ConditionPoisoned) != HeroesFeastSpell || both.Immune(ConditionStunned) != "" || foresight.Immune(ConditionCharmed) != "" {
		t.Error("wrong immunities")
	}

	effects := []RangerEffect{{Spell: ForesightSpell, CasterID: "a"}, {Spell: ForesightSpell, CasterID: "b"}, {Spell: MindBlankSpell, CasterID: "a"}}
	if kept, ended := EndForesight(effects, "a"); !ended || len(kept) != 2 || kept[0].CasterID != "b" || len(effects) != 3 {
		t.Errorf("EndForesight = %+v %v", kept, ended)
	}
	if !HolyAuraRebukes("fiend") || !HolyAuraRebukes("undead") || HolyAuraRebukes("humanoid") {
		t.Error("the aura Blinds the wrong creatures")
	}

	// Two feasts don't stack; the better one lasts.
	old := &AidEffect{CastID: "1", CasterID: "a", Bonus: 8, StartedAt: 0, ExpiresAt: day}
	if next, gain := StackFeast(old, AidEffect{CastID: "2", CasterID: "a", Bonus: 12, StartedAt: 10, ExpiresAt: 10 + day}, "", 10); next.Bonus != 12 || gain != 4 {
		t.Errorf("a better feast = %+v, gain %d", next, gain)
	}
}

func TestCreatedCharactersEndConcentration(t *testing.T) {
	b := &Build{Class: "sorcerer", Features: &FeatureFixture{}, Casting: &CastingBuild{Concentration: &Concentration{ID: "c", Spell: SpiderClimbSpell, CastSlotLevel: 2, ExpiresAt: 3600}}}
	sheet := &CharacterSheet{HP: Value{Value: 0}}
	if _, err := Lifecycle(b, sheet, EndConcentration, "", "", 10, nil); err == nil || b.Casting.Concentration == nil {
		t.Fatal("a character at 0 Hit Points ended Concentration")
	}
	sheet.HP.Value = 5
	r, err := Lifecycle(b, sheet, EndConcentration, "", "", 10, nil)
	if err != nil || r.Before == nil || r.After != nil || r.TimeAfter != 10 || b.Casting.Concentration != nil {
		t.Fatalf("receipt %+v, error %v", r, err)
	}
	if _, err := Lifecycle(b, sheet, EndConcentration, "", "", 10, nil); err == nil {
		t.Fatal("ended Concentration twice")
	}
}
