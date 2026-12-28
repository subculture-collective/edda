package srd521

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// traitBuild is a level 1 character's saved build and its sheet.
func traitBuild(t *testing.T, species, lineage, class string) (*Build, *CharacterSheet) {
	t.Helper()
	_, stats := speciesCharacter(t, species, lineage, class)
	var env struct {
		Build Build `json:"srd521"`
	}
	if err := json.Unmarshal(stats, &env); err != nil {
		t.Fatal(err)
	}
	return &env.Build, traitSheet(t, &env.Build)
}

func traitSheet(t *testing.T, b *Build) *CharacterSheet {
	t.Helper()
	stats, err := json.Marshal(map[string]any{"srd521": b})
	if err != nil {
		t.Fatal(err)
	}
	hp := classTraitTable[b.Class].hitDie + abilityModifier(b.Abilities["constitution"]) + speciesHP(b, 1)
	sheet, err := Project(stats, 1, hp, hp, 0)
	if err != nil || sheet == nil {
		t.Fatal(sheet, err)
	}
	return sheet
}

func TestStonecunning(t *testing.T) {
	b, sheet := traitBuild(t, "dwarf", "", "fighter")
	human, humanSheet := traitBuild(t, "human", "", "fighter")
	for name, c := range map[string]struct {
		sheet  *CharacterSheet
		ground string
		want   string
	}{
		"stone":     {sheet, GroundStone, ""},
		"wood":      {sheet, GroundOther, "isn't stone"},
		"unruled":   {sheet, "", "The GM hasn't said"},
		"not Dwarf": {humanSheet, GroundStone, "needs a Dwarf"},
	} {
		if got := StonecunningReason(c.sheet, c.ground); got != c.want && (c.want == "" || !strings.Contains(got, c.want)) {
			t.Errorf("%s: %q", name, got)
		}
	}
	if UseStonecunning(human, nil, 1, 0) == nil {
		t.Error("a Human used Stonecunning")
	}
	for i, now := range []int{100, 400} {
		if err := UseStonecunning(b, nil, 1, now); err != nil {
			t.Fatal(err)
		}
		if left := SpeciesUsesLeft(traitSheet(t, b), TraitStonecunning); left != 1-i {
			t.Errorf("%d uses left", left)
		}
	}
	if UseStonecunning(b, nil, 1, 500) == nil || !strings.Contains(StonecunningReason(traitSheet(t, b), GroundStone), "Long Rest") {
		t.Error("a third use at Proficiency Bonus +2")
	}
	for now, want := range map[int]int{400: 600, 999: 1, 1000: 0} {
		if feet, left := b.Species.Tremorsense(now); left != want || (feet == 60) != (want > 0) {
			t.Errorf("at %d: %d feet, %d s", now, feet, left)
		}
	}
	for onStone, want := range map[bool]string{true: "Tremorsense through stone, 9 minutes left", false: "only on ground the GM ruled to be stone"} {
		s := traitSheet(t, b)
		ApplyTremorsense(*b.Species, s, onStone, 420)
		i := slices.IndexFunc(s.Senses, func(s SheetSense) bool { return s.ID == TremorsenseSense })
		if i < 0 || !strings.Contains(s.Senses[i].Label, want) {
			t.Errorf("senses %+v", s.Senses)
		}
	}
	speciesRecovery(b, sheet, false, true)
	if SpeciesUsesLeft(traitSheet(t, b), TraitStonecunning) != 0 {
		t.Error("a Short Rest restored Stonecunning")
	}
	speciesRecovery(b, sheet, true, true)
	if SpeciesUsesLeft(traitSheet(t, b), TraitStonecunning) != 2 {
		t.Error("a Long Rest didn't restore Stonecunning")
	}
	human.Species.TremorsenseUntil = 5
	if human.Species.validate(1) == nil {
		t.Error("a Human record holds Tremorsense")
	}
}

func TestClockworkDevices(t *testing.T) {
	b, sheet := traitBuild(t, "gnome", "rock-gnome", "fighter")
	forest, forestSheet := traitBuild(t, "gnome", "forest-gnome", "fighter")
	if _, err := MakeClockworkDevice(forest, forestSheet, "a", PrestiLight, 0); err == nil {
		t.Error("a Forest Gnome made a device")
	}
	if len(OwnSpeciesActions(forestSheet, *forest.Species, 0)) != 0 {
		t.Error("a Forest Gnome is offered devices")
	}
	for _, effect := range []string{"", "fireball", PrestiLight + "+" + PrestiSnuff} {
		if ClockworkMakeReason(sheet, *b.Species, effect, 0) == "" {
			t.Errorf("made a device of %q", effect)
		}
	}
	for i, id := range []string{"a", "b", "c"} {
		if _, err := MakeClockworkDevice(b, sheet, id, PrestiLight, i*1000); err != nil {
			t.Fatal(err)
		}
	}
	if reason := ClockworkMakeReason(sheet, *b.Species, PrestiLight, 3000); !strings.Contains(reason, "already have three") {
		t.Errorf("a fourth device: %q", reason)
	}
	last := clockworkLifetime - 1
	if b.Species.Device("a", last) == nil || b.Species.Device("a", last+1) != nil || b.Species.Device("b", last+1) == nil {
		t.Error("a device works for exactly 8 hours")
	}
	// The expired device makes room and is forgotten.
	if _, err := MakeClockworkDevice(b, sheet, "d", PrestiSnuff, last+1); err != nil || len(b.Species.Devices) != 3 {
		t.Fatal(b.Species.Devices, err)
	}
	if _, err := DismantleClockworkDevice(b, "a", last+1); err == nil {
		t.Error("dismantled a device that no longer works")
	}
	if d, err := DismantleClockworkDevice(b, "d", last+1); err != nil || d.Effect != PrestiSnuff || len(b.Species.Devices) != 2 {
		t.Error(d, err)
	}
	if err := b.Species.validate(1); err != nil {
		t.Error(err)
	}
	for name, devices := range map[string][]ClockworkDevice{
		"duplicate": {{ID: "a", Effect: PrestiLight}, {ID: "a", Effect: PrestiLight}},
		"effect":    {{ID: "a", Effect: "fireball"}},
		"four":      {{ID: "a", Effect: PrestiLight}, {ID: "b", Effect: PrestiLight}, {ID: "c", Effect: PrestiLight}, {ID: "d", Effect: PrestiLight}},
	} {
		if (SpeciesRecord{ID: "gnome", Lineage: "rock-gnome", Devices: devices}).validateDevices() == nil {
			t.Errorf("%s: valid", name)
		}
	}
	for entry, want := range map[string][2]string{"clockwork/make/light": {"make", "light"}, "clockwork/use/a": {"use", "a"}, "clockwork/dismantle/a": {"dismantle", "a"}, "light": {}} {
		if verb, name := ParseClockworkEntry(entry); verb != want[0] || name != want[1] {
			t.Errorf("%s: %s %s", entry, verb, name)
		}
	}
}

func TestTrance(t *testing.T) {
	b, sheet := traitBuild(t, "elf", "wood-elf", "fighter")
	human, humanSheet := traitBuild(t, "human", "", "fighter")
	if LongRestHours(sheet) != 4 || LongRestHours(humanSheet) != 8 {
		t.Fatal("hours")
	}
	for stopped, elfStops := range map[int]bool{1: true, 3: true, 4: false, 7: false} {
		if (LongRestStopReason(sheet, stopped) == "") != elfStops || LongRestStopReason(humanSheet, stopped) != "" {
			t.Errorf("stopped after %d", stopped)
		}
	}
	if _, err := FeatureLongRest(b, sheet, "stopped-after-5", "x", 0); err == nil {
		t.Error("an Elf's rest stopped after it was finished")
	}
	r, err := FeatureLongRest(b, sheet, "", "elf", 0)
	if err != nil || r.TimeAfter != 4*3600 || !strings.Contains(r.Reason, "Trance") {
		t.Fatal(r, err)
	}
	r, err = FeatureLongRest(human, humanSheet, "", "human", 0)
	if err != nil || r.TimeAfter != 8*3600 || strings.Contains(r.Reason, "Trance") {
		t.Fatal(r, err)
	}
	// The wait between Long Rests is the same for an Elf.
	if _, err := FeatureLongRest(b, traitSheet(t, b), "", "again", 4*3600+15*3600); err == nil {
		t.Error("an Elf rested again within 16 hours")
	}
	for source, want := range map[string]bool{SleepSource: true, SourceID(EyebiteSpell): true, "knock-out": false} {
		if MagicSleep(ConditionInstance{Condition: ConditionUnconscious, Source: source}) != want {
			t.Errorf("%s", source)
		}
	}
	if MagicSleep(ConditionInstance{Condition: ConditionFrightened, Source: SourceID(EyebiteSpell)}) {
		t.Error("Eyebite's fear is no sleep")
	}
	for species, want := range map[string]bool{
		`{"srd521":{"species":{"id":"elf"}}}`:   true,
		`{"srd521":{"species":{"id":"dwarf"}}}`: false,
		`{"srd521":{"species":{"id":"elf"},"features":{"wild_shape":{"form":"wolf","revision":"` + beastRevision(t, "wolf") + `","started_at":0,"until":3600}}}}`: false,
	} {
		if MagicCantSleep([]byte(species), 100) != want {
			t.Errorf("magic can't put this character to sleep, want %t: %s", want, species)
		}
	}
}

func TestHighElfCantrip(t *testing.T) {
	b, sheet := traitBuild(t, "elf", "high-elf", "fighter")
	offered := func(id string) bool {
		return slices.ContainsFunc(sheet.LineageCantrips, func(o CreationOption) bool { return o.ID == id })
	}
	knows := func(id string) bool {
		return slices.ContainsFunc(sheet.Spellcasting.Spells, func(s Spell) bool { return s.ID == id })
	}
	if !offered(DancingLightsSpell) || offered(PrestidigitationSpell) || offered("sacred-flame") {
		t.Fatalf("offered %+v", sheet.LineageCantrips)
	}
	for _, o := range sheet.LineageCantrips {
		if initiateUncastable(b, 1, o.ID) != "" {
			t.Errorf("%s can't be cast", o.ID)
		}
	}
	change := "+lineage-cantrip="
	_, wood := traitBuild(t, "elf", "wood-elf", "fighter")
	for name, c := range map[string]struct {
		sheet       *CharacterSheet
		kind, entry string
	}{
		"Wood Elf":      {wood, LongRest, change + DancingLightsSpell},
		"known already": {sheet, LongRest, change + PrestidigitationSpell},
		"cleric spell":  {sheet, LongRest, change + "sacred-flame"},
		"two":           {sheet, LongRest, change + DancingLightsSpell + change + MageHandSpell},
		"empty":         {sheet, LongRest, change},
		"stopped rest":  {sheet, LongRest, "stopped-after-2" + change + DancingLightsSpell},
		"Short Rest":    {sheet, ShortRest, change + DancingLightsSpell},
	} {
		if RestCantripReason(c.sheet, c.kind, c.entry) == "" {
			t.Errorf("%s: allowed", name)
		}
	}
	now := 0
	swap := func(from, to string) {
		t.Helper()
		r, err := FeatureLongRest(b, sheet, change+to, "swap-"+to, now)
		if err != nil || !strings.Contains(r.Reason, LineageCantripName(from)+" is replaced by "+LineageCantripName(to)) {
			t.Fatal(r, err)
		}
		now = r.TimeAfter + 16*3600
		sheet = traitSheet(t, b)
		if !knows(to) || knows(from) || !offered(from) || offered(to) {
			t.Fatalf("after %s: %+v", to, sheet.LineageCantrips)
		}
	}
	swap(PrestidigitationSpell, DancingLightsSpell)
	swap(DancingLightsSpell, MageHandSpell)
	swap(MageHandSpell, PrestidigitationSpell)
	if b.Species.Cantrip != "" {
		t.Error("the first cantrip leaves nothing saved")
	}
}

// Each trait gives Advantage on saves against its own condition and no other.
func TestSpeciesSaveAdvantageNamesOneCondition(t *testing.T) {
	for _, tc := range []struct{ species, lineage, trait, condition string }{
		{"dwarf", "", "Dwarven Resilience", ConditionPoisoned},
		{"elf", "drow", "Fey Ancestry", ConditionCharmed},
		{"halfling", "", "Brave", ConditionFrightened},
	} {
		_, sheet := traitBuild(t, tc.species, tc.lineage, "fighter")
		for _, against := range []string{"", ConditionPoisoned, ConditionCharmed, ConditionFrightened} {
			want := ""
			if against == tc.condition {
				want = tc.trait
			}
			if got, _ := SpeciesSaveAdvantage(sheet, "wisdom", against); got != want {
				t.Errorf("%s against %q: %q, want %q", tc.species, against, got, want)
			}
		}
	}
}
