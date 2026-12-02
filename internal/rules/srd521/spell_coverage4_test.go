package srd521

import "testing"

func TestCoverage4SpellsMatchTheirSourceRecords(t *testing.T) {
	pinned := coveragePinned(t)
	for _, s := range coverage4Spells() {
		r, ok := pinned[s.ID]
		if !ok {
			t.Fatalf("%s has no pinned record", s.ID)
		}
		casting := map[string]string{"action": CastingAction, "bonus-action": CastingBonusAction, "1-minute": CastingMinute, "reaction": "reaction"}[r.CastingTime]
		cost := r.Components.Material != nil && r.Components.Material.CostCP != nil && *r.Components.Material.CostCP > 0
		if s.Label != r.Name || s.Level != r.Level || s.Casting != casting || s.Ritual != *r.Ritual || (s.Concentration > 0) != *r.Concentration || s.Somatic != *r.Components.Somatic || s.NoVerbal == *r.Components.Verbal || (s.MaterialText != "") != (r.Components.Material != nil) || s.Costly != cost {
			t.Errorf("%s: %+v does not match its record", s.ID, s)
		}
		if r.Concentration != nil && *r.Concentration && s.Concentration != r.DurationSeconds {
			t.Errorf("%s: concentration %d, record %d", s.ID, s.Concentration, r.DurationSeconds)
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

func TestStarryWispIsARangedRadiantSpellAttackThatScalesByTier(t *testing.T) {
	attack, ok := AttackSpellByID(StarryWispSpell)
	if !ok || !attack.Ranged || attack.Type != "radiant" || attack.Sides != 8 || attack.Dice != 0 || !IsCircleSpell(StarryWispSpell) {
		t.Fatalf("Starry Wisp: %+v", attack)
	}
	spell, _ := CohortSpellByID(StarryWispSpell)
	cantrips := []string{FireBoltSpell, RayOfFrostSpell, AcidSplashSpell, ShockingGraspSpell, ChillTouchSpell}
	for level, dice := range map[int]int{1: 1, 5: 2, 11: 3, 17: 4} {
		known := map[int]int{1: 3, 5: 4, 11: 5, 17: 5}[level]
		sheet := arcaneWizard(t, level, &WizardSpellbook{Cantrips: cantrips[:known], Book: []string{MagicMissileSpell}, Prepared: []string{MagicMissileSpell}}).sheet()
		got, err := ResolveSlotSpellAttack(sheet, spell, level, 0, 10, IncomingAttack{}, &waveDice{faces: []int{15, 3}})
		if err != nil || got.Outcome != "hit" || len(got.DamageDice) != dice || got.DamageType != "radiant" {
			t.Errorf("level %d: %+v %v", level, got, err)
		}
	}
}

func TestIceKnifeIsAnAttackAndABurstOfCold(t *testing.T) {
	attack, ok := AttackSpellByID(IceKnifeSpell)
	if !ok || !attack.Ranged || attack.Type != "piercing" || attack.Sides != 10 || attack.Dice != 1 || !attack.Fixed || !IsCircleSpell(IceKnifeSpell) {
		t.Fatalf("Ice Knife attack: %+v", attack)
	}
	area, ok := AreaSpellByID(IceKnifeSpell)
	if !ok || area.Shape != "sphere" || area.SizeFeet != 5 || area.Ability != "dexterity" || area.HalfOnSave || len(area.Damage) != 1 || area.Damage[0] != (DamageDice{"cold", 2, 6}) {
		t.Fatalf("Ice Knife burst: %+v", area)
	}
	// The burst is 2d6 Cold, 1d6 more for each slot level above 1; the attack
	// stays 1d10 Piercing whatever the slot.
	spell, _ := CohortSpellByID(IceKnifeSpell)
	for slot, count := range map[int]int{1: 2, 3: 4, 9: 10} {
		rolls, err := RollAreaDamage(spell, 11, slot, &waveDice{faces: []int{3}})
		if err != nil || len(rolls) != 1 || len(rolls[0].Dice) != count || rolls[0].Type != "cold" {
			t.Errorf("slot %d: %+v %v", slot, rolls, err)
		}
	}
	sheet := arcaneWizard(t, 5, &WizardSpellbook{Cantrips: []string{FireBoltSpell, RayOfFrostSpell, AcidSplashSpell, ShockingGraspSpell}, Book: []string{MagicMissileSpell, AcidArrowSpell}, Prepared: []string{MagicMissileSpell, AcidArrowSpell}}).sheet()
	for _, slot := range []int{1, 3} {
		got, err := ResolveSlotSpellAttack(sheet, spell, 5, slot, 10, IncomingAttack{}, &waveDice{faces: []int{15, 3}})
		if err != nil || got.Outcome != "hit" || len(got.DamageDice) != 1 || got.DamageType != "piercing" {
			t.Errorf("slot %d attack: %+v %v", slot, got, err)
		}
	}
}

func TestFlameBladeIsAMeleeSpellAttackThatAddsTheModifier(t *testing.T) {
	attack, ok := AttackSpellByID(FlameBladeSpell)
	if !ok || attack.Ranged || attack.Type != "fire" || attack.Sides != 6 || attack.Dice != 3 || !attack.AddModifier || IsCircleSpell(FlameBladeSpell) || !IsCoverage4Spell(FlameBladeSpell) || !IsRepeatSpell(FlameBladeSpell) {
		t.Fatalf("Flame Blade: %+v", attack)
	}
	spell, _ := CohortSpellByID(FlameBladeSpell)
	if CohortRange(spell, 5) != 5 || spell.CastingFor(CohortRepeat) != CastingAction || spell.CastingFor(CohortReinvoke) != CastingBonusAction || !FollowUp(CohortRelease) || !FollowUp(CohortReinvoke) || spell.NeedsComponents(CohortRepeat) {
		t.Errorf("Flame Blade casting: %+v", spell)
	}
	sheet := arcaneWizard(t, 5, &WizardSpellbook{Cantrips: []string{FireBoltSpell, RayOfFrostSpell, AcidSplashSpell, ShockingGraspSpell}, Book: []string{MagicMissileSpell, AcidArrowSpell}, Prepared: []string{MagicMissileSpell, AcidArrowSpell}}).sheet()
	modifier := sheet.Spellcasting.Modifier.Value
	// 3d6 plus the modifier, one more d6 for each slot level above 2; a
	// Critical Hit doubles the dice and not the modifier.
	for slot, count := range map[int]int{2: 3, 3: 4, 9: 10} {
		got, err := ResolveSlotSpellAttack(sheet, spell, 5, slot, 10, IncomingAttack{}, &waveDice{faces: []int{15, 3}})
		if err != nil || got.Outcome != "hit" || len(got.DamageDice) != count || got.Damage != 3*count+modifier || got.SpellModifier != modifier || got.DamageType != "fire" {
			t.Errorf("slot %d: %+v %v", slot, got, err)
		}
	}
	crit, err := ResolveSlotSpellAttack(sheet, spell, 5, 2, 10, IncomingAttack{}, &waveDice{faces: []int{20, 3}})
	if err != nil || crit.Outcome != "critical-hit" || len(crit.DamageDice) != 6 || crit.Damage != 18+modifier {
		t.Errorf("critical hit: %+v %v", crit, err)
	}
	if got := coverage4Choices(FlameBladeSpell); len(got) != 3 {
		t.Errorf("choices: %+v", got)
	}
}

func TestMeteorSwarmAndFireStormAreDexteritySaveBursts(t *testing.T) {
	meteor, ok := AreaSpellByID(MeteorSwarmSpell)
	if !ok || meteor.Shape != "sphere" || meteor.SizeFeet != 40 || meteor.Ability != "dexterity" || !meteor.HalfOnSave || !meteor.Fixed || !meteor.Ignites || !meteor.Objects || len(meteor.Damage) != 2 || meteor.Damage[0] != (DamageDice{"fire", 20, 6}) || meteor.Damage[1] != (DamageDice{"bludgeoning", 20, 6}) {
		t.Fatalf("Meteor Swarm: %+v", meteor)
	}
	storm, ok := AreaSpellByID(FireStormSpell)
	if !ok || storm.Shape != "cube" || !storm.UpTo || storm.SizeFeet != 100 || storm.Ability != "dexterity" || !storm.HalfOnSave || !storm.Fixed || !storm.Ignites || !storm.Objects || len(storm.Damage) != 1 || storm.Damage[0] != (DamageDice{"fire", 7, 10}) {
		t.Fatalf("Fire Storm: %+v", storm)
	}
	// Ten 10-foot cubes laid end to end are at most 100 feet; the ruling's size
	// is one to ten cubes.
	for size, want := range map[int]bool{0: false, 10: true, 100: true, 110: false} {
		if storm.AllowsSize(size, 7, 7) != want {
			t.Errorf("Fire Storm size %d: want %v", size, want)
		}
	}
	// A higher slot adds nothing to either.
	for _, id := range []string{MeteorSwarmSpell, FireStormSpell} {
		spell, _ := CohortSpellByID(id)
		first, err := RollAreaDamage(spell, 17, spell.Level, &waveDice{faces: []int{3}})
		if err != nil {
			t.Fatal(err)
		}
		if id == FireStormSpell {
			up, err := RollAreaDamage(spell, 17, 9, &waveDice{faces: []int{3}})
			if err != nil || len(up[0].Dice) != len(first[0].Dice) || up[0].Total != first[0].Total {
				t.Errorf("%s with a higher slot: %+v %v", id, up, err)
			}
		}
		if id == MeteorSwarmSpell && (len(first) != 2 || len(first[0].Dice) != 20 || len(first[1].Dice) != 20) {
			t.Errorf("Meteor Swarm dice: %+v", first)
		}
	}
}

func TestWeirdIsAWisdomSaveSphereThatFrightens(t *testing.T) {
	area, ok := AreaSpellByID(WeirdSpell)
	if !ok || area.Shape != "sphere" || area.SizeFeet != 30 || area.Ability != "wisdom" || !area.HalfOnSave || !area.Fixed || area.Effect != EffectWeird || len(area.Damage) != 1 || area.Damage[0] != (DamageDice{"psychic", 10, 10}) {
		t.Fatalf("Weird: %+v", area)
	}
	if ZoneSpell(WeirdSpell) || !IsCircleSpell(WeirdSpell) || WeirdRepeatDice != 5 || WeirdRepeatSides != 10 {
		t.Error("Weird holds no zone; its repeated damage is 5d10")
	}
	spell, _ := CohortSpellByID(WeirdSpell)
	rolls, err := RollAreaDamage(spell, 17, 9, &waveDice{faces: []int{4}})
	if err != nil || len(rolls[0].Dice) != 10 || rolls[0].Total != 40 {
		t.Errorf("damage: %+v %v", rolls, err)
	}
}

func TestGreaseAndZoneOfTruthAreTimedZonesWithoutConcentration(t *testing.T) {
	grease, ok := AreaSpellByID(GreaseSpell)
	if !ok || grease.Shape != "square" || grease.SizeFeet != 10 || grease.Ability != "dexterity" || grease.Effect != EffectGrease || len(grease.Damage) != 0 {
		t.Fatalf("Grease: %+v", grease)
	}
	truth, ok := AreaSpellByID(ZoneOfTruthSpell)
	if !ok || truth.Shape != "sphere" || truth.SizeFeet != 15 || truth.Ability != "charisma" || truth.Effect != EffectTruth {
		t.Fatalf("Zone of Truth: %+v", truth)
	}
	for _, id := range []string{GreaseSpell, ZoneOfTruthSpell} {
		spell, _ := CohortSpellByID(id)
		if !ZoneSpell(id) || spell.Concentration != 0 || !IsCircleSpell(id) {
			t.Errorf("%s: a zone no Concentration owns", id)
		}
	}
	g, _ := ZoneRuleFor(GreaseSpell)
	if !g.Difficult || !g.Forces(ZoneEnters) || !g.Forces(ZoneTurnEnd) || g.Forces(ZoneTurnStart) || g.Obscurement != "" {
		t.Errorf("Grease rule: %+v", g)
	}
	z, _ := ZoneRuleFor(ZoneOfTruthSpell)
	if z.Difficult || !z.Forces(ZoneEnters) || !z.Forces(ZoneTurnStart) || z.Forces(ZoneTurnEnd) {
		t.Errorf("Zone of Truth rule: %+v", z)
	}
	if GreaseSeconds != 60 || ZoneOfTruthSeconds != 600 {
		t.Error("Grease lasts 1 minute and Zone of Truth 10 minutes")
	}
}

func TestFeatherFallLandsTheFallerWithoutDamage(t *testing.T) {
	spell, ok := CohortSpellByID(FeatherFallSpell)
	if !ok || spell.Casting != CastingReaction || spell.Level != 1 || spell.MaxTargets != 5 || spell.RangeFeet != 60 || spell.Concentration != 0 || !IsCoverage4Spell(FeatherFallSpell) {
		t.Fatalf("Feather Fall: %+v", spell)
	}
	// 60 feet each round for the 10 rounds of the minute.
	if FeatherFallMaxFeet != 600 || !FeatherFallCovers(600) || FeatherFallCovers(601) {
		t.Errorf("a fall of up to %d feet lands before the minute ends", FeatherFallMaxFeet)
	}
	r, err := ResolveFall(Fall{HeightFeet: 200, Landing: FallSolid, HP: 30, FeatherFall: true}, &waveDice{faces: []int{6}})
	if err != nil || !r.FeatherFall || r.Damage != 0 || len(r.Dice) != 0 || r.HPAfter != 30 || r.ProneAfter || r.DiceCount != 20 {
		t.Fatalf("a soft landing: %+v %v", r, err)
	}
	// Already Prone stays Prone; a fall that outlasts the spell, or that joins
	// another reduction, isn't softened.
	if r, err := ResolveFall(Fall{HeightFeet: 20, Landing: FallSolid, HP: 30, ProneBefore: true, FeatherFall: true}, &waveDice{faces: []int{6}}); err != nil || !r.ProneAfter {
		t.Errorf("Prone before: %+v %v", r, err)
	}
	for _, f := range []Fall{{HeightFeet: 601, Landing: FallSolid, HP: 30, FeatherFall: true}, {HeightFeet: 50, Landing: FallSolid, HP: 30, FeatherFall: true, SlowFall: 10}} {
		if _, err := ResolveFall(f, &waveDice{faces: []int{6}}); err == nil {
			t.Errorf("%+v was softened", f)
		}
	}
	effect := FeatherFallEffect{CastID: "cast", CasterID: "me", StartedAt: 100, ExpiresAt: 160}
	if !effect.Live(100) || !effect.Live(159) || effect.Live(160) || effect.Live(99) || (&FeatherFallEffect{CastID: "cast", CasterID: "me", StartedAt: 100, ExpiresAt: 400}).Live(150) {
		t.Error("the effect lasts exactly 1 minute")
	}
	stats := []byte(`{"srd521_feather_fall":{"cast_id":"cast","caster_id":"me","started_at":100,"expires_at":160}}`)
	if got, err := DecodeFeatherFall(stats); err != nil || got == nil || !got.Live(120) {
		t.Errorf("decode: %+v %v", got, err)
	}
	if _, err := DecodeFeatherFall([]byte(`{"srd521_feather_fall":{"cast_id":"cast","extra":1}}`)); err == nil {
		t.Error("an unknown field was read")
	}
	if got, err := DecodeFeatherFall([]byte(`{}`)); got != nil || err != nil {
		t.Errorf("none: %+v %v", got, err)
	}
}
