package game

import (
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// What a feature offers follows what is spent, running or created.
func TestClassActionsFollowTheCharacter(t *testing.T) {
	blade := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	for name, tc := range map[string]struct {
		capabilities []string
		resources    map[string]int
		held         []HeldWeapon
		want         []string
	}{
		"nothing":            {nil, nil, nil, nil},
		"Dragon Wings, left": {[]string{srd521.FeatureDragonWings}, map[string]int{srd521.FeatureDragonWings: 1, "sorcery-points": 5}, nil, []string{"dragon-wings"}},
		"Dragon Wings, out": {[]string{srd521.FeatureDragonWings, "dragon-wings-active"}, map[string]int{"sorcery-points": 3}, nil,
			[]string{"dragon-wings", "dragon-wings:" + srd521.DragonWingsDismissEntry, "dragon-wings:" + srd521.DragonWingsRestoreEntry}},
		"Dragon Wings, too few points": {[]string{srd521.FeatureDragonWings}, map[string]int{"sorcery-points": 2}, nil, []string{"dragon-wings"}},
		"Holy Nimbus, spent": {[]string{srd521.FeatureHolyNimbus}, map[string]int{"spell-slot-5": 1}, nil,
			[]string{"holy-nimbus", "holy-nimbus:" + srd521.HolyNimbusRestoreEntry}},
		"Holy Nimbus, active and spent": {[]string{srd521.FeatureHolyNimbus, "holy-nimbus-active"}, nil, nil,
			[]string{"holy-nimbus", "holy-nimbus:" + srd521.HolyNimbusDismissEntry}},
		// A Bard regains a use with a slot of its own that is left; a Sorcerer
		// turns created slots into points too.
		"Font of Inspiration": {[]string{srd521.FeatureFontOfInspiration}, map[string]int{"spell-slot-1": 0, "spell-slot-3": 2, "created-slot-2": 1}, nil, []string{"font-of-inspiration/3"}},
		"Font of Magic": {[]string{srd521.FeatureFontOfMagic}, map[string]int{"spell-slot-1": 1, "created-slot-2": 1}, nil, []string{
			"flexible-casting-points/1", "flexible-casting-points/2",
			"flexible-casting-slot/1", "flexible-casting-slot/2", "flexible-casting-slot/3", "flexible-casting-slot/4", "flexible-casting-slot/5"}},
	} {
		t.Run(name, func(t *testing.T) {
			sheet := &srd521.CharacterSheet{Scope: "test-features-isolated-fixture"}
			for _, id := range tc.capabilities {
				sheet.Capabilities = append(sheet.Capabilities, srd521.Capability{ID: id, Playable: true})
			}
			for id, n := range tc.resources {
				sheet.Resources = append(sheet.Resources, srd521.Resource{ID: id, Current: n, Maximum: 9})
			}
			var got []string
			for _, a := range ClassActions(sheet, tc.held, false) {
				line := strings.TrimPrefix(a.Kind, "combat-")
				if a.EntryID != "" {
					line += ":" + a.EntryID
				}
				if a.SlotLevel > 0 {
					line += "/" + string(rune('0'+a.SlotLevel))
				}
				got = append(got, line)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}

	// A Paladin imbues each weapon it holds.
	paladin := &srd521.CharacterSheet{Scope: "paladin-3-features-isolated-fixture", Capabilities: []srd521.Capability{{ID: srd521.FeatureChannelDivinity, Playable: true}}}
	actions := ClassActions(paladin, []HeldWeapon{{blade, "Longsword"}}, false)
	if !slices.ContainsFunc(actions, func(a srd521.ClassAction) bool {
		return a.EntryID == srd521.ChannelSacredWeapon+":"+blade.String() && strings.Contains(a.Label, "Longsword")
	}) {
		t.Errorf("Sacred Weapon: %+v", actions)
	}
	// Magical Cunning says how much it regains.
	for _, master := range []bool{false, true} {
		warlock := &srd521.CharacterSheet{Scope: "warlock-20-features-isolated-fixture", Capabilities: []srd521.Capability{{ID: srd521.FeatureMagicalCunning, Playable: true}, {ID: srd521.FeatureEldritchMaster, Playable: master}}}
		if got := ClassActions(warlock, nil, false); len(got) != 1 || strings.Contains(got[0].Label, "all your expended") != master {
			t.Errorf("Eldritch Master %v: %+v", master, got)
		}
	}
	// Two of the Epic Boons have an action.
	boons := &srd521.CharacterSheet{Scope: "fighter-19-feat-selection-isolated-fixture", Capabilities: []srd521.Capability{{ID: "feat-" + srd521.FeatBoonOfFate}, {ID: "feat-" + srd521.FeatBoonOfTheNightSpirit}, {ID: "feat-" + srd521.FeatBoonOfDimensionalTravel}}}
	if got := ClassActions(boons, nil, false); len(got) != 2 || got[0].Kind != combat.EncounterNightSpirit || got[1].Kind != combat.EncounterBlinkSteps {
		t.Errorf("Epic Boons: %+v", got)
	}
	// Another rules record has no class features to list.
	if got := ClassActions(&srd521.CharacterSheet{Scope: "ordinary-level-1", Capabilities: []srd521.Capability{{ID: srd521.FeatureRage, Playable: true}}}, nil, false); got != nil {
		t.Errorf("without class features: %+v", got)
	}
}
