package srd521

import (
	"fmt"
	"slices"
	"testing"
)

func TestClericChannelDivinityPoolFollowsTheClassTable(t *testing.T) {
	for level := 1; level <= 20; level++ {
		want := map[bool]int{false: 0, true: 2}[level >= 2]
		switch {
		case level >= 18:
			want = 4
		case level >= 6:
			want = 3
		}
		if got := ClericChannelDivinityUses(level); got != want {
			t.Errorf("level %d: %d uses, want %d", level, got, want)
		}
		sheet := resourceBuild(t, "cleric", level, 10).sheet()
		got := resourceMap(sheet)[FeatureChannelDivinity]
		if (level >= 2) != (got != "") || (level >= 2 && got != fmt.Sprintf("%d/%d", want, want)) {
			t.Errorf("level %d pool %q", level, got)
		}
		if has := slices.Contains(ids(sheet.Capabilities), FeatureChannelDivinity); has != (level >= 2) {
			t.Errorf("level %d has Channel Divinity row: %v", level, has)
		}
		for id, from := range map[string]int{FeatureDivineSpark: 2, FeatureTurnUndead: 2, FeatureSearUndead: 5} {
			if has := slices.Contains(ids(sheet.Capabilities), id); has != (level >= from) {
				t.Errorf("level %d %s row: %v", level, id, has)
			}
		}
	}
	// A Paladin keeps its own table, and no other class has a pool.
	if ChannelDivinityCapacity("paladin", 3) != 2 || ChannelDivinityCapacity("paladin", 11) != 3 || ChannelDivinityCapacity("fighter", 20) != 0 || ChannelDivinityCapacity("cleric", 18) != 4 {
		t.Error("capacity by class")
	}
}

func TestClericChannelDivinityRecoversOneOnAShortRestAndAllOnALongRest(t *testing.T) {
	f := resourceBuild(t, "cleric", 6, 10)
	f.build.Features.ChannelDivinitySpent = 3
	sheet := f.sheet()
	if got := resourceMap(sheet)[FeatureChannelDivinity]; got != "0/3" {
		t.Fatalf("pool %s", got)
	}
	short := RecoverClassResources(&f.build, sheet, &RechargeEvent{Event: RestCompleted})
	if len(short) != 1 || short[0].Before != 0 || short[0].After != 1 || f.build.Features.ChannelDivinitySpent != 2 {
		t.Fatalf("short rest: %+v %+d", short, f.build.Features.ChannelDivinitySpent)
	}
	long := RecoverClassResources(&f.build, sheet, &RechargeEvent{Event: LongRestCompleted})
	if len(long) != 1 || long[0].After != 3 || f.build.Features.ChannelDivinitySpent != 0 {
		t.Fatalf("long rest: %+v", long)
	}
	// Preview recovers nothing and an unknown event recovers nothing.
	f.build.Features.ChannelDivinitySpent = 1
	sheet = f.sheet()
	if len(PreviewClassRecovery(&f.build, sheet, LongRestCompleted)) != 1 || f.build.Features.ChannelDivinitySpent != 1 || len(RecoverClassResources(&f.build, sheet, &RechargeEvent{Event: "preview"})) != 0 {
		t.Error("a preview or unknown event changed the ledger")
	}
	// A ledger above the pool, or on a Cleric below level 2, is unreadable.
	for _, tc := range []struct{ level, spent int }{{6, 4}, {1, 1}, {6, -1}} {
		bad := resourceBuild(t, "cleric", tc.level, 10)
		bad.build.Features.ChannelDivinitySpent = tc.spent
		if _, err := bad.project(); err == nil {
			t.Errorf("level %d spent %d projected", tc.level, tc.spent)
		}
	}
}

func TestSpendChannelDivinityNeedsTheFeatureAndAUse(t *testing.T) {
	f := resourceBuild(t, "paladin", 3, 16)
	sheet := f.sheet()
	b := &f.build
	for i := 0; i < 2; i++ {
		if err := SpendChannelDivinity(b, sheet); err != nil {
			t.Fatal(err)
		}
		sheet = f.sheet()
	}
	if err := SpendChannelDivinity(b, sheet); err == nil || b.Features.ChannelDivinitySpent != 2 {
		t.Fatalf("a spent pool paid: %v %d", err, b.Features.ChannelDivinitySpent)
	}
	fighter := resourceBuild(t, "fighter", 5, 10)
	if err := SpendChannelDivinity(&fighter.build, fighter.sheet()); err == nil || fighter.build.Features.ChannelDivinitySpent != 0 {
		t.Fatalf("a Fighter spent a use: %v", err)
	}
}

func TestOathOfDevotionAndLifeDomainOnTheFixtures(t *testing.T) {
	for _, tc := range []struct {
		class, subclass string
		level           int
		want            []string
	}{
		{"paladin", OathOfDevotion, 3, []string{OathOfDevotion, "oath-of-devotion-spells", "sacred-weapon"}},
		{"paladin", OathOfDevotion, 7, []string{OathOfDevotion, "oath-of-devotion-spells", "sacred-weapon", FeatureAuraOfDevotion}},
		{"paladin", OathOfDevotion, 20, []string{OathOfDevotion, "oath-of-devotion-spells", "sacred-weapon", FeatureAuraOfDevotion, "smite-of-protection", "holy-nimbus"}},
		{"cleric", LifeDomain, 3, []string{LifeDomain, "disciple-of-life", "life-domain-spells", "preserve-life"}},
		{"cleric", LifeDomain, 6, []string{LifeDomain, "disciple-of-life", "life-domain-spells", "preserve-life", "blessed-healer"}},
		{"cleric", LifeDomain, 17, []string{LifeDomain, "disciple-of-life", "life-domain-spells", "preserve-life", "blessed-healer", "supreme-healing"}},
	} {
		f := resourceBuild(t, tc.class, tc.level, 16)
		f.build.Features.Subclass = tc.subclass
		got := ids(f.sheet().Capabilities)
		have := []string{}
		for _, id := range got {
			if slices.Contains(tc.want, id) {
				have = append(have, id)
			}
		}
		if !slices.Equal(have, tc.want) {
			t.Errorf("%s %d: %v, want %v", tc.class, tc.level, have, tc.want)
		}
		// Only the subclass of the class is accepted, and never before level 3.
		other := resourceBuild(t, tc.class, tc.level, 16)
		other.build.Features.Subclass = map[string]string{"paladin": LifeDomain, "cleric": OathOfDevotion}[tc.class]
		if _, err := other.project(); err == nil {
			t.Errorf("%s accepted another class's subclass", tc.class)
		}
	}
	for _, tc := range []struct{ class, subclass string }{{"paladin", OathOfDevotion}, {"cleric", LifeDomain}} {
		early := resourceBuild(t, tc.class, 2, 16)
		early.build.Features.Subclass = tc.subclass
		if _, err := early.project(); err == nil {
			t.Errorf("%s subclass at level 2 projected", tc.class)
		}
	}
	// Devotion's Aura and Sacred Weapon are playable capabilities; its spells are only recorded.
	f := resourceBuild(t, "paladin", 7, 16)
	f.build.Features.Subclass = OathOfDevotion
	sheet := f.sheet()
	if !HasFeature(sheet, FeatureAuraOfDevotion) || !HasFeature(sheet, FeatureSacredWeapon) {
		t.Errorf("playable rows: %v", sheet.Capabilities)
	}
	// Without the oath there is no Aura of Devotion.
	if plain := resourceBuild(t, "paladin", 7, 16).sheet(); HasFeature(plain, FeatureAuraOfDevotion) {
		t.Error("a Paladin with no oath has Aura of Devotion")
	}
}

func TestAuraOfDevotionNeedsTheOathAnActiveLevelSevenAuraThatReaches(t *testing.T) {
	devout := func(id string, level, feet int) AuraSource {
		s := inAura(id, level, 3, feet)
		s.Devotion = true
		return s
	}
	oathless := inAura("o", 7, 3, 0)
	down := devout("d", 7, 0)
	down.Incapacitated = true
	enemy := devout("e", 7, 5)
	enemy.Ally = false
	for name, tc := range map[string]struct {
		sources []AuraSource
		want    bool
	}{
		"the Paladin itself":           {[]AuraSource{devout("p", 7, 0)}, true},
		"an ally at 10 feet":           {[]AuraSource{devout("p", 7, 10)}, true},
		"an ally at 11 feet":           {[]AuraSource{devout("p", 7, 11)}, false},
		"an ally at 30 feet, 18":       {[]AuraSource{devout("p", 18, 30)}, true},
		"an ally at 31 feet, 18":       {[]AuraSource{devout("p", 18, 31)}, false},
		"level 6":                      {[]AuraSource{devout("p", 6, 0)}, false},
		"another oath":                 {[]AuraSource{oathless}, false},
		"an Incapacitated Paladin":     {[]AuraSource{down}, false},
		"an enemy":                     {[]AuraSource{enemy}, false},
		"an unknown distance":          {[]AuraSource{{ID: "p", Level: 7, Ally: true, Devotion: true}}, false},
		"none":                         {nil, false},
		"a far aura beside a near one": {[]AuraSource{devout("p", 7, 50), devout("q", 9, 5)}, true},
	} {
		if got := DevotionImmune(tc.sources); got != tc.want {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
}

func TestCharmedIsSuppressedInTheAuraNotDeleted(t *testing.T) {
	held := Conditions{Instances: []ConditionInstance{charmedBy("c1", "foe"), frightenedBy("f1", "foe"), poisoned("p1", prefix+"spells/ray-of-sickness")}}
	inside := SuppressCharmed(held)
	if !slices.Equal(instanceIDs(inside), []string{"f1", "p1"}) || inside.Has(ConditionCharmed) {
		t.Fatalf("inside: %v", instanceIDs(inside))
	}
	if !slices.Equal(instanceIDs(held), []string{"c1", "f1", "p1"}) {
		t.Fatalf("the original changed: %v", instanceIDs(held))
	}
	if SuppressCharmed(Conditions{}).Has(ConditionCharmed) {
		t.Error("nothing to suppress")
	}
}

func TestSelfDevotionOnTheSheet(t *testing.T) {
	f := resourceBuild(t, "paladin", 7, 16)
	f.build.Features.Subclass = OathOfDevotion
	sheet := f.sheet()
	clear := &Conditions{}
	down := &Conditions{Incapacitated: true}
	if !SelfDevotion(sheet, clear) || SelfDevotion(sheet, down) || SelfDevotion(sheet, nil) {
		t.Error("the aura is active only while the Paladin is known not to be Incapacitated")
	}
	if SelfDevotion(resourceBuild(t, "paladin", 7, 16).sheet(), clear) {
		t.Error("no oath")
	}
}

func TestChannelEntryClassAndDice(t *testing.T) {
	for entry, class := range map[string]string{"divine-sense": "paladin", "abjure-foes": "paladin", "divine-spark:heal": "cleric", "turn-undead": "cleric", "preserve-life": "cleric", "nope": ""} {
		if got := ChannelEntryClass(entry); got != class {
			t.Errorf("%s: %q", entry, got)
		}
	}
	for level, dice := range map[int]int{2: 1, 6: 1, 7: 2, 12: 2, 13: 3, 17: 3, 18: 4, 20: 4} {
		if DivineSparkDice(level) != dice {
			t.Errorf("Divine Spark dice at %d", level)
		}
	}
	if SearUndeadDice(-1) != 1 || SearUndeadDice(0) != 1 || SearUndeadDice(4) != 4 || PreserveLifePool(7) != 35 {
		t.Error("dice and pool")
	}
}

func nimbusBuild(t *testing.T, level int) *featureBuild {
	t.Helper()
	f := resourceBuild(t, "paladin", level, 16)
	f.build.Features.Subclass = OathOfDevotion
	return f
}

func TestHolyNimbusNeedsTheOathAtLevelTwenty(t *testing.T) {
	for _, tc := range []struct {
		level    int
		subclass string
		has      bool
	}{{19, OathOfDevotion, false}, {20, OathOfDevotion, true}, {20, "", false}} {
		f := resourceBuild(t, "paladin", tc.level, 16)
		f.build.Features.Subclass = tc.subclass
		sheet := f.sheet()
		got := resourceMap(sheet)[FeatureHolyNimbus]
		if tc.has != (got == "1/1") || tc.has != HasFeature(sheet, FeatureHolyNimbus) {
			t.Errorf("level %d %q: pool %q", tc.level, tc.subclass, got)
		}
	}
	// A saved nimbus on a Paladin without it is unreadable.
	for name, mutate := range map[string]func(*FeatureFixture){
		"spent": func(f *FeatureFixture) { f.HolyNimbusSpent = 1 },
		"until": func(f *FeatureFixture) { until := 100; f.HolyNimbusUntil = &until },
	} {
		for _, level := range []int{19, 20} {
			f := resourceBuild(t, "paladin", level, 16)
			if level == 20 {
				f.build.Features.Subclass = ""
			} else {
				f.build.Features.Subclass = OathOfDevotion
			}
			mutate(f.build.Features)
			if _, err := f.project(); err == nil {
				t.Errorf("%s at level %d with no right to it projected", name, level)
			}
		}
	}
}

func TestHolyNimbusManifestEndRestore(t *testing.T) {
	f := nimbusBuild(t, 20)
	b := &f.build
	sheet := f.sheet()
	// Charisma +3, Proficiency Bonus +6.
	if HolyNimbusDamage(sheet) != 9 {
		t.Fatalf("damage %d", HolyNimbusDamage(sheet))
	}
	// Nothing to end or restore yet.
	for _, entry := range []string{HolyNimbusDismissEntry, HolyNimbusRestoreEntry, "bogus"} {
		if HolyNimbusReason(b, sheet, 100, entry) == "" {
			t.Errorf("%q available at the start", entry)
		}
	}
	r, err := UseHolyNimbus(b, sheet, 100, "")
	if err != nil || r.EndsAt != 700 || b.Features.HolyNimbusSpent != 1 || *b.Features.HolyNimbusUntil != 700 {
		t.Fatalf("manifest: %v %+v", err, r)
	}
	sheet = f.sheet()
	// It shines for 10 minutes and not a second longer; it can't start twice.
	if _, active := HolyNimbusActiveUntil(b, 699); !active {
		t.Error("expired early")
	}
	if _, active := HolyNimbusActiveUntil(b, 700); active {
		t.Error("shines past 10 minutes")
	}
	if HolyNimbusReason(b, sheet, 200, "") == "" {
		t.Error("manifested while it shines")
	}
	// Ending it takes no action and keeps the use spent.
	if _, err := UseHolyNimbus(b, sheet, 200, HolyNimbusDismissEntry); err != nil || b.Features.HolyNimbusUntil != nil || b.Features.HolyNimbusSpent != 1 {
		t.Fatalf("end: %v %+v", err, b.Features)
	}
	if HolyNimbusReason(b, f.sheet(), 300, "") == "" {
		t.Error("manifested with the use spent")
	}
	// A level 5 slot restores it once; the use can't be restored twice.
	sheet = f.sheet()
	slots := resourceMap(sheet)["spell-slot-5"]
	r, err = UseHolyNimbus(b, sheet, 300, HolyNimbusRestoreEntry)
	if err != nil || r.SlotSpent != 5 || b.Features.HolyNimbusSpent != 0 || b.Features.SlotsSpent[4] != 1 {
		t.Fatalf("restore: %v %+v slots %s", err, r, slots)
	}
	if HolyNimbusReason(b, f.sheet(), 300, HolyNimbusRestoreEntry) == "" {
		t.Error("restored an unspent use")
	}
	// With no level 5 slot left a restoration is refused.
	b.Features.HolyNimbusSpent = 1
	b.Features.SlotsSpent = []int{0, 0, 0, 0, 2}
	if reason := HolyNimbusReason(b, f.sheet(), 300, HolyNimbusRestoreEntry); reason == "" {
		t.Error("restored with no level 5 slot")
	}
	// A Long Rest restores the use; a Short Rest does not.
	b.Features.SlotsSpent = nil
	sheet = f.sheet()
	if short := RecoverClassResources(b, sheet, &RechargeEvent{Event: RestCompleted}); b.Features.HolyNimbusSpent != 1 {
		t.Fatalf("a Short Rest restored it: %+v", short)
	}
	RecoverClassResources(b, sheet, &RechargeEvent{Event: LongRestCompleted})
	if b.Features.HolyNimbusSpent != 0 {
		t.Error("a Long Rest did not restore it")
	}
}
