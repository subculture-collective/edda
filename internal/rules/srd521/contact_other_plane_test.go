package srd521

import (
	"github.com/google/uuid"
	"slices"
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

func TestWarlockContactPatronGrant(t *testing.T) {
	for _, level := range []int{8, 9} {
		g := warlockCaster(resourceBuild(t, "warlock", level, 16), nil, EldritchBlastSpell)
		sheet := g.sheet()
		spell := spellNamed(sheet, ContactOtherPlaneSpell)
		granted := slices.ContainsFunc(WarlockGrants(&g.build, level), func(g WarlockGrant) bool {
			return g.ID == ContactOtherPlaneSpell && g.Kind == "spell" && g.SourceID == ContactPatronSource && g.Instance == "level-9"
		})
		if (spell != nil) != (level == 9) || granted != (level == 9) {
			t.Fatalf("unexpected grant at %d: %v %v", level, spell, granted)
		}
		if spell != nil && (!spell.Prepared || spell.SourceID != ContactPatronSource) {
			t.Fatalf("lost provenance %+v", spell)
		}
		b := g.fresh()
		r, err := BeginCohortCast(&b, sheet, ContactOtherPlaneSpell+":"+ContactPatronChoice, 0, "test", 0)
		if (err == nil) != (level == 9) {
			t.Fatalf("level %d cast %+v %v", level, r, err)
		}
		if level == 9 && (r.SlotLevel != 5 || b.Features.PactSlotsSpent != 0 || b.Features.ContactPatronSpent != 1) {
			t.Fatalf("incorrect resource %+v", r)
		}
		b = g.fresh()
		if _, err := BeginCohortCast(&b, sheet, EldritchBlastSpell+":"+ContactPatronChoice, 0, "wrong", 0); err == nil {
			t.Fatal("wrong spell special cast")
		}
	}
}
