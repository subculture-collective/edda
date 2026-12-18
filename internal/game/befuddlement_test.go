package game

import (
	"encoding/json"
	"github.com/google/uuid"
	"testing"
)

func TestBefuddlementSourceExactFields(t *testing.T) {
	target, caster, cast := uuid.New(), uuid.New(), uuid.New()
	e := BefuddlementEffect{Profile: BefuddlementProfile, TargetID: target, CasterID: caster, CastID: cast}
	raw, _ := json.Marshal(e)
	if got, err := decodeBefuddlement(raw, target); err != nil || got == nil || *got != e {
		t.Fatalf("actual source %+v %v", got, err)
	}
	for _, mutate := range []func(*BefuddlementEffect){
		func(x *BefuddlementEffect) { x.Profile = "unknown" },
		func(x *BefuddlementEffect) { x.CastID = uuid.Nil },
		func(x *BefuddlementEffect) { x.TargetID = uuid.New() },
		func(x *BefuddlementEffect) { x.CasterID = uuid.Nil },
		func(x *BefuddlementEffect) { x.CasterID = target },
	} {
		copy := e
		mutate(&copy)
		raw, _ := json.Marshal(copy)
		if got, err := decodeBefuddlement(raw, target); err == nil || got != nil {
			t.Fatalf("invalid source %+v", copy)
		}
	}
	if d, err := decodeBefuddlement(nil, target); err != nil || d != nil {
		t.Fatalf("absent source %+v %v", d, err)
	}
}
