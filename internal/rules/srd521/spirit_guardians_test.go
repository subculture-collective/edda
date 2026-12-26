package srd521

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
)

type guardianFixture struct {
	t     *testing.T
	build Build
	level int
	hp    int
	xp    int
}

func newGuardianFixture(t *testing.T, level int) *guardianFixture {
	t.Helper()
	raw, err := os.ReadFile(fmt.Sprintf("testdata/cleric%d_spirit_guardians.json", level))
	if err != nil {
		t.Fatal(err)
	}
	var envelope struct {
		Build Build `json:"srd521"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		t.Fatal(err)
	}
	vitals := map[int][2]int{5: {38, 6500}, 7: {52, 23000}}[level]
	return &guardianFixture{t: t, build: envelope.Build, level: level, hp: vitals[0], xp: vitals[1]}
}

func (f *guardianFixture) project() (*CharacterSheet, error) {
	raw, err := json.Marshal(map[string]any{"srd521": f.build})
	if err != nil {
		f.t.Fatal(err)
	}
	return Project(raw, f.level, f.hp, f.hp, f.xp)
}

func (f *guardianFixture) sheet() *CharacterSheet {
	f.t.Helper()
	sheet, err := f.project()
	if err != nil {
		f.t.Fatal(err)
	}
	return sheet
}

func (f *guardianFixture) cast(slot int, designated ...string) (*EffectReceipt, error) {
	return CastSpiritGuardians(&f.build, f.sheet(), SpiritGuardiansInput{ActionID: "cast-1", CasterID: "caster", SlotLevel: slot, DesignatedIDs: designated, Designated: designated, Now: 28800})
}

func TestSpiritGuardiansFixtureProjectsLevelFiveAndSeven(t *testing.T) {
	for level, want := range map[int]struct {
		slots     []int
		resources []string
	}{5: {[]int{3}, []string{"spell-slot-3:2/2", "hit-dice:5/5"}}, 7: {[]int{3, 4}, []string{"spell-slot-3:3/3", "spell-slot-4:1/1", "hit-dice:7/7"}}} {
		sheet := newGuardianFixture(t, level).sheet()
		var resources []string
		for _, r := range sheet.Resources {
			resources = append(resources, fmt.Sprintf("%s:%d/%d", r.ID, r.Current, r.Maximum))
		}
		if !IsSpiritGuardiansFixture(sheet) || sheet.Proficiency.Value != 3 || sheet.Spellcasting.Modifier.Value != 3 || sheet.Saves["wisdom"].Value != 6 || sheet.Saves["constitution"].Value != 2 || sheet.Skills["insight"].Value != 6 {
			t.Fatalf("level %d sheet: %+v", level, sheet)
		}
		if len(sheet.Spellcasting.Spells) != 1 || sheet.Spellcasting.Spells[0].ID != SpiritGuardians || !slices.Equal(sheet.Spellcasting.Spells[0].SlotLevels, want.slots) || !slices.Equal(resources, want.resources) {
			t.Fatalf("level %d spells %+v resources %v", level, sheet.Spellcasting.Spells, resources)
		}
	}
}

func TestSpiritGuardiansFixtureNeedsItsExplicitEntitlement(t *testing.T) {
	for name, mutate := range map[string]func(*guardianFixture){
		"not entitled":    func(f *guardianFixture) { f.build.Casting.SpiritGuardians.Entitled = false },
		"other profile":   func(f *guardianFixture) { f.build.Casting.SpiritGuardians.Profile = "imported" },
		"no entitlement":  func(f *guardianFixture) { f.build.Casting.SpiritGuardians = nil },
		"level six":       func(f *guardianFixture) { f.level = 6 },
		"extra slot":      func(f *guardianFixture) { f.build.Casting.SpiritGuardians.Level4Slots = 1 },
		"other casting":   func(f *guardianFixture) { f.build.Casting.IsolatedBless = true },
		"level one slots": func(f *guardianFixture) { f.build.Casting.Slots = 2 },
		"armored":         func(f *guardianFixture) { f.build.Armor = "chain-mail" },
		"too little XP":   func(f *guardianFixture) { f.xp = 6499 },
		"other cast in save": func(f *guardianFixture) {
			f.build.Casting.Concentration = &Concentration{ID: "x", Spell: "shield-of-faith", ExpiresAt: 600}
		},
	} {
		f := newGuardianFixture(t, 5)
		mutate(f)
		if sheet, err := f.project(); err == nil {
			t.Fatalf("%s projected: %+v", name, sheet)
		}
	}
}

func TestSpiritGuardiansCastSpendsOneSlotAndKeepsTheDesignation(t *testing.T) {
	f := newGuardianFixture(t, 5)
	f.build.Casting.Concentration = nil
	receipt, err := f.cast(3, "ally")
	if err != nil {
		t.Fatal(err)
	}
	c := f.build.Casting.Concentration
	if receipt.SlotsBefore != 2 || receipt.SlotsAfter != 1 || f.build.Casting.SpiritGuardians.Level3Slots != 1 || c == nil || c.ID != "cast-1" || c.ExpiresAt != 28800+600 {
		t.Fatalf("cast: %+v %+v", receipt, c)
	}
	effect := c.SpiritGuardians
	if effect.SaveDC != 14 || effect.SlotLevel != 3 || effect.DamageType != "radiant" || effect.DamageDice() != 3 || !slices.Equal(effect.UnaffectedIDs, []string{"ally"}) {
		t.Fatalf("operands: %+v", effect)
	}
	// Reload restores the cast, designation and remaining duration exactly.
	reloaded := f.sheet().Concentration
	if reloaded == nil || reloaded.ID != "cast-1" || reloaded.ExpiresAt != c.ExpiresAt || !slices.Equal(reloaded.SpiritGuardians.UnaffectedIDs, []string{"ally"}) {
		t.Fatalf("reload: %+v", reloaded)
	}
	// Casting again replaces the earlier Concentration through the same field.
	second, err := CastSpiritGuardians(&f.build, f.sheet(), SpiritGuardiansInput{ActionID: "cast-2", CasterID: "caster", SlotLevel: 3, Now: 28900})
	if err != nil || second.Before.ID != "cast-1" || f.build.Casting.Concentration.ID != "cast-2" || len(f.build.Casting.Concentration.SpiritGuardians.UnaffectedIDs) != 0 {
		t.Fatalf("replacement: %+v %v", second, err)
	}
	if reason := SpiritGuardiansCastReason(&f.build, f.sheet(), 3); !strings.Contains(reason, "No level 3 spell slot remains") {
		t.Fatalf("exhausted: %q", reason)
	}
}

func TestSpiritGuardiansCastRefusals(t *testing.T) {
	for name, tc := range map[string]struct {
		level, slot int
		alignment   string
		dc          int
		designated  []string
		want        string
	}{
		"level two slot":                    {5, 2, "good", 14, nil, "level 3 or higher"},
		"level five has no level four slot": {5, 4, "good", 14, nil, "no level 4 spell slot"},
		"unaligned":                         {5, 3, "unaligned", 14, nil, "unaligned caster"},
		"unknown alignment":                 {5, 3, "", 14, nil, "unknown"},
		"misspelled alignment":              {7, 3, "Good", 14, nil, "unknown"},
		"unknown DC":                        {5, 3, "good", 0, nil, "spell save DC is unknown"},
		"caster designated":                 {5, 3, "good", 14, []string{"caster"}, "Including yourself"},
		"duplicate designation":             {5, 3, "good", 14, []string{"a", "a"}, "distinct"},
	} {
		f := newGuardianFixture(t, tc.level)
		f.build.Casting.SpiritGuardians.Alignment, f.build.Casting.SpiritGuardians.SaveDC = tc.alignment, tc.dc
		before := *f.build.Casting.SpiritGuardians
		if _, err := f.cast(tc.slot, tc.designated...); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%s: %v", name, err)
		}
		if *f.build.Casting.SpiritGuardians != before || f.build.Casting.Concentration != nil {
			t.Fatalf("%s mutated the caster", name)
		}
	}
	if reason := SpiritGuardiansCastReason(nil, nil, 3); !strings.Contains(reason, "not available") {
		t.Fatalf("no entitlement: %q", reason)
	}
}

func guardianCast(t *testing.T, level, slot int, alignment string, designated ...string) *Concentration {
	t.Helper()
	f := newGuardianFixture(t, level)
	f.build.Casting.SpiritGuardians.Alignment = alignment
	if _, err := f.cast(slot, designated...); err != nil {
		t.Fatal(err)
	}
	return f.build.Casting.Concentration
}

var guardianTurn = TurnIdentity{EncounterID: "fight", Round: 1, OwnerID: "caster", Sequence: 1}

func TestSpiritGuardiansSaveDamage(t *testing.T) {
	for _, tc := range []struct {
		level, slot int
		alignment   string
		dice        []int
		die         int
		damageType  string
		damage      int
		success     bool
	}{
		// DC 14 against Wisdom save +1: 12 fails and 13 succeeds.
		{5, 3, "good", []int{4, 5, 6}, 12, "radiant", 15, false},
		{5, 3, "good", []int{4, 5, 6}, 13, "radiant", 7, true},
		{5, 3, "neutral", []int{4, 5, 6}, 12, "radiant", 15, false},
		{5, 3, "evil", []int{4, 5, 6}, 12, "necrotic", 15, false},
		{7, 4, "good", []int{4, 5, 6, 3}, 12, "radiant", 18, false},
		{7, 4, "good", []int{4, 5, 6, 3}, 13, "radiant", 9, true},
	} {
		faces := zeroFaces(append(slices.Clone(tc.dice), tc.die))
		saves, err := ResolveEmanationSaves(guardianCast(t, tc.level, tc.slot, tc.alignment), "caster", guardianTurn, TriggerTurnEnd, []EmanationCreature{{ID: "foe", Name: "Foe", WisdomSave: 1}}, &faces)
		if err != nil || len(saves) != 1 || len(faces) != 0 {
			t.Fatalf("level %d: %+v %v", tc.level, saves, err)
		}
		save := saves[0]
		if save.Damage != tc.damage || save.DamageType != tc.damageType || save.Success != tc.success || save.SaveDC != 14 || save.Total != tc.die+1 || !slices.Equal(save.DamageDice, tc.dice) {
			t.Fatalf("level %d %s die %d: %+v", tc.level, tc.alignment, tc.die, save)
		}
		raw, err := json.Marshal(save.PublicReceipt())
		if err != nil {
			t.Fatal(err)
		}
		for _, private := range []string{`"die"`, `"modifier"`, `"total"`, `"hp`} {
			if strings.Contains(string(raw), private) {
				t.Fatalf("public receipt discloses %s: %s", private, raw)
			}
		}
	}
}

func TestSpiritGuardiansOneRollForCreaturesThatSaveTogether(t *testing.T) {
	// Three damage dice once, then each creature's own d20; the blessed one
	// adds its d4.
	dice := &blessDice{t: t, values: []int{3, 4, 5, 11, 11, 1}, sides: []int{8, 8, 8, 20, 20, 4}}
	saves, err := ResolveEmanationSaves(guardianCast(t, 5, 3, "good"), "caster", guardianTurn, TriggerEmanationMoved, []EmanationCreature{{ID: "a", Name: "A", WisdomSave: 1}, {ID: "b", Name: "B", WisdomSave: 0, Bless: "bless-cast"}}, dice)
	if err != nil || len(saves) != 2 || len(dice.values) != 0 {
		t.Fatalf("saves: %+v %v", saves, err)
	}
	if saves[0].Rolled != 15 || saves[1].Rolled != 15 || saves[0].Success || saves[0].Damage != 15 || !saves[1].Success || saves[1].Damage != 7 || saves[1].Bless.Die != 2 || saves[1].Total != 14 {
		t.Fatalf("shared roll: %+v", saves)
	}
}

// Advantage on Wisdom saves counts here too: the creature keeps the higher of two d20s.
func TestSpiritGuardiansSaveWithAdvantage(t *testing.T) {
	dice := &blessDice{t: t, values: []int{3, 4, 5, 2, 13, 2}, sides: []int{8, 8, 8, 20, 20, 20}}
	saves, err := ResolveEmanationSaves(guardianCast(t, 5, 3, "good"), "caster", guardianTurn, TriggerTurnEnd, []EmanationCreature{{ID: "a", Name: "A", WisdomSave: 1, Advantage: []string{BeaconOfHopeAdvantage}}, {ID: "b", Name: "B", WisdomSave: 1}}, dice)
	if err != nil || len(dice.values) != 0 || saves[0].Die != 14 || !saves[0].Success || saves[1].Die != 3 || saves[1].Success {
		t.Fatalf("saves: %+v %v", saves, err)
	}
}

func TestSpiritGuardiansResolveRefusals(t *testing.T) {
	cast := guardianCast(t, 5, 3, "good", "ally")
	one := []EmanationCreature{{ID: "foe", Name: "Foe"}}
	for name, tc := range map[string]struct {
		cast      *Concentration
		turn      TurnIdentity
		trigger   string
		creatures []EmanationCreature
	}{
		"start of turn trigger": {cast, guardianTurn, "creature-starts-turn-inside", one},
		"cast trigger":          {cast, guardianTurn, "cast", one},
		"designated creature":   {cast, guardianTurn, TriggerTurnEnd, []EmanationCreature{{ID: "ally"}}},
		"the caster":            {cast, guardianTurn, TriggerTurnEnd, []EmanationCreature{{ID: "caster"}}},
		"same creature twice":   {cast, guardianTurn, TriggerTurnEnd, []EmanationCreature{{ID: "foe"}, {ID: "foe"}}},
		"ended cast":            {nil, guardianTurn, TriggerTurnEnd, one},
		"incomplete turn":       {cast, TurnIdentity{Round: 1}, TriggerTurnEnd, one},
	} {
		dice := &zeroFaces{}
		if saves, err := ResolveEmanationSaves(tc.cast, "caster", tc.turn, tc.trigger, tc.creatures, dice); err == nil {
			t.Fatalf("%s accepted: %+v", name, saves)
		}
	}
}

func TestSpiritGuardiansOncePerTurn(t *testing.T) {
	cast := guardianCast(t, 5, 3, "good", "ally")
	ids := []string{"foe", "ally", "caster", "second"}
	saved := map[EmanationSaveKey]bool{}
	if due := EmanationTargets(cast, "caster", guardianTurn, ids, saved); !slices.Equal(due, []string{"foe", "second"}) {
		t.Fatalf("first trigger: %v", due)
	}
	saved[EmanationSaveKey{cast.ID, "foe", guardianTurn}] = true
	if due := EmanationTargets(cast, "caster", guardianTurn, ids, saved); !slices.Equal(due, []string{"second"}) {
		t.Fatalf("same turn: %v", due)
	}
	// A later turn in the same round is a new turn, as is the next round.
	for _, turn := range []TurnIdentity{{"fight", 1, "foe", 2}, {"fight", 2, "caster", 3}} {
		if due := EmanationTargets(cast, "caster", turn, ids, saved); !slices.Equal(due, []string{"foe", "second"}) {
			t.Fatalf("%+v: %v", turn, due)
		}
	}
	if due := EmanationTargets(nil, "caster", guardianTurn, ids, saved); due != nil {
		t.Fatalf("ended cast: %v", due)
	}
}

func TestSpiritGuardiansMembershipDistances(t *testing.T) {
	for _, tc := range []struct {
		feet   int
		cover  string
		inside bool
	}{{0, "none", true}, {10, "none", true}, {15, "three-quarters", true}, {15, "total", false}, {20, "none", false}} {
		if EmanationContains(tc.feet, tc.cover) != tc.inside {
			t.Fatalf("%d feet, %s cover: want %t", tc.feet, tc.cover, tc.inside)
		}
	}
}

func TestSpiritGuardiansHalvesEverySpeed(t *testing.T) {
	base := map[string]int{"walk": 30, "fly": 40}
	if got := ProjectSpeeds(base, true); !maps.Equal(got, map[string]int{"walk": 15, "fly": 20}) {
		t.Fatalf("projected: %v", got)
	}
	if got := ProjectSpeeds(base, false); !maps.Equal(got, base) || !maps.Equal(base, map[string]int{"walk": 30, "fly": 40}) {
		t.Fatalf("outside or base changed: %v %v", got, base)
	}
	if HalvedSpeed(25) != 12 || SpeedValue(25, true).Value != 12 || SpeedValue(25, false).Value != 25 {
		t.Fatal("halving must round down")
	}
	derivation := SpeedValue(30, true).Derivation
	last := derivation[len(derivation)-1]
	if last.SourceID != SwitchingSpeedAdaptationSource || last.Value != 0 || !strings.Contains(last.Label, "not source text") {
		t.Fatalf("adaptation not labelled: %+v", derivation)
	}
	for _, tc := range []struct {
		left, speed int
		halved      bool
		want        int
	}{
		{30, 30, true, 15}, {20, 30, true, 5}, {10, 30, true, -5}, {30, 30, false, 30}, {15, 25, true, 2}, {25, 30, false, 25},
	} {
		if got := SwitchingMovementLeft(tc.left, tc.speed, tc.halved); got != tc.want {
			t.Fatalf("%+v: %d", tc, got)
		}
	}
}

func TestSpiritGuardiansLifecycleAndConcentrationEndings(t *testing.T) {
	f := newGuardianFixture(t, 5)
	if _, err := f.cast(3); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{ShortRest, LongRest} {
		if _, err := Lifecycle(&f.build, f.sheet(), kind, "", "rest", 28800, &zeroFaces{}); err == nil {
			t.Fatalf("%s accepted for the fixture", kind)
		}
	}
	// A failed Constitution save after damage ends it through #353's adapter:
	// d20 1 + 2 against DC 10.
	damaged, err := ResolveConcentrationEvents(&f.build, f.sheet(), []ConcentrationEvent{{Kind: ConcentrationDamageSource, SourceID: "hit", Damage: 4, HPAfter: 34}}, 28800, &zeroFaces{1})
	if err != nil || len(damaged) != 1 || damaged[0].Check == nil || damaged[0].SlotsBefore != 1 || damaged[0].SlotsAfter != 1 || f.build.Casting.Concentration != nil {
		t.Fatalf("damage ending: %+v %v", damaged, err)
	}
	if f.build.Casting.SpiritGuardians.Level3Slots != 1 {
		t.Fatal("ending refunded the slot")
	}
	f = newGuardianFixture(t, 5)
	if _, err := f.cast(3); err != nil {
		t.Fatal(err)
	}
	ended, err := Lifecycle(&f.build, f.sheet(), EndConcentration, "", "end", 28800, nil)
	if err != nil || ended.After != nil || ended.SlotsBefore != 1 || ended.SlotsAfter != 1 || f.build.Casting.SpiritGuardians.Level3Slots != 1 {
		t.Fatalf("voluntary end: %+v %v", ended, err)
	}
	f = newGuardianFixture(t, 5)
	if _, err := f.cast(3); err != nil {
		t.Fatal(err)
	}
	waited, err := Lifecycle(&f.build, f.sheet(), WaitMinute, "", "wait", 28800+540, nil)
	if err != nil || waited.After != nil || !strings.Contains(waited.Reason, "Spirit Guardians expired") {
		t.Fatalf("ten minutes: %+v %v", waited, err)
	}
}
