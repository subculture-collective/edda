package srd521

import (
	"encoding/json"
	"slices"
	"testing"
)

// seqDice returns its faces in order, as zero-based values for Intn.
type seqDice struct {
	faces []int
	i     int
}

func (d *seqDice) Intn(n int) int {
	v := d.faces[d.i%len(d.faces)] - 1
	d.i++
	return v
}

// #911: 2d8, 1d8 more against a Fiend or Undead, 1d8 more for each slot level
// above 1.
func TestDivineSmiteDice(t *testing.T) {
	for _, tc := range []struct {
		slot         int
		creatureType string
		want         int
	}{
		{1, "humanoid", 2}, {2, "humanoid", 3}, {2, "fiend", 4}, {2, "undead", 4}, {1, "fiend", 3}, {5, "beast", 6}, {9, "undead", 11}, {3, "celestial", 4},
	} {
		if got := DivineSmiteDice(tc.slot, tc.creatureType); got != tc.want {
			t.Errorf("slot %d vs %s: %dd8, want %d", tc.slot, tc.creatureType, got, tc.want)
		}
	}
	r, err := ResolveDivineSmite(2, "fiend", &seqDice{faces: []int{8, 7, 6, 5}})
	if err != nil || len(r.Dice) != 4 || r.Damage != 26 || !r.TypeBonus {
		t.Fatalf("level 2 Fiend: %+v %v", r, err)
	}
	r, err = ResolveDivineSmite(2, "humanoid", &seqDice{faces: []int{8, 7, 6, 5}})
	if err != nil || len(r.Dice) != 3 || r.Damage != 21 || r.TypeBonus {
		t.Fatalf("level 2 Humanoid: %+v %v", r, err)
	}
	for name, tc := range map[string]struct {
		slot         int
		creatureType string
	}{"slot 0": {0, "fiend"}, "slot 10": {10, "fiend"}, "unknown type": {1, ""}} {
		if r, err := ResolveDivineSmite(tc.slot, tc.creatureType, &seqDice{faces: []int{1}}); err == nil {
			t.Errorf("%s: %+v", name, r)
		}
	}
	if _, err := ResolveDivineSmite(1, "fiend", nil); err == nil {
		t.Error("no dice source")
	}
}

func TestSmiteTriggersAreMeleeWeaponAndUnarmedHitsOnly(t *testing.T) {
	for kind, want := range map[string]bool{StrikeMeleeWeapon: true, StrikeUnarmed: true, StrikeRangedWeapon: false, StrikeSaveEffect: false, "spell-attack": false, "": false} {
		if SmiteTriggerKind(kind) != want {
			t.Errorf("%q: %v", kind, !want)
		}
	}
	for outcome, want := range map[string]bool{"hit": true, "critical-hit": true, "miss": false, "": false} {
		if SmiteHit(outcome) != want {
			t.Errorf("%q: %v", outcome, !want)
		}
	}
	for line, want := range map[string]string{"Humanoid (Any Race)": "humanoid", "Fiend (Devil)": "fiend", "Beast": "beast", "Undead, Neutral": "undead", " Dragon": "dragon", "": ""} {
		if CreatureTypeOf(line) != want {
			t.Errorf("%q: %q", line, CreatureTypeOf(line))
		}
	}
}

// #910: each weapon hit adds 1d4 Radiant, with no once-per-turn limit; an
// Unarmed Strike, a miss, a spell attack and an expired effect add nothing.
func TestDivineFavorAddsToEveryWeaponHit(t *testing.T) {
	effect := &DivineFavorEffect{CastID: "cast", StartedAt: 100, ExpiresAt: 160}
	for _, tc := range []struct {
		name    string
		effect  *DivineFavorEffect
		now     int
		kind    string
		outcome string
		want    bool
	}{
		{"a melee weapon hit", effect, 120, StrikeMeleeWeapon, "hit", true},
		{"a ranged weapon hit", effect, 120, StrikeRangedWeapon, "hit", true},
		{"a Critical Hit", effect, 100, StrikeMeleeWeapon, "critical-hit", true},
		{"the last second", effect, 159, StrikeMeleeWeapon, "hit", true},
		{"an Unarmed Strike only", effect, 120, StrikeUnarmed, "hit", false},
		{"a miss", effect, 120, StrikeMeleeWeapon, "miss", false},
		{"a spell attack", effect, 120, "spell-attack", "hit", false},
		{"expired", effect, 160, StrikeMeleeWeapon, "hit", false},
		{"before it starts", effect, 99, StrikeMeleeWeapon, "hit", false},
		{"no effect", nil, 120, StrikeMeleeWeapon, "hit", false},
		{"a forged length", &DivineFavorEffect{CastID: "c", StartedAt: 100, ExpiresAt: 700}, 120, StrikeMeleeWeapon, "hit", false},
	} {
		if got := DivineFavorApplies(tc.effect, tc.now, tc.kind, tc.outcome); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
	// Two weapon hits each add their own 1d4, doubled on a Critical Hit, apart
	// from the weapon's own damage.
	for _, tc := range []struct {
		outcome string
		faces   []int
		want    int
	}{{"hit", []int{3}, 3}, {"hit", []int{4}, 4}, {"critical-hit", []int{3, 2}, 5}} {
		r := &AttackReceipt{Outcome: tc.outcome, Damage: 7, DamageType: "slashing"}
		if err := ApplyDivineFavor(effect, 120, r, StrikeMeleeWeapon, &seqDice{faces: tc.faces}); err != nil {
			t.Fatal(err)
		}
		if r.DivineFavor == nil || r.DivineFavor.Damage != tc.want || r.DivineFavor.DamageType != "radiant" || r.Damage != 7 {
			t.Errorf("%s: %+v damage %d", tc.outcome, r.DivineFavor, r.Damage)
		}
	}
	if err := ApplyDivineFavor(effect, 120, &AttackReceipt{Outcome: "hit"}, StrikeUnarmed, &seqDice{faces: []int{1}}); err == nil {
		t.Error("an Unarmed Strike took Divine Favor")
	}
}

func TestDecodeDivineFavorIsStrict(t *testing.T) {
	good, _ := json.Marshal(map[string]any{DivineFavorKey: DivineFavorEffect{CastID: "c", StartedAt: 10, ExpiresAt: 70}})
	if e, err := DecodeDivineFavor(good); err != nil || e == nil || e.ExpiresAt != 70 {
		t.Fatalf("%+v %v", e, err)
	}
	if e, err := DecodeDivineFavor([]byte(`{}`)); e != nil || err != nil {
		t.Fatalf("missing: %+v %v", e, err)
	}
	for _, bad := range []string{
		`{"srd521_divine_favor":{"cast_id":"c","started_at":10,"expires_at":700}}`,
		`{"srd521_divine_favor":{"cast_id":"","started_at":10,"expires_at":70}}`,
		`{"srd521_divine_favor":{"cast_id":"c","started_at":10,"expires_at":70,"extra":1}}`,
		`{"srd521_divine_favor":{"cast_id":"c","started_at":-1,"expires_at":59}}`,
	} {
		if e, err := DecodeDivineFavor([]byte(bad)); err == nil {
			t.Errorf("%s: %+v", bad, e)
		}
	}
}

// The two spells are the Paladin's: a Cleric's cohort entitlement names them
// without getting them, and a Paladin must have them prepared.
func TestDivineSmiteAndFavorAreForPreparedPaladinsOnly(t *testing.T) {
	g := paladinCaster(paladinBuild(t, 5, 16), DivineSmiteSpell, DivineFavorSpell)
	sheet := g.sheet()
	for _, id := range []string{DivineSmiteSpell, DivineFavorSpell} {
		if s := spellNamed(sheet, id); s == nil || !s.Prepared || !slices.Equal(s.SlotLevels, []int{1, 2}) {
			t.Errorf("%s: %+v", id, s)
		}
		b := g.fresh()
		if !CohortEntitled(&b, id) {
			t.Errorf("%s not castable by the Paladin that prepared it", id)
		}
	}
	// Divine Smite needs only Verbal; Divine Favor needs a free hand too.
	if s, _ := CohortSpellByID(DivineSmiteSpell); s.Somatic || s.Concentration != 0 || s.Casting != CastingBonusAction {
		t.Errorf("Divine Smite: %+v", s)
	}
	if s, _ := CohortSpellByID(DivineFavorSpell); !s.Somatic || s.Concentration != 0 || s.Casting != CastingBonusAction {
		t.Errorf("Divine Favor: %+v", s)
	}
	unprepared := paladinCaster(paladinBuild(t, 5, 16), CureWoundsSpell)
	b := unprepared.fresh()
	if CohortEntitled(&b, DivineSmiteSpell) {
		t.Error("an unprepared Divine Smite is castable")
	}
	cleric := Build{Class: "cleric", Casting: &CastingBuild{SpellCohort: &SpellCohortFixture{Profile: SpellCohortProfile, Entitled: true, Spells: []string{DivineSmiteSpell, DivineFavorSpell, CureWoundsSpell}}}}
	if CohortEntitled(&cleric, DivineSmiteSpell) || CohortEntitled(&cleric, DivineFavorSpell) || !CohortEntitled(&cleric, CureWoundsSpell) {
		t.Error("a Cleric's cohort entitlement cast a Paladin spell")
	}
}
