package srd521

import (
	"strings"
	"testing"
)

func TestMagicCircleLastsLongerInAHigherSlot(t *testing.T) {
	circle, ok := StorySpellByID(MagicCircleSpell)
	if !ok {
		t.Fatal("no Magic Circle")
	}
	for slot, want := range map[int]int{3: 3600, 4: 7200, 9: 7 * 3600} {
		if got := circle.Span(CircleKeepsIn, slot, false); got != want {
			t.Errorf("slot %d lasts %d seconds, want %d", slot, got, want)
		}
	}
}

func TestBarrierStops(t *testing.T) {
	for _, tc := range []struct {
		spell string
		kinds []string
		kind  string
		want  bool
	}{
		{MagicCircleSpell, []string{"fiend", "undead"}, "undead", true},
		{MagicCircleSpell, []string{"fiend"}, "undead", false},
		{MagicCircleSpell, []string{"fiend"}, "", false},
		{AntilifeShellSpell, nil, "beast", true},
		{AntilifeShellSpell, nil, "humanoid", true},
		{AntilifeShellSpell, nil, "undead", false},
		{AntilifeShellSpell, nil, "construct", false},
		{AntilifeShellSpell, nil, "", false},
		{GlobeSpell, nil, "beast", false},
	} {
		if got := BarrierStops(tc.spell, tc.kinds, tc.kind); got != tc.want {
			t.Errorf("%s of %v stops %q: %v", tc.spell, tc.kinds, tc.kind, got)
		}
	}
	if got := strings.Join(CircleTypes(), " "); got != "celestial elemental fey fiend undead" {
		t.Errorf("circle types: %s", got)
	}
}

func TestBarrierEffects(t *testing.T) {
	circle, _ := StorySpellByID(MagicCircleSpell)
	globe, _ := StorySpellByID(GlobeSpell)
	for _, tc := range []struct{ got, want string }{
		{circle.EffectFor(CircleKeepsOut, 3), "can't willingly enter it"},
		{circle.EffectFor(CircleKeepsIn, 3), "can't willingly leave it"},
		{globe.EffectFor("", 6), "level 5 or lower"},
		{globe.EffectFor("", 8), "level 7 or lower"},
	} {
		if !strings.Contains(tc.got, tc.want) {
			t.Errorf("%q doesn't say %q", tc.got, tc.want)
		}
	}
}

func TestSanctuaryKeepsItsDC(t *testing.T) {
	cast := NewRangerSpellEffect(SanctuarySpell, "cast", "caster", 100, nil)
	if cast.valid() {
		t.Error("a Sanctuary without a DC is valid")
	}
	cast.DC = 15
	other := NewRangerSpellEffect(LongstriderSpell, "stride", "caster", 100, nil)
	if !cast.valid() || !other.valid() {
		t.Fatalf("%+v %v, %+v %v", cast, cast.valid(), other, other.valid())
	}
	if other.DC = 15; other.valid() {
		t.Error("Longstrider has a DC")
	}
	stats := []byte(`{"srd521_ranger_effects":[{"spell":"sanctuary","cast_id":"cast","caster_id":"caster","potency":1,"started_at":100,"expires_at":160,"dc":15}]}`)
	for now, want := range map[int]Wards{100: {Sanctuary: "cast", SanctuaryDC: 15}, 159: {Sanctuary: "cast", SanctuaryDC: 15}, 160: {}} {
		if got, err := StoredWards(stats, "target", now); err != nil || got != want {
			t.Errorf("at %d: %+v, %v", now, got, err)
		}
	}
}
