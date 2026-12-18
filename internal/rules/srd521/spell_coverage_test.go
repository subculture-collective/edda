package srd521

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// coveragePinned reads the pinned source record of each spell in this wave.
func coveragePinned(t *testing.T) map[string]SpellRecord {
	t.Helper()
	files, err := filepath.Glob("testdata/spells_2*.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("no pinned spell files: %v", err)
	}
	out := map[string]SpellRecord{}
	for _, f := range files {
		raw, err := os.Open(f)
		if err != nil {
			t.Fatal(err)
		}
		records, err := DecodeSpellRecords(raw)
		raw.Close()
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		for _, r := range records.Records {
			out[strings.TrimPrefix(r.ID, prefix+"spells/")] = r
		}
	}
	return out
}

func TestCoverageSpellsMatchTheirSourceRecords(t *testing.T) {
	pinned := coveragePinned(t)
	for _, s := range slices.Concat(coverageAreaSpells, coverageHealSpells, coverageEffectSpells) {
		r, ok := pinned[s.ID]
		if !ok {
			t.Fatalf("%s has no pinned record", s.ID)
		}
		casting := map[string]string{"action": CastingAction, "bonus-action": CastingBonusAction}[r.CastingTime]
		cost := r.Components.Material != nil && r.Components.Material.CostCP != nil && *r.Components.Material.CostCP > 0
		if s.Label != r.Name || s.Level != r.Level || s.Casting != casting || s.Ritual != *r.Ritual || (s.Concentration > 0) != *r.Concentration || s.Somatic != *r.Components.Somatic || s.NoVerbal == *r.Components.Verbal || (s.MaterialText != "") != (r.Components.Material != nil) || s.Costly != cost {
			t.Errorf("%s: %+v does not match its record", s.ID, s)
		}
		if r.Range.Kind == "feet" && s.RangeFeet != r.Range.Feet || r.Range.Kind == "touch" && s.RangeFeet != 5 || r.Range.Kind == "self" && s.RangeFeet != 0 {
			t.Errorf("%s: range %d for %+v", s.ID, s.RangeFeet, r.Range)
		}
		// The spell is castable by every class whose printed list names it.
		for _, class := range r.Lists {
			// The Bard's printed list is not a data file of its own.
			if class == "bard" {
				continue
			}
			if level, listed := coverageList(class, s.ID); !listed || level != s.Level {
				t.Errorf("%s: the %s list names it at level %d: %v", s.ID, class, level, listed)
			}
		}
		if got, ok := CohortSpellByID(s.ID); !ok || got.ID != s.ID {
			t.Errorf("%s is not a cohort spell", s.ID)
		}
	}
}

// coverageList reports a spell on a class's printed list.
func coverageList(class, id string) (int, bool) {
	switch class {
	case "wizard":
		s, ok := WizardListSpell(id)
		return s.Level, ok
	case "sorcerer":
		s, ok := SorcererListSpell(id)
		return s.Level, ok
	case "cleric":
		s, ok := ClericListSpell(id)
		return s.Level, ok
	case "druid":
		s, ok := DruidListSpell(id)
		return s.Level, ok
	case "paladin":
		s, ok := PaladinListSpell(id)
		return s.Level, ok
	case "ranger":
		s, ok := RangerListSpell(id)
		return s.Level, ok
	case "warlock":
		s, ok := WarlockListSpell(id)
		return s.Level, ok
	}
	return 0, false
}

func TestInflictWoundsIsAConstitutionSaveSpell(t *testing.T) {
	area, ok := AreaSpellByID(InflictWoundsSpell)
	if !ok || area.Shape != "creature" || area.Ability != "constitution" || !area.HalfOnSave || len(area.Damage) != 1 || area.Damage[0] != (DamageDice{"necrotic", 2, 10}) || area.Condition != "" {
		t.Fatalf("Inflict Wounds: %+v", area)
	}
	if !IsCircleSpell(InflictWoundsSpell) || !CreatureSave(InflictWoundsSpell) {
		t.Fatal("not routed through the area path")
	}
	// 2d10, and one more d10 for each slot level above 1.
	for slot, count := range map[int]int{1: 2, 2: 3, 5: 6, 9: 10} {
		rolls, err := RollAreaDamage(circle(t, InflictWoundsSpell), 5, slot, &waveDice{faces: []int{4}})
		if err != nil || len(rolls) != 1 || len(rolls[0].Dice) != count || rolls[0].Total != 4*count || rolls[0].Type != "necrotic" {
			t.Errorf("slot %d: %+v %v", slot, rolls, err)
		}
	}
	if _, err := RollAreaDamage(circle(t, InflictWoundsSpell), 5, 0, &waveDice{faces: []int{4}}); err == nil {
		t.Error("no cantrip casting")
	}
	if area.SaveDamage(11, true) != 5 || area.SaveDamage(11, false) != 11 {
		t.Error("half on a success, rounded down")
	}
}

func TestMoonbeamIsAConcentrationZone(t *testing.T) {
	area, ok := AreaSpellByID(MoonbeamSpell)
	if !ok || area.Shape != "cylinder" || area.SizeFeet != 5 || area.Ability != "constitution" || !area.HalfOnSave || len(area.Damage) != 1 || area.Damage[0] != (DamageDice{"radiant", 2, 10}) {
		t.Fatalf("Moonbeam: %+v", area)
	}
	rule, ok := ZoneRuleFor(MoonbeamSpell)
	if !ok || rule.Obscurement != ObscurementLight || rule.Difficult || !rule.Forces(ZoneEnters) || !rule.Forces(ZoneTurnEnd) || rule.Forces(ZoneTurnStart) {
		t.Fatalf("zone: %+v", rule)
	}
	if !area.AllowsSize(5, 2, 2) || area.AllowsSize(10, 2, 2) {
		t.Error("exactly a 5-foot radius")
	}
	// 2d10, one more d10 for each slot level above 2.
	for slot, count := range map[int]int{2: 2, 3: 3, 9: 9} {
		rolls, err := RollAreaDamage(circle(t, MoonbeamSpell), 5, slot, &waveDice{faces: []int{4}})
		if err != nil || len(rolls[0].Dice) != count || rolls[0].Type != "radiant" {
			t.Errorf("slot %d: %+v %v", slot, rolls, err)
		}
	}
}

func TestHealAmountAndConditions(t *testing.T) {
	for slot, want := range map[int]int{6: 70, 7: 80, 8: 90, 9: 100} {
		if got := HealAmount(slot); got != want {
			t.Errorf("slot %d heals %d, want %d", slot, got, want)
		}
	}
	if !slices.Equal(HealEndedConditions(), []string{ConditionBlinded, ConditionDeafened, ConditionPoisoned}) {
		t.Errorf("ends %v", HealEndedConditions())
	}
	// Heal ends exactly those three conditions, from every source.
	before := Conditions{Instances: []ConditionInstance{
		{ID: "a", Condition: ConditionBlinded, Source: prefix + "spells/color-spray"},
		{ID: "b", Condition: ConditionPoisoned, Source: prefix + "spells/ray-of-sickness"},
		{ID: "c", Condition: ConditionPoisoned, Source: prefix + "spells/stinking-cloud"},
		{ID: "d", Condition: ConditionCharmed, Source: prefix + "spells/charm-person", Creator: "caster"},
	}}
	receipt, err := ResolveConditionEnd(before, ConditionEndEvent{Source: HealSource, Conditions: HealEndedConditions()})
	if err != nil || len(receipt.Ended) != 3 || len(receipt.After.Instances) != 1 || receipt.After.Instances[0].Condition != ConditionCharmed {
		t.Fatalf("receipt: %+v %v", receipt, err)
	}
	if _, err := ResolveConditionEnd(before, ConditionEndEvent{Source: HealSource, Conditions: []string{ConditionCharmed}}); err == nil {
		t.Error("Heal does not end Charmed")
	}
}

func TestCoverageEffectsAreListedForTheirDuration(t *testing.T) {
	want := map[string]int{
		ComprehendLanguagesSpell: 3600, SpeakWithAnimalsSpell: 600, SeeInvisibilitySpell: 3600,
		TonguesSpell: 3600, TrueSeeingSpell: 3600, JumpSpell: 60, TelepathicBondSpell: 3600,
	}
	if len(coverageCapabilities) != len(want) {
		t.Fatalf("%d labels for %d spells", len(coverageCapabilities), len(want))
	}
	for spell, seconds := range want {
		if !CoverageEffectSpell(spell) || !IsRangerSpell(spell) || RangerEffectSeconds(spell) != seconds {
			t.Errorf("%s: %v %d", spell, CoverageEffectSpell(spell), RangerEffectSeconds(spell))
		}
		effect := RangerEffect{Spell: spell, CastID: "cast", CasterID: "caster", Potency: RangerEffectPotency(spell), StartedAt: 100, ExpiresAt: 100 + seconds}
		listed := func(recipient string, now int) bool {
			sheet := &CharacterSheet{}
			ApplyRangerEffects(sheet, []RangerEffect{effect}, recipient, now)
			return slices.ContainsFunc(sheet.Capabilities, func(c Capability) bool {
				return c.ID == spell && c.SourceID == SourceID(spell) && c.Label != "" && c.Playable == (spell == JumpSpell)
			})
		}
		// It is listed from the cast to the end of its span.
		if !listed("me", 100) || !listed("me", 100+seconds-1) || listed("me", 100+seconds) || listed("me", 99) {
			t.Errorf("%s: wrong span", spell)
		}
		if !effect.valid() {
			t.Errorf("%s: its own effect is not valid", spell)
		}
		effect.ExpiresAt++
		if effect.valid() {
			t.Errorf("%s: an effect of the wrong length is valid", spell)
		}
	}
	if RangerEffectPotency(JumpSpell) != 30 || RangerEffectPotency(TrueSeeingSpell) != 120 {
		t.Error("Jump's 30 feet and True Seeing's 120 feet are the potencies")
	}
	if JumpTargets(1) != 1 || JumpTargets(4) != 4 {
		t.Error("Jump touches one more creature for each slot level above 1")
	}
}
