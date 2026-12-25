package game

import (
	"encoding/json"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// What a character can do in another shape depends on the spell that gave it.
func TestShapeReason(t *testing.T) {
	cast := ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.FireBoltSpell}
	for name, tc := range map[string]struct {
		spell, form string
		intent      ActionIntent
		want        string
	}{
		"Polymorph: cast":                 {"", "wolf", cast, "You are a Wolf: you can't speak or cast spells until the Polymorph ends."},
		"Polymorph: rest":                 {"", "wolf", ActionIntent{Kind: srd521.LongRest}, "Wait for your own shape first."},
		"Polymorph: move":                 {"", "wolf", ActionIntent{Kind: combat.EncounterMove}, ""},
		"Polymorph: use an item":          {"", "wolf", ActionIntent{Kind: srd521.ItemUse}, "your gear and your own abilities wait"},
		"Shapechange: cast":               {srd521.ShapechangeSpell, "wyvern", cast, ""},
		"Shapechange: Shield":             {srd521.ShapechangeSpell, "wyvern", ActionIntent{Kind: combat.EncounterShield, SlotLevel: 1}, ""},
		"Shapechange: use an item":        {srd521.ShapechangeSpell, "wyvern", ActionIntent{Kind: srd521.ItemUse}, ""},
		"Shapechange: weapon":             {srd521.ShapechangeSpell, "wyvern", ActionIntent{Kind: srd521.MartialAttack}, "your other abilities wait"},
		"Shapechange: rest":               {srd521.ShapechangeSpell, "wyvern", ActionIntent{Kind: srd521.ShortRest}, "You are a Wyvern until Shapechange ends, within the hour."},
		"Animal Shapes: cast":             {srd521.AnimalShapesSpell, "wolf", cast, "You are a Wolf: you can't cast spells until Animal Shapes ends."},
		"Animal Shapes: transform again":  {srd521.AnimalShapesSpell, "wolf", ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.AnimalShapesSpell + ":" + srd521.StoryShift}, ""},
		"Animal Shapes: rest":             {srd521.AnimalShapesSpell, "wolf", ActionIntent{Kind: srd521.LongRest}, ""},
		"Animal Shapes: end it":           {srd521.AnimalShapesSpell, "wolf", ActionIntent{Kind: srd521.EndAnimalShape}, ""},
		"True Polymorph: cast":            {srd521.TruePolymorphSpell, "wyvern", cast, "You are a Wyvern: you can't speak or cast spells until True Polymorph ends."},
		"True Polymorph: rest":            {srd521.TruePolymorphSpell, "wyvern", ActionIntent{Kind: srd521.LongRest}, ""},
		"True Polymorph: weapon":          {srd521.TruePolymorphSpell, "wyvern", ActionIntent{Kind: srd521.MartialAttack}, "your gear and your own abilities wait, and you act as that creature can."},
		"Shapechange: end Animal Shapes":  {srd521.ShapechangeSpell, "wyvern", ActionIntent{Kind: srd521.EndAnimalShape}, "your other abilities wait"},
		"Animal Shapes: drink from a cup": {srd521.AnimalShapesSpell, "wolf", ActionIntent{Kind: srd521.ConsumableUse}, "your gear and your own abilities wait"},
	} {
		f, err := srd521.ShapeFormRecord(tc.form)
		if err != nil {
			t.Fatal(err)
		}
		stats, err := json.Marshal(map[string]any{"srd521": map[string]any{"polymorph": srd521.Polymorphed{Spell: tc.spell, Form: f.Slug, Revision: f.Revision}}})
		if err != nil {
			t.Fatal(err)
		}
		if got := shapeReason(domain.PlayerCharacter{Stats: stats}, tc.intent); (got == "") != (tc.want == "") || !strings.Contains(got, tc.want) {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}
}
