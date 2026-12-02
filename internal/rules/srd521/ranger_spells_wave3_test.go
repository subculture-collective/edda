package srd521

import (
	"slices"
	"testing"
)

func TestEnsnaringStrikeRules(t *testing.T) {
	spell, ok := CohortSpellByID(EnsnaringStrikeSpell)
	if !ok || !IsRangerSpell(EnsnaringStrikeSpell) || spell.Level != 1 || spell.Casting != CastingBonusAction || spell.Concentration != 60 || spell.Somatic || spell.MaterialText != "" {
		t.Fatalf("spell: %+v %t", spell, ok)
	}
	if RangerSpellAccess(EnsnaringStrikeSpell, false) != nil {
		t.Fatal("a Ranger spell")
	}
	// One d6 for each slot level, from level 1.
	for slot, want := range map[int]int{1: 1, 2: 2, 5: 5} {
		rolls, total, err := RollEnsnaring(slot, &zeroFaces{3, 3, 3, 3, 3})
		if err != nil || len(rolls) != want || total != 3*want || EnsnaringDice(slot) != want {
			t.Errorf("slot %d: %v %d %v", slot, rolls, total, err)
		}
	}
	if _, _, err := RollEnsnaring(0, &zeroFaces{}); err == nil {
		t.Error("slot 0")
	}
	// A weapon hit, melee or ranged: never an Unarmed Strike.
	if !EnsnaringTriggerKind(StrikeMeleeWeapon) || !EnsnaringTriggerKind(StrikeRangedWeapon) || EnsnaringTriggerKind(StrikeUnarmed) || EnsnaringTriggerKind("") {
		t.Fatal("trigger kinds")
	}
	// Large or larger saves with Advantage.
	for size, want := range map[string]bool{"tiny": false, "small": false, "medium": false, "large": true, "huge": true, "gargantuan": true, "": false} {
		if EnsnaringAdvantage(size) != want {
			t.Errorf("%q", size)
		}
	}
	if EnsnaringInstanceID("c1") == EnsnaringInstanceID("c2") {
		t.Fatal("instance IDs")
	}
}

func TestRangerCastsEnsnaringStrikeAndShillelagh(t *testing.T) {
	// Level 5, Wisdom 16: slots 4 and 2.
	stats := rangerCohortStats(`["ensnaring-strike","hunters-mark"]`, "[4,2,0,0,0,0,0,0,0]", false)
	sheet, err := Project(stats, 5, 44, 44, 6500)
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, s := range sheet.Spellcasting.Spells {
		if s.ID == EnsnaringStrikeSpell {
			found = true
			if !slices.Equal(s.Components, []string{"verbal"}) || !slices.Equal(s.SlotLevels, []int{1, 2}) {
				t.Fatalf("Ensnaring Strike: %+v", s)
			}
		}
	}
	if !found {
		t.Fatal("not listed")
	}
	// Shillelagh is a Druid cantrip: Druidic Warrior only.
	if _, err := Project(rangerCohortStats(`["shillelagh"]`, "[4,2,0,0,0,0,0,0,0]", false), 5, 44, 44, 6500); err == nil {
		t.Fatal("Shillelagh without Druidic Warrior")
	}
	druid, err := Project(rangerCohortStats(`["shillelagh"]`, "[4,2,0,0,0,0,0,0,0]", true), 5, 44, 44, 6500)
	if err != nil {
		t.Fatal(err)
	}
	if s := druid.Spellcasting.Spells[0]; s.ID != ShillelaghSpell || !slices.Equal(s.Components, []string{"verbal", "somatic", "material (mistletoe)"}) || len(s.SlotLevels) != 0 {
		t.Fatalf("Shillelagh: %+v", s)
	}
	if spell, _ := CohortSpellByID(ShillelaghSpell); spell.Level != 0 || spell.Casting != CastingBonusAction || spell.Concentration != 0 {
		t.Fatalf("spell: %+v", spell)
	}
}

func TestShillelaghChangesTheAttack(t *testing.T) {
	for level, want := range map[int][2]int{1: {1, 8}, 4: {1, 8}, 5: {1, 10}, 10: {1, 10}, 11: {1, 12}, 16: {1, 12}, 17: {2, 6}, 20: {2, 6}} {
		if dice, sides := ShillelaghDie(level); [2]int{dice, sides} != want {
			t.Errorf("level %d: %dd%d", level, dice, sides)
		}
	}
	if !ShillelaghWeapon("club") || !ShillelaghWeapon("quarterstaff") || ShillelaghWeapon("longsword") || ShillelaghWeapon("greatclub") {
		t.Fatal("weapons")
	}
	effect := &ShillelaghEffect{CastID: "c", CasterID: "p", StartedAt: 100, ExpiresAt: 160}
	if effect.Live(99) || !effect.Live(100) || !effect.Live(159) || effect.Live(160) || (*ShillelaghEffect)(nil).Live(100) || (&ShillelaghEffect{CastID: "c", CasterID: "p", StartedAt: 100, ExpiresAt: 200}).Live(100) {
		t.Fatal("span")
	}

	// A level 5 Ranger, Wisdom 16 (+3), Strength 10 (+0), Proficiency +3.
	sheet, err := Project(rangerCohortStats(`["hunters-mark"]`, "[4,2,0,0,0,0,0,0,0]", false), 5, 44, 44, 6500)
	if err != nil {
		t.Fatal(err)
	}
	if ShillelaghAbility(sheet) != "wisdom" {
		t.Fatalf("ability %q", ShillelaghAbility(sheet))
	}
	club := mustWeapon(t, "club") // 1d4 Bludgeoning, Simple
	// Without the spell: d20 12 + 0 + 3 = 15 hits AC 14; d4 of 3 + 0.
	plain, err := ResolveWeaponAttack(sheet, club, 14, IncomingAttack{}, &zeroFaces{12, 3})
	if err != nil || plain.Total != 15 || plain.Damage != 3 || plain.DamageType != "bludgeoning" {
		t.Fatalf("plain: %+v %v", plain, err)
	}
	// With it: Wisdom +3 on the roll and the damage, a d10 at level 5.
	facts := IncomingAttack{SpellAbility: ShillelaghAbility(sheet)}
	r, err := ResolveWeaponAttack(sheet, ShillelaghAttack(club, 5, false), 14, facts, &zeroFaces{12, 7})
	if err != nil || r.Total != 18 || r.Damage != 10 || r.DamageType != "bludgeoning" || len(r.DamageDice) != 1 {
		t.Fatalf("shillelagh: %+v %v", r, err)
	}
	if !hasTerm(r.Modifier, prefix+"character/ability-modifiers") || len(r.Modifier.Derivation) == 0 || r.Modifier.Derivation[0].Label != "Wisdom" {
		t.Fatalf("modifier: %+v", r.Modifier)
	}
	// Force on request; a Critical Hit doubles the die; the Quarterstaff's own
	// d6 is replaced too.
	staff := ShillelaghAttack(mustWeapon(t, "quarterstaff"), 17, true)
	if staff.Damage.Dice != 2 || staff.Damage.Sides != 6 || staff.Damage.Type != "force" {
		t.Fatalf("staff: %+v", staff.Damage)
	}
	crit, err := ResolveWeaponAttack(sheet, ShillelaghAttack(club, 5, true), 14, facts, &zeroFaces{20, 4, 5})
	if err != nil || crit.Outcome != "critical-hit" || len(crit.DamageDice) != 2 || crit.Damage != 4+5+3 || crit.DamageType != "force" {
		t.Fatalf("critical: %+v %v", crit, err)
	}
	// Strength as good as the spellcasting ability leaves the weapon alone.
	strong := *sheet
	strong.Abilities = map[string]Ability{}
	for k, v := range sheet.Abilities {
		strong.Abilities[k] = v
	}
	strong.Abilities["strength"] = sheet.Abilities["wisdom"]
	if ShillelaghAbility(&strong) != "" || ShillelaghAbility(nil) != "" {
		t.Fatal("equal Strength")
	}
}
