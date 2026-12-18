package srd521

import (
	"github.com/google/uuid"
	"testing"
)

func TestLegendLoreSource(t *testing.T) {
	yes, no := true, false
	id := uuid.NewString()
	r := LegendLoreRuling{Profile: LegendLoreProfile, Location: "here", Subjects: []LegendLoreSubject{{ID: id, Subject: "The bronze crown", Kind: "object", Famous: &yes, Prior: "Its last owner", Summary: "Its true origin"}}}
	if r.Validate("here") != nil {
		t.Fatal("valid lore refused")
	}
	if s, ok := r.Select("subject-" + id); !ok || s.Outcome() != "Its true origin" {
		t.Fatal("authorized selection")
	}
	if _, ok := r.Select("subject-" + uuid.NewString()); ok {
		t.Fatal("foreign choice")
	}
	if r.Validate("other") == nil {
		t.Fatal("foreign location")
	}
	r.Subjects[0].Kind = "monster"
	if r.Validate("here") == nil {
		t.Fatal("unsupported kind")
	}
	r.Subjects[0].Kind = "person"
	r.Subjects[0].Famous = &no
	if r.Validate("here") == nil {
		t.Fatal("unfamous subject supplied lore")
	}
	r.Subjects[0].Summary = ""
	if r.Validate("here") != nil {
		t.Fatal("no-lore ruling refused")
	}
	if s, ok := r.Select("subject-" + id); !ok || s.Outcome() == "" {
		t.Fatal("known absence")
	}
}
