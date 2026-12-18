package srd521

import (
	"encoding/json"
	"github.com/google/uuid"
	"testing"
)

func TestScryingSourceModifiers(t *testing.T) {
	for know, k := range map[string]int{"secondhand": 5, "firsthand": 0, "extensive": -5} {
		for connection, c := range map[string]int{"none": 0, "likeness": -2, "possession": -4, "body-part": -10} {
			r := ScryingRuling{Knowledge: know, Connection: connection}
			if connection != "none" {
				r.ConnectionItem = uuid.New()
			}
			if m, ok := r.Modifier(); !ok || m != k+c {
				t.Fatalf("%s %s: %d", know, connection, m)
			}
		}
	}
}

func TestScryingSensorFailedSaveBinding(t *testing.T) {
	cast, caster, target, from, to := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	s := ScryingSensor{Cast: cast, Caster: caster, Target: target, InitialCasterLocation: from, InitialTargetLocation: to, RelativeDistance: 10, StartedAt: 600, ExpiresAt: 1200}
	c := &Concentration{ID: cast.String(), Spell: ScryingSpell, StartedAt: 600, ExpiresAt: 1200}
	attempt := ScryingAttempt{CastID: cast, Target: target, At: 600, Modifier: 0, Save: SaveRoll{Dice: []int{3}, Die: 3, Total: 3, DC: 15, Success: false}}
	raw, _ := json.Marshal(map[string]any{ScryingSensorKey: s, ScryingAttemptsKey: []ScryingAttempt{attempt}})
	if got, err := DecodeScryingSensor(raw, caster, c, 1199); err != nil || got == nil || got.RelativeDistance != 10 {
		t.Fatalf("sensor %+v %v", got, err)
	}
	if got, err := DecodeScryingSensor(raw, caster, c, 1200); err != nil || got != nil {
		t.Fatal("expired sensor")
	}
	s.RelativeDistance = 11
	if s.Valid() {
		t.Fatal("11ft sensor")
	}
	s.RelativeDistance = 10
	attempt.Save.Total = 20
	attempt.Save.Die = 20
	attempt.Save.Dice = []int{20}
	attempt.Save.Success = true
	raw, _ = json.Marshal(map[string]any{ScryingSensorKey: s, ScryingAttemptsKey: []ScryingAttempt{attempt}})
	if got, err := DecodeScryingSensor(raw, caster, c, 1199); err == nil || got != nil {
		t.Fatal("successful save accepted")
	}
}

func TestScryingFixedLocationSource(t *testing.T) {
	cast, caster, from, to := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	yes, no := true, false
	r := ScryingLocationRuling{Profile: "scrying-seen-location-v1", CasterLocation: from, Location: to, Seen: &yes, SamePlane: &yes}
	if !r.Valid(from) {
		t.Fatal("seen location")
	}
	r.Seen = &no
	if r.Valid(from) {
		t.Fatal("heard-only")
	}
	s := ScryingLocationSensor{Cast: cast, Caster: caster, InitialCasterLocation: from, Location: to, StartedAt: 600, ExpiresAt: 1200}
	c := &Concentration{ID: cast.String(), Spell: ScryingSpell, StartedAt: 600, ExpiresAt: 1200}
	raw, _ := json.Marshal(map[string]any{ScryingLocationSensorKey: s})
	if got, err := DecodeScryingLocationSensor(raw, caster, c, 1199); err != nil || got == nil || got.Location != to {
		t.Fatalf("sensor %+v %v", got, err)
	}
	if got, err := DecodeScryingLocationSensor(raw, caster, c, 1200); err != nil || got != nil {
		t.Fatal("expired")
	}
	if FollowUp(ScryingLocationChoice) {
		t.Fatal("fixed sensor is a new paid cast, not a follow-up")
	}
}
