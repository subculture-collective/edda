package srd521

import (
	"slices"
	"strings"
	"testing"
)

// #1191: a cast entry names its Metamagic options after "+"; Careful and
// Heightened Spell name creatures. Anything else spelled after "+" is not a
// cast entry.
func TestSplitMetamagicEntry(t *testing.T) {
	base, picks, ok := SplitMetamagicEntry("burning-hands+careful-spell=a,b+empowered-spell")
	if !ok || base != "burning-hands" || len(picks) != 2 || !slices.Equal(picks[0].Targets, []string{"a", "b"}) || picks[1].Option != "empowered-spell" || len(picks[1].Targets) != 0 {
		t.Fatalf("split: %q %+v %v", base, picks, ok)
	}
	if base, picks, ok := SplitMetamagicEntry("chromatic-orb:fire"); !ok || base != "chromatic-orb:fire" || len(picks) != 0 {
		t.Fatalf("no options: %q %+v %v", base, picks, ok)
	}
	if spell, choice, ok := ParseCohortEntry("chromatic-orb:fire+seeking-spell"); !ok || spell.ID != ChromaticOrbSpell || choice != "fire" {
		t.Fatalf("parse with options: %+v %q %v", spell, choice, ok)
	}
	for _, entry := range []string{
		"fire-bolt+", "fire-bolt+bogus-spell", "fire-bolt+seeking-spell+seeking-spell",
		"fire-bolt+distant-spell=a", "burning-hands+careful-spell=", "burning-hands+careful-spell=a,,b",
	} {
		if _, _, ok := SplitMetamagicEntry(entry); ok {
			t.Errorf("%q split", entry)
		}
		if _, _, ok := ParseCohortEntry(entry); ok {
			t.Errorf("%q parsed", entry)
		}
	}
}

// Each option is played only where the cast path rolls its effect.
func TestMetamagicPlayedOnTheCastPath(t *testing.T) {
	g, sheet := metamagicSorcerer(t, false, "careful-spell", "heightened-spell", "empowered-spell", "seeking-spell")
	for _, c := range []struct {
		option, spell string
		played        bool
	}{
		{"careful-spell", FireballSpell, true},
		{"heightened-spell", BurningHandsSpell, true},
		{"empowered-spell", FireballSpell, true},
		{"empowered-spell", FireBoltSpell, true},
		{"seeking-spell", ScorchingRaySpell, true},
		// A save spell the area resolver does not roll, and an attack with
		// an area beside it.
		{"careful-spell", DisintegrateSpell, false},
		{"heightened-spell", DisintegrateSpell, false},
		{"seeking-spell", IceKnifeSpell, false},
		{"empowered-spell", IceKnifeSpell, false},
	} {
		p, err := PlanMetamagic(&g.build, sheet, []string{c.option}, MetamagicCast{Spell: circle(t, c.spell)})
		if (err == nil) != c.played {
			t.Errorf("%s on %s: %+v %v", c.option, c.spell, p, err)
		}
		if !c.played && err != nil && !strings.Contains(err.Error(), "not played on this spell's cast") && !strings.Contains(err.Error(), "can't modify") {
			t.Errorf("%s on %s: %v", c.option, c.spell, err)
		}
	}
}

// SpendMetamagicCast spends every option but Seeking Spell, whose point waits
// for a miss, and refuses a plan the points no longer cover.
func TestSpendMetamagicCastLeavesSeekingForTheMiss(t *testing.T) {
	g, sheet := metamagicSorcerer(t, false, "seeking-spell", "empowered-spell", "quickened-spell", "distant-spell")
	plan, err := SpendMetamagicCast(&g.build, sheet, []string{"seeking-spell", "empowered-spell"}, MetamagicCast{Spell: circle(t, FireBoltSpell)})
	if err != nil || plan.Total != 2 || plan.PointsAfter != 9 || g.build.Features.SorceryPointsSpent != 1 {
		t.Fatalf("spend: %+v %v spent %d", plan, err, g.build.Features.SorceryPointsSpent)
	}
	// Seeking Spell's point must be there even though it is spent later.
	g, _ = metamagicSorcerer(t, false, "seeking-spell", "empowered-spell", "quickened-spell", "distant-spell")
	g.build.Features.SorceryPointsSpent = 9
	if p, err := SpendMetamagicCast(&g.build, g.sheet(), []string{"seeking-spell", "empowered-spell"}, MetamagicCast{Spell: circle(t, FireBoltSpell)}); err == nil || g.build.Features.SorceryPointsSpent != 9 {
		t.Errorf("one point paid for two: %+v %v", p, err)
	}
}

// Empowered Spell picks the lowest dice below the die's average, up to the
// Charisma modifier.
func TestEmpowerIndicesPicksTheLowestDice(t *testing.T) {
	_, sheet := metamagicSorcerer(t, false)
	for _, c := range []struct {
		rolls []int
		sides int
		want  []int
	}{
		{[]int{3, 5, 1, 6, 2, 4}, 6, []int{2, 4, 0}},
		{[]int{4, 5, 6}, 6, []int{}},
		{[]int{5, 6}, 10, []int{0}},
		{[]int{1, 1, 1, 1}, 8, []int{0, 1, 2}},
	} {
		if got := EmpowerIndices(sheet, c.rolls, c.sides); !slices.Equal(got, c.want) {
			t.Errorf("%v d%d: %v, want %v", c.rolls, c.sides, got, c.want)
		}
	}
	if DistantRange(5, true) != 30 || DistantRange(5, false) != 10 || DistantRange(4, false) != 4 || DistantRange(120, false) != 240 || DistantRange(60, false) != 120 {
		t.Error("Distant Spell range")
	}
}

// Subtle Spell drops the Verbal and Somatic components and a Material one that
// costs nothing; a costly Material component is still needed.
func TestSubtleSpellComponents(t *testing.T) {
	g := arcaneCaster(sorcerer(t, 5, 16), FireBoltSpell)
	g.build.Casting.Verbal, g.build.Casting.Somatic, g.build.Casting.Focus = false, false, false
	fireball := circle(t, FireballSpell)
	if MetamagicComponentsFor(&g.build, fireball, "", nil) == "" {
		t.Fatal("a caster without components cast Fireball")
	}
	subtle := []MetamagicPick{{Option: "subtle-spell"}}
	if reason := MetamagicComponentsFor(&g.build, fireball, "", subtle); reason != "" {
		t.Errorf("Subtle Fireball: %s", reason)
	}
	costly := fireball
	costly.MaterialText, costly.Costly = "a diamond worth 300+ GP, consumed", true
	if MetamagicComponentsFor(&g.build, costly, "", subtle) == "" {
		t.Error("Subtle Spell dropped a costly Material component")
	}
	consumed := fireball
	consumed.MaterialText, consumed.Costly = "sprig, consumed", false
	if MetamagicComponentsFor(&g.build, consumed, "", subtle) == "" {
		t.Error("Subtle Spell dropped an unpriced consumed Material component")
	}

}

// Extended Spell doubles the concentration, up to 24 hours, and marks it for
// Advantage on the saves that keep it; Quickened Spell names a Bonus Action.
func TestBeginCohortCastPlaysExtendedAndQuickened(t *testing.T) {
	g := arcaneCaster(sorcerer(t, 5, 16), BlurSpell, FireBoltSpell)
	g.build.Features.Metamagic = []string{"extended-spell", "quickened-spell"}
	r, err := BeginCohortCast(&g.build, g.sheet(), BlurSpell+"+extended-spell", 2, "cast", 100)
	if err != nil || r.After == nil || r.After.ExpiresAt != 100+120 || !r.After.Extended {
		t.Fatalf("Extended Blur: %+v %v", r, err)
	}
	g = arcaneCaster(sorcerer(t, 5, 16), BlurSpell, FireBoltSpell)
	plain, err := BeginCohortCast(&g.build, g.sheet(), BlurSpell, 2, "cast", 100)
	if err != nil || plain.After.ExpiresAt != 160 || plain.After.Extended {
		t.Fatalf("plain Blur: %+v %v", plain, err)
	}
	quick, err := BeginCohortCast(&g.build, g.sheet(), FireBoltSpell+"+quickened-spell", 0, "cast", 100)
	if err != nil || !strings.Contains(quick.Reason, "Bonus Action") {
		t.Fatalf("Quickened Fire Bolt: %+v %v", quick, err)
	}
}

// learn-metamagic chooses the two options a level gives through the Sorcerer
// choice action.
func TestSorcererChoiceLearnsMetamagic(t *testing.T) {
	g := arcaneCaster(sorcerer(t, 5, 16), FireBoltSpell)
	next, choice, err := ApplySorcererChoice(&g.build, 5, "learn-metamagic/seeking-spell/empowered-spell")
	if err != nil || !slices.Equal(next.Features.Metamagic, []string{"seeking-spell", "empowered-spell"}) || !slices.Equal(choice.Added, []string{"seeking-spell", "empowered-spell"}) || len(g.build.Features.Metamagic) != 0 {
		t.Fatalf("learn: %+v %+v %v", next.Features.Metamagic, choice, err)
	}
	for entry, want := range map[string]string{
		"learn-metamagic/seeking-spell":                  "A Sorcerer choice is",
		"learn-metamagic/seeking-spell/seeking-spell":    "distinct printed option",
		"learn-metamagic/seeking-spell/fast-spell":       "distinct printed option",
		"learn-metamagic/seeking-spell/empowered-spell/": "A Sorcerer choice is",
	} {
		if _, _, err := ApplySorcererChoice(&g.build, 5, entry); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", entry, err)
		}
	}
	// The level's two are known: no more until level 10, and none at level 1.
	if _, _, err := ApplySorcererChoice(next, 5, "learn-metamagic/careful-spell/subtle-spell"); err == nil {
		t.Error("a third and fourth option at level 5")
	}
	one := arcaneCaster(sorcerer(t, 1, 16), FireBoltSpell)
	if _, _, err := ApplySorcererChoice(&one.build, 1, "learn-metamagic/careful-spell/subtle-spell"); err == nil {
		t.Error("Metamagic at level 1")
	}
}

func TestDistantSpellUsesPrintedRangeKind(t *testing.T) {
	for _, tt := range []struct {
		id         string
		base, want int
		allowed    bool
	}{
		{ShockingGraspSpell, 5, 30, true},
		{RayOfFrostSpell, 60, 120, true},
		{VampiricTouchSpell, 5, 5, false},
		{BlurSpell, 0, 0, false},
		{"unsupported-source", 15, 15, false},
	} {
		got, ok := DistantSpellRange(CohortSpell{ID: tt.id, RangeFeet: tt.base}, tt.base)
		if got != tt.want || ok != tt.allowed {
			t.Errorf("%s: range %d, available=%v", tt.id, got, ok)
		}
	}
}

func TestExtendedCastAdvantageOnEachMaintenanceSaveOnly(t *testing.T) {
	g := arcaneCaster(sorcerer(t, 5, 16), BlurSpell)
	g.build.Features.Metamagic = []string{"extended-spell", "quickened-spell"}
	r, err := BeginCohortCast(&g.build, g.sheet(), BlurSpell+"+extended-spell", 2, "extended", 100)
	if err != nil || r.After == nil {
		t.Fatalf("cast %+v %v", r, err)
	}
	sheet := g.sheet()
	rolls := &queueDice{values: []int{0, 19, 0, 19}}
	saves, err := ResolveConcentrationEvents(&g.build, sheet, []ConcentrationEvent{damage("a", 1, 15), damage("b", 1, 14)}, 105, rolls)
	if err != nil || len(saves) != 2 || rolls.calls != 4 {
		t.Fatalf("maintenance %+v, %v, dice %d", saves, err, rolls.calls)
	}
	for _, s := range saves {
		if s.Before.ID != "extended" || len(s.Check.Dice) != 2 || s.Check.Outcome != "success" {
			t.Fatalf("save %+v", s)
		}
	}
	other := &queueDice{values: []int{19}}
	check, err := ResolveCheck(sheet, Check{Kind: SavingThrow, Ability: "constitution"}, Difficulty{Value: 10, PlayerKnown: true, OutcomeKnown: true}, other)
	if err != nil || len(check.PlayerReceipt().Dice) != 1 || other.calls != 1 {
		t.Fatalf("normal save %+v, %v", check, err)
	}
	r, err = BeginCohortCast(&g.build, g.sheet(), BlurSpell, 2, "plain", 106)
	if err != nil || r.After == nil {
		t.Fatalf("cast %+v %v", r, err)
	}
	other = &queueDice{values: []int{19}}
	saves, err = ResolveConcentrationEvents(&g.build, g.sheet(), []ConcentrationEvent{damage("c", 1, 13)}, 107, other)
	if err != nil || len(saves) != 1 || other.calls != 1 || saves[0].Before.ID != "plain" || len(saves[0].Check.Dice) != 1 {
		t.Fatalf("replacement %+v, %v", saves, err)
	}
}
