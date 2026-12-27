package game

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestWizardBookLines(t *testing.T) {
	id := uuid.New()
	shield := srd521.BookSpell{ID: "shield", Name: "Shield", Level: 1, Hours: 1, PriceCP: 1000}
	web := srd521.BookSpell{ID: "web", Name: "Web", Level: 2, Hours: 4, PriceCP: 10000}
	for name, tc := range map[string]struct {
		offer *srd521.BookOffer
		want  []string
	}{
		"nothing": {},
		"a blank Book": {&srd521.BookOffer{Work: srd521.WorkNew, Spells: []srd521.BookSpell{shield}}, []string{
			"/copy-spell " + id.String() + "=SPELL,SPELL to write a new spellbook in it from your prepared spells: shield (1 hour, 10 GP).",
		}},
		"found notes": {&srd521.BookOffer{Work: srd521.WorkFound, Spells: []srd521.BookSpell{shield, web}, Holds: []string{"Shield", "Web"}}, []string{
			"Holds Shield and Web.", "/copy-spell " + id.String() + "=SPELL,SPELL to copy its spells into your spellbook: shield (1 hour, 10 GP), web (4 hours, 100 GP).",
		}},
		"another own book": {&srd521.BookOffer{Use: true, Holds: []string{"Web"}, Reason: "Make it your spellbook before you write in it."}, []string{
			"Holds Web.", "/copy-spell " + id.String() + "=use to make it your spellbook.", "Make it your spellbook before you write in it.",
		}},
	} {
		if got := WizardBookLines(tc.offer, id); strings.Join(got, "\n") != strings.Join(tc.want, "\n") {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}
}

func TestBookWorkOutcome(t *testing.T) {
	web := []srd521.BookSpell{{ID: "web", Name: "Web", Level: 2}}
	for work, want := range map[string]string{
		srd521.WorkNew:    "Mira writes a new spellbook with Web. 2 hours and 20 GP are spent.",
		srd521.WorkBackup: "Mira copies Web into a second spellbook. 2 hours and 20 GP are spent.",
		srd521.WorkAdd:    "Mira copies Web into a second spellbook. 2 hours and 20 GP are spent.",
		srd521.WorkWrite:  "Mira writes Web in the spellbook. 2 hours and 20 GP are spent.",
		srd521.WorkFound:  "Mira copies Web into the spellbook. 2 hours and 20 GP are spent.",
		srd521.WorkSwitch: "Mira now uses another spellbook.",
	} {
		if got := BookWorkOutcome("Mira", &srd521.BookWork{Work: work, Spells: web, Hours: 2, PriceCP: 2000}); got != want {
			t.Errorf("%s: %q, want %q", work, got, want)
		}
	}
}
