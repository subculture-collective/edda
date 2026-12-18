package srd521

import (
	"github.com/google/uuid"
	"testing"
)

func TestContactOtherPlaneExactState(t *testing.T) {
	yes, no := true, false
	r := ContactRuling{Profile: ContactRulingProfile, EntityID: uuid.New(), EntityKind: "demigod", OtherPlane: &yes, Questions: []ContactQuestionRuling{{ID: uuid.New(), Question: "Will the gate open?", Answer: "Yes"}}}
	if r.Validate() != nil {
		t.Fatal("valid contact")
	}
	r.OtherPlane = &no
	if r.Validate() == nil {
		t.Fatal("same-plane entity")
	}
	r.OtherPlane = &yes
	r.Questions[0].Answer = "Not today"
	if r.Validate() == nil {
		t.Fatal("unruled phrase")
	}
	r.Questions[0].MisleadingWord = true
	if r.Validate() != nil {
		t.Fatal("ruled phrase")
	}
	w := ContactWindow{CastID: uuid.New(), EntityID: r.EntityID, StartedAt: 100, ExpiresAt: 160, Asked: 4}
	if !w.Live(159) || w.Live(160) || w.Live(99) {
		t.Fatal("window timing")
	}
	w.Asked = 5
	if w.Live(159) {
		t.Fatal("sixth question")
	}
}
