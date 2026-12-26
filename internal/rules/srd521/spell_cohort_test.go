package srd521

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

type cohortFace int

func (f cohortFace) Intn(n int) int { return min(int(f), n) - 1 }

// cohortStats is the isolated total-level Cleric with Wisdom 16 and
// Constitution 14.
func cohortStats(level int, slots string) []byte {
	return []byte(fmt.Sprintf(`{"srd521":{"class":"cleric","abilities":{"strength":10,"dexterity":12,"constitution":14,"intelligence":10,"wisdom":16,"charisma":10},"skills":["insight"],"armor":"none","hit_dice":%d,"casting":{"verbal":true,"somatic":true,"focus":true,"prepared":false,"shield_prepared":false,"slots":0,"spell_cohort":{"profile":"cleric-spell-cohort-isolated-v1","isolated_entitlement":true,"spells":["sacred-flame","spare-the-dying","aid","guidance","detect-magic","magic-weapon"],"slots":%s}}}}`, level, slots))
}

func TestSpellCohortProjection(t *testing.T) {
	sheet, err := Project(cohortStats(5, "[4,3,2,0,0,0,0,0,0]"), 5, 38, 38, 6500)
	if err != nil {
		t.Fatal(err)
	}
	if !IsSpellCohortFixture(sheet) || sheet.Proficiency.Value != 3 || len(sheet.Spellcasting.Spells) != 6 {
		t.Fatalf("sheet: %+v", sheet)
	}
	if got := sheet.Spellcasting.Spells[2].SlotLevels; !slices.Equal(got, []int{2, 3}) {
		t.Fatalf("Aid slots: %v", got)
	}
	for name, bad := range map[string]struct {
		stats              []byte
		level, hp, max, xp int
	}{
		"total 21":      {cohortStats(5, "[4,3,2,0,0,0,0,0,0]"), 21, 38, 38, 400000},
		"too many":      {cohortStats(5, "[4,3,3,0,0,0,0,0,0]"), 5, 38, 38, 6500},
		"no level 4":    {cohortStats(5, "[4,3,2,1,0,0,0,0,0]"), 5, 38, 38, 6500},
		"short on XP":   {cohortStats(5, "[4,3,2,0,0,0,0,0,0]"), 5, 38, 38, 6499},
		"not entitled":  {[]byte(strings.Replace(string(cohortStats(5, "[4,3,2,0,0,0,0,0,0]")), `"isolated_entitlement":true`, `"isolated_entitlement":false`, 1)), 5, 38, 38, 6500},
		"unknown spell": {[]byte(strings.Replace(string(cohortStats(5, "[4,3,2,0,0,0,0,0,0]")), `"aid"`, `"no-such-spell"`, 1)), 5, 38, 38, 6500},
	} {
		if _, err := Project(bad.stats, bad.level, bad.hp, bad.max, bad.xp); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	// A live Aid adds its own term to the saved maximum, and only that.
	aided := []byte(strings.Replace(string(cohortStats(5, "[4,3,2,0,0,0,0,0,0]")), `{"srd521":`, `{"srd521_aid":{"cast_id":"a","caster_id":"b","bonus":10,"expires_at":99},"srd521":`, 1))
	sheet, err = Project(aided, 5, 48, 48, 6500)
	if err != nil || sheet.MaxHP.Value != 48 || sheet.HP.Value != 48 || sheet.MaxHP.Derivation[len(sheet.MaxHP.Derivation)-1].Label != "Aid" {
		t.Fatalf("aided: %+v %v", sheet, err)
	}
	if _, err := Project(aided, 5, 49, 48, 6500); err == nil {
		t.Fatal("HP above the aided maximum accepted")
	}
	if _, err := Project(aided, 5, 38, 38, 6500); err == nil {
		t.Fatal("Aid without its maximum accepted")
	}
}

func TestSpellCohortNumbers(t *testing.T) {
	// Total level, not class level, scales cantrips.
	for level, want := range map[int]int{1: 1, 4: 1, 5: 2, 10: 2, 11: 3, 16: 3, 17: 4, 20: 4} {
		if got := CantripTier(level); got != want {
			t.Errorf("tier at %d = %d", level, got)
		}
	}
	spare, _ := CohortSpellByID(SpareTheDyingSpell)
	for level, want := range map[int]int{1: 15, 5: 30, 11: 60, 17: 120} {
		if got := CohortRange(spare, level); got != want {
			t.Errorf("Spare the Dying range at %d = %d", level, got)
		}
	}
	for slot, want := range map[int]int{2: 5, 3: 10, 9: 40} {
		if AidBonus(slot) != want {
			t.Errorf("Aid at %d = %d", slot, AidBonus(slot))
		}
	}
	for slot, want := range map[int]int{2: 1, 3: 2, 5: 2, 6: 3, 9: 3} {
		if MagicWeaponBonus(slot) != want {
			t.Errorf("Magic Weapon at %d = %d", slot, MagicWeaponBonus(slot))
		}
	}
	// A level 5 failure deals 2d8; a success deals nothing.
	failed, err := ResolveSacredFlame(5, 14, 0, "", "", cohortFace(8))
	if err != nil || failed.Damage != 16 || len(failed.Dice) != 2 {
		t.Fatalf("failed save: %+v %v", failed, err)
	}
	if passed, err := ResolveSacredFlame(5, 8, 0, "", "", cohortFace(8)); err != nil || !passed.Success || passed.Damage != 0 {
		t.Fatalf("passed save: %+v %v", passed, err)
	}
	if rolls, total, err := MassHealingWordRoll(4, 3, cohortFace(4)); err != nil || len(rolls) != 3 || total != 15 {
		t.Fatalf("Mass Healing Word: %v %d %v", rolls, total, err)
	}
	if _, _, err := MassHealingWordRoll(2, 3, cohortFace(4)); err == nil {
		t.Fatal("level 2 Mass Healing Word accepted")
	}
}

func TestRevivalElapsedSkipsReposeOnce(t *testing.T) {
	day := 86400
	for _, c := range []struct {
		name    string
		reposes []ReposeInterval
		want    int
	}{
		{"none", nil, 20 * day},
		{"paused", []ReposeInterval{{StartedAt: day, ExpiresAt: 11 * day}}, 10 * day},
		{"overlap", []ReposeInterval{{StartedAt: 6 * day, ExpiresAt: 16 * day}, {StartedAt: day, ExpiresAt: 11 * day}}, 5 * day},
		{"nested", []ReposeInterval{{StartedAt: day, ExpiresAt: 11 * day}, {StartedAt: 2 * day, ExpiresAt: 3 * day}}, 10 * day},
		{"still running", []ReposeInterval{{StartedAt: 15 * day, ExpiresAt: 25 * day}}, 15 * day},
	} {
		if got := RevivalElapsed(0, 20*day, c.reposes); got != c.want {
			t.Errorf("%s: %d days, want %d", c.name, got/day, c.want/day)
		}
	}
}

func TestGuidanceAddsToTheChosenSkillCheckOnly(t *testing.T) {
	sheet, err := Project(cohortStats(5, "[4,3,2,0,0,0,0,0,0]"), 5, 38, 38, 6500)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		check Check
		want  bool
	}{
		{Check{Kind: AbilityCheck, Ability: "wisdom", Skill: "insight", Guidance: "g"}, true},
		{Check{Kind: AbilityCheck, Ability: "wisdom", Guidance: "g"}, false},
		{Check{Kind: SavingThrow, Ability: "wisdom", Guidance: "g"}, false},
	} {
		r, err := ResolveCheck(sheet, c.check, Difficulty{}, cohortFace(3))
		if err != nil || (r.PlayerReceipt().Guidance != nil) != c.want {
			t.Fatalf("%+v: %+v %v", c.check, r, err)
		}
	}
}

func TestBeginCohortCastCostsAndRefusals(t *testing.T) {
	project := func() (*Build, *CharacterSheet) {
		t.Helper()
		stats := cohortStats(5, "[4,3,2,0,0,0,0,0,0]")
		sheet, err := Project(stats, 5, 38, 38, 6500)
		if err != nil {
			t.Fatal(err)
		}
		return &Build{Class: "cleric", Casting: &CastingBuild{Verbal: true, Somatic: true, Focus: true, SpellCohort: &SpellCohortFixture{Spells: []string{AidSpell, DetectMagicID, GuidanceSpell}, Slots: [9]int{4, 3, 2}}}}, sheet
	}
	b, sheet := project()
	r, err := BeginCohortCast(b, sheet, "detect-magic:ritual", 0, "cast", 100)
	if err != nil || r.SlotsAfter != r.SlotsBefore || r.TimeAfter != 706 || r.After == nil || r.After.StartedAt != 706 {
		t.Fatalf("Ritual: %+v %v", r, err)
	}
	b, sheet = project()
	if r, err = BeginCohortCast(b, sheet, "aid", 3, "cast", 100); err != nil || b.Casting.SpellCohort.Slots[2] != 1 || r.SlotsAfter != 8 {
		t.Fatalf("slot: %+v %v", r, err)
	}
	for _, c := range []struct {
		entry string
		slot  int
	}{{"aid", 1}, {"aid", 4}, {"aid:ritual", 0}, {"aid:", 2}, {"detect-magic:ritual", 1}, {"guidance", 0}, {"guidance:athletics", 1}, {"sacred-flame", 0}, {"detect-magic:sense", 0}} {
		b, sheet = project()
		if _, err := BeginCohortCast(b, sheet, c.entry, c.slot, "cast", 100); err == nil {
			t.Errorf("%s at %d accepted", c.entry, c.slot)
		}
	}
}
