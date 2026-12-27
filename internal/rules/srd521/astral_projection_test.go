package srd521

import (
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func plainStats(t *testing.T, raw []byte) (out map[string]any) {
	t.Helper()
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestAstralProjectionIsATripToOnePlane(t *testing.T) {
	spell, ok := StorySpellByID(AstralProjectionSpell)
	if !ok {
		t.Fatal("not played")
	}
	trip, ok := spell.Trip("", 9)
	if !ok || trip.Company != 8 || trip.Feet != 10 {
		t.Fatalf("%+v", trip)
	}
	for _, c := range []struct {
		here, there string
		want        bool
	}{
		{"", AstralPlane, true}, {"Feywild", "the astral plane", true}, {"", "Astral Sea", true}, {AstralPlane, AstralPlane, false}, {"", "Feywild", false}, {"", "", false},
	} {
		if got := trip.Reaches(c.here, c.there); got != c.want {
			t.Errorf("from %q to %q: %v", c.here, c.there, got)
		}
	}
	if need := spell.ComponentNeed(); !need.Consumed {
		t.Errorf("%+v", need)
	}
	uses := spell.Uses(false)
	if len(uses) != 1 || uses[0].ID != StoryHome {
		t.Errorf("%+v", uses)
	}
}

// Whatever becomes of the astral form, the body is as it was left.
func TestAnAstralFormLeavesTheBodyAlone(t *testing.T) {
	f := resourceBuild(t, "wizard", 17, 10)
	f.build.HitDice = 9
	before := f.statsWith(map[string]any{ExhaustionKey: exhaustionLevels(2), "srd521_contact": map[string]any{"a": 1}})
	stats, err := EnterAstral(before, AstralForm{CastID: "cast", Caster: "me", Place: "the inn", Items: json.RawMessage(`[]`)}, 31, f.hp)
	if err != nil {
		t.Fatal(err)
	}
	form := AstralOf(stats)
	if form == nil || form.Own.HP != 31 || form.Own.MaxHP != f.hp || form.Own.HitDice != 9 || !strings.Contains(form.Note(), "Unconscious in the inn") || AstralOf(before) != nil || !BodySpared(stats) || BodySpared(before) {
		t.Fatalf("%+v", form)
	}
	// The form is like its body.
	own, err := Project(before, f.level, 31, f.hp, f.xp)
	if err != nil {
		t.Fatal(err)
	}
	sheet, err := Project(stats, f.level, 31, f.hp, f.xp)
	if err != nil || !reflect.DeepEqual(own.Abilities, sheet.Abilities) || !reflect.DeepEqual(own.Resources, sheet.Resources) || sheet.Exhaustion != 2 {
		t.Fatalf("%v: %+v", err, sheet)
	}
	if _, err := EnterAstral(stats, AstralForm{}, 1, 1); err == nil {
		t.Error("an astral form left its body again")
	}

	hurt := plainStats(t, stats)
	hurt["srd521_death_saves"] = map[string]any{"dead": true}
	hurt[DeathRecordKey] = NewDeathRecord(5, DeathByDamage)
	hurt["srd521_conditions"] = map[string]any{"poisoned": true}
	delete(hurt, ExhaustionKey)
	hurt["srd521"].(map[string]any)["hit_dice"] = 1
	hurt["srd521_geas"] = map[string]any{"kept": true}
	raw, _ := json.Marshal(hurt)
	back, left, err := LeaveAstral(raw, 100)
	if err != nil || left.Own.HP != 31 {
		t.Fatalf("%+v, %v", left, err)
	}
	got, want := plainStats(t, back), plainStats(t, before)
	want["srd521_geas"] = map[string]any{"kept": true}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("before %v\nafter  %v", want, got)
	}
	if _, _, err := LeaveAstral(back, 0); err == nil {
		t.Error("the body woke twice")
	}
}

// Food and water are counted by the day: a body that needed none for days starts anew.
func TestABodyThatWaitedCountsItsMealsAnew(t *testing.T) {
	const noon = 5*NutritionDaySeconds + NutritionDaySeconds/2
	counts := map[string]any{nutritionKey: map[string]any{"last_day": 5}, waterKey: map[string]any{"last_day": 5}}
	meals := func(stats []byte) int {
		out := plainStats(t, stats)
		maps.DeleteFunc(out, func(key string, _ any) bool { return !slices.Contains([]string{nutritionKey, waterKey}, key) })
		return len(out)
	}
	f := resourceBuild(t, "wizard", 17, 10)
	form, err := EnterAstral(f.statsWith(counts), AstralForm{CastID: "cast"}, 10, 10)
	if err != nil {
		t.Fatal(err)
	}
	_, _, _, _, hosted, _ := jarred(t, "spy", counts)
	for _, c := range []struct{ later, want int }{{60, 2}, {NutritionDaySeconds, 0}, {40 * NutritionDaySeconds, 0}} {
		back, _, err := LeaveAstral(form, noon+c.later)
		if err != nil || meals(back) != c.want {
			t.Errorf("astral form, %d seconds later: %d counts, %v", c.later, meals(back), err)
		}
		if back, _, err = LeaveHost(hosted, noon+c.later); err != nil || meals(back) != c.want {
			t.Errorf("host, %d seconds later: %d counts, %v", c.later, meals(back), err)
		}
	}
}

// A form that a Druid takes as an astral form doesn't change the body.
func TestAnAstralFormLeavesItsWildShape(t *testing.T) {
	f := resourceBuild(t, "druid", 11, 10)
	f.build.Features.WildShape = nil
	own := f.statsWith(nil)
	stats, err := EnterAstral(own, AstralForm{CastID: "cast"}, 10, 10)
	if err != nil {
		t.Fatal(err)
	}
	body, err := readBody(stats)
	if err != nil {
		t.Fatal(err)
	}
	b := readBuild(stats)
	b.Features.WildShape = &WildShapeState{Form: "wolf", Revision: beastRevision(t, "wolf"), StartedAt: 10, Until: 9999}
	if body.stats["srd521"], err = json.Marshal(b); err != nil {
		t.Fatal(err)
	}
	shifted, _ := json.Marshal(body.stats)
	if !InWildShape(shifted, 50) || InWildShape(own, 50) {
		t.Fatal("no Wild Shape")
	}
	back, _, err := LeaveAstral(shifted, 60)
	if err != nil || InWildShape(back, 60) || strings.Contains(string(back), "wild_shape\"") {
		t.Errorf("%v: %s", err, back)
	}
}

func TestACreaturesAstralForm(t *testing.T) {
	before := []byte(`{"srd521_conditions":{"prone":true},"mood":"calm"}`)
	in, err := EnterAstralCreature(before, AstralForm{CastID: "cast", Place: "the inn"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if form := AstralOf(in); form == nil || form.Own.HP != 0 || form.Place != "the inn" {
		t.Fatalf("%+v", form)
	}
	if _, err := EnterAstralCreature(in, AstralForm{}, 1); err == nil {
		t.Error("an astral form left its body again")
	}
	changed := plainStats(t, in)
	changed[DeathRecordKey], changed["mood"] = NewDeathRecord(5, DeathByDamage), "angry"
	delete(changed, "srd521_conditions")
	raw, _ := json.Marshal(changed)
	out, _, err := LeaveAstralCreature(raw, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := plainStats(t, out); !reflect.DeepEqual(got, map[string]any{"srd521_conditions": map[string]any{"prone": true}, "mood": "angry"}) {
		t.Errorf("%v", got)
	}
	if _, _, err := LeaveAstralCreature(out, 0); err == nil {
		t.Error("the body woke twice")
	}
	if in, err = EnterAstralCreature(nil, AstralForm{}, 4); err != nil || AstralOf(in) == nil {
		t.Errorf("a creature without a record: %s, %v", in, err)
	}
}

// A drop to 0 Hit Points, and even a death outright, only ends the astral form.
func TestAnAstralFormThatDropsIsOnlyGone(t *testing.T) {
	f := resourceBuild(t, "wizard", 17, 10)
	own := f.statsWith(nil)
	form, err := EnterAstral(own, AstralForm{CastID: "cast"}, 10, 10)
	if err != nil {
		t.Fatal(err)
	}
	for _, damage := range []int{12, 500} {
		_, drop, err := ResolvePlayerDamage(10, 10, damage, false, DeathSaves{})
		if err != nil {
			t.Fatal(err)
		}
		if got := SpareDrop(own, drop); got != drop || got.Spared() {
			t.Errorf("%d damage to a body: %+v", damage, got)
		}
		got := SpareDrop(form, drop)
		if got.Event != ZeroHPAstral || !got.Spared() || got.After.Dead || !strings.Contains(got.Reason, "the astral form is gone") {
			t.Errorf("%d damage to a form: %+v", damage, got)
		}
		_, _, _, _, hosted, _ := jarred(t, "spy", nil)
		if got := SpareDrop(hosted, drop); got.Event != ZeroHPHost || !got.Spared() {
			t.Errorf("%d damage to a host: %+v", damage, got)
		}
	}
}
