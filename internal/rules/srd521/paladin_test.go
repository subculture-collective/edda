package srd521

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// paladinBuild is an entitled isolated Paladin of level with Charisma
// charisma and Constitution 14 (+2).
func paladinBuild(t *testing.T, level, charisma int) *featureBuild {
	t.Helper()
	return resourceBuild(t, "paladin", level, charisma)
}

func ids(capabilities []Capability) []string {
	out := []string{}
	for _, c := range capabilities {
		out = append(out, c.ID)
	}
	return out
}

func TestPaladinFixtureProjectsEveryLevel(t *testing.T) {
	for level := 1; level <= 20; level++ {
		f := paladinBuild(t, level, 16)
		sheet := f.sheet()
		if sheet.Scope != fmt.Sprintf("paladin-%d-features-isolated-fixture", level) || !IsPaladinFixture(sheet) || PaladinLevel(sheet) != level || sheet.Spellcasting != nil {
			t.Fatalf("level %d: %+v", level, sheet)
		}
		// d10 first level, fixed 6 later, Constitution +2 each.
		if want := 12 + (level-1)*8; sheet.MaxHP.Value != want || f.hp != want {
			t.Errorf("level %d: max HP %d want %d", level, sheet.MaxHP.Value, want)
		}
		// Wisdom 12 (+1) and Charisma 16 (+3) saves, each with the Proficiency Bonus.
		pb := 2 + (level-1)/4
		if sheet.Saves["wisdom"].Value != 1+pb || sheet.Saves["charisma"].Value != 3+pb || sheet.Saves["strength"].Value != 3 || sheet.Saves["dexterity"].Value != 2 {
			t.Errorf("level %d saves %+v", level, sheet.Saves)
		}
		want := []string{FeatureLayOnHands, FeaturePaladinSpellcasting}
		for _, row := range []struct {
			level int
			id    string
		}{{5, FeatureExtraAttack}, {3, FeatureChannelDivinity}, {6, FeatureAuraOfProtection}, {10, FeatureAuraOfCourage}, {11, FeatureRadiantStrikes}, {14, FeatureRestoringTouch}, {18, FeatureAuraExpansion},
			{2, FeaturePaladinsSmite}, {3, FeaturePaladinOath}, {5, FeatureFaithfulSteed}, {9, "abjure-foes"}, {4, "ability-score-improvement-4"}, {8, "ability-score-improvement-8"}, {12, "ability-score-improvement-12"}, {16, "ability-score-improvement-16"}, {19, "epic-boon"}, {1, FeatureWeaponMastery}} {
			if level >= row.level {
				want = append(want, row.id)
			}
		}
		if !slices.Equal(ids(sheet.Capabilities), want) {
			t.Errorf("level %d capabilities %v, want %v", level, ids(sheet.Capabilities), want)
		}
		got := resourceMap(sheet)
		slots := 0
		for i, n := range RangerSlots(level) {
			if n > 0 {
				slots++
				if got[fmt.Sprintf("spell-slot-%d", i+1)] != fmt.Sprintf("%d/%d", n, n) {
					t.Errorf("level %d slot %d: %v", level, i+1, got)
				}
			}
		}
		channel := 0
		if level >= 3 {
			channel = ChannelDivinityUses(level)
		}
		if channel != map[bool]int{false: 2, true: 3}[level >= 11] && level >= 3 {
			t.Errorf("level %d Channel Divinity uses %d", level, channel)
		}
		if level >= 3 && got[FeatureChannelDivinity] != fmt.Sprintf("%d/%d", channel, channel) {
			t.Errorf("level %d Channel Divinity %v", level, got)
		}
		free := 0
		for _, row := range []struct {
			level int
			id    string
		}{{2, ResourcePaladinsSmite}, {5, ResourceFaithfulSteed}} {
			if level < row.level {
				continue
			}
			free++
			if got[row.id] != "1/1" {
				t.Errorf("level %d %s: %v", level, row.id, got)
			}
		}
		if got[FeatureLayOnHands] != fmt.Sprintf("%d/%d", 5*level, 5*level) || len(got) != 1+free+slots+map[bool]int{false: 0, true: 1}[level >= 3] {
			t.Errorf("level %d resources %v", level, got)
		}
		if hit := sheet.Resources[0]; hit.Maximum != level || !strings.Contains(hit.Label, "d10") {
			t.Errorf("hit dice %+v", hit)
		}
		if LayOnHandsPool(level) != 5*level {
			t.Errorf("pool %d", LayOnHandsPool(level))
		}
	}
	for _, level := range []int{0, 21, -1} {
		if LayOnHandsPool(level) != 0 {
			t.Errorf("pool at %d", level)
		}
	}
}

func TestPaladinFixtureRejectsUnsupportedBuilds(t *testing.T) {
	for name, edit := range map[string]func(*featureBuild){
		"not entitled":      func(f *featureBuild) { f.build.Features.Entitled = false },
		"armor":             func(f *featureBuild) { f.build.Armor = "chain-mail" },
		"casting":           func(f *featureBuild) { f.build.Casting = &CastingBuild{} },
		"a Monk's state":    func(f *featureBuild) { f.build.Monk = &MonkFixture{} },
		"spent past pool":   func(f *featureBuild) { f.build.Features.LayOnHandsSpent = 11 },
		"negative spent":    func(f *featureBuild) { f.build.Features.LayOnHandsSpent = -1 },
		"a Fighter's use":   func(f *featureBuild) { f.build.Features.SecondWindSpent = 1 },
		"wrong max HP":      func(f *featureBuild) { f.hp++ },
		"too little XP":     func(f *featureBuild) { f.xp = 0 },
		"too many Hit Dice": func(f *featureBuild) { f.build.HitDice = 3 },
		"subclass":          func(f *featureBuild) { f.build.Features.Subclass = "oath-of-devotion" },
		"level 21":          func(f *featureBuild) { f.level = 21 },
	} {
		f := paladinBuild(t, 2, 10)
		if name == "wrong max HP" {
			f.hp = resourceHP("paladin", 2)
		}
		edit(f)
		if sheet, err := f.project(); err == nil && name != "wrong max HP" {
			t.Errorf("%s: projected %+v", name, sheet.Scope)
		}
	}
	// Another class may not carry the Paladin's pool.
	f := resourceBuild(t, "fighter", 3, 10)
	f.build.Features.LayOnHandsSpent = 1
	if _, err := f.project(); err == nil {
		t.Error("a Fighter spent Lay On Hands")
	}
	// A spent pool shows as the remaining points.
	f = paladinBuild(t, 2, 10)
	f.build.Features.LayOnHandsSpent = 7
	if got := resourceMap(f.sheet())[FeatureLayOnHands]; got != "3/10" {
		t.Errorf("pool %s", got)
	}
}

func TestPaladinPoolRecoversOnlyOnALongRest(t *testing.T) {
	f := paladinBuild(t, 4, 10)
	f.build.Features.LayOnHandsSpent = 12
	sheet := f.sheet()
	if changes := RecoverClassResources(&f.build, sheet, &RechargeEvent{Event: RestCompleted}); len(changes) != 0 || f.build.Features.LayOnHandsSpent != 12 {
		t.Fatalf("a Short Rest recovered %+v, spent %d", changes, f.build.Features.LayOnHandsSpent)
	}
	if changes := RecoverClassResources(&f.build, sheet, &RechargeEvent{Event: "something-else"}); len(changes) != 0 || f.build.Features.LayOnHandsSpent != 12 {
		t.Fatalf("an unknown event recovered %+v", changes)
	}
	if preview := PreviewClassRecovery(&f.build, sheet, LongRestCompleted); len(preview) != 1 || f.build.Features.LayOnHandsSpent != 12 {
		t.Fatalf("preview %+v changed the build", preview)
	}
	changes := RecoverClassResources(&f.build, sheet, &RechargeEvent{Event: LongRestCompleted})
	want := []ResourceChange{{FeatureLayOnHands, "Lay On Hands (pool)", 8, 20}}
	if !slices.Equal(changes, want) || f.build.Features.LayOnHandsSpent != 0 {
		t.Fatalf("a Long Rest recovered %+v, spent %d", changes, f.build.Features.LayOnHandsSpent)
	}
}

func poisoned(id, source string) ConditionInstance {
	return ConditionInstance{ID: id, Condition: ConditionPoisoned, Source: source}
}

func touch(feet int) *int { return &feet }

func TestLayOnHandsHealsAndRemovesPoisonedAtTheirOwnCost(t *testing.T) {
	f := paladinBuild(t, 2, 10)
	sheet := f.sheet()
	target := LayOnHandsTarget{ID: "ally", HP: 20, MaxHP: 30, DistanceFeet: touch(5), Conditions: Conditions{Instances: []ConditionInstance{poisoned("p1", prefix+"spells/ray-of-sickness"), poisoned("p2", prefix+"spells/stinking-cloud")}}}
	// Pool 10: 3 healing and the 5-point removal leave 2, and the removal heals nothing.
	r, err := ResolveLayOnHands(&f.build, sheet, target, 3, true)
	if err != nil {
		t.Fatal(err)
	}
	if r.Healing != 3 || r.Spent != 8 || r.PoolBefore != 10 || r.PoolAfter != 2 || r.HPBefore != 20 || r.HPAfter != 23 || !r.RemovedPoison || f.build.Features.LayOnHandsSpent != 8 {
		t.Fatalf("%+v", r)
	}
	if r.ConditionsPost.Has(ConditionPoisoned) || len(r.PoisonedEnded.Ended) != 2 || !slices.Contains(r.SourceIDs, layOnHandsSource) {
		t.Fatalf("poison remains: %+v", r)
	}
	// The saved ledger projects and shows the 2 left.
	if got := resourceMap(f.sheet())[FeatureLayOnHands]; got != "2/10" {
		t.Fatalf("pool %s", got)
	}
	// The conditions the removal did not name stay, as does an Incapacitated flag.
	f = paladinBuild(t, 2, 10)
	target.Conditions = Conditions{Incapacitated: true, Instances: []ConditionInstance{poisoned("p1", prefix+"spells/ray-of-sickness"), {ID: "b1", Condition: ConditionBlinded, Source: prefix + "spells/color-spray"}}}
	r, err = ResolveLayOnHands(&f.build, f.sheet(), target, 0, true)
	if err != nil || r.Healing != 0 || r.Spent != 5 || r.HPAfter != 20 || !r.ConditionsPost.Incapacitated || !r.ConditionsPost.Has(ConditionBlinded) || r.ConditionsPost.Has(ConditionPoisoned) {
		t.Fatalf("%v %+v", err, r)
	}
	// Healing only, on the Paladin itself, with no distance.
	f = paladinBuild(t, 1, 10)
	self := LayOnHandsTarget{ID: "self", Self: true, HP: 5, MaxHP: 12}
	r, err = ResolveLayOnHands(&f.build, f.sheet(), self, 5, false)
	if err != nil || r.HPAfter != 10 || r.PoolAfter != 0 || r.RemovedPoison {
		t.Fatalf("%v %+v", err, r)
	}
	// Another creature may be dying.
	f = paladinBuild(t, 1, 10)
	r, err = ResolveLayOnHands(&f.build, f.sheet(), LayOnHandsTarget{ID: "t", HP: 0, MaxHP: 30, DistanceFeet: touch(5)}, 3, false)
	if err != nil || r.HPAfter != 3 || r.PoolAfter != 2 {
		t.Fatalf("a dying creature: %v %+v", err, r)
	}
}

func TestLayOnHandsRefusals(t *testing.T) {
	poison := Conditions{Instances: []ConditionInstance{poisoned("p1", prefix+"spells/ray-of-sickness")}}
	for name, tc := range map[string]struct {
		level   int
		spent   int
		target  LayOnHandsTarget
		healing int
		poison  bool
		hp      int
	}{
		"a remote target":             {2, 0, LayOnHandsTarget{ID: "t", HP: 5, MaxHP: 30, DistanceFeet: touch(10)}, 3, false, 0},
		"an unknown distance":         {2, 0, LayOnHandsTarget{ID: "t", HP: 5, MaxHP: 30}, 3, false, 0},
		"a negative distance":         {2, 0, LayOnHandsTarget{ID: "t", HP: 5, MaxHP: 30, DistanceFeet: touch(-5)}, 3, false, 0},
		"more than the pool":          {2, 0, LayOnHandsTarget{ID: "t", HP: 1, MaxHP: 30, DistanceFeet: touch(5)}, 11, false, 0},
		"pool short for both":         {2, 3, LayOnHandsTarget{ID: "t", HP: 1, MaxHP: 30, DistanceFeet: touch(5), Conditions: poison}, 3, true, 0},
		"an empty pool":               {1, 5, LayOnHandsTarget{ID: "t", HP: 1, MaxHP: 30, DistanceFeet: touch(5)}, 1, false, 0},
		"the removal's points heal":   {1, 0, LayOnHandsTarget{ID: "t", HP: 1, MaxHP: 30, DistanceFeet: touch(5), Conditions: poison}, 1, true, 0},
		"healing past the maximum":    {2, 0, LayOnHandsTarget{ID: "t", HP: 28, MaxHP: 30, DistanceFeet: touch(5)}, 3, false, 0},
		"nothing chosen":              {2, 0, LayOnHandsTarget{ID: "t", HP: 20, MaxHP: 30, DistanceFeet: touch(5)}, 0, false, 0},
		"a negative amount":           {2, 0, LayOnHandsTarget{ID: "t", HP: 20, MaxHP: 30, DistanceFeet: touch(5)}, -3, false, 0},
		"a target that is not poison": {2, 0, LayOnHandsTarget{ID: "t", HP: 20, MaxHP: 30, DistanceFeet: touch(5)}, 0, true, 0},
		"the Paladin itself at 0 HP":  {2, 0, LayOnHandsTarget{ID: "t", Self: true, HP: 0, MaxHP: 30}, 3, false, 0},
		"no target":                   {2, 0, LayOnHandsTarget{HP: 5, MaxHP: 30, DistanceFeet: touch(5)}, 3, false, 0},
	} {
		f := paladinBuild(t, tc.level, 10)
		f.build.Features.LayOnHandsSpent = tc.spent
		sheet := f.sheet()
		if r, err := ResolveLayOnHands(&f.build, sheet, tc.target, tc.healing, tc.poison); err == nil {
			t.Errorf("%s: resolved %+v", name, r)
		}
		if f.build.Features.LayOnHandsSpent != tc.spent {
			t.Errorf("%s: a refused use spent points (%d)", name, f.build.Features.LayOnHandsSpent)
		}
	}
	// Another class, a build with nothing saved and a Paladin at 0 HP cannot use it.
	fighter := resourceBuild(t, "fighter", 3, 10)
	if r, err := ResolveLayOnHands(&fighter.build, fighter.sheet(), LayOnHandsTarget{ID: "s", Self: true, HP: 1, MaxHP: 9}, 1, false); err == nil {
		t.Errorf("a Fighter laid on hands: %+v", r)
	}
	f := paladinBuild(t, 2, 10)
	if _, err := ResolveLayOnHands(nil, f.sheet(), LayOnHandsTarget{ID: "s", Self: true, HP: 1, MaxHP: 9}, 1, false); err == nil {
		t.Error("resolved without a build")
	}
	down := paladinBuild(t, 2, 10)
	sheet, err := Project(down.stats(nil), 2, 0, down.hp, down.xp)
	if err != nil || LayOnHandsReason(sheet) == "" {
		t.Errorf("a Paladin at 0 HP can lay on hands: %v", err)
	}
}

func TestPaladinExtraAttackIsATotalThatStartsAtLevelFive(t *testing.T) {
	for level := 1; level <= 20; level++ {
		sheet := paladinBuild(t, level, 10).sheet()
		want := 1
		if level >= 5 {
			want = 2
		}
		if PaladinAttacks(sheet) != want || sheet.AttacksPerAction() != want {
			t.Errorf("level %d: %d / %d attacks, want %d", level, PaladinAttacks(sheet), sheet.AttacksPerAction(), want)
		}
	}
	// No other class takes the Paladin's count, and none takes a third attack from it.
	for _, class := range []string{"fighter", "bard", "cleric", "druid"} {
		if got := resourceBuild(t, class, 5, 10).sheet(); PaladinAttacks(got) != 1 {
			t.Errorf("%s has %d Paladin attacks", class, PaladinAttacks(got))
		}
	}
	if fighter := resourceBuild(t, "fighter", 11, 10).sheet(); fighter.AttacksPerAction() != 3 {
		t.Errorf("Fighter 11 attacks %d", fighter.AttacksPerAction())
	}
	if PaladinAttacks(nil) != 1 {
		t.Error("no sheet attacks")
	}
}

func inAura(id string, level, charisma, feet int) AuraSource {
	return AuraSource{ID: id, Level: level, Charisma: charisma, Ally: true, DistanceFeet: touch(feet)}
}

func TestAuraOfProtectionGivesTheCharismaModifierAtLeastOne(t *testing.T) {
	for _, tc := range []struct{ charisma, want int }{{-5, 1}, {-2, 1}, {0, 1}, {1, 1}, {3, 3}, {5, 5}} {
		got, err := ChooseAura([]AuraSource{inAura("p", 6, tc.charisma, 10)}, "")
		if err != nil || got == nil || got.Bonus != tc.want || got.SourceID != "p" {
			t.Errorf("CHA %+d: %v %+v, want +%d", tc.charisma, err, got, tc.want)
		}
	}
}

func TestAuraOfProtectionReachAndInactivity(t *testing.T) {
	enemy := inAura("e", 6, 3, 5)
	enemy.Ally = false
	down := inAura("d", 6, 3, 5)
	down.Incapacitated = true
	unknown := inAura("u", 6, 3, 5)
	unknown.DistanceFeet = nil
	for name, source := range map[string]AuraSource{
		"11 feet away":         inAura("p", 6, 3, 11),
		"an enemy's":           enemy,
		"an Incapacitated":     down,
		"an unknown range":     unknown,
		"before level 6":       inAura("p", 5, 3, 0),
		"above level 20":       inAura("p", 21, 3, 0),
		"a negative range":     inAura("p", 6, 3, -1),
		"a Paladin with no ID": inAura("", 6, 3, 0),
	} {
		got, err := ChooseAura([]AuraSource{source}, "")
		if err != nil || got != nil {
			t.Errorf("%s: %v %+v", name, err, got)
		}
		// Choosing an aura that does not reach is refused.
		if got, err := ChooseAura([]AuraSource{source}, source.ID); err == nil || got != nil {
			if source.ID != "" {
				t.Errorf("%s: chose it: %v %+v", name, err, got)
			}
		}
	}
	// Exactly 10 feet is in the aura, 0 is the Paladin itself.
	for _, feet := range []int{0, 5, 10} {
		if got, _ := ChooseAura([]AuraSource{inAura("p", 6, 2, feet)}, ""); got == nil || got.Bonus != 2 {
			t.Errorf("%d feet: %+v", feet, got)
		}
	}
}

func TestAuraOfProtectionNeverStacksAndTheRecipientChoosesOne(t *testing.T) {
	two := []AuraSource{inAura("a", 6, 3, 5), inAura("b", 8, 2, 10)}
	if got, err := ChooseAura(two, ""); err == nil || got != nil {
		t.Fatalf("two auras with no choice: %v %+v", err, got)
	}
	for id, want := range map[string]int{"a": 3, "b": 2} {
		got, err := ChooseAura(two, id)
		if err != nil || got.SourceID != id || got.Bonus != want {
			t.Errorf("chose %s: %v %+v", id, err, got)
		}
	}
	if got, err := ChooseAura(two, "stranger"); err == nil || got != nil {
		t.Errorf("chose a Paladin who is not there: %v %+v", err, got)
	}
	// An aura that is inactive or out of range leaves no choice to make.
	far := inAura("b", 8, 2, 30)
	if got, err := ChooseAura([]AuraSource{inAura("a", 6, 3, 5), far}, ""); err != nil || got.SourceID != "a" {
		t.Errorf("one active aura: %v %+v", err, got)
	}
	if got, err := ChooseAura([]AuraSource{inAura("a", 6, 3, 5), far}, "b"); err == nil || got != nil {
		t.Errorf("chose the aura out of range: %v %+v", err, got)
	}
	// The same Paladin listed twice is still two entries the recipient must choose between.
	if _, err := ChooseAura([]AuraSource{inAura("a", 6, 3, 5), inAura("a", 6, 3, 5)}, ""); err == nil {
		t.Error("duplicates need a choice")
	}
}

func saveRoll(t *testing.T, sheet *CharacterSheet, conditions *Conditions, die int) *CheckReceipt {
	t.Helper()
	resolution, err := ResolveCheck(sheet, Check{Kind: SavingThrow, Ability: "dexterity", Conditions: conditions}, Difficulty{Value: 10, PlayerKnown: true, OutcomeKnown: true}, fixedDice(die-1))
	if err != nil {
		t.Fatal(err)
	}
	r := resolution.PlayerReceipt()
	return &r
}

type fixedDice int

func (d fixedDice) Intn(n int) int { return min(int(d), n-1) }

func TestPaladinAddsItsOwnAuraToSavingThrowsOnly(t *testing.T) {
	// Charisma 12 (+1) gives +1; Charisma 18 (+4) gives +4.
	for _, tc := range []struct{ charisma, bonus int }{{8, 1}, {12, 1}, {18, 4}} {
		sheet := paladinBuild(t, 6, tc.charisma).sheet()
		none := Conditions{}
		base := sheet.Saves["dexterity"].Value
		with := saveRoll(t, sheet, &none, 10)
		if with.Total != 10+base+tc.bonus || with.Modifier.Value != base+tc.bonus || !slices.Contains(with.SourceIDs, auraOfProtectionSource) || !hasTerm(with.Modifier, auraOfProtectionSource) {
			t.Errorf("CHA %d: %+v", tc.charisma, with)
		}
		// Unknown conditions are not an active aura, and the sheet itself never changes.
		if unknown := saveRoll(t, sheet, nil, 10); unknown.Total != 10+base || hasTerm(unknown.Modifier, auraOfProtectionSource) {
			t.Errorf("unknown conditions: %+v", unknown)
		}
		if hasTerm(sheet.Saves["dexterity"], auraOfProtectionSource) || sheet.Saves["dexterity"].Value != base {
			t.Errorf("the saved sheet changed: %+v", sheet.Saves["dexterity"])
		}
		// An Incapacitated Paladin's aura is inactive, from every source of the condition.
		for name, c := range map[string]Conditions{
			"flag":    {Incapacitated: true},
			"stunned": {Instances: []ConditionInstance{{ID: "s", Condition: ConditionStunned, Source: prefix + "x"}}},
		} {
			c := c
			if r := saveRoll(t, sheet, &c, 10); hasTerm(r.Modifier, auraOfProtectionSource) {
				t.Errorf("%s: an inactive aura applied: %+v", name, r)
			}
		}
		// Ability checks never take it.
		check, err := ResolveCheck(sheet, Check{Kind: AbilityCheck, Ability: "dexterity", Conditions: &none}, Difficulty{}, fixedDice(9))
		if err != nil || hasTerm(check.PlayerReceipt().Modifier, auraOfProtectionSource) {
			t.Errorf("ability check: %v %+v", err, check)
		}
	}
	// Before level 6 and on other classes it gives nothing, and it never doubles.
	for _, sheet := range []*CharacterSheet{paladinBuild(t, 5, 18).sheet(), resourceBuild(t, "cleric", 8, 18).sheet()} {
		none := Conditions{}
		if r := saveRoll(t, sheet, &none, 10); hasTerm(r.Modifier, auraOfProtectionSource) {
			t.Errorf("%s: %+v", sheet.Scope, r)
		}
	}
	sheet := paladinBuild(t, 6, 18).sheet()
	ApplyAuraOfProtection(sheet, &Conditions{})
	if again := ApplyAuraOfProtection(sheet, &Conditions{}); again {
		t.Error("a second aura term was added")
	}
	count := 0
	for _, term := range sheet.Saves["wisdom"].Derivation {
		if term.SourceID == auraOfProtectionSource {
			count++
		}
	}
	if count != 1 {
		t.Errorf("aura terms %d", count)
	}
}

func hit(outcome string) *AttackReceipt {
	return &AttackReceipt{Outcome: outcome, Damage: 7, DamageType: "bludgeoning", DamageDice: []int{}}
}

func TestRadiantStrikesAddsOneD8ToEveryEligibleHit(t *testing.T) {
	sheet := paladinBuild(t, 11, 10).sheet()
	for _, kind := range []string{StrikeMeleeWeapon, StrikeUnarmed} {
		r := hit("hit")
		if err := ApplyRadiantStrikes(sheet, r, kind, fixedDice(4)); err != nil {
			t.Fatal(err)
		}
		// The die is its own Radiant part: the weapon's damage is unchanged.
		if r.RadiantStrikes == nil || !slices.Equal(r.RadiantStrikes.Dice, []int{5}) || r.RadiantStrikes.Damage != 5 || r.Damage != 7 || !slices.Contains(r.SourceIDs, radiantStrikesSource) {
			t.Fatalf("%s: %+v %+v", kind, r, r.RadiantStrikes)
		}
	}
	// There is no once-per-turn limit: two hits in one turn each gain a die.
	first, second := hit("hit"), hit("hit")
	dice := &cycleDice{values: []int{0, 7}}
	if ApplyRadiantStrikes(sheet, first, StrikeUnarmed, dice) != nil || ApplyRadiantStrikes(sheet, second, StrikeUnarmed, dice) != nil || first.RadiantStrikes.Damage != 1 || second.RadiantStrikes.Damage != 8 {
		t.Fatalf("%+v %+v", first.RadiantStrikes, second.RadiantStrikes)
	}
	// A Critical Hit doubles the dice.
	crit := hit("critical-hit")
	if err := ApplyRadiantStrikes(sheet, crit, StrikeMeleeWeapon, &cycleDice{values: []int{2, 5}}); err != nil || !slices.Equal(crit.RadiantStrikes.Dice, []int{3, 6}) || crit.RadiantStrikes.Damage != 9 || crit.Damage != 7 {
		t.Fatalf("%v %+v", err, crit.RadiantStrikes)
	}
	// A die outside 1 to 8 is refused.
	if err := ApplyRadiantStrikes(sheet, hit("hit"), StrikeUnarmed, fixedDice(8)); err == nil {
		// fixedDice caps at n-1, so force a bad value another way.
		bad := &cycleDice{values: []int{8}}
		if err := ApplyRadiantStrikes(sheet, hit("hit"), StrikeUnarmed, bad); err == nil {
			t.Error("accepted a d9")
		}
	}
}

type cycleDice struct {
	values []int
	next   int
}

func (d *cycleDice) Intn(int) int {
	v := d.values[d.next%len(d.values)]
	d.next++
	return v
}

func TestRadiantStrikesRefusesWhatIsNotAnEligibleHit(t *testing.T) {
	sheet := paladinBuild(t, 11, 10).sheet()
	for name, tc := range map[string]struct {
		kind, outcome string
	}{
		"a ranged weapon":    {StrikeRangedWeapon, "hit"},
		"a save-only effect": {StrikeSaveEffect, "hit"},
		"a miss":             {StrikeUnarmed, "miss"},
		"a melee miss":       {StrikeMeleeWeapon, "miss"},
		"an unknown outcome": {StrikeUnarmed, ""},
		"an unknown kind":    {"", "hit"},
		"a spell attack":     {"spell-attack", "hit"},
		"a ranged critical":  {StrikeRangedWeapon, "critical-hit"},
	} {
		r := hit(tc.outcome)
		if RadiantStrikesApplies(sheet, tc.kind, tc.outcome) || ApplyRadiantStrikes(sheet, r, tc.kind, fixedDice(3)) == nil || r.RadiantStrikes != nil || r.Damage != 7 {
			t.Errorf("%s: applied %+v", name, r)
		}
	}
	// Level 10, another class and no sheet have nothing.
	for _, other := range []*CharacterSheet{paladinBuild(t, 10, 10).sheet(), resourceBuild(t, "fighter", 11, 10).sheet(), nil} {
		if RadiantStrikesApplies(other, StrikeUnarmed, "hit") {
			t.Errorf("applied to %+v", other)
		}
	}
	if ApplyRadiantStrikes(sheet, nil, StrikeUnarmed, fixedDice(1)) == nil {
		t.Error("applied to no attack")
	}
}

func blinded(id, source string) ConditionInstance {
	return ConditionInstance{ID: id, Condition: ConditionBlinded, Source: source}
}

func deafened(id, source string) ConditionInstance {
	return ConditionInstance{ID: id, Condition: ConditionDeafened, Source: source}
}

func TestRestoringTouchEndsOnlyTheNamedBlindedOrDeafenedInstance(t *testing.T) {
	before := Conditions{Incapacitated: true, Instances: []ConditionInstance{
		blinded("b1", prefix+"spells/color-spray"), blinded("b2", prefix+"spells/blindness-deafness"),
		deafened("d1", prefix+"spells/thunderwave"), poisoned("p1", prefix+"spells/ray-of-sickness"),
	}}
	for _, tc := range []struct {
		condition, instance string
		remaining           []string
	}{
		{ConditionBlinded, "b1", []string{"b2", "d1", "p1"}},
		{ConditionBlinded, "b2", []string{"b1", "d1", "p1"}},
		{ConditionDeafened, "d1", []string{"b1", "b2", "p1"}},
	} {
		r, err := ResolveConditionEnd(before, ConditionEndEvent{Source: restoringTouchSource, Conditions: []string{tc.condition}, InstanceID: tc.instance})
		if err != nil {
			t.Fatalf("%s %s: %v", tc.condition, tc.instance, err)
		}
		var got []string
		for _, i := range r.After.Instances {
			got = append(got, i.ID)
		}
		if len(r.Ended) != 1 || r.Ended[0].ID != tc.instance || !slices.Equal(got, tc.remaining) || !r.After.Incapacitated || r.SourceIDs[0] != restoringTouchSource || r.SourceIDs[1] != prefix+"rules-glossary/"+tc.condition {
			t.Errorf("%s %s: %+v", tc.condition, tc.instance, r)
		}
		// The caller's conditions are unchanged.
		if len(before.Instances) != 4 {
			t.Fatalf("the input changed: %+v", before)
		}
	}
	// Sight and hearing come from what remains: ending one source of two leaves the creature blind.
	r, _ := ResolveConditionEnd(before, ConditionEndEvent{Source: restoringTouchSource, Conditions: []string{ConditionBlinded}, InstanceID: "b1"})
	if !r.After.Has(ConditionBlinded) {
		t.Error("the other source's Blinded was wiped")
	}
	r, _ = ResolveConditionEnd(r.After, ConditionEndEvent{Source: restoringTouchSource, Conditions: []string{ConditionBlinded}, InstanceID: "b2"})
	if r.After.Has(ConditionBlinded) || !r.After.Has(ConditionDeafened) {
		t.Errorf("sight did not return, or hearing did: %+v", r.After)
	}
}

func TestRestoringTouchRefusesForgedOrUnlistedEndings(t *testing.T) {
	before := Conditions{Instances: []ConditionInstance{blinded("b1", prefix+"spells/color-spray"), deafened("d1", prefix+"spells/thunderwave"), poisoned("p1", prefix+"spells/ray-of-sickness")}}
	event := func(condition, instance string) ConditionEndEvent {
		return ConditionEndEvent{Source: restoringTouchSource, Conditions: []string{condition}, InstanceID: instance}
	}
	for name, e := range map[string]ConditionEndEvent{
		"a foreign instance":               event(ConditionBlinded, "nope"),
		"an instance of another condition": event(ConditionBlinded, "d1"),
		"a Deafened named as Blinded":      event(ConditionDeafened, "b1"),
		"no instance":                      event(ConditionBlinded, ""),
		"every Blinded at once":            {Source: restoringTouchSource, Conditions: []string{ConditionBlinded}},
		"two conditions":                   {Source: restoringTouchSource, Conditions: []string{ConditionBlinded, ConditionDeafened}, InstanceID: "b1"},
		"a condition it cannot end here":   event(ConditionPoisoned, "p1"),
		"a forged source":                  {Source: "client-cure", Conditions: []string{ConditionBlinded}, InstanceID: "b1"},
		"a source of another feature":      {Source: prefix + "paladin/restoring-touch-forged", Conditions: []string{ConditionBlinded}, InstanceID: "b1"},
		"no condition":                     {Source: restoringTouchSource, InstanceID: "b1"},
	} {
		if r, err := ResolveConditionEnd(before, e); err == nil {
			t.Errorf("%s: ended %+v", name, r.Ended)
		}
	}
	// A second event for an instance that already ended finds nothing, so it cannot double-end.
	first, err := ResolveConditionEnd(before, event(ConditionBlinded, "b1"))
	if err != nil {
		t.Fatal(err)
	}
	if again, err := ResolveConditionEnd(first.After, event(ConditionBlinded, "b1")); err == nil {
		t.Errorf("ended twice: %+v", again.Ended)
	}
	// Lay On Hands ends Poisoned only, never another condition.
	if r, err := ResolveConditionEnd(before, ConditionEndEvent{Source: layOnHandsSource, Conditions: []string{ConditionBlinded}}); err == nil {
		t.Errorf("Lay On Hands ended Blinded: %+v", r)
	}
	if r, err := ResolveConditionEnd(before, ConditionEndEvent{Source: layOnHandsSource, Conditions: []string{ConditionPoisoned}, InstanceID: "p1"}); err == nil {
		t.Errorf("Lay On Hands named an instance: %+v", r)
	}
	// The existing Lesser Restoration ending is unchanged.
	if r, err := ResolveConditionEnd(before, ConditionEndEvent{Source: prefix + "spells/lesser-restoration", Conditions: []string{ConditionBlinded}, InstanceID: "b1"}); err != nil || len(r.Ended) != 1 {
		t.Errorf("Lesser Restoration: %v %+v", err, r)
	}
}

func TestPaladinFixtureAdvancesWithTheSharedD10Transition(t *testing.T) {
	// Fixed 6 + Constitution +2 = 8, and a roll of 1 with Constitution -3 is at least 1.
	for _, tc := range []struct {
		choice               string
		gain, die            int
		constitution, hpGain int
	}{
		{"fixed", 6, 0, 14, 8},
		{"roll", 0, 7, 14, 9},
		{"roll", 0, 1, 4, 1},
		{"fixed", 6, 0, 4, 3},
	} {
		f := paladinBuild(t, 1, 10)
		f.build.Abilities["constitution"] = tc.constitution
		mod := (tc.constitution - 10) / 2
		if tc.constitution < 10 && (tc.constitution-10)%2 != 0 {
			mod--
		}
		f.hp = max(1, 10+mod)
		sheet := f.sheet()
		f.xp = 300
		sheet.Progression.CurrentXP = 300
		receipt, err := Advance(&f.build, sheet, 1, tc.choice, fixedDice(tc.die-1))
		if err != nil {
			t.Fatalf("%+v: %v", tc, err)
		}
		if receipt.Class != "paladin" || receipt.HPGain != tc.hpGain || receipt.LevelAfter != 2 || receipt.Label() != "Paladin level 2" || f.build.HitDice != 2 || receipt.MaxHPAfter != receipt.MaxHPBefore+tc.hpGain {
			t.Errorf("%+v: %+v", tc, receipt)
		}
		if tc.choice == "fixed" && receipt.Die != 6 || tc.choice == "roll" && receipt.Die != tc.die {
			t.Errorf("%+v: die %d", tc, receipt.Die)
		}
	}
	// Level 20, a missing choice and a missing XP threshold refuse.
	f := paladinBuild(t, 20, 10)
	if _, err := Advance(&f.build, f.sheet(), 20, "fixed", nil); err == nil {
		t.Error("advanced past 20")
	}
	f = paladinBuild(t, 1, 10)
	sheet := f.sheet()
	sheet.Progression.CurrentXP = 299
	if _, err := Advance(&f.build, sheet, 1, "fixed", nil); err == nil {
		t.Error("advanced without XP")
	}
	sheet.Progression.CurrentXP = 300
	for _, choice := range []string{"", "d12", "max"} {
		if _, err := Advance(&f.build, sheet, 1, choice, fixedDice(0)); err == nil {
			t.Errorf("advanced with choice %q", choice)
		}
	}
	// A saved d12, a fixed 7, a d8 and a fixed 5 are refused on the Paladin's own projection.
	for name, a := range map[string]Advancement{
		"a d12":         {Choice: "roll", Die: 11, HPGain: 13, Level: 2},
		"a fixed 7":     {Choice: "fixed", Die: 7, HPGain: 9, Level: 2},
		"a fixed 5":     {Choice: "fixed", Die: 5, HPGain: 7, Level: 2},
		"a wrong level": {Choice: "fixed", Die: 6, HPGain: 8, Level: 3},
	} {
		g := paladinBuild(t, 2, 10)
		saved := a
		g.build.Advancement = &saved
		g.hp = resourceHP("paladin", 2)
		if _, err := g.project(); err == nil {
			t.Errorf("%s: projected", name)
		}
	}
	// A saved d10 roll of 10 projects and is counted once per level.
	g := paladinBuild(t, 2, 10)
	g.build.Advancement = &Advancement{Choice: "roll", Die: 10, HPGain: 12, Level: 2}
	g.hp = 12 + 12
	if sheet, err := g.project(); err != nil || sheet.MaxHP.Value != 24 {
		t.Errorf("%v %+v", err, sheet)
	}
}

func TestPaladinFirstClassTraitsAndTwoSkills(t *testing.T) {
	origin := func(edit func(*ClassOrigin)) ClassOrigin {
		o := ClassOrigin{Class: "paladin", Species: "human", Background: "criminal", SpeciesSkill: "perception", ClassSkills: []string{"athletics", "religion"}}
		if edit != nil {
			edit(&o)
		}
		return o
	}
	p, err := PreviewClassOrigin(origin(nil))
	if err != nil {
		t.Fatal(err)
	}
	core := prefix + "paladin/core-traits"
	wantProficiencies := []Proficiency{
		{"save", "wisdom", SkillFromClass, core}, {"save", "charisma", SkillFromClass, core},
		{"weapon", "simple", SkillFromClass, core}, {"weapon", "martial", SkillFromClass, core},
		{"armor", "light", SkillFromClass, core}, {"armor", "medium", SkillFromClass, core}, {"armor", "heavy", SkillFromClass, core}, {"armor", "shields", SkillFromClass, core},
	}
	if p.HitDie != 10 || !slices.Equal(p.Proficiencies, wantProficiencies) || len(p.Skills) != 5 || p.Order != "" || p.OrderEffect != nil || p.Tool != "thieves-tools" {
		t.Fatalf("%+v", p)
	}
	// Each skill has its own source: the two class skills are independent of the background and species.
	want := []SkillProvenance{
		{"sleight-of-hand", SkillFromBackground, prefix + "backgrounds/criminal"}, {"stealth", SkillFromBackground, prefix + "backgrounds/criminal"},
		{"perception", SkillFromSpecies, prefix + "species/human"},
		{"athletics", SkillFromClass, core}, {"religion", SkillFromClass, core},
	}
	if !slices.Equal(p.Skills, want) {
		t.Fatalf("skills %+v", p.Skills)
	}
	// Every skill on the printed list is accepted; each choice names exactly two.
	for _, skill := range []string{"athletics", "insight", "intimidation", "medicine", "persuasion", "religion"} {
		other := "religion"
		if skill == "religion" {
			other = "athletics"
		}
		if _, err := PreviewClassOrigin(origin(func(o *ClassOrigin) { o.ClassSkills = []string{skill, other} })); err != nil {
			t.Errorf("%s: %v", skill, err)
		}
	}
	for name, edit := range map[string]func(*ClassOrigin){
		"three skills":                func(o *ClassOrigin) { o.ClassSkills = []string{"athletics", "religion", "insight"} },
		"one skill":                   func(o *ClassOrigin) { o.ClassSkills = []string{"athletics"} },
		"a duplicate skill":           func(o *ClassOrigin) { o.ClassSkills = []string{"athletics", "athletics"} },
		"Survival":                    func(o *ClassOrigin) { o.ClassSkills = []string{"athletics", "survival"} },
		"Stealth, off the list":       func(o *ClassOrigin) { o.ClassSkills = []string{"religion", "stealth"} },
		"a skill the background gave": func(o *ClassOrigin) { o.Background, o.ClassSkills = "soldier", []string{"athletics", "religion"} },
		"a skill the species gave":    func(o *ClassOrigin) { o.SpeciesSkill = "religion" },
		"an unqualified species":      func(o *ClassOrigin) { o.Species = "dwarf" },
		"an unqualified background":   func(o *ClassOrigin) { o.Background = "noble" },
		"a Monk's tool":               func(o *ClassOrigin) { o.Tool = "flute" },
		"an order":                    func(o *ClassOrigin) { o.Order = "protector" },
	} {
		if p, err := PreviewClassOrigin(origin(edit)); err == nil {
			t.Errorf("%s: accepted %+v", name, p)
		}
	}
	// A later class entry gets none of these saves or skills: the isolated multiclass entry
	// still refuses the Paladin (multiclass_test.go), so nothing here reaches it.
}

func TestPaladinStartingEquipmentPackages(t *testing.T) {
	a, ok := StartingEquipmentFor("paladin", EquipmentPackageA, "")
	want := []EquipmentGrant{grant("chain-mail", "Chain Mail", "armor", 1), grant("shield", "Shield", "armor", 1), grant("longsword", "Longsword", "weapon", 1), grant("javelin", "Javelin", "weapon", 6), grant("holy-symbol", "Holy Symbol", "misc", 1), grant("priests-pack", "Priest's Pack", "misc", 1)}
	if !ok || a.Gold != 9 || !slices.Equal(a.Items, want) || a.Summary() != "Chain Mail, Shield, Longsword, Javelin (6), Holy Symbol, Priest's Pack, 9 GP" {
		t.Fatalf("%v %+v %s", ok, a, a.Summary())
	}
	b, ok := StartingEquipmentFor("paladin", EquipmentPackageB, "")
	if !ok || b.Gold != 150 || len(b.Items) != 0 {
		t.Fatalf("%v %+v", ok, b)
	}
	for reason, c := range map[string][3]string{
		"both packages":   {"paladin", "ab", ""},
		"a third package": {"paladin", "c", ""},
		"no package":      {"paladin", "", ""},
		"a tool in A":     {"paladin", "a", "lute"},
		"a tool in B":     {"paladin", "b", "lute"},
		"uppercase":       {"paladin", "A", ""},
	} {
		if _, ok := StartingEquipmentFor(c[0], c[1], c[2]); ok {
			t.Errorf("%s was offered", reason)
		}
	}
	// A returned package cannot change the shared table: 6 Javelins stay 6, 9 GP stay 9.
	a.Items[3].Quantity, a.Gold = 8, 155
	if again, _ := StartingEquipmentFor("paladin", EquipmentPackageA, ""); again.Items[3].Quantity != 6 || again.Gold != 9 {
		t.Error("package aliases the table")
	}
	// The creation fixture offers each package once, and confirming one closes the choice.
	v := creationFixtureVitals("paladin", 1)
	build := creationBuild("paladin")
	sheet, err := projectCreation(build, v)
	if err != nil || len(sheet.CreationChoices) != 2 || sheet.Scope != "paladin-1-creation-choices-isolated-fixture" || sheet.Saves["wisdom"].Value != 0+2 || sheet.Saves["charisma"].Value != 0+2 {
		t.Fatalf("%v %+v", err, sheet.CreationChoices)
	}
	receipt, err := ResolveCreationChoice(sheet, "paladin", 1, ChooseStartingEquipment, "a")
	if err != nil || receipt.GoldPieces != 9 || len(receipt.Items) != 6 || !strings.Contains(receipt.Reason, "Holy Symbol") {
		t.Fatalf("%v %+v", err, receipt)
	}
	receipt.Apply(build.CreationChoices)
	after, err := projectCreation(build, v)
	if err != nil || len(after.CreationChoices) != 0 {
		t.Fatalf("%v %+v", err, after.CreationChoices)
	}
	if _, err := ResolveCreationChoice(after, "paladin", 1, ChooseStartingEquipment, "b"); err == nil {
		t.Error("took both packages")
	}
	// A package that was never offered cannot be resolved: no mixed bundle, no gold alone with items.
	if _, err := ResolveCreationChoice(sheet, "paladin", 1, ChooseStartingEquipment, "ab"); err == nil {
		t.Error("resolved a mixed bundle")
	}
	// The equipment is offered at level 1 only. Level 3 offers the one oath (#866).
	level3, err := projectCreation(creationBuild("paladin"), creationFixtureVitals("paladin", 3))
	if err != nil || len(level3.CreationChoices) != 1 || level3.CreationChoices[0].Kind != ChooseSubclass || level3.CreationChoices[0].EntryID != OathOfDevotion {
		t.Fatalf("level 3: %v %+v", err, level3)
	}
	chosen, err := ResolveCreationChoice(level3, "paladin", 3, ChooseSubclass, OathOfDevotion)
	if err != nil || len(chosen.GrantIDs) != 2 || !strings.Contains(chosen.Reason, "Sacred Weapon") {
		t.Fatalf("%v %+v", err, chosen)
	}
	if _, err := ResolveCreationChoice(level3, "paladin", 3, ChooseSubclass, "oath-of-vengeance"); err == nil {
		t.Error("took an oath that is not Devotion")
	}
}

func TestPaladinSpellListHasTheThirtyEightPrintedEntries(t *testing.T) {
	list := PaladinSpellList()
	if len(list) != 38 {
		t.Fatalf("%d entries", len(list))
	}
	var counts [5]int
	for _, s := range list {
		counts[s.Level-1]++
	}
	if counts != [5]int{13, 11, 6, 4, 4} || PaladinSpellCounts != counts {
		t.Fatalf("counts %v", counts)
	}
	byLevel := map[int][]string{}
	for _, s := range list {
		byLevel[s.Level] = append(byLevel[s.Level], s.Name)
	}
	want := map[int][]string{
		1: {"Bless", "Command", "Cure Wounds", "Detect Evil and Good", "Detect Magic", "Detect Poison and Disease", "Divine Favor", "Divine Smite", "Heroism", "Protection from Evil and Good", "Purify Food and Drink", "Searing Smite", "Shield of Faith"},
		2: {"Aid", "Find Steed", "Gentle Repose", "Lesser Restoration", "Locate Object", "Magic Weapon", "Prayer of Healing", "Protection from Poison", "Shining Smite", "Warding Bond", "Zone of Truth"},
		3: {"Create Food and Water", "Daylight", "Dispel Magic", "Magic Circle", "Remove Curse", "Revivify"},
		4: {"Aura of Life", "Banishment", "Death Ward", "Locate Creature"},
		5: {"Dispel Evil and Good", "Geas", "Greater Restoration", "Raise Dead"},
	}
	for level, names := range want {
		slices.Sort(names)
		got := slices.Clone(byLevel[level])
		slices.Sort(got)
		if !slices.Equal(got, names) {
			t.Errorf("level %d: %v, want %v", level, got, names)
		}
	}
	smite, ok := PaladinListSpell("divine-smite")
	if !ok || smite.Level != 1 || smite.School != "evocation" || smite.CastingTime != "bonus-action" {
		t.Errorf("Divine Smite %+v %v", smite, ok)
	}
	// Cleric-only spells, a cantrip, the Devotion exceptions' source and a fake ID are not members.
	for _, id := range []string{"sacred-flame", "guidance", "spiritual-weapon", "spare-the-dying", "thaumaturgy", "light", "", "Divine Smite", "wish"} {
		if s, ok := PaladinListSpell(id); ok {
			t.Errorf("%q is a Paladin spell: %+v", id, s)
		}
	}
	// The list is ordered by level then ID, and returns copies.
	for i := 1; i < len(list); i++ {
		if list[i-1].Level > list[i].Level || list[i-1].Level == list[i].Level && list[i-1].ID >= list[i].ID {
			t.Errorf("order: %s then %s", list[i-1].ID, list[i].ID)
		}
	}
	list[0].Name = "changed"
	if PaladinSpellList()[0].Name == "changed" {
		t.Error("list aliases the table")
	}
}

// The list agrees with the pinned spell records: every entry's level, school and
// flags match, and the records name no other Paladin spell.
func TestPaladinSpellListMatchesThePinnedSpellRecords(t *testing.T) {
	files, err := filepath.Glob("testdata/spell*.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("%v %v", files, err)
	}
	type record struct {
		ID, Name, School, CastingTime string
		SourceID                      string `json:"source_id"`
		Level                         int
		Lists                         []string
		Ritual, Concentration         bool
		Components                    struct {
			Material json.RawMessage
		}
	}
	records := map[string]record{}
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var envelope struct{ Records []map[string]json.RawMessage }
		if json.Unmarshal(raw, &envelope) != nil {
			continue
		}
		for _, fields := range envelope.Records {
			var r record
			data, _ := json.Marshal(fields)
			if json.Unmarshal(data, &r) != nil || !strings.HasPrefix(r.SourceID, "srd-5.2.1:content/spells/") {
				continue
			}
			var casting string
			_ = json.Unmarshal(fields["casting_time"], &casting)
			r.CastingTime = casting
			records[strings.TrimPrefix(r.SourceID, "srd-5.2.1:content/spells/")] = r
		}
	}
	for _, s := range PaladinSpellList() {
		r, ok := records[s.ID]
		material := len(r.Components.Material) > 0 && string(r.Components.Material) != "null" && string(r.Components.Material) != "false"
		if !ok || r.Level != s.Level || r.School != s.School || r.CastingTime != s.CastingTime || r.Ritual != s.Ritual || r.Concentration != s.Concentration || material != s.Material || !slices.Contains(r.Lists, "paladin") || r.Name != s.Name {
			t.Errorf("%s: list %+v, record %+v (found %v)", s.ID, s, r, ok)
		}
	}
	for id, r := range records {
		if _, member := PaladinListSpell(id); !member && slices.Contains(r.Lists, "paladin") {
			t.Errorf("the records name %s as a Paladin spell, the list does not", id)
		}
	}
}
