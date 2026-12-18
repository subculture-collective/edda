package srd521

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// hunterBuild is a Ranger fixture of level with the chosen subclass and
// Hunter's Prey.
func hunterBuild(t *testing.T, level int, subclass, prey string) *featureBuild {
	t.Helper()
	f := rangerBuild(t, level)
	f.build.Features.Subclass, f.build.Features.HuntersPrey = subclass, prey
	return f
}

func TestHunterSelectionIsRangerLevelThreeAndOwnLevel(t *testing.T) {
	// Hunter's Prey is saved only on a chosen Hunter of Ranger level 3 or more,
	// and only as one of the two listed options.
	for level := 1; level <= 20; level++ {
		for _, prey := range []string{FeatureColossusSlayer, FeatureHordeBreaker} {
			sheet, err := hunterBuild(t, level, Hunter, prey).project()
			if level < subclassLevel {
				if err == nil {
					t.Errorf("a Hunter at Ranger level %d projected", level)
				}
				continue
			}
			if err != nil {
				t.Fatalf("level %d %s: %v", level, prey, err)
			}
			// Only the chosen option is granted, never the other.
			other := FeatureHordeBreaker
			if prey == other {
				other = FeatureColossusSlayer
			}
			ids := capabilityIDs(sheet)
			if !slices.Contains(ids, prey) || slices.Contains(ids, other) || !slices.Contains(ids, FeatureHuntersLore) {
				t.Errorf("level %d %s: %v", level, prey, ids)
			}
		}
	}
	for reason, build := range map[string]*featureBuild{
		"no subclass":    hunterBuild(t, 5, "", FeatureColossusSlayer),
		"no such option": hunterBuild(t, 5, Hunter, "superior-hunters-prey"),
		"both options":   hunterBuild(t, 5, Hunter, FeatureColossusSlayer+","+FeatureHordeBreaker),
		"a Fighter":      resourceBuild(t, "fighter", 5, 10),
	} {
		build.build.Features.HuntersPrey = map[bool]string{true: FeatureColossusSlayer, false: build.build.Features.HuntersPrey}[reason == "a Fighter"]
		if _, err := build.project(); err == nil {
			t.Errorf("%s projected", reason)
		}
	}
	// A Hunter that has not picked an option has none of them.
	ids := capabilityIDs(hunterBuild(t, 5, Hunter, "").sheet())
	if slices.Contains(ids, FeatureColossusSlayer) || slices.Contains(ids, FeatureHordeBreaker) {
		t.Errorf("an unchosen Hunter's Prey: %v", ids)
	}
}

// rangerSlotsJSON is the Ranger's slots of level as a JSON array.
func rangerSlotsJSON(level int) string {
	slots := RangerSlots(level)
	raw, _ := json.Marshal(slots[:])
	return string(raw)
}

// hunterCohort is the spell cohort Ranger of level that holds a Hunter's Mark,
// with the chosen subclass and Hunter's Prey; its sheet is the one a mark and
// the Hunter's features share.
func hunterCohort(t *testing.T, level int, subclass, prey string) *CharacterSheet {
	t.Helper()
	stats := []byte(fmt.Sprintf(`{"srd521":{"class":"ranger","abilities":{"strength":10,"dexterity":14,"constitution":14,"intelligence":10,"wisdom":16,"charisma":10},"skills":["survival","stealth","perception"],"armor":"none","hit_dice":%d,"casting":{"verbal":true,"somatic":true,"focus":true,"prepared":false,"shield_prepared":false,"slots":0,"spell_cohort":{"profile":"ranger-spell-cohort-isolated-v1","isolated_entitlement":true,"subclass":%q,"hunters_prey":%q,"spells":["hunters-mark"],"slots":%v}}}}`, level, subclass, prey, rangerSlotsJSON(level)))
	hp := 10 + 2 + (level-1)*8
	sheet, err := Project(stats, level, hp, hp, clericLevelXP[level])
	if err != nil {
		t.Fatalf("level %d %q %q: %v", level, subclass, prey, err)
	}
	return sheet
}

func TestCohortHunterNeedsTheChosenSubclassAtOwnRangerLevelThree(t *testing.T) {
	for _, level := range []int{1, 2} {
		stats := fmt.Sprintf(`{"srd521":{"class":"ranger","abilities":{"strength":10,"dexterity":14,"constitution":14,"intelligence":10,"wisdom":16,"charisma":10},"skills":["survival","stealth","perception"],"armor":"none","hit_dice":%d,"casting":{"verbal":true,"somatic":true,"focus":true,"prepared":false,"shield_prepared":false,"slots":0,"spell_cohort":{"profile":"ranger-spell-cohort-isolated-v1","isolated_entitlement":true,"subclass":"hunter","spells":["hunters-mark"],"slots":%v}}}}`, level, rangerSlotsJSON(level))
		hp := 10 + 2 + (level-1)*8
		if _, err := Project([]byte(stats), level, hp, hp, clericLevelXP[level]); err == nil {
			t.Errorf("a Hunter at Ranger level %d projected", level)
		}
	}
	for level := 3; level <= 20; level++ {
		ids := capabilityIDs(hunterCohort(t, level, Hunter, FeatureHordeBreaker))
		for _, feature := range []struct {
			id    string
			level int
		}{{Hunter, 3}, {FeatureHuntersLore, 3}, {"hunters-prey", 3}, {"defensive-tactics", 7}, {"superior-hunters-prey", 11}, {"superior-hunters-defense", 15}, {FeatureHordeBreaker, 3}, {FeaturePreciseHunter, 17}, {FeatureForeSlayer, 20}} {
			if slices.Contains(ids, feature.id) != (level >= feature.level) {
				t.Errorf("level %d feature %s: %v", level, feature.id, ids)
			}
		}
		if slices.Contains(ids, FeatureColossusSlayer) {
			t.Errorf("level %d: the unchosen Colossus Slayer: %v", level, ids)
		}
	}
	// Without the Hunter none of the subclass's features, but the class's own.
	ids := capabilityIDs(hunterCohort(t, 20, "", ""))
	for _, id := range []string{Hunter, FeatureHuntersLore, FeatureColossusSlayer, FeatureHordeBreaker} {
		if slices.Contains(ids, id) {
			t.Errorf("an unchosen Hunter has %s", id)
		}
	}
	if !slices.Contains(ids, FeaturePreciseHunter) || !slices.Contains(ids, FeatureForeSlayer) {
		t.Errorf("level 20 class features: %v", ids)
	}
	// Another subclass, a prey without the Hunter and a second option are refused.
	for name, c := range map[string][2]string{"another subclass": {"champion", ""}, "prey with no subclass": {"", FeatureColossusSlayer}, "unknown prey": {Hunter, "superior-hunters-prey"}, "two options": {Hunter, FeatureColossusSlayer + "," + FeatureHordeBreaker}} {
		stats := fmt.Sprintf(`{"srd521":{"class":"ranger","abilities":{"strength":10,"dexterity":14,"constitution":14,"intelligence":10,"wisdom":16,"charisma":10},"skills":["survival","stealth","perception"],"armor":"none","hit_dice":5,"casting":{"verbal":true,"somatic":true,"focus":true,"prepared":false,"shield_prepared":false,"slots":0,"spell_cohort":{"profile":"ranger-spell-cohort-isolated-v1","isolated_entitlement":true,"subclass":%q,"hunters_prey":%q,"spells":["hunters-mark"],"slots":[4,2,0,0,0,0,0,0,0]}}}}`, c[0], c[1])
		if _, err := Project([]byte(stats), 5, 44, 44, 6500); err == nil {
			t.Errorf("%s projected", name)
		}
	}
}

func TestPreciseHunterAndForeSlayerFollowOwnRangerLevel(t *testing.T) {
	for level := 1; level <= 20; level++ {
		ids := capabilityIDs(rangerBuild(t, level).sheet())
		if slices.Contains(ids, FeaturePreciseHunter) != (level >= PreciseHunterLevel) || slices.Contains(ids, FeatureForeSlayer) != (level >= ForeSlayerLevel) {
			t.Errorf("level %d: %v", level, ids)
		}
	}
}

func markedBy(target string, now int) *Concentration {
	return &Concentration{Spell: HuntersMarkSpell, StartedAt: now - 10, ExpiresAt: now + 3600, RecipientIDs: []string{target}}
}

func TestPreciseHunterNeedsTheOwnCurrentMark(t *testing.T) {
	sheet := hunterCohort(t, 17, "", "")
	sheet.Concentration = markedBy("wolf", 100)
	if !PreciseHunterApplies(sheet, "wolf", 100) {
		t.Fatal("the marked creature has no Advantage")
	}
	for reason, c := range map[string]struct {
		sheet  *CharacterSheet
		target string
		now    int
	}{
		"another creature": {sheet, "owl", 100},
		"expired":          {sheet, "wolf", 100 + 3600},
		"not yet":          {sheet, "wolf", 89},
	} {
		if PreciseHunterApplies(c.sheet, c.target, c.now) {
			t.Errorf("%s: Advantage", reason)
		}
	}
	// A mark that moved to another creature gives the first none.
	moved := hunterCohort(t, 17, "", "")
	moved.Concentration = markedBy("owl", 100)
	if PreciseHunterApplies(moved, "wolf", 100) || !PreciseHunterApplies(moved, "owl", 100) {
		t.Error("a moved mark")
	}
	// A Hex, another spell, no concentration, level 16 and a sheet that is
	// no Ranger fixture give none.
	hex := hunterCohort(t, 17, "", "")
	hex.Concentration = &Concentration{Spell: HexSpell, StartedAt: 90, ExpiresAt: 3600, RecipientIDs: []string{"wolf"}, Choice: "strength"}
	low := hunterCohort(t, 16, "", "")
	low.Concentration = markedBy("wolf", 100)
	for reason, s := range map[string]*CharacterSheet{"a Hex": hex, "level 16": low, "no concentration": hunterCohort(t, 17, "", ""), "no sheet": nil} {
		if PreciseHunterApplies(s, "wolf", 100) {
			t.Errorf("%s: Advantage", reason)
		}
	}
}

func TestForeSlayerReplacesOnlyTheMarkDie(t *testing.T) {
	if got := HuntersMarkDieOf(hunterCohort(t, 20, "", "")); got != 10 {
		t.Fatalf("level 20: d%d", got)
	}
	for _, level := range []int{3, 19} {
		if got := HuntersMarkDieOf(rangerBuild(t, level).sheet()); got != 6 {
			t.Fatalf("level %d: d%d", level, got)
		}
	}
	// One die rather than an extra die; two on a Critical Hit; a miss adds none.
	for outcome, want := range map[string]int{"hit": 1, "critical-hit": 2} {
		extra, err := RollHuntersMarkDie(outcome, ForeSlayerDie, cohortFace(9))
		if err != nil || len(extra.Dice) != want || extra.Damage != 9*want {
			t.Errorf("%s: %+v %v", outcome, extra, err)
		}
	}
	if extra, err := RollHuntersMarkDie("miss", ForeSlayerDie, cohortFace(9)); err != nil || extra != nil {
		t.Fatalf("miss: %+v %v", extra, err)
	}
	// The top face is 10 on the d10 and 6 on the d6.
	for die, want := range map[int]int{ForeSlayerDie: 10, HuntersMarkDie: 6} {
		if extra, err := RollHuntersMarkDie("hit", die, cohortFace(10)); err != nil || extra.Damage != want {
			t.Fatalf("d%d: %+v %v", die, extra, err)
		}
	}
}

func TestColossusSlayerNeedsAMissingHitPointAndOncePerTurn(t *testing.T) {
	sheet := hunterCohort(t, 3, Hunter, FeatureColossusSlayer)
	hit := func() *AttackReceipt { return &AttackReceipt{Outcome: "hit", DamageType: "piercing", Damage: 7} }
	for reason, c := range map[string]struct {
		sheet         *CharacterSheet
		r             *AttackReceipt
		hp, max       int
		used, applies bool
	}{
		"wounded":         {sheet, hit(), 9, 10, false, true},
		"one missing":     {sheet, hit(), 9, 10, false, true},
		"full":            {sheet, hit(), 10, 10, false, false},
		"unknown maximum": {sheet, hit(), 9, 0, false, false},
		"used":            {sheet, hit(), 9, 10, true, false},
		"a miss":          {sheet, &AttackReceipt{Outcome: "miss"}, 9, 10, false, false},
		"horde breaker":   {hunterCohort(t, 3, Hunter, FeatureHordeBreaker), hit(), 9, 10, false, false},
		"no prey":         {hunterCohort(t, 3, Hunter, ""), hit(), 9, 10, false, false},
		"no subclass":     {hunterCohort(t, 5, "", ""), hit(), 9, 10, false, false},
	} {
		if got := ColossusSlayerReason(c.sheet, c.r, c.hp, c.max, c.used) == ""; got != c.applies {
			t.Errorf("%s: %v", reason, got)
		}
	}
	// The hit's HP reasons never say anything about Hit Points.
	for _, reason := range []string{ColossusSlayerReason(sheet, hit(), 10, 10, false), ColossusSlayerReason(sheet, hit(), 9, 0, false)} {
		if reason != "Colossus Slayer does not apply to this hit." {
			t.Errorf("reason %q", reason)
		}
	}
	// 1d8 of the weapon's type, a separate part: D8 = 5; two dice on a critical hit.
	r := hit()
	if err := ApplyColossusSlayer(sheet, r, &waveDice{faces: []int{5}}); err != nil {
		t.Fatal(err)
	}
	if e := r.ColossusSlayer; e == nil || e.Damage != 5 || len(e.Dice) != 1 || e.DamageType != "piercing" || r.Damage != 7 {
		t.Fatalf("hit: %+v %d", r.ColossusSlayer, r.Damage)
	}
	crit := &AttackReceipt{Outcome: "critical-hit", DamageType: "slashing", Damage: 14}
	if err := ApplyColossusSlayer(sheet, crit, &waveDice{faces: []int{5, 3}}); err != nil || crit.ColossusSlayer.Damage != 8 || len(crit.ColossusSlayer.Dice) != 2 || crit.Damage != 14 {
		t.Fatalf("critical: %+v %v", crit.ColossusSlayer, err)
	}
	if ApplyColossusSlayer(hunterCohort(t, 3, Hunter, FeatureHordeBreaker), hit(), &waveDice{faces: []int{5}}) == nil {
		t.Fatal("Horde Breaker rolled Colossus Slayer")
	}
}

func TestHordeBreakerIsOncePerOwnTurnAgainstAnUnattackedCreature(t *testing.T) {
	horde := hunterCohort(t, 3, Hunter, FeatureHordeBreaker)
	for reason, c := range map[string]struct {
		sheet               *CharacterSheet
		own, used, attacked bool
		applies             bool
	}{
		"own turn":        {horde, true, false, false, true},
		"another's turn":  {horde, false, false, false, false},
		"used":            {horde, true, true, false, false},
		"already hit":     {horde, true, false, true, false},
		"colossus slayer": {hunterCohort(t, 3, Hunter, FeatureColossusSlayer), true, false, false, false},
		"no subclass":     {hunterCohort(t, 5, "", ""), true, false, false, false},
	} {
		if got := HordeBreakerReason(c.sheet, c.own, c.used, c.attacked) == ""; got != c.applies {
			t.Errorf("%s: %v", reason, got)
		}
	}
}

func TestHuntersLoreDisclosesOnlyTheOwnMarkedCreaturesDefenses(t *testing.T) {
	sheet := hunterCohort(t, 3, Hunter, FeatureColossusSlayer)
	sheet.Concentration = markedBy("wolf", 100)
	block := &Monster{Name: "Wolf", Immunities: []string{"poison"}, Resistances: []string{"cold"}, Vulnerabilities: []string{"fire"}, ConditionImmunities: []string{"charmed"}, HP: MonsterHP{Average: 11}}
	lore := HuntersLoreFor(sheet, "wolf", 100, block)
	if lore == nil || !slices.Equal(lore.Immunities, []string{"poison"}) || !slices.Equal(lore.Resistances, []string{"cold"}) || !slices.Equal(lore.Vulnerabilities, []string{"fire"}) || !slices.Equal(lore.ConditionImmunities, []string{"charmed"}) {
		t.Fatalf("lore: %+v", lore)
	}
	want := "Hunter's Lore: Wolf has damage Immunities: poison; Resistances: cold; Vulnerabilities: fire; condition Immunities: charmed."
	if got := lore.Text("Wolf"); got != want {
		t.Fatalf("text %q", got)
	}
	none := HuntersLoreFor(sheet, "wolf", 100, &Monster{Name: "Wolf"})
	if got := none.Text("Wolf"); got != "Hunter's Lore: Wolf has no damage Immunities; no Resistances; no Vulnerabilities; no condition Immunities." {
		t.Fatalf("none %q", got)
	}
	// Nothing leaks beyond the four lists.
	for _, forbidden := range []string{"11", "HP", "Hit Points"} {
		if strings.Contains(lore.Text("Wolf"), forbidden) {
			t.Errorf("lore says %q", forbidden)
		}
	}
	moved, expired := hunterCohort(t, 5, "", ""), hunterCohort(t, 5, "", "")
	moved.Concentration, expired.Concentration = markedBy("owl", 100), markedBy("wolf", 100)
	hex := hunterCohort(t, 3, Hunter, FeatureColossusSlayer)
	hex.Concentration = &Concentration{Spell: HexSpell, StartedAt: 90, ExpiresAt: 3600, RecipientIDs: []string{"wolf"}, Choice: "strength"}
	for reason, got := range map[string]*HuntersLoreDefenses{
		"another creature":    HuntersLoreFor(sheet, "owl", 100, block),
		"expired":             HuntersLoreFor(sheet, "wolf", 100+3600, block),
		"moved":               HuntersLoreFor(sheet, "wolf", 100, block),
		"no stat block":       HuntersLoreFor(sheet, "wolf", 100, nil),
		"a Hex":               HuntersLoreFor(hex, "wolf", 100, block),
		"a Ranger, no Hunter": HuntersLoreFor(expired, "wolf", 100, block),
		"no sheet":            HuntersLoreFor(nil, "wolf", 100, block),
	} {
		if reason == "moved" {
			sheet.Concentration = markedBy("owl", 100)
			got = HuntersLoreFor(sheet, "wolf", 100, block)
		}
		if got != nil {
			t.Errorf("%s: %+v", reason, got)
		}
	}
}

func TestHunterChoiceAuthorityUsesOwnLevelAndSubclass(t *testing.T) {
	for _, row := range []struct {
		level            int
		subclass, choice string
		available        bool
	}{
		{3, Hunter, FeatureColossusSlayer, true},
		{6, Hunter, FeatureMultiattackDefense, false},
		{7, Hunter, FeatureMultiattackDefense, true},
		{7, "", FeatureHordeBreaker, false},
		{7, Hunter, "superior-hunters-prey", false},
	} {
		f := hunterBuild(t, row.level, row.subclass, "")
		sheet, err := f.project()
		if err != nil {
			t.Fatal(err)
		}
		_, err = ApplyHunterChoice(&f.build, sheet, row.choice, false)
		if (err == nil) != row.available {
			t.Fatalf("%+v: %v", row, err)
		}
	}
}
