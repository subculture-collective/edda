package srd521

import (
	"github.com/google/uuid"
	"testing"
)

func TestIdentifySourceObject(t *testing.T) {
	charges := 3
	r, ok := IdentifyPinnedItem(MissileWandID, ItemRecord{ItemFacts: ItemFacts{Charges: &charges}})
	if !ok || r.Charges == nil || *r.Charges != 3 || r.AttunementRequired == nil || *r.AttunementRequired {
		t.Fatalf("wand: %+v", r)
	}
	charges = 8
	if _, ok := IdentifyPinnedItem(MissileWandID, ItemRecord{ItemFacts: ItemFacts{Charges: &charges}}); ok {
		t.Fatal("impossible charges")
	}
	if r, ok := IdentifyPinnedItem(CloakOfProtectionID, ItemRecord{}); !ok || r.AttunementRequired == nil || !*r.AttunementRequired {
		t.Fatal("attunement required")
	}
	if _, ok := IdentifyPinnedItem("invented", ItemRecord{}); ok {
		t.Fatal("unknown source")
	}
	id := uuid.New()
	seconds := 60
	yes := true
	rule := IdentifyRuling{Profile: IdentifyTouchProfile, Location: "here", Items: []IdentifyTouch{{ItemID: id, Seconds: &seconds, Continuous: &yes}}}
	if rule.Validate("here") != nil || !rule.CanTouch(id, 60) || rule.CanTouch(id, 660) || rule.CanTouch(uuid.New(), 60) {
		t.Fatal("touch boundaries")
	}
	yes = false
	if rule.CanTouch(id, 60) {
		t.Fatal("interrupted touch")
	}
}
