package srd521

import (
	"slices"
	"testing"
)

// #862: Blessed Warrior is exactly two Charisma Cleric cantrips, one of them
// replaced with each Paladin level.
func TestBlessedWarriorCantrips(t *testing.T) {
	g := paladinCaster(paladinBuild(t, 2, 16))
	g.build.Features.PaladinStyle = blessedWarriorStyle
	b := g.fresh()
	sheet := g.sheet()
	styles := func(sheet *CharacterSheet) []CreationChoice {
		return slices.DeleteFunc(slices.Clone(sheet.CreationChoices), func(c CreationChoice) bool { return c.Kind != ChoosePaladinStyle })
	}
	if len(styles(sheet)) != 1 {
		t.Fatalf("open choices: %+v", sheet.CreationChoices)
	}
	receipt, next, err := ResolvePaladinStyle(&b, sheet, styles(sheet)[0].EntryID)
	if err != nil || !slices.Equal(next.BlessedCantrips, []string{"guidance", "sacred-flame"}) || next.BlessedCantripReplacedAt != 2 || receipt.Kind != ChoosePaladinStyle {
		t.Fatalf("%+v %+v %v", receipt, next, err)
	}
	for name, entry := range map[string]string{
		"one cantrip":    "paladin-style/blessed-cantrips/guidance",
		"three cantrips": "paladin-style/blessed-cantrips/guidance/sacred-flame/mending",
		"same twice":     "paladin-style/blessed-cantrips/guidance/guidance",
		"Wizard-only":    "paladin-style/blessed-cantrips/guidance/fire-bolt",
		"leveled spell":  "paladin-style/blessed-cantrips/guidance/bane",
		"swap too early": "paladin-style/swap-cantrip/guidance/mending",
		"second style":   "paladin-style/defense",
	} {
		if _, _, err := ResolvePaladinStyle(&b, sheet, entry); err == nil {
			t.Errorf("%s accepted", name)
		}
	}

	g.build.Features.BlessedCantrips, g.build.Features.BlessedCantripReplacedAt = []string{"guidance", "sacred-flame"}, 2
	sheet = g.sheet()
	for _, id := range []string{"guidance", "sacred-flame"} {
		if s := spellNamed(sheet, id); s == nil || !s.Prepared || len(s.SlotLevels) != 0 {
			t.Fatalf("%s: %+v", id, s)
		}
	}
	if sheet.Spellcasting.Ability != "charisma" || len(styles(sheet)) != 0 {
		t.Fatalf("spellcasting: %+v", sheet.Spellcasting)
	}
	// The cantrips don't use the prepared spell count.
	full := paladinCaster(paladinBuild(t, 2, 16), CureWoundsSpell, DetectMagicID, DivineSmiteSpell)
	full.build.Features.PaladinStyle = blessedWarriorStyle
	full.build.Features.BlessedCantrips, full.build.Features.BlessedCantripReplacedAt = []string{"guidance", "sacred-flame"}, 2
	full.sheet()
	b = g.fresh()
	cast, err := BeginCohortCast(&b, sheet, "guidance:"+spellNamed(sheet, "guidance").Choices[0].ID, 0, "cast-g", 100)
	if err != nil || cast.SlotsBefore != cast.SlotsAfter {
		t.Fatalf("Guidance: %+v %v", cast, err)
	}
	b = g.fresh()
	if _, _, err := ResolvePaladinStyle(&b, sheet, "paladin-style/swap-cantrip/guidance/mending"); err == nil {
		t.Error("swap without a Paladin level accepted")
	}

	// The next Paladin level replaces exactly one.
	up := paladinCaster(paladinBuild(t, 3, 16))
	up.build.Features.PaladinStyle = blessedWarriorStyle
	up.build.Features.BlessedCantrips, up.build.Features.BlessedCantripReplacedAt = []string{"guidance", "sacred-flame"}, 2
	b = up.fresh()
	_, next, err = ResolvePaladinStyle(&b, up.sheet(), "paladin-style/swap-cantrip/guidance/light")
	if err != nil || !slices.Equal(next.BlessedCantrips, []string{"light", "sacred-flame"}) || next.BlessedCantripReplacedAt != 3 {
		t.Fatalf("swap: %+v %v", next, err)
	}
	if !slices.Equal(b.Features.BlessedCantrips, []string{"guidance", "sacred-flame"}) {
		t.Fatal("preview changed the build")
	}
	for name, entry := range map[string]string{
		"not known":    "paladin-style/swap-cantrip/mending/resistance",
		"already held": "paladin-style/swap-cantrip/guidance/sacred-flame",
		"Wizard-only":  "paladin-style/swap-cantrip/guidance/fire-bolt",
		"two swaps":    "paladin-style/swap-cantrip/guidance/mending/sacred-flame/resistance",
	} {
		b = up.fresh()
		if _, _, err := ResolvePaladinStyle(&b, up.sheet(), entry); err == nil {
			t.Errorf("%s accepted", name)
		}
	}

	// Light casts from the Paladin's Holy Symbol and can be saved.
	up.build.Features.BlessedCantrips, up.build.Features.BlessedCantripReplacedAt = next.BlessedCantrips, next.BlessedCantripReplacedAt
	b = up.fresh()
	light, err := CastLight(&b, up.sheet(), "item-1", "Longsword", "white", "cast-l", 100)
	if err != nil || light.After == nil {
		t.Fatalf("Light: %+v %v", light, err)
	}
	up.build.Casting.Light = light.After
	up.sheet()
	// A Paladin without it can't cast it.
	b = g.fresh()
	if _, err := CastLight(&b, g.sheet(), "item-1", "Longsword", "white", "cast-n", 100); err == nil {
		t.Error("unknown Light cast")
	}
}
