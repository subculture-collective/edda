package srd521

import (
	"slices"
	"testing"
)

// furyDruid is an entitled Druid of this level and Wisdom with the Elemental
// Fury option; wisdom is the score.
func furyDruid(t *testing.T, level, wisdom int, option string, spells ...string) *featureBuild {
	t.Helper()
	g := druidCaster(resourceBuild(t, "druid", level, 10), spells...)
	g.build.Abilities["wisdom"] = wisdom
	g.build.Features.ElementalFury = option
	return g
}

func TestElementalFuryOptionNeedsALevelSevenDruid(t *testing.T) {
	for name, tc := range map[string]struct {
		class  string
		level  int
		option string
		ok     bool
	}{
		"potent at 7":         {"druid", 7, ElementalFuryPotent, true},
		"primal at 7":         {"druid", 7, ElementalFuryPrimal, true},
		"none at 7":           {"druid", 7, "", true},
		"level 6":             {"druid", 6, ElementalFuryPotent, false},
		"an unknown option":   {"druid", 7, "divine-strike", false},
		"a Cleric's":          {"cleric", 7, ElementalFuryPotent, false},
		"improved is a level": {"druid", 15, ElementalFuryPrimal, true},
	} {
		f := resourceBuild(t, tc.class, tc.level, 10)
		f.build.Features.ElementalFury = tc.option
		if _, err := f.project(); (err == nil) != tc.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
	potent, primal := furyDruid(t, 7, 16, ElementalFuryPotent).sheet(), furyDruid(t, 7, 16, ElementalFuryPrimal).sheet()
	if !HasFeature(potent, FeaturePotentSpellcasting) || HasFeature(potent, FeaturePrimalStrike) || !HasFeature(primal, FeaturePrimalStrike) || HasFeature(primal, FeaturePotentSpellcasting) {
		t.Fatal("exactly one option")
	}
}

// #656: Potent Spellcasting adds the Wisdom modifier to a Druid cantrip's
// damage only.
func TestPotentSpellcastingAddsWisdomToDruidCantripDamageOnly(t *testing.T) {
	g := furyDruid(t, 7, 18, ElementalFuryPotent, ProduceFlameSpell, PoisonSpraySpell, CureWoundsSpell)
	sheet := g.sheet()
	// Wisdom 18 is +4. A Druid cantrip gets it; a leveled spell, healing and
	// another class's cantrip don't.
	for id, want := range map[string]int{ProduceFlameSpell: 4, PoisonSpraySpell: 4, CureWoundsSpell: 0, SacredFlameSpell: 0, MagicWeaponSpell: 0} {
		if got := PotentCantripBonus(sheet, circle(t, id)); got != want {
			t.Errorf("%s bonus %d, want %d", id, got, want)
		}
	}
	// Produce Flame hits for 2d8 at level 7 (Proficiency +3, Wisdom +4):
	// d20 12 + 7 = 19 hits AC 18. Dice 5 and 6 plus the +4.
	hit, err := ResolveSpellAttack(sheet, circle(t, ProduceFlameSpell), 7, 18, IncomingAttack{}, &waveDice{faces: []int{12, 5, 6}})
	if err != nil || hit.Outcome != "hit" || hit.Damage != 15 || hit.PotentSpellcasting != 4 || len(hit.DamageDice) != 2 {
		t.Fatalf("hit: %+v %v", hit, err)
	}
	// A Critical Hit doubles the dice and not the bonus.
	crit, _ := ResolveSpellAttack(sheet, circle(t, ProduceFlameSpell), 7, 30, IncomingAttack{}, &waveDice{faces: []int{20, 1, 2, 3, 4}})
	if crit.Outcome != "critical-hit" || crit.Damage != 10+4 || len(crit.DamageDice) != 4 {
		t.Fatalf("critical: %+v", crit)
	}
	// A miss deals nothing and gets nothing.
	miss, _ := ResolveSpellAttack(sheet, circle(t, ProduceFlameSpell), 7, 30, IncomingAttack{}, &waveDice{faces: []int{2, 5, 6}})
	if miss.Outcome != "miss" || miss.Damage != 0 || miss.PotentSpellcasting != 0 {
		t.Fatalf("miss: %+v", miss)
	}
	// A negative modifier is kept: Wisdom 6 is -2, and the damage never
	// falls below 0.
	weak := furyDruid(t, 7, 6, ElementalFuryPotent, ProduceFlameSpell).sheet()
	low, _ := ResolveSpellAttack(weak, circle(t, ProduceFlameSpell), 7, 5, IncomingAttack{}, &waveDice{faces: []int{15, 5, 6}})
	if low.PotentSpellcasting != -2 || low.Damage != 9 {
		t.Fatalf("negative: %+v", low)
	}
	floor, _ := ResolveSpellAttack(weak, circle(t, ProduceFlameSpell), 7, 5, IncomingAttack{}, &waveDice{faces: []int{15, 1, 1}})
	if floor.Damage != 0 {
		t.Fatalf("floor: %+v", floor)
	}
	// Without the option, at level 6, or with Primal Strike chosen, nothing.
	for name, other := range map[string]*CharacterSheet{
		"primal":   furyDruid(t, 7, 18, ElementalFuryPrimal, ProduceFlameSpell).sheet(),
		"no pick":  furyDruid(t, 7, 18, "", ProduceFlameSpell).sheet(),
		"level 6":  furyDruid(t, 6, 18, "", ProduceFlameSpell).sheet(),
		"a Cleric": resourceBuild(t, "cleric", 7, 10).sheet(),
	} {
		if PotentCantripBonus(other, circle(t, ProduceFlameSpell)) != 0 {
			t.Errorf("%s gets the bonus", name)
		}
	}
	// A Circle of the Land cantrip is a Druid spell for its Druid.
	land := druidCaster(circleBuild(t, 7, "arid"), ProduceFlameSpell)
	land.build.Abilities["wisdom"], land.build.Features.ElementalFury = 18, ElementalFuryPotent
	if got := PotentCantripBonus(land.sheet(), circle(t, FireBoltSpell)); got != 4 {
		t.Errorf("Circle Fire Bolt bonus %d", got)
	}
	if got := PotentCantripBonus(sheet, circle(t, FireBoltSpell)); got != 0 {
		t.Errorf("Fire Bolt without a land: %d", got)
	}
}

// #658: from level 15 a chosen Potent Spellcasting adds 300 feet to a Druid
// cantrip with a range of 10 feet or more.
func TestImprovedPotentSpellcastingLengthensDruidCantripRange(t *testing.T) {
	at := func(level int, option string) *CharacterSheet {
		return furyDruid(t, level, 16, option, ProduceFlameSpell, PoisonSpraySpell, SpareTheDyingSpell).sheet()
	}
	flame, spray, mending := circle(t, ProduceFlameSpell), circle(t, PoisonSpraySpell), circle(t, MendingSpell)
	if got := PotentRange(at(15, ElementalFuryPotent), spray, 30); got != 330 {
		t.Errorf("Poison Spray at 15: %d", got)
	}
	if got := PotentRange(at(15, ElementalFuryPotent), flame, 60); got != 360 {
		t.Errorf("Produce Flame at 15: %d", got)
	}
	// Level 14, the other option and no option keep the printed range.
	for name, sheet := range map[string]*CharacterSheet{"level 14": at(14, ElementalFuryPotent), "primal": at(15, ElementalFuryPrimal), "no pick": at(15, "")} {
		if got := PotentRange(sheet, spray, 30); got != 30 {
			t.Errorf("%s: %d", name, got)
		}
	}
	// A Touch or Self range (below 10 feet), a leveled spell and another class's
	// cantrip are unchanged; exactly 10 feet qualifies.
	sheet := at(15, ElementalFuryPotent)
	for _, c := range []struct {
		spell CohortSpell
		feet  int
		want  int
	}{{mending, 5, 5}, {mending, 0, 0}, {circle(t, CureWoundsSpell), 5, 5}, {circle(t, FireballSpell), 150, 150}, {circle(t, SacredFlameSpell), 60, 60}, {spray, 10, 310}, {spray, 9, 9}} {
		if got := PotentRange(sheet, c.spell, c.feet); got != c.want {
			t.Errorf("%s %d feet: %d, want %d", c.spell.ID, c.feet, got, c.want)
		}
	}
	// The Wisdom damage stays at 15, once.
	hit, _ := ResolveSpellAttack(sheet, circle(t, ProduceFlameSpell), 15, 5, IncomingAttack{}, &waveDice{faces: []int{15, 4, 4, 4}})
	if hit.PotentSpellcasting != 3 || hit.Damage != 12+3 {
		t.Fatalf("level 15 hit: %+v", hit)
	}
}

// #657, #659: Primal Strike adds 1d8 of a chosen type once per turn, 2d8 from
// level 15, never both.
func TestPrimalStrikeRollsOneOrTwoDiceOnAHit(t *testing.T) {
	seven, fifteen := furyDruid(t, 7, 12, ElementalFuryPrimal).sheet(), furyDruid(t, 15, 12, ElementalFuryPrimal).sheet()
	if PrimalStrikeDice(6) != 0 || PrimalStrikeDice(7) != 1 || PrimalStrikeDice(14) != 1 || PrimalStrikeDice(15) != 2 || PrimalStrikeDice(20) != 2 {
		t.Fatal("dice by level")
	}
	if PrimalStrikeReason(seven, true, true, false) != "" || PrimalStrikeReason(seven, false, true, false) == "" || PrimalStrikeReason(seven, true, false, false) == "" || PrimalStrikeReason(seven, true, true, true) == "" {
		t.Fatal("reasons")
	}
	if PrimalStrikeReason(furyDruid(t, 7, 12, ElementalFuryPotent).sheet(), true, true, false) == "" || PrimalStrikeReason(furyDruid(t, 7, 12, "").sheet(), true, true, false) == "" || PrimalStrikeReason(resourceBuild(t, "cleric", 7, 10).sheet(), true, true, false) == "" {
		t.Fatal("another option or class")
	}
	hit := &AttackReceipt{Outcome: "hit", Damage: 5}
	if err := ApplyPrimalStrike(seven, hit, "cold", &zeroFaces{6}); err != nil || hit.PrimalStrike.Damage != 6 || hit.Damage != 5 || hit.PrimalStrike.DamageType != "cold" || len(hit.PrimalStrike.Dice) != 1 {
		t.Fatalf("%+v %v", hit.PrimalStrike, err)
	}
	// Level 15 rolls 2d8 in place of the 1d8, never 3d8; a Critical Hit doubles.
	improved := &AttackReceipt{Outcome: "hit", Damage: 5}
	if err := ApplyPrimalStrike(fifteen, improved, "thunder", &zeroFaces{3, 5}); err != nil || len(improved.PrimalStrike.Dice) != 2 || improved.PrimalStrike.Damage != 8 || improved.Damage != 5 {
		t.Fatalf("level 15 hit: %+v %v", improved.PrimalStrike, err)
	}
	crit := &AttackReceipt{Outcome: "critical-hit"}
	if err := ApplyPrimalStrike(fifteen, crit, "lightning", &zeroFaces{1, 2, 3, 4}); err != nil || len(crit.PrimalStrike.Dice) != 4 || crit.PrimalStrike.Damage != 10 {
		t.Fatalf("critical: %+v %v", crit.PrimalStrike, err)
	}
	for _, bad := range []string{"acid", "radiant", "", "fire,cold"} {
		if ApplyPrimalStrike(seven, &AttackReceipt{Outcome: "hit"}, bad, &zeroFaces{1}) == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	// The weapon entry carries the type; the Wild Shape entry does too.
	if id, o, ok := ParseWeaponEntry("club+primal-fire"); !ok || id != "club" || o.Primal != "fire" {
		t.Errorf("weapon entry: %q %+v %t", id, o, ok)
	}
	for _, entry := range []string{"club+primal-acid", "club+primal-fire+primal-cold", "club+primal-"} {
		if _, _, ok := ParseWeaponEntry(entry); ok {
			t.Errorf("%q accepted", entry)
		}
	}
	if id, primal, ok := ParseWildShapeAttackEntry("attack:bite+primal-lightning"); !ok || id != "bite" || primal != "lightning" {
		t.Errorf("form entry: %q %q %t", id, primal, ok)
	}
	if id, primal, ok := ParseWildShapeAttackEntry("attack:bite"); !ok || id != "bite" || primal != "" {
		t.Errorf("plain form entry: %q %q %t", id, primal, ok)
	}
	// Knocking a creature out goes with either.
	for _, entry := range []string{"attack:bite+knock-out", "attack:bite+primal-fire+knock-out", "attack:bite+knock-out+primal-fire"} {
		if id, _, ok := ParseWildShapeAttackEntry(entry); !ok || id != "bite" || !KnockOutEntry(entry) {
			t.Errorf("%q: %q %t", entry, id, ok)
		}
	}
	for _, entry := range []string{"bite", "attack:", "attack:+knock-out", "attack:bite+knock-out+knock-out", "attack:bite+primal-acid", "attack:bite+divine-radiant", "attack:bite+primal-fire+primal-cold"} {
		if _, _, ok := ParseWildShapeAttackEntry(entry); ok {
			t.Errorf("%q accepted", entry)
		}
	}
	if !slices.Equal(PrimalStrikeTypes, []string{"cold", "fire", "lightning", "thunder"}) {
		t.Fatal("types")
	}
}
