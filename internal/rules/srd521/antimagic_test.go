package srd521

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestAntimagicFieldContract(t *testing.T) {
	spell, ok := StorySpellByID(AntimagicFieldSpell)
	if !ok || spell.Level != 8 || spell.Concentration != 3600 || !spell.Barrier || !strings.Contains(spell.Effect, "Dispel Magic does nothing to the aura") || !BarrierFollows(AntimagicFieldSpell) || !BarrierFollows(AntilifeShellSpell) || BarrierFollows(GlobeSpell) {
		t.Fatalf("%+v", spell)
	}
}

// Quell takes the caster's own magic out of its stats and keeps everything else, and says
// how many Hit Points went with it.
func TestQuellSetsTheCastersMagicAside(t *testing.T) {
	const stories = "srd521_story_magic"
	blinded := ConditionInstance{ID: "a", Condition: ConditionBlinded, Source: SourceID(BlindnessDeafnessSpell)}
	down := ConditionInstance{ID: "b", Condition: ConditionPoisoned, Source: SourceID(RayOfSicknessSpell)}
	conditions, err := Conditions{}.WithInstance(blinded)
	if err != nil {
		t.Fatal(err)
	}
	if conditions, err = conditions.WithInstance(down); err != nil {
		t.Fatal(err)
	}
	stats, err := json.Marshal(map[string]any{
		AidKey: AidEffect{Bonus: 10}, FeastKey: AidEffect{Bonus: 7}, DeathWardKey: map[string]any{"expires_at": 9},
		"srd521_curses": []string{"kept"}, "srd521_conditions": conditions,
		stories: []map[string]any{{"spell": BlinkSpell, "until": 5}, {"spell": TinyHutSpell, "until": 6}, {"spell": ContingencySpell, "until": 7}},
	})
	if err != nil {
		t.Fatal(err)
	}
	build := Build{Casting: &CastingBuild{Light: &LightEffect{}, SpellCohort: &SpellCohortFixture{Flame: &FlameEffect{}}}}
	out, q, err := Quell(stats, &build, "cast", stories)
	if err != nil {
		t.Fatal(err)
	}
	if q.CastID != "cast" || q.Bonus != 17 || len(q.Keys) != 3 || q.Light == nil || q.Flame == nil || len(q.Story) != 2 || build.Casting.Light != nil || build.Casting.SpellCohort.Flame != nil {
		t.Fatalf("%+v", q)
	}
	var after map[string]json.RawMessage
	if err := json.Unmarshal(out, &after); err != nil {
		t.Fatal(err)
	}
	if !Quelled(out) || Quelled(stats) || after[AidKey] != nil || after[FeastKey] != nil || after[DeathWardKey] != nil || after["srd521_curses"] == nil ||
		strings.Contains(string(after[stories]), BlinkSpell) || !strings.Contains(string(after[stories]), TinyHutSpell) {
		t.Fatalf("%s", out)
	}
	held, err := DecodeConditions(out)
	if err != nil || held.Has(ConditionBlinded) || !held.Has(ConditionPoisoned) || !held.AnyQuelled() || held.Quell(false, Wards{}).AnyQuelled() || !held.Quell(false, Wards{}).Has(ConditionBlinded) {
		t.Fatalf("%+v, %v", held, err)
	}
	if _, _, err := Quell(out, &build, "again", stories); err == nil {
		t.Fatal("a second field goes up inside the first")
	}
	// A caster with nothing on it is inside its field all the same.
	if out, q, err = Quell([]byte(`{"srd521":{}}`), &Build{}, "cast", stories); err != nil || !Quelled(out) || q.Bonus != 0 || len(q.Keys) != 0 {
		t.Fatalf("%s, %+v, %v", out, q, err)
	}
}

// The field suppresses ongoing spells. What a spell with no duration left behind goes on,
// and so does whatever isn't a spell.
func TestAntimagicFieldSuppressesOnlyOngoingSpells(t *testing.T) {
	paths, err := filepath.Glob("testdata/spells_*.json")
	if err != nil || len(paths) == 0 {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var file struct {
			Records []SpellRecord `json:"records"`
		}
		if err := json.Unmarshal(raw, &file); err != nil {
			continue
		}
		for _, r := range file.Records {
			id := strings.TrimPrefix(r.ID, prefix+"spells/")
			spent := slices.Contains(spentConditions, id)
			seen[id] = spent
			gives := slices.ContainsFunc(r.RequiredMechanics, func(m string) bool { return strings.HasPrefix(m, "condition.") })
			if spent && r.Duration != "instantaneous" || gives && r.Duration == "instantaneous" && !spent && id != "vicious-mockery" {
				t.Errorf("%s lasts %s and gives a condition: %v", id, r.Duration, gives)
			}
		}
	}
	for _, id := range spentConditions {
		if !seen[id] {
			t.Errorf("no record of %s", id)
		}
	}
	for _, i := range []ConditionInstance{
		{Condition: ConditionProne, Source: SourceID(GreaseSpell)},
		{Condition: ConditionGrappled, Source: "srd-5.2.1:content/actions/unarmed-strike"},
		{Condition: ConditionStunned, Source: SourceID(PowerWordStunSpell)},
	} {
		if i.ongoing() {
			t.Errorf("%+v is suppressed", i)
		}
	}
	if held := (ConditionInstance{Condition: ConditionParalyzed, Source: SourceID(HoldPersonSpell)}); !held.ongoing() {
		t.Error("Hold Person isn't suppressed")
	}
}
