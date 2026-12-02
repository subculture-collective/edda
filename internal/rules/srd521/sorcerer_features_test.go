package srd521

import (
	"slices"
	"testing"
)

func sorcerer(t *testing.T, level, charisma int) *featureBuild {
	t.Helper()
	return resourceBuild(t, "sorcerer", level, charisma)
}

func draconic(t *testing.T, level int) *featureBuild {
	t.Helper()
	g := sorcerer(t, level, 16)
	g.build.Features.Subclass = DraconicSorcery
	return g
}

func TestMetamagicCountsFollowTheTable(t *testing.T) {
	for level, want := range map[int]int{1: 0, 2: 2, 9: 2, 10: 4, 16: 4, 17: 6, 20: 6} {
		if got := MetamagicKnown(level); got != want {
			t.Errorf("level %d knows %d, want %d", level, got, want)
		}
	}
	// Choose two at 2, two more at 10 and two more at 17.
	g := sorcerer(t, 2, 10)
	for _, step := range []struct {
		level int
		picks []string
	}{{2, []string{"careful-spell", "twinned-spell"}}, {10, []string{"subtle-spell", "quickened-spell"}}, {17, []string{"seeking-spell", "distant-spell"}}} {
		level, picks := step.level, step.picks
		if err := ChooseMetamagic(&g.build, level, picks); err != nil {
			t.Fatalf("level %d: %v", level, err)
		}
		g.level, g.hp, g.xp = level, resourceHP("sorcerer", level), clericLevelXP[level]
		g.build.HitDice = level
		sheet, err := g.project()
		if err != nil {
			t.Fatalf("level %d: %v", level, err)
		}
		if len(g.build.Features.Metamagic) != MetamagicKnown(level) {
			t.Errorf("level %d knows %v", level, g.build.Features.Metamagic)
		}
		if !slices.ContainsFunc(sheet.Capabilities, func(c Capability) bool { return c.ID == "metamagic-options" }) {
			t.Errorf("level %d lists no Metamagic options", level)
		}
	}
}

func TestMetamagicSelectionRefusals(t *testing.T) {
	for reason, c := range map[string]struct {
		level int
		known []string
		picks []string
	}{
		"four at level 9":      {9, []string{"careful-spell", "twinned-spell"}, []string{"subtle-spell", "quickened-spell"}},
		"one pick":             {2, nil, []string{"careful-spell"}},
		"three picks":          {2, nil, []string{"careful-spell", "twinned-spell", "subtle-spell"}},
		"a duplicate pick":     {2, nil, []string{"careful-spell", "careful-spell"}},
		"an already known one": {10, []string{"careful-spell", "twinned-spell"}, []string{"careful-spell", "subtle-spell"}},
		"an unknown variant":   {2, nil, []string{"careful-spell", "overpowered-spell"}},
		"level 1":              {1, nil, []string{"careful-spell", "twinned-spell"}},
	} {
		g := sorcerer(t, c.level, 10)
		g.build.Features.Metamagic = slices.Clone(c.known)
		if err := ChooseMetamagic(&g.build, c.level, c.picks); err == nil {
			t.Errorf("%s was accepted", reason)
		} else if !slices.Equal(g.build.Features.Metamagic, c.known) {
			t.Errorf("%s changed the options", reason)
		}
	}
	for reason, options := range map[string][]string{"four at level 9": {"careful-spell", "twinned-spell", "subtle-spell", "quickened-spell"}, "a duplicate": {"careful-spell", "careful-spell"}, "an unknown variant": {"careful-spell", "overpowered-spell"}, "one": {"careful-spell"}} {
		g := sorcerer(t, 9, 10)
		g.build.Features.Metamagic = options
		if _, err := g.project(); err == nil {
			t.Errorf("a level 9 Sorcerer with %s projected", reason)
		}
	}
	if err := ChooseMetamagic(&resourceBuild(t, "wizard", 2, 10).build, 2, []string{"careful-spell", "twinned-spell"}); err == nil {
		t.Error("a Wizard chose Metamagic")
	}
}

func TestMetamagicReplacement(t *testing.T) {
	g := sorcerer(t, 3, 10)
	g.build.Features.Metamagic = []string{"careful-spell", "twinned-spell"}
	if err := ReplaceMetamagic(&g.build, 3, "twinned-spell", "subtle-spell"); err != nil || !slices.Equal(g.build.Features.Metamagic, []string{"careful-spell", "subtle-spell"}) {
		t.Fatalf("%v %v", err, g.build.Features.Metamagic)
	}
	for reason, c := range map[string][2]string{"an unknown old option": {"quickened-spell", "seeking-spell"}, "an already known replacement": {"careful-spell", "subtle-spell"}, "an unknown source variant": {"careful-spell", "overpowered-spell"}} {
		if err := ReplaceMetamagic(&g.build, 3, c[0], c[1]); err == nil {
			t.Errorf("%s was accepted", reason)
		}
	}
	if !slices.Equal(g.build.Features.Metamagic, []string{"careful-spell", "subtle-spell"}) {
		t.Errorf("a refusal changed the options: %v", g.build.Features.Metamagic)
	}
}

type zeroDice struct{}

func (zeroDice) Intn(int) int { return 0 }

func shortRest(t *testing.T, g *featureBuild, entry string) (*EffectReceipt, error) {
	t.Helper()
	return FeatureShortRest(&g.build, g.sheet(), entry, "action-1", 100000, zeroDice{})
}

func TestSorcerousRestorationRegainsPointsOnce(t *testing.T) {
	g := sorcerer(t, 5, 10)
	g.build.Features.SorceryPointsSpent = 5
	r, err := shortRest(t, g, RestoreEntry(2))
	if err != nil {
		t.Fatal(err)
	}
	if g.build.Features.SorceryPointsSpent != 3 || g.build.Features.RestorationSpent != 1 {
		t.Fatalf("spent %d, restoration %d", g.build.Features.SorceryPointsSpent, g.build.Features.RestorationSpent)
	}
	if got := resourceMap(g.sheet())[ResourceSorceryPoints]; got != "2/5" {
		t.Errorf("points %s", got)
	}
	if !slices.ContainsFunc(r.Recovered, func(c ResourceChange) bool { return c.ID == ResourceSorceryPoints && c.Before == 0 && c.After == 2 }) {
		t.Errorf("receipt %+v", r.Recovered)
	}
	// A second Short Rest before a Long Rest regains nothing, and fails whole.
	before := *g.build.Features
	if _, err := shortRest(t, g, RestoreEntry(1)); err == nil || g.build.Features.SorceryPointsSpent != before.SorceryPointsSpent {
		t.Errorf("second restoration: %v", err)
	}
	// The Long Rest resets it.
	if _, err := FeatureLongRest(&g.build, g.sheet(), "", "action-2", 200000); err != nil {
		t.Fatal(err)
	}
	if g.build.Features.RestorationSpent != 0 || g.build.Features.SorceryPointsSpent != 0 {
		t.Errorf("Long Rest left %+v", g.build.Features)
	}
}

func TestSorcerousRestorationRefusals(t *testing.T) {
	for reason, c := range map[string]struct {
		level, spent int
		entry        string
	}{
		"rounded up (3 of level 5)": {5, 5, RestoreEntry(3)},
		"nothing expended":          {5, 0, RestoreEntry(1)},
		"more than expended":        {5, 1, RestoreEntry(2)},
		"zero points":               {5, 3, "restore-0"},
		"level 4":                   {4, 4, RestoreEntry(1)},
		"a bad spelling":            {5, 3, "restore-02"},
		"a repeat part":             {5, 3, "restore-1+restore-1"},
	} {
		g := sorcerer(t, c.level, 10)
		g.build.Features.SorceryPointsSpent = c.spent
		if _, err := shortRest(t, g, c.entry); err == nil {
			t.Errorf("%s was accepted", reason)
		}
	}
	// The count is half the Sorcerer level, not the total level: a Sorcerer 5
	// regains 2 at most even if its character level were higher.
	if SorcerousRestorationMax(5) != 2 || SorcerousRestorationMax(20) != 10 {
		t.Error("wrong half level")
	}
	// Hit Dice and the restoration combine.
	g := sorcerer(t, 6, 10)
	g.build.Features.SorceryPointsSpent = 4
	if _, err := shortRest(t, g, "hit-dice-1+"+RestoreEntry(3)); err != nil || g.build.Features.SorceryPointsSpent != 1 {
		t.Errorf("%v %d", err, g.build.Features.SorceryPointsSpent)
	}
	for _, class := range []string{"wizard", "bard"} {
		w := resourceBuild(t, class, 5, 10)
		if _, err := shortRest(t, w, RestoreEntry(1)); err == nil {
			t.Errorf("a %s restored Sorcery Points", class)
		}
	}
}

func TestSorceryIncarnatePaysTwoPointsForInnateSorcery(t *testing.T) {
	g := sorcerer(t, 7, 10)
	g.build.Features.InnateSorcerySpent = 2
	sheet := g.sheet()
	if !HasFeature(sheet, FeatureSorceryIncarnate) {
		t.Fatal("no Sorcery Incarnate")
	}
	r, err := ActivateInnateSorcery(&g.build, sheet, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if r.PointsSpent != 2 || r.UsesBefore != 0 || r.UsesAfter != 0 || g.build.Features.SorceryPointsSpent != 2 || g.build.Features.InnateSorcerySpent != 2 || *g.build.Features.InnateSorceryUntil != 1060 {
		t.Errorf("%+v %+v", r, g.build.Features)
	}
	// With a use left the points are never charged.
	h := sorcerer(t, 7, 10)
	h.build.Features.InnateSorcerySpent = 1
	if r, err := ActivateInnateSorcery(&h.build, h.sheet(), 1000); err != nil || r.PointsSpent != 0 || h.build.Features.SorceryPointsSpent != 0 || h.build.Features.InnateSorcerySpent != 2 {
		t.Errorf("one use left: %v %+v %+v", err, r, h.build.Features)
	}
	for reason, mutate := range map[string]func(*featureBuild){
		"one point left": func(g *featureBuild) { g.build.Features.SorceryPointsSpent = 6 },
		"no points left": func(g *featureBuild) { g.build.Features.SorceryPointsSpent = 7 },
	} {
		g := sorcerer(t, 7, 10)
		g.build.Features.InnateSorcerySpent = 2
		mutate(g)
		if why := InnateSorceryReason(&g.build, g.sheet(), 0); why == "" {
			t.Errorf("%s activated", reason)
		}
	}
	// Level 6 has no Incarnate, whatever the total level.
	l6 := sorcerer(t, 6, 10)
	l6.build.Features.InnateSorcerySpent = 2
	if InnateSorceryReason(&l6.build, l6.sheet(), 0) == "" {
		t.Error("a level 6 Sorcerer paid points")
	}
	if _, err := ActivateInnateSorcery(&l6.build, l6.sheet(), 0); err == nil || l6.build.Features.SorceryPointsSpent != 0 {
		t.Errorf("level 6: %v", err)
	}
}

func TestInnateSorceryRecoversOnlyOnALongRest(t *testing.T) {
	g := sorcerer(t, 3, 10)
	g.build.Features.InnateSorcerySpent = 2
	if _, err := shortRest(t, g, ""); err != nil || g.build.Features.InnateSorcerySpent != 2 {
		t.Errorf("a Short Rest recovered: %v %d", err, g.build.Features.InnateSorcerySpent)
	}
	if changes := PreviewClassRecovery(&g.build, g.sheet(), RestCompleted); len(changes) != 0 || g.build.Features.InnateSorcerySpent != 2 {
		t.Errorf("a preview recovered %v", changes)
	}
	// A saved ledger over the table's two uses does not project.
	g.build.Features.InnateSorcerySpent = 3
	if _, err := g.project(); err == nil {
		t.Error("three uses projected")
	}
	g.build.Features.InnateSorcerySpent = 2
	r, err := FeatureLongRest(&g.build, g.sheet(), "", "action-2", 200000)
	if err != nil || g.build.Features.InnateSorcerySpent != 0 || !slices.ContainsFunc(r.Recovered, func(c ResourceChange) bool { return c.ID == FeatureInnateSorcery && c.Before == 0 && c.After == 2 }) {
		t.Fatalf("%v %+v", err, r.Recovered)
	}
	// The same event replayed recovers nothing more.
	if changes := RecoverClassResources(&g.build, g.sheet(), r.Recharge); len(changes) != 0 {
		t.Errorf("a replayed event recovered %v", changes)
	}
	if changes := RecoverClassResources(&g.build, g.sheet(), nil); changes != nil {
		t.Errorf("no event recovered %v", changes)
	}
}

func TestDraconicResilienceDerivesUnarmoredArmorClass(t *testing.T) {
	g := draconic(t, 3)
	sheet := g.sheet()
	// Dexterity 14 (+2), Charisma 16 (+3).
	if ac := sheet.Defenses["armor-class"]; ac.Value != 15 || len(ac.Derivation) != 3 {
		t.Errorf("AC %+v", ac)
	}
	// The ability modifiers, not the scores, are added; another character's
	// Charisma changes nothing.
	g.build.Abilities["charisma"] = 20
	if ac := g.sheet().Defenses["armor-class"].Value; ac != 17 {
		t.Errorf("Charisma 20 gave AC %d", ac)
	}
	// Armor or a shield is outside the fixture and does not project.
	armored := draconic(t, 3)
	armored.build.Armor = "leather"
	if _, err := armored.project(); err == nil {
		t.Error("an armored Draconic Sorcerer projected")
	}
	// Without the subclass, or any other class, the bound Armor Class stays.
	for name, plain := range map[string]*featureBuild{"no subclass": sorcerer(t, 3, 16), "wizard": resourceBuild(t, "wizard", 3, 16)} {
		if ac := plain.sheet().Defenses["armor-class"]; ac.Value != 14 {
			t.Errorf("%s: AC %d", name, ac.Value)
		}
	}
}

func TestElementalAffinityChoosesOneTypeOfResistance(t *testing.T) {
	for _, damageType := range ElementalAffinityTypes {
		g := draconic(t, 6)
		g.build.Features.ElementalAffinity = damageType
		sheet := g.sheet()
		if len(sheet.Resistances) != 1 || sheet.Resistances[0].DamageType != damageType {
			t.Errorf("%s: %+v", damageType, sheet.Resistances)
			continue
		}
	}
	g := draconic(t, 6)
	g.build.Features.ElementalAffinity = "fire"
	sheet := g.sheet()
	if damage, applied, err := ApplyResistance(sheet.Resistances, DamagePart{"fire", 9}); err != nil || damage != 4 || applied == nil {
		t.Errorf("fire: %d %v %v", damage, applied, err)
	}
	for _, other := range []string{"cold", "thunder"} {
		if damage, _, err := ApplyResistance(sheet.Resistances, DamagePart{other, 9}); err != nil || damage != 9 {
			t.Errorf("%s resisted: %d %v", other, damage, err)
		}
	}
	// No choice yet gives no Resistance.
	if r := draconic(t, 6).sheet().Resistances; len(r) != 0 {
		t.Errorf("an unchosen affinity resisted: %+v", r)
	}
	for reason, mutate := range map[string]func(*featureBuild){
		"Thunder":   func(g *featureBuild) { g.build.Features.ElementalAffinity = "thunder" },
		"all types": func(g *featureBuild) { g.build.Features.ElementalAffinity = "acid,cold,fire,lightning,poison" },
		"level 5": func(g *featureBuild) {
			g.level, g.hp, g.xp, g.build.HitDice = 5, resourceHP("sorcerer", 5), clericLevelXP[5], 5
			g.build.Features.ElementalAffinity = "fire"
		},
		"no subclass": func(g *featureBuild) { g.build.Features.Subclass = ""; g.build.Features.ElementalAffinity = "fire" },
		"a Wizard's affinity": func(g *featureBuild) {
			g.build.Class = "wizard"
			g.build.Features.ElementalAffinity = "fire"
			g.build.Features.Spellbook = wizardBook(6)
		},
	} {
		g := draconic(t, 6)
		mutate(g)
		if _, err := g.project(); err == nil {
			t.Errorf("%s projected", reason)
		}
	}
}

func TestDragonWingsManifestDismissAndRestore(t *testing.T) {
	g := draconic(t, 14)
	sheet := g.sheet()
	if got := resourceMap(sheet)[FeatureDragonWings]; got != "1/1" {
		t.Fatalf("wings %s", got)
	}
	r, err := ManifestDragonWings(&g.build, sheet, 1000)
	if err != nil || r.EndsAt != 4600 || r.FlySpeedFeet != 60 {
		t.Fatalf("%v %+v", err, r)
	}
	ApplyDragonWings(&g.build, g.sheet(), 4599)
	if !slices.Contains(capabilityIDs(func() *CharacterSheet { s := g.sheet(); ApplyDragonWings(&g.build, s, 4599); return s }()), "dragon-wings-active") {
		t.Error("manifested wings are not listed")
	}
	if got := resourceMap(g.sheet())[FeatureDragonWings]; got != "0/1" {
		t.Errorf("wings %s", got)
	}
	// They end after an hour; manifesting again needs a restored use.
	if _, ok := DragonWingsActiveUntil(&g.build, 4600); ok {
		t.Error("wings outlast the hour")
	}
	if _, err := ManifestDragonWings(&g.build, g.sheet(), 4600); err == nil {
		t.Error("recast without a use")
	}
	// 3 points restore the use; 2 do not, and a full use cannot be restored.
	if _, err := RestoreDragonWings(&g.build, g.sheet()); err != nil || g.build.Features.SorceryPointsSpent != 3 || g.build.Features.DragonWingsSpent != 0 {
		t.Fatalf("restore: %v %+v", err, g.build.Features)
	}
	if _, err := RestoreDragonWings(&g.build, g.sheet()); err == nil {
		t.Error("restored an unspent use")
	}
	if _, err := ManifestDragonWings(&g.build, g.sheet(), 5000); err != nil {
		t.Fatal(err)
	}
	// Dismissing takes no action and does not give the use back.
	if _, err := DismissDragonWings(&g.build, g.sheet(), 5100); err != nil || g.build.Features.DragonWingsUntil != nil || g.build.Features.DragonWingsSpent != 1 {
		t.Errorf("dismiss: %v %+v", err, g.build.Features)
	}
	if _, err := DismissDragonWings(&g.build, g.sheet(), 5200); err == nil {
		t.Error("dismissed wings that were away")
	}
	// Not enough points.
	g.build.Features.SorceryPointsSpent = 12
	if _, err := RestoreDragonWings(&g.build, g.sheet()); err == nil || g.build.Features.DragonWingsSpent != 1 {
		t.Errorf("restore with 2 points: %v", err)
	}
	// A Long Rest restores the use.
	if _, err := FeatureLongRest(&g.build, g.sheet(), "", "action-3", 90000); err != nil || g.build.Features.DragonWingsSpent != 0 {
		t.Errorf("Long Rest: %v %+v", err, g.build.Features)
	}
}

func TestDragonWingsRefusals(t *testing.T) {
	for reason, g := range map[string]*featureBuild{"level 13": draconic(t, 13), "no subclass": sorcerer(t, 14, 16), "a Wizard": resourceBuild(t, "wizard", 14, 16)} {
		if DragonWingsReason(&g.build, g.sheet(), 0) == "" {
			t.Errorf("%s manifested wings", reason)
		}
		if got := resourceMap(g.sheet())[FeatureDragonWings]; got != "" {
			t.Errorf("%s has a wings use %s", reason, got)
		}
	}
	g := draconic(t, 14)
	if _, err := ManifestDragonWings(&g.build, g.sheet(), 0); err != nil {
		t.Fatal(err)
	}
	if _, err := ManifestDragonWings(&g.build, g.sheet(), 10); err == nil {
		t.Error("manifested while manifested")
	}
	bad := draconic(t, 13)
	bad.build.Features.DragonWingsSpent = 1
	if _, err := bad.project(); err == nil {
		t.Error("a level 13 Sorcerer spent wings")
	}
	until := 100
	plain := sorcerer(t, 14, 16)
	plain.build.Features.DragonWingsUntil = &until
	if _, err := plain.project(); err == nil {
		t.Error("a Sorcerer without the subclass has manifested wings")
	}
}
