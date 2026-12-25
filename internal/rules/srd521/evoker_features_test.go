package srd521

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// evoker is an Evoker Wizard with Intelligence 18.
func evoker(t *testing.T, level int) *featureBuild {
	t.Helper()
	g := resourceBuild(t, "wizard", level, 10)
	g.build.Features.Subclass = Evoker
	g.build.Abilities["intelligence"] = 18
	return g
}

func cohortSpell(t *testing.T, id string) CohortSpell {
	t.Helper()
	s, ok := CohortSpellByID(id)
	if !ok {
		t.Fatalf("no spell %s", id)
	}
	return s
}

// rollHit rolls a spell attack's damage after an attack roll of outcome.
func rollHit(t *testing.T, sheet *CharacterSheet, id, outcome string, level, slot int, dice Dice) *AttackReceipt {
	t.Helper()
	spell, ok := AttackSpellByID(id)
	if !ok {
		t.Fatalf("no attack spell %s", id)
	}
	hit, err := finishSpellAttackDamage(sheet, cohortSpell(t, id), spell, level, slot, &AttackReceipt{Outcome: outcome}, dice)
	if err != nil {
		t.Fatal(err)
	}
	return hit
}

// castable lists the open spells for which reason is "".
func castable(reason func(CohortSpell) string) []string {
	var out []string
	for _, s := range cohortSpellContracts() {
		if reason(s) == "" {
			out = append(out, s.ID)
		}
	}
	slices.Sort(out)
	return out
}

func TestEvokerEntryNamesItsOptions(t *testing.T) {
	pick := EvokerEntry("fireball+sculpt-spells=a,b+overchannel")
	if !pick.Sculpting || !slices.Equal(pick.Sculpt, []string{"a", "b"}) || !pick.Overchannel {
		t.Fatalf("%+v", pick)
	}
	if pick := EvokerEntry("fireball+quickened-spell"); pick.Sculpting || pick.Overchannel || pick.Sculpt != nil {
		t.Fatalf("%+v", pick)
	}
	for _, entry := range []string{"fireball", "fireball+overchannel", "fireball+sculpt-spells", "fireball+sculpt-spells=a", "fireball+sculpt-spells=a,b+overchannel"} {
		if spell, picks, ok := SplitMetamagicEntry(entry); !ok || spell != "fireball" || len(picks) != 0 {
			t.Errorf("%s was refused: %q %v", entry, spell, picks)
		}
	}
	for _, entry := range []string{"fireball+overchannel=a", "fireball+overchannel+overchannel", "fireball+sculpt-spells=", "fireball+sculpt-spells=a,a", "fireball+sculpt-spells=a,", "fireball+sculpt-spells=a+sculpt-spells=b"} {
		if _, _, ok := SplitMetamagicEntry(entry); ok {
			t.Errorf("%s was accepted", entry)
		}
	}
}

func TestSculptSpellsShapesWizardEvocationAreas(t *testing.T) {
	sheet := evoker(t, 20).sheet()
	want := []string{AcidSplashSpell, "burning-hands", "cone-of-cold", DelayedBlastSpell, "fireball", "freezing-sphere", GustOfWindSpell, "ice-storm", "lightning-bolt", "meteor-swarm", PrismaticSpraySpell, "shatter", "sunbeam", "sunburst", "thunderwave", "vitriolic-sphere", "wall-of-fire"}
	slices.Sort(want)
	if got := castable(func(s CohortSpell) string { return SculptReason(sheet, s, "") }); !slices.Equal(got, want) {
		t.Errorf("Sculpt Spells\n got %v\nwant %v", got, want)
	}
	fireball := cohortSpell(t, "fireball")
	for name, other := range map[string]*CharacterSheet{"an Evoker of level 5": evoker(t, 5).sheet(), "a Wizard with no subclass": resourceBuild(t, "wizard", 20, 10).sheet(), "a Sorcerer": resourceBuild(t, "sorcerer", 20, 18).sheet()} {
		if SculptReason(other, fireball, "") == "" {
			t.Errorf("%s sculpts", name)
		}
	}
	if SculptReason(evoker(t, 6).sheet(), fireball, "") != "" {
		t.Error("an Evoker of level 6 can't sculpt Fireball")
	}
	if SculptReason(sheet, cohortSpell(t, "sunbeam"), CohortRepeat) == "" {
		t.Error("a later beam is sculpted anew")
	}
	for level, limit := range map[int]int{0: 1, 1: 2, 3: 4, 5: 6, 9: 10} {
		if got := SculptLimit(level); got != limit {
			t.Errorf("level %d protects %d, want %d", level, got, limit)
		}
	}
}

func TestOverchannelMaximizesWizardSlotSpells(t *testing.T) {
	sheet := evoker(t, 20).sheet()
	want := []string{"acid-arrow", "black-tentacles", "blight", "burning-hands", "chromatic-orb", "cloudkill", "cone-of-cold", "fireball", "ice-knife", "ice-storm", "lightning-bolt", "magic-missile", "mind-spike", "phantasmal-killer", "ray-of-sickness", "scorching-ray", "shatter", "thunderwave", "vampiric-touch", "vitriolic-sphere", "wall-of-fire"}
	if got := castable(func(s CohortSpell) string { return OverchannelReason(sheet, s, "", s.Level, true) }); !slices.Equal(got, want) {
		t.Errorf("Overchannel\n got %v\nwant %v", got, want)
	}
	fireball := cohortSpell(t, "fireball")
	for name, c := range map[string]struct {
		sheet *CharacterSheet
		spell CohortSpell
		slot  int
		paid  bool
	}{
		"level 13":        {evoker(t, 13).sheet(), fireball, 3, true},
		"no subclass":     {resourceBuild(t, "wizard", 20, 10).sheet(), fireball, 3, true},
		"a level 6 slot":  {sheet, fireball, 6, true},
		"a free cast":     {sheet, fireball, 3, false},
		"a cantrip":       {sheet, cohortSpell(t, "fire-bolt"), 0, false},
		"no damage":       {sheet, cohortSpell(t, "fly"), 3, true},
		"a Cleric spell":  {sheet, cohortSpell(t, "guiding-bolt"), 1, true},
		"no damage (sph)": {sheet, cohortSpell(t, FlamingSphereSpell), 2, true},
	} {
		if OverchannelReason(c.sheet, c.spell, "", c.slot, c.paid) == "" {
			t.Errorf("%s was overchanneled", name)
		}
	}
	if OverchannelReason(evoker(t, 14).sheet(), fireball, "", 5, true) != "" {
		t.Error("level 14 with a level 5 slot was refused")
	}
}

func TestOverchannelMakesEveryDamageDieItsHighest(t *testing.T) {
	g := evoker(t, 14)
	power := func(id string, dice Dice) Dice {
		return PowerSpell(&g.build, g.sheet(), cohortSpell(t, id), nil, true, dice)
	}
	ones := func() *constDice { return &constDice{face: 1} }
	// 8d6 is 48, and Empowered Evocation adds +4 to that one roll.
	if rolls, err := RollAreaDamage(cohortSpell(t, "fireball"), 14, 3, power("fireball", ones())); err != nil || len(rolls) != 1 || rolls[0].Total != 48+4 {
		t.Errorf("Fireball: %v %+v", err, rolls)
	}
	// Ice Storm has two rolls; only the first takes the bonus.
	if rolls, err := RollAreaDamage(cohortSpell(t, "ice-storm"), 14, 4, power("ice-storm", ones())); err != nil || len(rolls) != 2 || rolls[0].Total+rolls[1].Total != 2*10+4*6+4 {
		t.Errorf("Ice Storm: %v %+v", err, rolls)
	}
	// Blight is Necromancy: maximized, with no Evocation bonus.
	if rolls, err := RollAreaDamage(cohortSpell(t, "blight"), 14, 4, power("blight", ones())); err != nil || len(rolls) != 1 || rolls[0].Total != 8*8 {
		t.Errorf("Blight: %v %+v", err, rolls)
	}
	// A Chromatic Orb deals its maximum but leaps on the dice it rolls.
	hit := rollHit(t, g.sheet(), ChromaticOrbSpell, "hit", 14, 1, power(ChromaticOrbSpell, &waveDice{faces: []int{1, 2, 3}}))
	if hit.Damage != 24+4 || hit.SpellBonus != 4 || !slices.Equal(hit.DamageDice, []int{8, 8, 8}) || !slices.Equal(hit.LeapDice, []int{1, 2, 3}) {
		t.Errorf("Chromatic Orb: %+v", hit)
	}
	// Every other die of the cast is still rolled: the d20s and the d12s.
	if got := power("fireball", ones()).Intn(20); got != 0 {
		t.Errorf("a d20 shows %d", got+1)
	}
	// Acid Arrow's splash is half of its maximum and the bonus: 4d4 and +4.
	if miss := rollHit(t, g.sheet(), AcidArrowSpell, "miss", 14, 2, power(AcidArrowSpell, ones())); miss.Damage != (16+4)/2 {
		t.Errorf("Acid Arrow's splash: %+v", miss)
	}
}

func TestEmpoweredEvocationAddsToOneDamageRoll(t *testing.T) {
	for level, bonus := range map[int]int{9: 0, 10: 4, 20: 4} {
		sheet := evoker(t, level).sheet()
		if got := EmpoweredEvocationBonus(sheet, cohortSpell(t, "fireball")); got != bonus {
			t.Errorf("level %d adds %d, want %d", level, got, bonus)
		}
		if EmpoweredEvocationBonus(sheet, cohortSpell(t, "blight")) != 0 {
			t.Error("a Necromancy spell got the bonus")
		}
	}
	g := evoker(t, 10)
	g.build.Abilities["intelligence"] = 8
	if got := EmpoweredEvocationBonus(g.sheet(), cohortSpell(t, "fireball")); got != 0 {
		t.Errorf("Intelligence 8 adds %d", got)
	}
	// Three rays are three damage rolls: the first hit takes the bonus. A
	// Critical Hit doubles its dice and not the bonus.
	g = evoker(t, 10)
	dice := PowerSpell(&g.build, g.sheet(), cohortSpell(t, "scorching-ray"), nil, false, &waveDice{faces: []int{3, 3, 3, 3, 2, 2}})
	if first := rollHit(t, g.sheet(), "scorching-ray", "critical-hit", 10, 2, dice); first.Damage != 12+4 || first.SpellBonus != 4 {
		t.Fatalf("%+v", first)
	}
	if second := rollHit(t, g.sheet(), "scorching-ray", "hit", 10, 2, dice); second.Damage != 4 || second.SpellBonus != 0 {
		t.Fatalf("%+v", second)
	}
	r := &CohortCastReceipt{}
	NotePower(r, dice)
	if r.Power == nil || r.Power.Feature != "Empowered Evocation" || r.Power.Bonus != 4 || !slices.Contains(r.SourceIDs, EmpoweredEvocationSource()) {
		t.Errorf("%+v", r)
	}
	// Dice no feature touches are passed on as they are.
	plain := &waveDice{faces: []int{1}}
	if got := PowerSpell(&g.build, g.sheet(), cohortSpell(t, "blight"), nil, false, plain); got != Dice(plain) {
		t.Errorf("%T", got)
	}
}

func TestElementalAffinityAddsToACastOfItsType(t *testing.T) {
	g := draconic(t, 6)
	g.build.Features.ElementalAffinity = "cold"
	fireball := cohortSpell(t, "fireball")
	charisma := g.sheet().Abilities["charisma"].Modifier.Value
	if charisma < 1 {
		t.Fatalf("Charisma modifier %d", charisma)
	}
	total := func(m *MetamagicPlan) int {
		rolls, err := RollAreaDamage(fireball, 6, 3, PowerSpell(&g.build, g.sheet(), fireball, m, false, &constDice{face: 1}))
		if err != nil {
			t.Fatal(err)
		}
		return rolls[0].Total
	}
	if got := total(nil); got != 8 {
		t.Errorf("Fire damage took the Cold bonus: %d", got)
	}
	// Transmuted Spell makes the Fireball deal Cold damage, which counts.
	if got := total(&MetamagicPlan{Transmutation: &DamageTransmutation{From: "fire", To: "cold"}, Charges: []MetamagicCharge{{Option: "transmuted-spell"}}}); got != 8+charisma {
		t.Errorf("transmuted to Cold: %d", got)
	}
	g.build.Features.ElementalAffinity = "fire"
	if got := total(nil); got != 8+charisma {
		t.Errorf("Fire: %d", got)
	}
}

func TestOverchannelHarmsItsCasterFromTheSecondUse(t *testing.T) {
	for _, c := range []struct{ prior, slot, dice int }{{0, 5, 0}, {1, 3, 6}, {2, 3, 9}, {3, 3, 12}, {1, 1, 2}, {2, 5, 15}} {
		if got := OverchannelBacklash(c.prior, c.slot); got != c.dice {
			t.Errorf("use %d with slot %d deals %dd12, want %dd12", c.prior+1, c.slot, got, c.dice)
		}
	}
	g := evoker(t, 14)
	if got := resourceMap(g.sheet())[FeatureOverchannel]; got != "1/1" {
		t.Fatalf("resource %q", got)
	}
	if text := OverchannelPreview(&g.build, 3); !strings.Contains(text, "free") {
		t.Error(text)
	}
	for use, want := range []int{0, 6, 9} {
		r := &CohortCastReceipt{SlotLevel: 3}
		n, err := SpendOverchannel(&g.build, r)
		if err != nil || n != want || r.Power.OverchannelUse != use+1 {
			t.Fatalf("use %d: %d %v %+v", use+1, n, err, r.Power)
		}
		if n == 0 {
			continue
		}
		part, err := RollBacklash(n, r, &constDice{face: 2})
		if err != nil || part.Type != "necrotic" || part.Amount != 2*n || r.Power.Necrotic != 2*n || len(r.Power.Backlash) != n {
			t.Fatalf("%v %+v %+v", err, part, r.Power)
		}
	}
	if text := OverchannelPreview(&g.build, 3); !strings.Contains(text, "12d12") {
		t.Error(text)
	}
	if got := resourceMap(g.sheet())[FeatureOverchannel]; got != "0/1" {
		t.Errorf("resource %q", got)
	}
	// A Short Rest changes neither count; a Long Rest clears both.
	RecoverClassResources(&g.build, g.sheet(), &RechargeEvent{Event: RestCompleted, ActionID: "short"})
	if got := g.build.Features.OverchannelUses(); got != 3 {
		t.Errorf("after a Short Rest: %d", got)
	}
	RecoverClassResources(&g.build, g.sheet(), &RechargeEvent{Event: LongRestCompleted, ActionID: "long"})
	if got := g.build.Features.OverchannelUses(); got != 0 {
		t.Errorf("after a Long Rest: %d", got)
	}
	for reason, change := range map[string]func(*FeatureFixture){
		"repeats with no first use": func(f *FeatureFixture) { f.OverchannelRepeats = 1 },
		"a negative count":          func(f *FeatureFixture) { f.OverchannelSpent, f.OverchannelRepeats = 1, -1 },
		"two free uses":             func(f *FeatureFixture) { f.OverchannelSpent = 2 },
	} {
		bad := evoker(t, 14)
		change(bad.build.Features)
		if _, err := bad.project(); err == nil {
			t.Errorf("%s projected", reason)
		}
	}
	low := evoker(t, 13)
	low.build.Features.OverchannelSpent = 1
	if _, err := low.project(); err == nil {
		t.Error("a level 13 Evoker spent Overchannel")
	}
	if !IgnoresResistance(OverchannelDamagePrefix+"x") || IgnoresResistance("fireball-x") {
		t.Error("only Overchannel's damage ignores Resistance")
	}
}

func TestEvokerFeaturesAtEachWizardLevel(t *testing.T) {
	fireball := cohortSpell(t, "fireball")
	for level := 5; level <= 20; level++ {
		sheet := evoker(t, level).sheet()
		got := fmt.Sprint(SculptReason(sheet, fireball, "") == "", EmpoweredEvocationBonus(sheet, fireball), OverchannelReason(sheet, fireball, "", 3, true) == "")
		want := fmt.Sprint(level >= 6, map[bool]int{true: 4}[level >= 10], level >= 14)
		if got != want {
			t.Errorf("level %d: %s, want %s", level, got, want)
		}
	}
}
