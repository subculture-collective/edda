package srd521

import (
	"slices"
	"strings"
	"testing"
)

// #1505, #1507, #1509, #1510, #1525, #1526, #1516: each invocation needs its
// level, its pact invocation and its choice, and no other.
func TestMoreInvocationPrerequisites(t *testing.T) {
	for _, c := range []struct {
		level       int
		invocations []string
		ok          bool
		note        string
	}{
		{1, []string{"eldritch-mind"}, true, "Eldritch Mind has no level"},
		{1, []string{"devils-sight"}, false, "Devil's Sight needs level 2"},
		{2, []string{"devils-sight"}, true, ""},
		{2, []string{"fiendish-vigor"}, true, ""},
		{2, []string{"eldritch-spear:chill-touch"}, true, ""},
		{2, []string{"eldritch-spear"}, false, "a cantrip is chosen"},
		{2, []string{"eldritch-spear:poison-spray"}, false, "a cantrip the Warlock doesn't know"},
		{2, []string{"eldritch-spear:charm-person"}, false, "a leveled spell"},
		{5, []string{"eldritch-spear:chill-touch", "eldritch-spear:eldritch-blast"}, true, "repeat with a different cantrip"},
		{5, []string{"eldritch-spear:chill-touch", "eldritch-spear:chill-touch"}, false, "the same cantrip twice"},
		{2, []string{"repelling-blast:eldritch-blast"}, true, ""},
		{2, []string{"eldritch-mind:chill-touch"}, false, "takes no choice"},
		{5, []string{"thirsting-blade"}, false, "needs Pact of the Blade"},
		{5, []string{"pact-of-the-blade", "thirsting-blade"}, true, ""},
		{3, []string{"pact-of-the-blade", "thirsting-blade"}, false, "Thirsting Blade needs level 5"},
		{9, []string{"pact-of-the-blade", "lifedrinker:necrotic"}, true, ""},
		{9, []string{"pact-of-the-blade", "lifedrinker:fire"}, false, "Lifedrinker's types"},
		{9, []string{"pact-of-the-blade", "lifedrinker"}, false, "a type is chosen"},
		{9, []string{"lifedrinker:psychic"}, false, "needs Pact of the Blade"},
		{5, []string{"pact-of-the-blade", "lifedrinker:radiant"}, false, "Lifedrinker needs level 9"},
		{12, []string{"pact-of-the-blade", "thirsting-blade", "devouring-blade"}, true, ""},
		{11, []string{"pact-of-the-blade", "thirsting-blade", "devouring-blade"}, false, "Devouring Blade needs level 12"},
		{12, []string{"pact-of-the-blade", "devouring-blade"}, false, "needs Thirsting Blade"},
		{5, []string{"pact-of-the-blade", "eldritch-smite"}, true, ""},
		{4, []string{"pact-of-the-blade", "eldritch-smite"}, false, "Eldritch Smite needs level 5"},
		{5, []string{"eldritch-smite"}, false, "needs Pact of the Blade"},
		{15, []string{"witch-sight"}, true, ""},
		{14, []string{"witch-sight"}, false, "Witch Sight needs level 15"},
		{15, []string{"witch-sight", "witch-sight"}, false, "not repeatable"},
	} {
		g := warlockCaster(resourceBuild(t, "warlock", c.level, 16), c.invocations, ChillTouchSpell, EldritchBlastSpell, CharmPersonSpell)
		_, err := g.project()
		if (err == nil) != c.ok {
			t.Errorf("level %d %v (%s): %v", c.level, c.invocations, c.note, err)
		}
	}
	// Fiendish Vigor needs Pact Magic: the cast entitlement.
	plain := resourceBuild(t, "warlock", 2, 16)
	plain.build.Features.Invocations = []string{"fiendish-vigor"}
	if _, err := plain.project(); err == nil {
		t.Fatal("Fiendish Vigor without Pact Magic")
	}
}

// #1509: Eldritch Spear adds 30 feet for each Warlock level to the cantrip it
// chose, when that cantrip's own range is 10 feet or more, and to no other.
func TestEldritchSpearAddsRangeByWarlockLevel(t *testing.T) {
	g := warlockCaster(resourceBuild(t, "warlock", 5, 16), []string{"eldritch-spear:eldritch-blast"}, ChillTouchSpell, EldritchBlastSpell)
	sheet := g.sheet()
	blast, _ := CohortSpellByID(EldritchBlastSpell)
	touch, _ := CohortSpellByID(ChillTouchSpell)
	if got := EldritchSpearBonus(sheet, blast, 120); got != 150 {
		t.Fatalf("a Warlock 5 adds %d feet", got)
	}
	if EldritchSpearBonus(sheet, blast, 5) != 0 || EldritchSpearBonus(sheet, touch, 120) != 0 {
		t.Fatal("a shorter range or another cantrip gained range")
	}
	if leveled, _ := CohortSpellByID(CharmPersonSpell); EldritchSpearBonus(sheet, leveled, 30) != 0 {
		t.Fatal("a leveled spell gained range")
	}
	if !slices.ContainsFunc(sheet.Capabilities, func(c Capability) bool {
		return c.ID == "eldritch-spear:eldritch-blast" && c.Playable && strings.Contains(c.Label, "Eldritch Blast")
	}) {
		t.Fatalf("capabilities %+v", sheet.Capabilities)
	}
	// The grant record names the chosen cantrip under the invocation's own source.
	var found bool
	for _, grant := range WarlockGrants(&g.build, 5) {
		if grant.Instance == "invocation/eldritch-spear:eldritch-blast" && grant.Kind == "cantrip-rider" && grant.ID == "eldritch-blast" {
			found = true
		}
	}
	if !found {
		t.Fatal("no grant")
	}
}

// #1507: Eldritch Mind gives Advantage on a Constitution saving throw to
// maintain Concentration, and on no other roll.
func TestEldritchMindAdvantageOnConcentrationSaves(t *testing.T) {
	with := warlockCaster(resourceBuild(t, "warlock", 5, 16), []string{"eldritch-mind"}, HexSpell)
	without := warlockCaster(resourceBuild(t, "warlock", 5, 16), nil, HexSpell)
	save := func(g *featureBuild) *EffectReceipt {
		b := g.fresh()
		b.Casting.Concentration = &Concentration{ID: "c", Spell: HexSpell, StartedAt: 0, ExpiresAt: 3600, RecipientIDs: []string{"owl"}, Choice: "wisdom"}
		sheet := g.sheet()
		// Two d20s, 3 then 19: Advantage keeps the 19, an ordinary roll the 3.
		rs, err := ResolveConcentrationEvents(&b, sheet, []ConcentrationEvent{{Kind: ConcentrationDamageSource, SourceID: "hit", Damage: 20, HPAfter: sheet.HP.Value - 20}}, 100, &seqDice{faces: []int{3, 19}})
		if err != nil || len(rs) != 1 {
			t.Fatalf("%v %+v", err, rs)
		}
		return rs[0]
	}
	adv, plain := save(with), save(without)
	if adv.Check.Mode != "advantage" || !slices.Equal(adv.Check.AdvantageFrom, []string{EldritchMindAdvantage}) || adv.Check.Outcome != "success" || !slices.Contains(adv.Check.SourceIDs, eldritchMindSource) || adv.Reason != "Concentration maintained after damage." {
		t.Fatalf("with Eldritch Mind: %+v", adv.Check)
	}
	if plain.Check.Mode != "ordinary" || len(plain.Check.AdvantageFrom) != 0 || plain.Check.Outcome != "failure" {
		t.Fatalf("without: %+v", plain.Check)
	}
	// An ordinary Constitution save and another ability get nothing.
	sheet := with.sheet()
	for _, check := range []Check{{Kind: SavingThrow, Ability: "constitution"}, {Kind: SavingThrow, Ability: "wisdom", Concentration: true}, {Kind: AbilityCheck, Ability: "constitution", Concentration: true}} {
		if EldritchMindApplies(sheet, check) {
			t.Errorf("%+v", check)
		}
	}
}

// #1510: Fiendish Vigor casts False Life on yourself at level 1 without a slot.
func TestFiendishVigorCastsFalseLifeWithoutASlot(t *testing.T) {
	g := warlockCaster(resourceBuild(t, "warlock", 5, 16), []string{"fiendish-vigor"}, CharmPersonSpell)
	sheet := g.sheet()
	s := spellNamed(sheet, FalseLifeSpell)
	if s == nil || s.Prepared || !slices.Equal(s.SlotLevels, []int{1}) || len(s.Choices) != 1 || s.Choices[0].ID != CohortVigor {
		t.Fatalf("False Life on the sheet: %+v", s)
	}
	b := g.fresh()
	r, err := BeginCohortCast(&b, sheet, FalseLifeSpell+":"+CohortVigor, 1, "cast-1", 100)
	if err != nil || r.SlotLevel != 1 || r.SlotsAfter != r.SlotsBefore || b.Features.PactSlotsSpent != 0 || !slices.Contains(r.SourceIDs, fiendishVigorSource) {
		t.Fatalf("cast %+v %v", r, err)
	}
	for _, c := range []struct {
		entry string
		slot  int
	}{{FalseLifeSpell, 1}, {FalseLifeSpell, 3}, {FalseLifeSpell + ":" + CohortVigor, 3}, {MageArmorSpell + ":" + CohortVigor, 1}} {
		b = g.fresh()
		if _, err := BeginCohortCast(&b, sheet, c.entry, c.slot, "cast-2", 100); err == nil {
			t.Fatalf("%s at %d", c.entry, c.slot)
		}
	}
}

// #1486: the menu offers each invocation the Warlock qualifies for, and the
// choice action learns one from its entry.
func TestMoreInvocationsAreChosenThroughTheMenu(t *testing.T) {
	g := warlockCaster(resourceBuild(t, "warlock", 9, 16), []string{"pact-of-the-blade"}, ChillTouchSpell, EldritchBlastSpell)
	offered := map[string]bool{}
	for _, c := range warlockOpenChoices(&g.build, 9) {
		offered[c.EntryID] = true
	}
	for _, want := range []string{"invocation/eldritch-mind", "invocation/devils-sight", "invocation/fiendish-vigor", "invocation/thirsting-blade", "invocation/lifedrinker:necrotic", "invocation/eldritch-spear:chill-touch", "invocation/repelling-blast:eldritch-blast"} {
		if !offered[want] {
			t.Errorf("%s is not offered: %v", want, offered)
		}
	}
	next, choice, err := ApplyWarlockChoice(&g.build, 9, "invocation/lifedrinker:psychic")
	if err != nil || !slices.Contains(next.Features.Invocations, "lifedrinker:psychic") || len(choice.Added) < 2 {
		t.Fatalf("lifedrinker: %+v %v", choice, err)
	}
	// Pact of the Blade can't be replaced while Lifedrinker needs it.
	if _, _, err := ApplyWarlockChoice(next, 9, "replace-invocation/pact-of-the-blade/armor-of-shadows"); err == nil {
		t.Fatal("replaced the pact Lifedrinker needs")
	}
}

// #1532, #1539: the pact weapon (while the bond lasts) and the Book of Shadows
// are Spellcasting Foci: they cover a Material component with no price that the
// spell doesn't consume, and nothing else does.
func TestPactWeaponAndBookOfShadowsAreSpellcastingFoci(t *testing.T) {
	cast := func(invocations []string, weapon string) (available bool, err error) {
		g := warlockCaster(resourceBuild(t, "warlock", 5, 16), invocations, HexSpell)
		g.build.Casting.Focus = false
		g.build.Features.PactWeapon = weapon
		sheet := g.sheet()
		b := g.fresh()
		_, err = BeginCohortCast(&b, sheet, "hex:wisdom", 3, "cast-1", 100)
		return spellNamed(sheet, HexSpell).ComponentsAvailable, err
	}
	// Hex's Material component is the petrified eye of a newt, no price.
	if ok, err := cast(nil, ""); ok || err == nil {
		t.Fatalf("no focus at all: %t %v", ok, err)
	}
	if ok, err := cast([]string{"pact-of-the-blade"}, ""); ok || err == nil {
		t.Fatalf("Pact of the Blade without a bond: %t %v", ok, err)
	}
	if ok, err := cast([]string{"pact-of-the-blade"}, "longsword"); !ok || err != nil {
		t.Fatalf("bonded pact weapon: %t %v", ok, err)
	}
	if ok, err := cast([]string{"pact-of-the-tome:" + testTome[len("pact-of-the-tome:"):]}, ""); !ok || err != nil {
		t.Fatalf("Book of Shadows: %t %v", ok, err)
	}
	// The shared adapter keeps a priced or consumed component out of a focus's
	// reach: the focus here is only the flag it reads.
	g := warlockCaster(resourceBuild(t, "warlock", 5, 16), []string{"pact-of-the-blade"}, HexSpell)
	g.build.Features.PactWeapon = "longsword"
	for _, need := range []ComponentNeed{{Label: "Costly", Verbal: true, Material: "a diamond worth 300+ GP", Costly: true}, {Label: "Consumed", Verbal: true, Material: "ash, consumed", Consumed: true}} {
		if ResolveCastComponents(need, ComponentAccess{Source: CastFromClass, Voice: true, FreeHand: true, Focus: true}) == "" {
			t.Errorf("%s was covered by a focus", need.Label)
		}
	}
	if WarlockFocus(&g.build) != "pact weapon" {
		t.Fatal("focus")
	}
}

// #1533: more than 5 feet away for at least 60 seconds ends the bond; the
// ruling is read strictly and an unreadable one ends nothing.
func TestPactAwayRuling(t *testing.T) {
	ruling := func(feet, since int) *PactAway {
		return DecodePactAway([]byte(`{"srd521_pact_away":{"profile":"pact-away-v1","feet":` + itoa(feet) + `,"since":` + itoa(since) + `}}`))
	}
	for _, c := range []struct {
		feet, since, now int
		lapsed           bool
	}{{6, 0, 60, true}, {6, 0, 59, false}, {5, 0, 600, false}, {0, 0, 600, false}, {500, 100, 160, true}, {6, 100, 90, false}} {
		if got := ruling(c.feet, c.since).Lapsed(c.now); got != c.lapsed {
			t.Errorf("%+v: %t", c, got)
		}
	}
	for _, bad := range []string{``, `{}`, `{"srd521_pact_away":{"profile":"other","feet":9,"since":0}}`, `{"srd521_pact_away":{"profile":"pact-away-v1","feet":9,"since":0,"extra":1}}`, `{"srd521_pact_away":{"profile":"pact-away-v1","feet":-1,"since":0}}`} {
		if DecodePactAway([]byte(bad)).Lapsed(1000) {
			t.Errorf("%q ended a bond", bad)
		}
	}
	for entry, want := range map[string]string{"x+pact-necrotic": "necrotic", "x+pact-psychic": "psychic", "x+pact-radiant": "radiant"} {
		if _, o, ok := ParseWeaponEntry(entry); !ok || o.Pact != want {
			t.Errorf("%s: %+v %t", entry, o, ok)
		}
	}
	for _, bad := range []string{"x+pact-force", "x+pact-necrotic+pact-psychic", "x+pact-"} {
		if _, _, ok := ParseWeaponEntry(bad); ok {
			t.Errorf("%s accepted", bad)
		}
	}
}

// #1516: Lifedrinker adds 1d6 of its type to a pact weapon hit, doubled on a
// Critical Hit, once per turn; a Hit Die heals its roll plus Constitution, at
// least 1.
func TestLifedrinkerRules(t *testing.T) {
	g := warlockCaster(resourceBuild(t, "warlock", 9, 16), []string{"pact-of-the-blade", "lifedrinker:radiant"}, ChillTouchSpell)
	g.build.Features.PactWeapon = "longsword"
	sheet := g.sheet()
	if LifedrinkerType(sheet) != "radiant" {
		t.Fatalf("type %q", LifedrinkerType(sheet))
	}
	hit, crit, miss := &AttackReceipt{Outcome: "hit", Damage: 7}, &AttackReceipt{Outcome: "critical-hit", Damage: 14}, &AttackReceipt{Outcome: "miss"}
	for _, c := range []struct {
		r         *AttackReceipt
		pact      bool
		own, used bool
		want      string
	}{{hit, true, true, false, ""}, {crit, true, true, false, ""}, {miss, true, true, false, "needs a hit"}, {hit, false, true, false, "bonded pact weapon"}, {hit, true, false, false, "own turn"}, {hit, true, true, true, "already used"}} {
		if got := LifedrinkerReason(sheet, c.pact, c.r, c.own, c.used); (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
			t.Errorf("%+v: %q", c, got)
		}
	}
	if err := ApplyLifedrinker(sheet, hit, cohortFace(5)); err != nil || hit.Lifedrinker == nil || hit.Lifedrinker.Damage != 5 || hit.Lifedrinker.DamageType != "radiant" || hit.Damage != 7 {
		t.Fatalf("hit: %+v %v", hit, err)
	}
	if err := ApplyLifedrinker(sheet, crit, cohortFace(5)); err != nil || len(crit.Lifedrinker.Dice) != 2 || crit.Lifedrinker.Damage != 10 || crit.Damage != 14 {
		t.Fatalf("critical: %+v %v", crit, err)
	}
	for _, c := range []struct{ die, con, want int }{{4, 2, 6}, {1, -3, 1}, {8, 0, 8}, {2, -1, 1}} {
		if LifedrinkerHeal(c.die, c.con) != c.want {
			t.Errorf("%+v: %d", c, LifedrinkerHeal(c.die, c.con))
		}
	}
	if HitDiceLeft(sheet) != 9 {
		t.Fatalf("hit dice %d", HitDiceLeft(sheet))
	}
	if LifedrinkerType(warlockCaster(resourceBuild(t, "warlock", 9, 16), nil, ChillTouchSpell).sheet()) != "" {
		t.Fatal("a type without the invocation")
	}
}

// #1526: Thirsting Blade makes the Attack action attack twice with the bonded
// pact weapon, and it doesn't stack with another feature's Extra Attack.
func TestThirstingBladeAttacks(t *testing.T) {
	bonded := warlockCaster(resourceBuild(t, "warlock", 5, 16), []string{"pact-of-the-blade", "thirsting-blade"}, ChillTouchSpell)
	bonded.build.Features.PactWeapon = "longsword"
	sheet := bonded.sheet()
	if ThirstingAttacks(sheet) != 2 || sheet.AttacksPerAction() != 2 || !ThirstingOnly(sheet) {
		t.Fatalf("attacks %d/%d", ThirstingAttacks(sheet), sheet.AttacksPerAction())
	}
	// Without a bond there is no pact weapon to attack with.
	unbonded := warlockCaster(resourceBuild(t, "warlock", 5, 16), []string{"pact-of-the-blade", "thirsting-blade"}, ChillTouchSpell)
	if sheet := unbonded.sheet(); ThirstingAttacks(sheet) != 1 || sheet.AttacksPerAction() != 1 || ThirstingOnly(sheet) {
		t.Fatalf("unbonded: %d", ThirstingAttacks(sheet))
	}
	// Without the invocation a bonded Warlock attacks once.
	plain := warlockCaster(resourceBuild(t, "warlock", 5, 16), []string{"pact-of-the-blade"}, ChillTouchSpell)
	plain.build.Features.PactWeapon = "longsword"
	if sheet := plain.sheet(); sheet.AttacksPerAction() != 1 {
		t.Fatalf("plain: %d", sheet.AttacksPerAction())
	}
}

// #1506: Devouring Blade replaces Thirsting Blade's extra attack with two:
// three pact weapon attacks in all, never four.
func TestDevouringBladeAttacks(t *testing.T) {
	g := warlockCaster(resourceBuild(t, "warlock", 12, 16), []string{"pact-of-the-blade", "thirsting-blade", "devouring-blade"}, ChillTouchSpell)
	g.build.Features.PactWeapon = "longsword"
	sheet := g.sheet()
	if ThirstingAttacks(sheet) != 3 || sheet.AttacksPerAction() != 3 || !ThirstingOnly(sheet) {
		t.Fatalf("attacks %d/%d", ThirstingAttacks(sheet), sheet.AttacksPerAction())
	}
	if _, ok := capability(sheet, FeatureDevouring); !ok {
		t.Fatal("no Devouring Blade row")
	}
	// Without the bond it makes one attack.
	unbonded := warlockCaster(resourceBuild(t, "warlock", 12, 16), []string{"pact-of-the-blade", "thirsting-blade", "devouring-blade"}, ChillTouchSpell)
	if n := unbonded.sheet().AttacksPerAction(); n != 1 {
		t.Fatalf("unbonded: %d", n)
	}
}

// #1508: Eldritch Smite rolls 1d8 plus 1d8 per Pact Magic slot level of Force
// damage on a pact weapon hit, once per turn, and needs a slot left.
func TestEldritchSmiteRules(t *testing.T) {
	g := warlockCaster(resourceBuild(t, "warlock", 5, 16), []string{"pact-of-the-blade", "eldritch-smite"}, ChillTouchSpell)
	g.build.Features.PactWeapon = "longsword"
	sheet := g.sheet()
	hit, crit, miss := &AttackReceipt{Outcome: "hit", Damage: 7}, &AttackReceipt{Outcome: "critical-hit", Damage: 14}, &AttackReceipt{Outcome: "miss"}
	for _, c := range []struct {
		r         *AttackReceipt
		pact      bool
		own, used bool
		want      string
	}{{hit, true, true, false, ""}, {miss, true, true, false, "needs a hit"}, {hit, false, true, false, "bonded pact weapon"}, {hit, true, false, false, "own turn"}, {hit, true, true, true, "already used"}} {
		if got := EldritchSmiteReason(sheet, c.pact, c.r, c.own, c.used); (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
			t.Errorf("%+v: %q", c, got)
		}
	}
	// Warlock 5's slot is level 3: 4d8.
	if err := ApplyEldritchSmite(sheet, hit, cohortFace(5)); err != nil || hit.EldritchSmite == nil || len(hit.EldritchSmite.Dice) != 4 || hit.EldritchSmite.Damage != 20 || hit.EldritchSmite.DamageType != "force" || hit.EldritchSmiteSlot != 3 || hit.Damage != 7 {
		t.Fatalf("hit: %+v %v", hit, err)
	}
	if err := ApplyEldritchSmite(sheet, crit, cohortFace(5)); err != nil || len(crit.EldritchSmite.Dice) != 8 || crit.Damage != 14 {
		t.Fatalf("critical: %+v %v", crit, err)
	}
	// With both slots spent there is nothing to expend.
	g.build.Features.PactSlotsSpent = 2
	if got := EldritchSmiteReason(g.sheet(), true, &AttackReceipt{Outcome: "hit"}, true, false); !strings.Contains(got, "slot") {
		t.Fatalf("no slot: %q", got)
	}
	for size, ok := range map[string]bool{"medium": true, "huge": true, "gargantuan": false} {
		if EldritchSmiteProneSize(size) != ok {
			t.Errorf("%s: %v", size, !ok)
		}
	}
	plain := warlockCaster(resourceBuild(t, "warlock", 5, 16), []string{"pact-of-the-blade"}, ChillTouchSpell)
	plain.build.Features.PactWeapon = "longsword"
	if EldritchSmiteReason(plain.sheet(), true, &AttackReceipt{Outcome: "hit"}, true, false) == "" {
		t.Fatal("a smite without the invocation")
	}
	if _, rest, ok := ParseWeaponEntry("x+eldritch-smite-prone"); !ok || !rest.EldritchSmite || !rest.SmiteProne {
		t.Fatalf("entry %+v", rest)
	}
	if _, _, ok := ParseWeaponEntry("x+eldritch-smite+eldritch-smite-prone"); ok {
		t.Fatal("two smites in one entry")
	}
}

// #1529: Witch Sight gives Truesight 30 feet from Warlock level 15.
func TestWitchSightTruesight(t *testing.T) {
	g := resourceBuild(t, "warlock", 15, 16)
	g.build.Features.Invocations = []string{"witch-sight"}
	var feet []int
	for _, s := range g.sheet().Senses {
		if s.ID == TruesightSense {
			feet = append(feet, s.Feet)
		}
	}
	if !slices.Equal(feet, []int{30}) {
		t.Fatalf("truesight %v", feet)
	}
	if _, ok := capability(g.sheet(), FeatureWitchSight); !ok {
		t.Fatal("no Witch Sight row")
	}
	for _, s := range resourceBuild(t, "warlock", 15, 16).sheet().Senses {
		if s.ID == TruesightSense {
			t.Fatal("Truesight without the invocation")
		}
	}
}

func TestWarlockWhispersGraveExactSource(t *testing.T) {
	for _, level := range []int{6, 7} {
		g := warlockCaster(resourceBuild(t, "warlock", level, 16), nil, EldritchBlastSpell)
		b, grant, err := ApplyWarlockChoice(&g.build, level, "invocation/"+FeatureWhispersGrave)
		if (err == nil) != (level == 7) {
			t.Fatalf("level %d: %v", level, err)
		}
		if level < 7 {
			continue
		}
		if !slices.ContainsFunc(grant.Added, func(g WarlockGrant) bool { return g.ID == SpeakDeadSpell && g.SourceID == WhispersGraveSource }) {
			t.Fatalf("grant %+v", grant)
		}
		g.build = *b
		g.build.Features.PactSlotsSpent = PactSlots(level)
		sheet := g.sheet()
		cast := SpeakDeadSpell + ":" + CohortWhispersGrave
		detached := g.fresh()
		r, err := BeginCohortCast(&detached, sheet, cast, 0, "whispers", 0)
		if err != nil || r.SlotsBefore != 0 || r.SlotsAfter != 0 || r.SlotLevel != 3 || !slices.Contains(r.SourceIDs, WhispersGraveSource) {
			t.Fatalf("source cast %+v %v", r, err)
		}
		if _, err := BeginCohortCast(&detached, sheet, SpeakDeadSpell, 4, "ordinary", 0); err == nil {
			t.Fatal("ordinary Pact casting admitted")
		}
		if _, _, err := ApplyWarlockChoice(&g.build, level, "invocation/"+FeatureWhispersGrave); err == nil {
			t.Fatal("repeatable invocation")
		}
	}
}

// #1504, #1517, #1518, #1519, #1521, #1527, #1528: an invocation casts its own spell without
// a slot from its Warlock level on, and nothing else: not another spell, not with a slot, and
// not without the invocation.
func TestInvocationsThatCastWithoutASlot(t *testing.T) {
	for _, c := range []struct {
		invocation string
		level      int
		spell      string
		choice     string
	}{
		{FeatureAscendantStep, 5, LevitateSpell, CohortAscendantStep},
		{FeatureMaskOfManyFaces, 2, DisguiseSelfSpell, CohortMaskOfManyFaces},
		{FeatureMyriadForms, 5, AlterSelfSpell, AlterSelfAquatic},
		{FeatureMistyVisions, 2, SilentImageSpell, CohortMistyVisions},
		{FeatureOtherworldlyLeap, 2, JumpSpell, CohortOtherworldlyLeap},
		{FeatureDistantRealms, 9, ArcaneEyeSpell, CohortDistantRealms},
		{FeatureWhispersGrave, 7, SpeakDeadSpell, CohortWhispersGrave},
	} {
		spell, ok := CohortSpellByID(c.spell)
		if !ok {
			t.Fatalf("no spell %s", c.spell)
		}
		reason := func(level int, held []string, spell CohortSpell, slot int) string {
			g := warlockCaster(resourceBuild(t, "warlock", max(level, 1), 16), held, ChillTouchSpell)
			b := g.fresh()
			return WarlockAccessReason(&b, level, spell, c.choice, slot)
		}
		held := []string{c.invocation}
		if got := reason(c.level, held, spell, 0); got != "" {
			t.Errorf("%s at level %d: %s", c.invocation, c.level, got)
		}
		if early := resourceBuild(t, "warlock", c.level, 16).fresh(); invocationReason(&early, c.level-1, c.invocation) == "" {
			t.Errorf("%s is learned below level %d", c.invocation, c.level)
		}
		if reason(c.level, []string{FeatureEldritchMind}, spell, 0) == "" {
			t.Errorf("%s casts without the invocation", c.spell)
		}
		if reason(c.level, held, spell, max(1, spell.Level)) == "" {
			t.Errorf("%s spends a slot", c.invocation)
		}
		other, _ := CohortSpellByID(CharmPersonSpell)
		if reason(c.level, held, other, 0) == "" {
			t.Errorf("%s casts Charm Person", c.invocation)
		}
		sheet := warlockCaster(resourceBuild(t, "warlock", c.level, 16), held, ChillTouchSpell).sheet()
		s := spellNamed(sheet, c.spell)
		if s == nil || len(s.SlotLevels) > 1 || !slices.ContainsFunc(s.Choices, func(o SpellChoice) bool { return strings.HasPrefix(o.ID, c.choice) && o.Slotless }) {
			t.Errorf("%s on the sheet: %+v", c.spell, s)
		}
	}
}

// #1525: Repelling Blast pushes a Large or smaller creature 10 feet, with the cantrip it
// names, which needs an attack roll.
func TestRepellingBlastSizesAndCantrips(t *testing.T) {
	if RepellingBlastFeet != 10 {
		t.Fatalf("pushes %d feet", RepellingBlastFeet)
	}
	for size, want := range map[string]bool{"tiny": true, "small": true, "medium": true, "large": true, "huge": false, "gargantuan": false} {
		if got, err := PushSizeAllows(size); err != nil || got != want {
			t.Errorf("%s: %t %v", size, got, err)
		}
	}
	g := warlockCaster(resourceBuild(t, "warlock", 5, 16), []string{"repelling-blast:eldritch-blast"}, EldritchBlastSpell, ChillTouchSpell, PoisonSpraySpell)
	if sheet := g.sheet(); !HasFeature(sheet, FeatureRepelling+":"+EldritchBlastSpell) || HasFeature(sheet, FeatureRepelling+":"+ChillTouchSpell) {
		t.Fatal("the push isn't Eldritch Blast's alone")
	}
	if _, _, err := ApplyWarlockChoice(&g.build, 5, "invocation/repelling-blast:eldritch-blast"); err == nil {
		t.Fatal("the same cantrip was chosen twice")
	}
	if next, _, err := ApplyWarlockChoice(&g.build, 5, "invocation/repelling-blast:chill-touch"); err != nil || !slices.Contains(next.Features.Invocations, "repelling-blast:chill-touch") {
		t.Fatalf("a second cantrip: %v", err)
	}
}
