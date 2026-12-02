package srd521

import (
	"os"
	"slices"
	"strings"
	"testing"
)

func TestCoverage3SpellsMatchTheirSourceRecords(t *testing.T) {
	pinned := coveragePinned(t)
	// Bestow Curse is pinned in the batch before the one the helper reads.
	raw, err := os.Open("testdata/spells_198.json")
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	earlier, err := DecodeSpellRecords(raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range earlier.Records {
		pinned[strings.TrimPrefix(r.ID, prefix+"spells/")] = r
	}
	for _, s := range slices.Concat(coverage3Spells, coverage3AreaSpells) {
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
		if got, ok := CohortSpellByID(s.ID); !ok || got.ID != s.ID || (IsCoverage3Spell(s.ID) == slices.ContainsFunc(coverage3AreaSpells, func(a CohortSpell) bool { return a.ID == s.ID })) {
			t.Errorf("%s is not a cohort spell", s.ID)
		}
	}
}

func TestMirrorImageHitGoesToADuplicateOnAnyFaceOfThreeOrMore(t *testing.T) {
	for _, c := range []struct {
		name     string
		images   int
		faces    []int
		redirect bool
		after    int
	}{
		{"three images, 1 3 and 6: one is hit", 3, []int{1, 3, 6}, true, 2},
		{"three images, all low: the real creature is hit", 3, []int{1, 2, 2}, false, 3},
		{"a 2 is not a redirect", 1, []int{2}, false, 1},
		{"a 3 is", 1, []int{3}, true, 0},
		{"two images, one high", 2, []int{2, 5}, true, 1},
	} {
		got, err := ResolveMirrorImage(c.images, &waveDice{faces: c.faces})
		if err != nil || got.Redirected != c.redirect || got.After != c.after || got.Remaining != c.images || !slices.Equal(got.Dice, c.faces) {
			t.Errorf("%s: %+v %v", c.name, got, err)
		}
	}
	// A hit with no duplicate left rolls nothing, and a fourth is never made.
	for _, images := range []int{0, 4} {
		if got, err := ResolveMirrorImage(images, &waveDice{faces: []int{6, 6, 6, 6}}); err == nil {
			t.Errorf("%d images: %+v", images, got)
		}
	}
	if b := MirrorImageBypass(3, "x"); b.Redirected || b.After != 3 || len(b.Dice) != 0 {
		t.Errorf("bypass: %+v", b)
	}
}

func TestFireShieldChoosesOneResistanceAndTheOtherEruption(t *testing.T) {
	for choice, want := range map[string][2]string{FireShieldWarm: {"cold", "fire"}, FireShieldChill: {"fire", "cold"}} {
		resisted := FireShieldResistances("cast", choice)
		if len(resisted) != 1 || resisted[0].DamageType != want[0] || resisted[0].Validate() != nil {
			t.Errorf("%s resists %+v", choice, resisted)
		}
		got, err := RollFireShield(choice, &waveDice{faces: []int{3, 7}})
		if err != nil || got.DamageType != want[1] || got.Damage != 10 || len(got.Dice) != 2 {
			t.Errorf("%s erupts %+v %v", choice, got, err)
		}
	}
	// Neither a missing choice nor a third one is a shield.
	for _, choice := range []string{"", "both", "fire"} {
		if len(FireShieldResistances("cast", choice)) != 0 {
			t.Errorf("%q resists", choice)
		}
		if _, err := RollFireShield(choice, &waveDice{faces: []int{1, 1}}); err == nil {
			t.Errorf("%q erupts", choice)
		}
	}
	spell, _ := CohortSpellByID(FireShieldSpell)
	if !spell.ChoiceRequired() || len(spell.Choices()) != 2 {
		t.Errorf("choices: %+v", spell.Choices())
	}
}

func TestBestowCurseChoicesDurationsAndNecroticDamage(t *testing.T) {
	spell, ok := CohortSpellByID(BestowCurseSpell)
	if !ok || !IsCircleSpell(BestowCurseSpell) || !IsFoeRollSpell(BestowCurseSpell) || IsCoverage3Spell(BestowCurseSpell) || !spell.ChoiceRequired() || FoeRollSave(BestowCurseSpell) != "wisdom" || FoeRollTargets(BestowCurseSpell, 4) != 1 {
		t.Fatalf("spell: %+v", spell)
	}
	// Six abilities and three other curses; nothing else is a curse.
	if got := spell.Choices(); len(got) != 9 {
		t.Fatalf("choices: %+v", got)
	}
	for _, c := range []string{"strength", "charisma", BestowCurseAttack, BestowCurseDodge, BestowCurseNecrotic} {
		if _, _, ok := BestowCurseChoice(c); !ok {
			t.Errorf("%s is not a curse", c)
		}
	}
	if kind, ability, _ := BestowCurseChoice("wisdom"); kind != "ability" || ability != "wisdom" {
		t.Errorf("ability curse: %s %s", kind, ability)
	}
	for _, c := range []string{"", "luck", "Strength", "both"} {
		if _, _, ok := BestowCurseChoice(c); ok {
			t.Errorf("%q is a curse", c)
		}
	}
	// Concentration lasts 1 minute, or 10 minutes with a level 4 slot; a level 5
	// or higher slot takes none (#1844).
	for slot, want := range map[int]int{3: 60, 4: 600, 5: 0, 6: 0, 7: 0, 8: 0, 9: 0} {
		if BestowCurseSeconds(slot) != want || spell.ConcentrationFor(slot) != want || spell.Concentrates(slot) != (want > 0) {
			t.Errorf("slot %d concentrates for %d", slot, BestowCurseSeconds(slot))
		}
	}
	for _, c := range []struct {
		outcome string
		dice    int
	}{{"hit", 1}, {"critical-hit", 2}, {"miss", 0}} {
		got, err := RollBestowCurse(c.outcome, &waveDice{faces: []int{8, 5}})
		switch {
		case err != nil || (c.dice == 0) != (got == nil):
			t.Errorf("%s: %+v %v", c.outcome, got, err)
		case got != nil && (len(got.Dice) != c.dice || got.DamageType != "necrotic"):
			t.Errorf("%s: %+v", c.outcome, got)
		}
	}
}

// Bestow Curse's duration with each slot (SRD 5.2.1 PDF p. 112): 1 minute,
// 10 minutes, 8 hours (levels 5 and 6), 24 hours (7 and 8), until dispelled
// (level 9). A level outside 3 to 9 is no casting (#1844).
func TestBestowCurseDurationFollowsTheSlot(t *testing.T) {
	for _, c := range []struct {
		slot    int
		seconds int
		forever bool
	}{{3, 60, false}, {4, 600, false}, {5, 8 * 3600, false}, {6, 8 * 3600, false}, {7, 24 * 3600, false}, {8, 24 * 3600, false}, {9, 0, true}, {2, 0, false}, {0, 0, false}, {10, 0, false}, {-1, 0, false}} {
		seconds, forever := BestowCurseDuration(c.slot)
		if seconds != c.seconds || forever != c.forever {
			t.Errorf("slot %d lasts %d forever=%v, want %d %v", c.slot, seconds, forever, c.seconds, c.forever)
		}
	}
	// Only the level 3 and 4 slots concentrate, so a level 5 casting keeps the
	// caster's other Concentration and starts none of its own.
	spell := mustCohort(t, BestowCurseSpell)
	for slot := 3; slot <= 9; slot++ {
		if spell.Concentrates(slot) != (slot <= 4) {
			t.Errorf("slot %d concentrates=%v", slot, spell.Concentrates(slot))
		}
	}
	// Another concentration spell is unchanged by the slot.
	if hex := mustCohort(t, HexSpell); !hex.Concentrates(1) || !hex.Concentrates(9) {
		t.Error("Hex stopped concentrating")
	}
}
