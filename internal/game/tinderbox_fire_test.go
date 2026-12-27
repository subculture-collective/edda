package game

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"github.com/google/uuid"
)

// #1730: a Tinderbox lights fuel that the GM ruled ready, exposed or not, on a flammable
// thing that nobody holds, and on the character's own turn.
func TestTinderboxFire(t *testing.T) {
	actor, place, thing := uuid.New(), uuid.New(), uuid.New()
	ruling := TinderboxFireRuling{Actor: actor, Location: place, Revision: "r1", Target: thing, Fuel: "exposed"}
	for fuel, ok := range map[string]bool{"exposed": true, "prepared-unexposed": true, "wet": false, "": false} {
		r := ruling
		r.Fuel = fuel
		if err := r.Validate(); (err == nil) != ok {
			t.Errorf("fuel %q: %v", fuel, err)
		}
	}
	nowhere := ruling
	nowhere.Location = uuid.Nil
	if nowhere.Validate() == nil {
		t.Error("fuel nowhere was accepted")
	}
	if r, err := ReadTinderboxFireRuling([]byte(`{}`)); err != nil || r != nil {
		t.Errorf("no ruling: %+v, %v", r, err)
	}
	if _, err := ReadTinderboxFireRuling([]byte(`{"srd521_tinderbox_fire":{"fuel":"exposed"}}`)); err == nil {
		t.Error("a ruling without a target was read")
	}

	yes, no := true, false
	for name, tc := range map[string]struct {
		flammable, attended *bool
		want                bool
	}{"dry wood": {&yes, &no, true}, "stone": {&no, &no, false}, "a torch in a hand": {&yes, &yes, false}} {
		if got := (&ObjectFacts{Flammable: tc.flammable, Attended: tc.attended}).Ignites(); got != tc.want {
			t.Errorf("%s: %v", name, got)
		}
	}

	pc := domain.PlayerCharacter{ID: actor, Status: "active", HP: 5, CurrentLocationID: &place, Stats: []byte(`{}`)}
	things := []CohortTarget{{ID: thing, Name: "Candle"}}
	pose := TinderboxFirePose(pc, nil, things, 60, nil)
	if pose == "" || pose == TinderboxFirePose(pc, nil, things, 66, nil) {
		t.Errorf("the scene %q outlasts a round", pose)
	}
	if TinderboxFireRevision(pc, pose) == "" || TinderboxFireRevision(pc, "") != "" {
		t.Error("a ruling needs a scene")
	}
	down := pc
	down.HP = 0
	foe := &combat.Encounter{Status: "active", Actors: []combat.EncounterActor{{ID: uuid.New(), HP: 5}, {ID: actor, Player: true, HP: 5}}, Reaction: &combat.ReactionState{}}
	for name, got := range map[string]string{
		"nothing to light":        TinderboxFirePose(pc, nil, nil, 60, nil),
		"a character at 0":        TinderboxFirePose(down, nil, things, 60, nil),
		"another creature's turn": TinderboxFirePose(pc, foe, things, 60, nil),
	} {
		if got != "" {
			t.Errorf("%s: %q", name, got)
		}
	}
}
