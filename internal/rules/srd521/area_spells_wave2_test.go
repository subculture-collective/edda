package srd521

import (
	"strings"
	"testing"
)

func TestWaveTwoSpellContracts(t *testing.T) {
	for id, want := range map[string]struct {
		level         int
		concentration int
		rangeFeet     int
		material      string
	}{
		HoldPersonSpell:        {2, 60, 60, "a straight piece of iron"},
		WebSpell:               {2, 3600, 60, "a bit of spiderweb"},
		RayOfSicknessSpell:     {1, 0, 60, ""},
		StinkingCloudSpell:     {3, 60, 90, "a rotten egg"},
		FreedomOfMovementSpell: {4, 0, 5, "a leather strap"},
	} {
		s := circle(t, id)
		if !IsCircleSpell(id) || s.Level != want.level || s.Casting != CastingAction || s.Concentration != want.concentration || s.RangeFeet != want.rangeFeet || !s.Somatic || s.MaterialText != want.material || s.Costly {
			t.Errorf("%s: %+v", id, s)
		}
	}
	// One more target for each slot level above the spell's.
	for slot, want := range map[int]int{2: 1, 3: 2, 4: 3, 9: 8} {
		if got := HoldPersonTargets(slot); got != want {
			t.Errorf("Hold Person slot %d: %d targets, want %d", slot, got, want)
		}
	}
	for slot, want := range map[int]int{4: 1, 5: 2, 6: 3} {
		if got := FreedomOfMovementTargets(slot); got != want {
			t.Errorf("Freedom of Movement slot %d: %d targets, want %d", slot, got, want)
		}
	}
	for _, entry := range []string{"hold-person", "web", "ray-of-sickness", "stinking-cloud", "freedom-of-movement"} {
		if _, choice, ok := ParseCohortEntry(entry); !ok || choice != "" || circle(t, entry).ChoiceRequired() {
			t.Errorf("%s needs no choice", entry)
		}
	}
	// Stinking Cloud, like Fog Cloud, can be dispersed by a ruled strong wind.
	if _, _, ok := ParseCohortEntry("stinking-cloud:disperse"); !ok || !FollowUp(CohortDisperse) {
		t.Error("stinking-cloud:disperse refused")
	}
}

func TestZoneRules(t *testing.T) {
	for id, want := range map[string]struct {
		obscurement string
		difficult   bool
		triggers    []string
	}{
		FogCloudSpell:      {ObscurementHeavy, false, nil},
		StinkingCloudSpell: {ObscurementHeavy, false, []string{ZoneTurnStart}},
		SleetStormSpell:    {ObscurementHeavy, true, []string{ZoneEnters, ZoneTurnStart}},
		InsectPlagueSpell:  {ObscurementLight, true, []string{ZoneEnters, ZoneTurnEnd}},
		WebSpell:           {ObscurementLight, true, []string{ZoneEnters, ZoneTurnStart}},
	} {
		r, ok := ZoneRuleFor(id)
		if !ok || !ZoneSpell(id) || r.Obscurement != want.obscurement || r.Difficult != want.difficult {
			t.Errorf("%s: %+v", id, r)
		}
		for _, trigger := range []string{ZoneEnters, ZoneTurnStart, ZoneTurnEnd} {
			wanted := false
			for _, w := range want.triggers {
				wanted = wanted || w == trigger
			}
			if r.Forces(trigger) != wanted {
				t.Errorf("%s forces %s: %t", id, trigger, r.Forces(trigger))
			}
		}
	}
	if ZoneSpell(HoldPersonSpell) || ZoneSpell(FireballSpell) {
		t.Error("only the concentration areas are zones")
	}
}

func TestHeavyObscurementBlocksSight(t *testing.T) {
	seen := Combatant{ID: "a"}
	fogged := Combatant{ID: "b", Obscurement: ObscurementHeavy}
	hazy := Combatant{ID: "c", Obscurement: ObscurementLight}
	if !CanSee(seen, seen) || CanSee(seen, fogged) || !CanSee(seen, hazy) {
		t.Fatal("only a Heavily Obscured target can't be seen; a Lightly Obscured one can")
	}
	// A creature in the fog still sees out of it: the observer is not the
	// obscured one.
	if !CanSee(fogged, seen) {
		t.Error("the foggy creature sees its target")
	}
	// An attacker has Disadvantage against a target it can't see and
	// Advantage when it attacks from where it can't be seen, not both.
	into, err := ConditionAttack(seen, fogged, true, nil)
	if err != nil || len(into.Disadvantage) != 1 || into.Disadvantage[0] != TargetObscured || len(into.Advantage) != 0 {
		t.Fatalf("into the fog: %+v %v", into, err)
	}
	out, err := ConditionAttack(fogged, seen, true, nil)
	if err != nil || len(out.Advantage) != 1 || out.Advantage[0] != AttackerObscured || len(out.Disadvantage) != 0 {
		t.Fatalf("out of the fog: %+v %v", out, err)
	}
	if light, _ := ConditionAttack(seen, hazy, true, nil); len(light.Advantage)+len(light.Disadvantage) != 0 {
		t.Fatalf("Light obscurement changes no attack roll: %+v", light)
	}
	if both, _ := ConditionAttack(fogged, fogged, true, nil); len(both.Advantage) != 1 || len(both.Disadvantage) != 1 {
		t.Fatalf("each unseen by the other: %+v", both)
	}
	// A Blinded attacker already has its own Disadvantage; it is not counted twice.
	blind := Combatant{ID: "d", Conditions: Conditions{Instances: []ConditionInstance{{ID: "x", Condition: ConditionBlinded, Source: "srd-5.2.1:test"}}}}
	if f, _ := ConditionAttack(blind, fogged, true, nil); len(f.Disadvantage) != 1 || f.Disadvantage[0] != AttackerBlinded {
		t.Fatalf("Blinded: %+v", f)
	}
	if !strings.Contains(into.SourceIDs[0], "vision-and-light") {
		t.Errorf("source %v", into.SourceIDs)
	}
}

func TestStinkingCloudPoisonTakesNoActionOrBonusAction(t *testing.T) {
	stink := Conditions{Instances: []ConditionInstance{{ID: "s", Condition: ConditionPoisoned, Source: StinkingCloudSource}}}
	other := Conditions{Instances: []ConditionInstance{{ID: "p", Condition: ConditionPoisoned, Source: RayOfSicknessSource}}}
	if !stink.CantTakeActions() || other.CantTakeActions() || (Conditions{}).CantTakeActions() {
		t.Fatal("only Stinking Cloud's own poison takes the action and Bonus Action")
	}
	if reason := stink.UnavailableReason(false); !strings.Contains(reason, "Stinking Cloud") {
		t.Errorf("action: %q", reason)
	}
	// It may still move, and it is not Incapacitated, so a Reaction stays open.
	if stink.UnavailableReason(true) != "" || stink.IsIncapacitated() || stink.Effects().NoActions {
		t.Error("movement and Reactions stay open")
	}
	// An ordinary Poisoned condition only gives Disadvantage.
	if other.UnavailableReason(false) != "" {
		t.Error("Ray of Sickness's poison takes no action")
	}
	// Poisoned from either source gives the attacker Disadvantage.
	if f, _ := ConditionAttack(Combatant{ID: "a", Conditions: stink}, Combatant{ID: "b"}, true, nil); len(f.Disadvantage) != 1 || f.Disadvantage[0] != AttackerPoisoned {
		t.Errorf("Poisoned attacker: %+v", f)
	}
}

func TestRayOfSicknessAttack(t *testing.T) {
	sheet, err := Project(cohortStats(5, "[4,3,2,0,0,0,0,0,0]"), 5, 38, 38, 6500)
	if err != nil {
		t.Fatal(err)
	}
	ray := circle(t, RayOfSicknessSpell)
	// Proficiency 3 + Wisdom 3: d20 12 + 6 = 18 hits AC 18 for 2d8 poison (8 on each die here).
	hit, err := ResolveSlotSpellAttack(sheet, ray, 5, 1, 18, IncomingAttack{}, cohortFace(12))
	if err != nil || hit.Outcome != "hit" || len(hit.DamageDice) != 2 || hit.Damage != 16 || hit.DamageType != "poison" {
		t.Fatalf("slot 1: %+v %v", hit, err)
	}
	if up, _ := ResolveSlotSpellAttack(sheet, ray, 5, 3, 14, IncomingAttack{}, cohortFace(12)); len(up.DamageDice) != 4 || up.Damage != 32 {
		t.Fatalf("slot 3 adds 2d8: %+v", up)
	}
	if crit, _ := ResolveSlotSpellAttack(sheet, ray, 5, 2, 30, IncomingAttack{}, cohortFace(20)); crit.Outcome != "critical-hit" || len(crit.DamageDice) != 6 {
		t.Fatalf("a critical hit doubles every die: %+v", crit)
	}
	miss, _ := ResolveSlotSpellAttack(sheet, ray, 5, 1, 19, IncomingAttack{}, cohortFace(12))
	if miss.Outcome != "miss" || miss.Damage != 0 || len(miss.DamageDice) != 0 {
		t.Fatalf("a miss deals nothing: %+v", miss)
	}
	// A leveled spell needs its slot; a cantrip takes none.
	if _, err := ResolveSlotSpellAttack(sheet, ray, 5, 0, 10, IncomingAttack{}, cohortFace(8)); err == nil {
		t.Error("Ray of Sickness needs a slot")
	}
	if _, err := ResolveSlotSpellAttack(sheet, circle(t, FireBoltSpell), 5, 1, 10, IncomingAttack{}, cohortFace(8)); err == nil {
		t.Error("Fire Bolt takes no slot")
	}
}

func TestFreedomOfMovementEffect(t *testing.T) {
	stats := []byte(`{"srd521_freedom_of_movement":{"cast_id":"c","caster_id":"k","started_at":100,"expires_at":3700}}`)
	effect, err := DecodeFreedomOfMovement(stats)
	if err != nil || effect == nil {
		t.Fatalf("decode: %v", err)
	}
	for now, want := range map[int]bool{99: false, 100: true, 3699: true, 3700: false} {
		if effect.Live(now) != want {
			t.Errorf("live at %d: %t", now, !want)
		}
	}
	if none, err := DecodeFreedomOfMovement([]byte(`{}`)); err != nil || none != nil || none.Live(0) {
		t.Error("missing is none")
	}
	for _, bad := range []string{
		`{"srd521_freedom_of_movement":{"cast_id":"c","caster_id":"k","started_at":100,"expires_at":3000}}`,
		`{"srd521_freedom_of_movement":{"cast_id":"c","caster_id":"k","started_at":100,"expires_at":3700,"extra":1}}`,
		`{"srd521_freedom_of_movement":{"caster_id":"k","started_at":100,"expires_at":3700}}`,
	} {
		if _, err := DecodeFreedomOfMovement([]byte(bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	// Only a spell is a magical effect; only Paralyzed and Restrained are blocked.
	if !MagicalSource(HoldPersonSource) || !MagicalSource(WebSource) || MagicalSource("srd-5.2.1:content/monsters/giant-spider") || MagicalSource("srd-5.2.1:content/rules-glossary/unarmed-strike") {
		t.Error("magical sources")
	}
	for condition, want := range map[string]bool{ConditionParalyzed: true, ConditionRestrained: true, ConditionPoisoned: false, ConditionStunned: false, ConditionGrappled: false} {
		if FreedomBlocks(condition) != want {
			t.Errorf("%s blocked: %t", condition, !want)
		}
	}
}
