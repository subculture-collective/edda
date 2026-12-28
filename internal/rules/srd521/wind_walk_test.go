package srd521

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func windWalkStats(t *testing.T, w WindWalk) []byte {
	t.Helper()
	raw, err := json.Marshal(map[string]any{WindWalkKey: w})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestWindWalkCompany(t *testing.T) {
	spell := travelSpell(t, WindWalkSpell)
	for _, slot := range []int{6, 9} {
		if got, goes := spell.Trip("", slot); !goes || !reflect.DeepEqual(got, Trip{Stay: true, Company: 10, Feet: 30}) {
			t.Errorf("slot %d: %+v %v", slot, got, goes)
		}
		if spell.Span("", slot, false) != 8*storyHour {
			t.Errorf("slot %d lasts %d seconds", slot, spell.Span("", slot, false))
		}
	}
	if _, goes := spell.Trip(StoryEnd, 6); goes {
		t.Error("ending the spell takes nobody along")
	}
	if spell.Concentration != 0 || !StoryUse(StoryEnd) {
		t.Errorf("%+v", spell)
	}
}

func TestWindWalkChangesForm(t *testing.T) {
	cast := WindWalk{Cast: "c", Caster: "x", Slot: 6, At: 100, Until: 100 + 8*storyHour, Cloud: true}
	back := cast.Turn(1000)
	again := back.Turn(5000)
	for name, tt := range map[string]struct {
		walk                       WindWalk
		now                        int
		cloud, changing, reverting bool
		label                      string
	}{
		"a cloud from the casting on":     {cast, 100, true, false, false, "you are a wisp of cloud"},
		"taking its own shape":            {back, 1000, true, true, true, "are Stunned until that is done"},
		"its last second of that":         {back, 1059, true, true, true, "are Stunned until that is done"},
		"in its own shape":                {back, 1060, false, false, false, "can become a wisp of cloud again"},
		"becoming a cloud again":          {again, 5000, false, true, false, "you are becoming a wisp of cloud"},
		"a cloud again after that minute": {again, 5060, true, false, false, "you are a wisp of cloud"},
	} {
		w := &tt.walk
		if w.IsCloud(tt.now) != tt.cloud || w.Changing(tt.now) != tt.changing || w.Reverting(tt.now) != tt.reverting || !strings.Contains(w.Label(tt.now), tt.label) {
			t.Errorf("%s: cloud %v, changing %v, reverting %v, %q", name, w.IsCloud(tt.now), w.Changing(tt.now), w.Reverting(tt.now), w.Label(tt.now))
		}
	}
	stun := back.Stun()
	if stun.Condition != ConditionStunned || stun.Until != 1060 || !IsWindWalkInstance(stun.ID) || IsWindWalkInstance("prone") {
		t.Errorf("%+v", stun)
	}
	var none *WindWalk
	if none.IsCloud(0) || none.Changing(0) || none.Reverting(0) {
		t.Error("a creature without the spell is in a form of it")
	}
}

func TestWindWalkOnACreature(t *testing.T) {
	walk := WindWalk{Cast: "c", Caster: "x", Slot: 6, At: 100, Until: 200, Cloud: true}
	stats := windWalkStats(t, walk)
	for now, want := range map[int]bool{99: false, 100: true, 199: true, 200: false} {
		if got := WindWalkOn(stats, now); (got != nil) != want || want && *got != walk {
			t.Errorf("at %d: %+v", now, got)
		}
	}
	for _, stored := range []string{"", "{}", `{"srd521_wind_walk":3}`} {
		if got := WindWalkOn([]byte(stored), 150); got != nil {
			t.Errorf("%q: %+v", stored, got)
		}
	}
}

func TestACloudsWards(t *testing.T) {
	walk := WindWalk{Cast: "c", Caster: "x", Slot: 6, At: 100, Until: 5000, Cloud: true}
	cloud, err := StoredWards(windWalkStats(t, walk), "x", 150)
	if err != nil || cloud.Cloud != "c" || cloud.Immune(ConditionProne) != WindWalkSpell || cloud.Immune(ConditionStunned) != "" {
		t.Fatalf("%+v %v", cloud, err)
	}
	kinds := map[string]bool{}
	for _, r := range cloud.Resistances() {
		kinds[r.DamageType] = r.Name == "Wind Walk" && r.Origin == SourceID(WindWalkSpell)
	}
	if len(kinds) != 3 || !kinds["bludgeoning"] || !kinds["piercing"] || !kinds["slashing"] {
		t.Errorf("%+v", kinds)
	}
	// In its own shape the spell gives nothing.
	own, err := StoredWards(windWalkStats(t, walk.Turn(200)), "x", 260)
	if err != nil || own != (Wards{}) {
		t.Errorf("%+v %v", own, err)
	}
}
