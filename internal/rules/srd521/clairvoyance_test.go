package srd521

import (
	"encoding/json"
	"github.com/google/uuid"
	"testing"
)

func TestClairvoyanceExactSensorSource(t *testing.T) {
	caster, scene, dst, cast := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	d := 5280
	r := ClairvoyanceRuling{Profile: "clairvoyance-location-v1", CasterLocation: scene, Destination: dst, Familiarity: "visited", DistanceFeet: &d}
	if !r.Valid(scene) {
		t.Fatal("range boundary rejected")
	}
	d++
	if r.Valid(scene) {
		t.Fatal("outside range accepted")
	}
	d = 5
	if r.Valid(uuid.New()) {
		t.Fatal("stale caster scene")
	}
	spell, ok := CohortSpellByID(ClairvoyanceSpell)
	if !ok || spell.RangeFeet != 5280 || spell.Concentration != 600 || spell.Casting != CastingTenMinutes || !spell.ChoiceRequired() || spell.ComponentNeed().Consumed {
		t.Fatalf("source %+v", spell)
	}
	s := ClairvoyanceSensor{Cast: cast, Caster: caster, Destination: dst, Mode: ClairvoyanceSeeing, StartedAt: 600, ExpiresAt: 1200}
	c := &Concentration{ID: cast.String(), Spell: ClairvoyanceSpell, StartedAt: 600, ExpiresAt: 1200}
	raw, _ := json.Marshal(map[string]any{ClairvoyanceSensorKey: s})
	if got, err := DecodeClairvoyanceSensor(raw, caster, c, 1199); err != nil || got == nil || got.Destination != dst {
		t.Fatalf("active %+v %v", got, err)
	}
	for _, v := range []struct {
		who uuid.UUID
		c   *Concentration
		now int
	}{{caster, c, 1200}, {uuid.New(), c, 1199}, {caster, nil, 1199}} {
		if got, err := DecodeClairvoyanceSensor(raw, v.who, v.c, v.now); err != nil || got != nil {
			t.Fatalf("inactive %+v %v", got, err)
		}
	}
}

func TestClairvoyancePerceptionSourceModes(t *testing.T) {
	id, loc := uuid.New(), uuid.New()
	s := ClairvoyanceSensor{Cast: id, Destination: loc, Mode: ClairvoyanceSeeing}
	v := ClairvoyanceView{ClairvoyanceViewRuling: ClairvoyanceViewRuling{Cast: id, Location: loc, Seeing: "Seen", Hearing: "Heard"}, At: 600}
	if v.For(s, ClairvoyanceSeeing, 600) != "Seen" || v.For(s, ClairvoyanceHearing, 600) != "Heard" || v.For(s, "both", 600) != "" || v.For(s, ClairvoyanceSeeing, 601) != "" {
		t.Fatal("private modes")
	}
	if OtherClairvoyanceSense(ClairvoyanceSeeing) != ClairvoyanceHearing || OtherClairvoyanceSense(ClairvoyanceHearing) != ClairvoyanceSeeing {
		t.Fatal("switch")
	}
	spell, _ := CohortSpellByID(ClairvoyanceSpell)
	if spell.CastingFor(ClairvoyanceSwitch) != CastingBonusAction || !FollowUp(ClairvoyanceSwitch) || !FollowUp(ClairvoyancePerceive) {
		t.Fatal("source action")
	}
}
