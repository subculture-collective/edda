package srd521

import (
	"slices"
	"testing"
)

var sorcererCantripSet = []string{FireBoltSpell, RayOfFrostSpell, ShockingGraspSpell, AcidSplashSpell}

// #1180: a Sorcerer knows 4 cantrips, a fifth at level 4 and a sixth at level
// 10, and may replace one when it gains a Sorcerer level.
func TestSorcererCantripsFollowTheTableAndLevelGain(t *testing.T) {
	g := arcaneCaster(sorcerer(t, 3, 16), slices.Concat(sorcererCantripSet, []string{BurningHandsSpell, DetectMagicID})...)
	b := g.fresh()
	if _, _, err := ApplySorcererChoice(&b, 3, "learn-sorcerer-cantrip/"+ChillTouchSpell); err == nil {
		t.Error("a fifth cantrip at level 3")
	}
	five, c, err := ApplySorcererChoice(&b, 4, "learn-sorcerer-cantrip/"+ChillTouchSpell)
	if err != nil || !slices.Equal(c.Added, []string{ChillTouchSpell}) || len(five.Casting.SpellCohort.Spells) != 7 || len(b.Casting.SpellCohort.Spells) != 6 {
		t.Fatalf("fifth cantrip: %+v %v", c, err)
	}
	if _, _, err := ApplySorcererChoice(five, 9, "learn-sorcerer-cantrip/"+PrestidigitationSpell); err == nil {
		t.Error("a sixth cantrip at level 9")
	}
	if six, _, err := ApplySorcererChoice(five, 10, "learn-sorcerer-cantrip/"+PrestidigitationSpell); err != nil || len(six.Casting.SpellCohort.Spells) != 8 {
		t.Errorf("sixth cantrip at level 10: %v", err)
	}
	for entry, why := range map[string]string{
		"learn-sorcerer-cantrip/" + FireBoltSpell:     "already known",
		"learn-sorcerer-cantrip/" + BurningHandsSpell: "a level 1 spell in the cantrips",
		"learn-sorcerer-cantrip/" + SacredFlameSpell:  "not on the Sorcerer list",
		"learn-sorcerer-cantrip/unknown-effect":       "an unknown effect",
		"learn-sorcerer-cantrip/":                     "no spell",
		"learn-sorcerer-cantrip/a/b":                  "two spells",
		"learn-cantrip/" + ChillTouchSpell:            "another class's verb",
	} {
		if _, _, err := ApplySorcererChoice(&b, 4, entry); err == nil {
			t.Errorf("%s accepted: %s", entry, why)
		}
	}

	// One replacement for each Sorcerer level: a second at the same level is
	// refused, the next level allows another.
	swapped, c, err := ApplySorcererChoice(&b, 3, "swap-sorcerer-cantrip/"+FireBoltSpell+"/"+ChillTouchSpell)
	if err != nil || !slices.Equal(c.Removed, []string{FireBoltSpell}) || !slices.Equal(c.Added, []string{ChillTouchSpell}) || swapped.Features.SorcererCantripReplacedAt != 3 || b.Features.SorcererCantripReplacedAt != 0 {
		t.Fatalf("swap: %+v %v", c, err)
	}
	if _, _, err := ApplySorcererChoice(swapped, 3, "swap-sorcerer-cantrip/"+RayOfFrostSpell+"/"+PrestidigitationSpell); err == nil {
		t.Error("two replacements at one level")
	}
	if _, _, err := ApplySorcererChoice(swapped, 4, "swap-sorcerer-cantrip/"+RayOfFrostSpell+"/"+PrestidigitationSpell); err != nil {
		t.Errorf("the next level's replacement: %v", err)
	}
	for _, entry := range []string{
		"swap-sorcerer-cantrip/" + BurningHandsSpell + "/" + ChillTouchSpell,            // not a cantrip
		"swap-sorcerer-cantrip/" + FireBoltSpell + "/" + BurningHandsSpell,              // a spell for a cantrip
		"swap-sorcerer-cantrip/" + FireBoltSpell + "/" + FireBoltSpell,                  // the same
		"swap-sorcerer-cantrip/" + FireBoltSpell + "/" + RayOfFrostSpell,                // known
		"swap-sorcerer-cantrip/" + ChillTouchSpell + "/" + PrestidigitationSpell,        // not known
		"swap-sorcerer-cantrip/" + FireBoltSpell + "/" + SacredFlameSpell,               // off the list
		"swap-sorcerer-cantrip/" + FireBoltSpell,                                        // one name
		"swap-sorcerer-cantrip/" + FireBoltSpell + "/" + ChillTouchSpell + "/" + "more", // three names
	} {
		if _, _, err := ApplySorcererChoice(&b, 3, entry); err == nil {
			t.Errorf("%s accepted", entry)
		}
	}
	// Only the isolated Sorcerer with the cast entitlement chooses.
	w := arcaneWizard(t, 3, wizardBook(3)).fresh()
	if _, _, err := ApplySorcererChoice(&w, 3, "learn-sorcerer-cantrip/"+ChillTouchSpell); err == nil {
		t.Error("a Wizard chose Sorcerer cantrips")
	}
}

// #1181: a Sorcerer prepares 2 level 1 spells at level 1, the table's count
// after that from the levels it has slots for, and replaces one on each level
// gain. Draconic Spells are always prepared and outside the count.
func TestSorcererPreparedSpellsFollowTheTableAndLevelGain(t *testing.T) {
	// Level 1: two level 1 spells, never a level 2 spell.
	g := arcaneCaster(sorcerer(t, 1, 16), slices.Concat(sorcererCantripSet, []string{BurningHandsSpell})...)
	b := g.fresh()
	two, _, err := ApplySorcererChoice(&b, 1, "learn-sorcerer-spell/"+DetectMagicID)
	if err != nil || len(two.Casting.SpellCohort.Spells) != 6 {
		t.Fatalf("second spell: %v", err)
	}
	for _, entry := range []string{"learn-sorcerer-spell/" + SleepSpell, "learn-sorcerer-spell/" + BlurSpell} {
		if _, _, err := ApplySorcererChoice(two, 1, entry); err == nil {
			t.Errorf("%s accepted at level 1", entry)
		}
	}
	if _, _, err := ApplySorcererChoice(&b, 1, "learn-sorcerer-spell/"+BlurSpell); err == nil {
		t.Error("an initial level 2 spell")
	}

	// Level 3: six prepared spells of level 1 and 2.
	leveled := []string{BurningHandsSpell, DetectMagicID, FogCloudSpell, SleepSpell, BlurSpell}
	g = arcaneCaster(sorcerer(t, 3, 16), slices.Concat(sorcererCantripSet, leveled)...)
	b = g.fresh()
	six, c, err := ApplySorcererChoice(&b, 3, "learn-sorcerer-spell/"+WebSpell)
	if err != nil || !slices.Equal(c.Added, []string{WebSpell}) {
		t.Fatalf("sixth spell: %+v %v", c, err)
	}
	if _, _, err := ApplySorcererChoice(six, 3, "learn-sorcerer-spell/"+MistyStepSpell); err == nil {
		t.Error("a seventh spell at level 3")
	}
	if _, _, err := ApplySorcererChoice(&b, 3, "learn-sorcerer-spell/"+FireballSpell); err == nil {
		t.Error("a level 3 spell with no level 3 slot")
	}
	for entry, why := range map[string]string{
		"learn-sorcerer-spell/" + BurningHandsSpell: "already prepared",
		"learn-sorcerer-spell/" + FireBoltSpell:     "a cantrip",
		"learn-sorcerer-spell/" + SacredFlameSpell:  "off the list",
		"learn-sorcerer-spell/not-a-spell":          "unknown",
	} {
		if _, _, err := ApplySorcererChoice(&b, 3, entry); err == nil {
			t.Errorf("%s accepted: %s", entry, why)
		}
	}

	// A replacement happens on a level gain, once; a rest is not one.
	swapped, c, err := ApplySorcererChoice(six, 3, "swap-sorcerer-spell/"+BurningHandsSpell+"/"+MistyStepSpell)
	if err != nil || !slices.Equal(c.Removed, []string{BurningHandsSpell}) || swapped.Features.SorcererSpellReplacedAt != 3 {
		t.Fatalf("swap: %+v %v", c, err)
	}
	if _, _, err := ApplySorcererChoice(swapped, 3, "swap-sorcerer-spell/"+SleepSpell+"/"+MagicMissileSpell); err == nil {
		t.Error("two replacements at one level")
	}
	if _, _, err := ApplySorcererChoice(swapped, 4, "swap-sorcerer-spell/"+SleepSpell+"/"+MagicMissileSpell); err != nil {
		t.Errorf("the next level's replacement: %v", err)
	}
	// A cantrip replacement is separate from a spell replacement.
	if _, _, err := ApplySorcererChoice(swapped, 3, "swap-sorcerer-cantrip/"+FireBoltSpell+"/"+ChillTouchSpell); err != nil {
		t.Errorf("a cantrip replacement after a spell one: %v", err)
	}
	for _, entry := range []string{
		"swap-sorcerer-spell/" + FireBoltSpell + "/" + MistyStepSpell,            // a cantrip
		"swap-sorcerer-spell/" + BurningHandsSpell + "/" + ChillTouchSpell,       // a cantrip for a spell
		"swap-sorcerer-spell/" + BurningHandsSpell + "/" + FireballSpell,         // no level 3 slot
		"swap-sorcerer-spell/" + BurningHandsSpell + "/" + SleepSpell,            // already prepared
		"swap-sorcerer-spell/" + MistyStepSpell + "/" + MagicMissileSpell,        // not prepared
		"swap-sorcerer-spell/" + BurningHandsSpell + "/" + BurningHandsSpell,     // the same
		"swap-sorcerer-spell/" + BurningHandsSpell + "/" + SleepSpell + "/extra", // three names
	} {
		if _, _, err := ApplySorcererChoice(&b, 3, entry); err == nil {
			t.Errorf("%s accepted", entry)
		}
	}
}

func TestSorcererDraconicSpellsAreAlwaysPreparedOutsideTheCount(t *testing.T) {
	leveled := []string{BurningHandsSpell, DetectMagicID, FogCloudSpell, SleepSpell, BlurSpell, WebSpell}
	g := arcaneCaster(draconic(t, 3), slices.Concat(sorcererCantripSet, leveled)...)
	sheet := g.sheet()
	// Six chosen spells at level 3, and four Draconic spells besides: only the
	// ones the cohort can cast are listed, and none counts against the six.
	b := g.fresh()
	if got := sorcererAlwaysPrepared(&b, 3); !slices.Equal(got, []string{"alter-self", ChromaticOrbSpell, "command", "dragons-breath"}) {
		t.Fatalf("Draconic Spells at 3: %v", got)
	}
	if s := spellNamed(sheet, ChromaticOrbSpell); s == nil || !s.Prepared || !slices.Equal(s.SlotLevels, []int{1, 2}) {
		t.Fatalf("Chromatic Orb: %+v", s)
	}
	if !CohortEntitledAt(&b, 3, ChromaticOrbSpell) {
		t.Error("an always-prepared spell is not entitled")
	}
	if _, _, err := ApplySorcererChoice(&b, 3, "learn-sorcerer-spell/"+MistyStepSpell); err == nil {
		t.Error("a seventh chosen spell, counting nothing for Draconic Spells")
	}
	if _, _, err := ApplySorcererChoice(&b, 3, "swap-sorcerer-spell/"+BurningHandsSpell+"/"+ChromaticOrbSpell); err == nil {
		t.Error("replacing a spell with an always-prepared one")
	}
	// Levels add pairs: Fear and Fly at 5, Arcane Eye and Charm Monster at 7,
	// Legend Lore and Summon Dragon at 9.
	for level, want := range map[int]int{2: 0, 3: 4, 4: 4, 5: 6, 6: 6, 7: 8, 9: 10, 20: 10} {
		if got := len(sorcererAlwaysPrepared(&b, level)); got != want {
			t.Errorf("level %d always prepares %d spells, want %d", level, got, want)
		}
	}
	// Only a Draconic Sorcerer has them.
	plain := arcaneCaster(sorcerer(t, 3, 16), slices.Concat(sorcererCantripSet, leveled)...).fresh()
	if sorcererAlwaysPrepared(&plain, 3) != nil || CohortEntitledAt(&plain, 3, ChromaticOrbSpell) {
		t.Error("a Sorcerer with no subclass has Draconic Spells")
	}
	// Seven chosen spells at level 3 are too many, whatever else is prepared.
	over := arcaneCaster(draconic(t, 3), slices.Concat(sorcererCantripSet, leveled, []string{MistyStepSpell})...)
	if _, err := over.project(); err == nil {
		t.Error("seven chosen spells at level 3 projected")
	}
}
