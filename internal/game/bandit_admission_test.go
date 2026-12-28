package game

import (
	"testing"

	"github.com/google/uuid"
)

func TestBanditAdmissionExplicitGeometryAndRevocation(t *testing.T) {
	yes, no, near, far := true, false, 5, 81
	d := BanditAdmissionDeclaration{ActorID: uuid.New(), LocationID: uuid.New(), NPCID: uuid.New(), Revision: "seen", Admit: &yes, Distance: &near, Visible: &yes, ClearGround: &yes, Cover: "half", Light: "bright", Obscurement: "none"}
	if !d.Valid() {
		t.Fatal("explicit supported geometry")
	}
	for _, bad := range []BanditAdmissionDeclaration{
		{ActorID: d.ActorID, LocationID: d.LocationID, NPCID: d.NPCID, Revision: d.Revision, Admit: &no, Distance: &near},
		func() BanditAdmissionDeclaration { x := d; x.Visible = nil; return x }(),
		func() BanditAdmissionDeclaration { x := d; x.ClearGround = &no; return x }(),
		func() BanditAdmissionDeclaration { x := d; x.Distance = &far; return x }(),
		func() BanditAdmissionDeclaration { x := d; x.Cover = "total"; return x }(),
		func() BanditAdmissionDeclaration { x := d; x.Obscurement = ""; return x }(),
	} {
		if bad.Valid() {
			t.Fatalf("unsafe declaration: %+v", bad)
		}
	}
	if !(BanditAdmissionDeclaration{ActorID: d.ActorID, LocationID: d.LocationID, NPCID: d.NPCID, Revision: d.Revision, Admit: &no}).Valid() {
		t.Fatal("exact revocation")
	}
	if !eligibleBanditCandidate([]byte(`{}`)) {
		t.Fatal("ordinary disclosed identity rejected")
	}
	if !eligibleBanditCandidate([]byte(`{"srd521_conditions":{},"srd521_geas":{},"srd521_spared":{},"srd521_experience_awarded":"x"}`)) {
		t.Fatal("a creature marked by a spell and a fight rejected")
	}
	for _, facts := range []string{`{"hidden":true}`, `{"srd521_object":{}}`, `{"srd521_target":{"profile":"bandit-v1"}}`, `{"srd521_ally":{}}`} {
		if eligibleBanditCandidate([]byte(facts)) {
			t.Fatalf("conflicting identity: %s", facts)
		}
	}
}
