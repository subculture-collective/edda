package srd521

import (
	"slices"
	"testing"
)

func TestCoverage2SpellsMatchTheirSourceRecords(t *testing.T) {
	pinned := coveragePinned(t)
	for _, s := range coverage2Spells() {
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
		for _, class := range r.Lists {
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

func TestGuidingBoltIsARangedRadiantSpellAttack(t *testing.T) {
	attack, ok := AttackSpellByID(GuidingBoltSpell)
	if !ok || !attack.Ranged || attack.Type != "radiant" || attack.Sides != 6 || attack.Dice != 4 || !IsCircleSpell(GuidingBoltSpell) {
		t.Fatalf("Guiding Bolt: %+v", attack)
	}
	// 4d6, and one more d6 for each slot level above 1; a hit doubles on a Critical Hit.
	spell, _ := CohortSpellByID(GuidingBoltSpell)
	sheet := arcaneWizard(t, 5, &WizardSpellbook{Cantrips: []string{FireBoltSpell, RayOfFrostSpell, AcidSplashSpell, ShockingGraspSpell}, Book: []string{AcidArrowSpell}, Prepared: []string{AcidArrowSpell}}).sheet()
	for slot, count := range map[int]int{1: 4, 3: 6, 9: 12} {
		got, err := ResolveSlotSpellAttack(sheet, spell, 5, slot, 10, IncomingAttack{}, &waveDice{faces: []int{15, 3}})
		if err != nil || got.Outcome != "hit" || len(got.DamageDice) != count || got.Damage != 3*count || got.DamageType != "radiant" {
			t.Errorf("slot %d: %+v %v", slot, got, err)
		}
	}
	crit, err := ResolveSlotSpellAttack(sheet, spell, 5, 1, 10, IncomingAttack{}, &waveDice{faces: []int{20, 3}})
	if err != nil || crit.Outcome != "critical-hit" || len(crit.DamageDice) != 8 {
		t.Errorf("critical hit: %+v %v", crit, err)
	}
}

func TestFaerieFireIsADexteritySaveCubeWithoutDamage(t *testing.T) {
	area, ok := AreaSpellByID(FaerieFireSpell)
	if !ok || area.Shape != "cube" || area.SizeFeet != 20 || area.Ability != "dexterity" || !area.Exposed || len(area.Damage) != 0 || area.Condition != "" {
		t.Fatalf("Faerie Fire: %+v", area)
	}
	if ZoneSpell(FaerieFireSpell) || !IsCircleSpell(FaerieFireSpell) {
		t.Error("Faerie Fire is an area spell that holds no zone")
	}
}

func TestSightSpellsGiveSheetSenses(t *testing.T) {
	apply := func(spell string, now int) []SheetSense {
		sheet := &CharacterSheet{Senses: []SheetSense{{ID: "darkvision", Feet: 60}}}
		effect := RangerEffect{Spell: spell, CastID: "cast", CasterID: "me", Potency: RangerEffectPotency(spell), StartedAt: 100, ExpiresAt: 100 + RangerEffectSeconds(spell)}
		ApplyRangerEffects(sheet, []RangerEffect{effect}, "me", now)
		return sheet.Senses
	}
	has := func(senses []SheetSense, id string, feet int) bool {
		return slices.ContainsFunc(senses, func(s SheetSense) bool { return s.ID == id && s.Feet == feet })
	}
	if got := apply(TrueSeeingSpell, 100); !has(got, TruesightSense, 120) || !has(got, "darkvision", 60) {
		t.Errorf("True Seeing: %+v", got)
	}
	if got := apply(TrueSeeingSpell, 100+3600); has(got, TruesightSense, 120) {
		t.Errorf("True Seeing outlived its hour: %+v", got)
	}
	if got := apply(SeeInvisibilitySpell, 100); !has(got, SeeInvisibilitySense, 0) {
		t.Errorf("See Invisibility: %+v", got)
	}
	if got := apply(JumpSpell, 100); has(got, SeeInvisibilitySense, 0) || has(got, TruesightSense, 30) {
		t.Errorf("Jump gives no sense: %+v", got)
	}
}
