package srd521

import (
	"slices"
	"strings"
	"testing"
)

// innateSorcerer is a level 5 Sorcerer (Charisma 16, Proficiency Bonus 3:
// spell save DC 14) whose Innate Sorcery runs until campaign second 200.
func innateSorcerer(t *testing.T, until *int) (*featureBuild, *CharacterSheet) {
	t.Helper()
	g := arcaneCaster(sorcerer(t, 5, 16), FireBoltSpell, FireballSpell)
	g.build.Features.InnateSorceryUntil = until
	sheet := g.sheet()
	ApplyInnateSorcery(&g.build, sheet, 100)
	return g, sheet
}

// #1188: while Innate Sorcery is active the Sorcerer's spell save DC is 1
// higher and its spell attack rolls have Advantage.
func TestInnateSorceryRaisesTheDCAndAdvantagesSpellAttacks(t *testing.T) {
	until := 200
	_, sheet := innateSorcerer(t, &until)
	if SpellSaveDC(sheet) != 15 || InnateSorceryBonus(sheet) != 1 {
		t.Fatalf("active DC %d", SpellSaveDC(sheet))
	}
	hit, err := ResolveSpellAttack(sheet, circle(t, FireBoltSpell), 5, 10, IncomingAttack{}, &waveDice{faces: []int{4, 15, 3}})
	if err != nil || !slices.Equal(hit.Advantage, []string{InnateSorceryAdvantage}) || !slices.Equal(hit.D20s, []int{4, 15}) || hit.Die != 15 || hit.Outcome != "hit" {
		t.Fatalf("attack: %+v %v", hit, err)
	}
	// The caller's facts are not changed, and other Advantage is kept once.
	facts := IncomingAttack{Advantage: []string{"Faerie Fire"}}
	if r, err := ResolveSpellAttack(sheet, circle(t, FireBoltSpell), 5, 10, facts, &waveDice{faces: []int{4, 15, 3}}); err != nil || !slices.Equal(r.Advantage, []string{"Faerie Fire", InnateSorceryAdvantage}) || len(facts.Advantage) != 1 {
		t.Fatalf("with other Advantage: %+v %v", r, err)
	}
	// Disadvantage and Advantage cancel, as for any roll.
	if r, err := ResolveSpellAttack(sheet, circle(t, FireBoltSpell), 5, 10, IncomingAttack{Disadvantage: []string{"Blur"}}, &waveDice{faces: []int{4, 15, 3}}); err != nil || len(r.D20s) != 0 || r.Die != 4 {
		t.Fatalf("with Disadvantage: %+v %v", r, err)
	}

	// A second listing does not stack the bonus: it is +1, never +2.
	g, sheet := innateSorcerer(t, &until)
	ApplyInnateSorcery(&g.build, sheet, 100)
	if SpellSaveDC(sheet) != 15 {
		t.Errorf("a repeated listing gave DC %d", SpellSaveDC(sheet))
	}

	// Expired, never started and unlisted: no bonus and no Advantage.
	for name, until := range map[string]*int{"expired": ptr(100), "never started": nil, "just ended": ptr(100)} {
		_, sheet := innateSorcerer(t, until)
		if SpellSaveDC(sheet) != 14 || InnateSorceryBonus(sheet) != 0 {
			t.Errorf("%s DC %d", name, SpellSaveDC(sheet))
		}
		r, err := ResolveSpellAttack(sheet, circle(t, FireBoltSpell), 5, 10, IncomingAttack{}, &waveDice{faces: []int{4, 15, 3}})
		if err != nil || len(r.Advantage) != 0 || len(r.D20s) != 0 {
			t.Errorf("%s attack: %+v %v", name, r, err)
		}
	}

	// Another class's DC never gets it, even with the same listing text.
	w := arcaneWizard(t, 5, &WizardSpellbook{Cantrips: []string{FireBoltSpell, RayOfFrostSpell, AcidSplashSpell, ChillTouchSpell}, Book: []string{CharmPersonSpell}, Prepared: []string{CharmPersonSpell}})
	ws := w.sheet()
	ws.Capabilities = append(ws.Capabilities, Capability{ID: "innate-sorcery-active"})
	if SpellSaveDC(ws) != 8+3+3 || InnateSorceryActive(ws) {
		t.Errorf("a Wizard's DC %d", SpellSaveDC(ws))
	}
}

func ptr(n int) *int { return &n }

// metamagicSorcerer is a level 10 Sorcerer (10 Sorcery Points, Charisma 16)
// that knows four options, with Innate Sorcery active when incarnate is set.
func metamagicSorcerer(t *testing.T, incarnate bool, known ...string) (*featureBuild, *CharacterSheet) {
	t.Helper()
	g := arcaneCaster(sorcerer(t, 10, 16), FireBoltSpell, FireballSpell)
	g.build.Features.Metamagic = slices.Clone(known)
	if incarnate {
		until := 200
		g.build.Features.InnateSorceryUntil = &until
	}
	sheet := g.sheet()
	ApplyInnateSorcery(&g.build, sheet, 100)
	return g, sheet
}

// #1191: one option per spell, Empowered and Seeking Spell beside it, two
// ordinary options with Sorcery Incarnate while Innate Sorcery is active; every
// option pays its own printed cost.
func TestMetamagicCombinationProtocol(t *testing.T) {
	fireball := MetamagicCast{Spell: circle(t, FireballSpell)}
	known := []string{"distant-spell", "empowered-spell", "careful-spell", "heightened-spell"}
	g, sheet := metamagicSorcerer(t, false, known...)

	plan, err := PlanMetamagic(&g.build, sheet, []string{"distant-spell", "empowered-spell"}, fireball)
	if err != nil || plan.Total != 2 || plan.PointsBefore != 10 || plan.PointsAfter != 8 || plan.Incarnate || len(plan.Charges) != 2 || g.build.Features.SorceryPointsSpent != 0 {
		t.Fatalf("Distant and Empowered: %+v %v", plan, err)
	}
	if one, err := PlanMetamagic(&g.build, sheet, []string{"heightened-spell"}, fireball); err != nil || one.Total != 2 {
		t.Errorf("Heightened costs %+v %v", one, err)
	}
	for name, c := range map[string]struct {
		options []string
		cast    MetamagicCast
	}{
		"Careful and Heightened ordinarily": {[]string{"careful-spell", "heightened-spell"}, fireball},
		"Distant and Careful":               {[]string{"distant-spell", "careful-spell"}, fireball},
		"an unchosen option":                {[]string{"quickened-spell"}, fireball},
		"an unknown option":                 {[]string{"overpowered-spell"}, fireball},
		"a repeat":                          {[]string{"empowered-spell", "empowered-spell"}, fireball},
		"no option":                         {nil, fireball},
		"a spell that rolls no damage":      {[]string{"empowered-spell"}, MetamagicCast{Spell: circle(t, FogCloudSpell)}},
		"a save option on an attack":        {[]string{"careful-spell"}, MetamagicCast{Spell: circle(t, FireBoltSpell)}},
		"no spell":                          {[]string{"distant-spell"}, MetamagicCast{}},
	} {
		if p, err := PlanMetamagic(&g.build, sheet, c.options, c.cast); err == nil {
			t.Errorf("%s planned: %+v", name, p)
		}
	}

	// The second cost is never free: a pool of 1 pays for one option, not two.
	g.build.Features.SorceryPointsSpent = 9
	poor := g.sheet()
	if p, err := PlanMetamagic(&g.build, poor, []string{"distant-spell", "empowered-spell"}, fireball); err == nil || !strings.Contains(err.Error(), "cost 2 Sorcery Points and you have 1") {
		t.Errorf("a second cost for free: %+v %v", p, err)
	}
	g.build.Features.SorceryPointsSpent = 0

	// Spending pays both costs together, from the one pool, and nothing else.
	b := g.fresh()
	spent, err := SpendMetamagicPlan(&b, sheet, []string{"distant-spell", "empowered-spell"}, fireball)
	if err != nil || spent.Total != 2 || b.Features.SorceryPointsSpent != 2 || g.build.Features.SorceryPointsSpent != 0 {
		t.Fatalf("spend: %+v %v", spent, err)
	}
	b = g.fresh()
	if _, err := SpendMetamagicPlan(&b, sheet, []string{"distant-spell", "careful-spell"}, fireball); err == nil || b.Features.SorceryPointsSpent != 0 {
		t.Errorf("a refused plan spent %d", b.Features.SorceryPointsSpent)
	}

	// Sorcery Incarnate: with Innate Sorcery active, two ordinary options are
	// allowed, each paid in full (Careful 1 + Heightened 2), and Empowered
	// still goes beside them; three ordinary ones never are.
	g, sheet = metamagicSorcerer(t, true, known...)
	if !InnateSorceryActive(sheet) || !HasFeature(sheet, FeatureSorceryIncarnate) {
		t.Fatal("the fixture lacks active Sorcery Incarnate")
	}
	two, err := PlanMetamagic(&g.build, sheet, []string{"careful-spell", "heightened-spell"}, fireball)
	if err != nil || !two.Incarnate || two.Total != 3 || !slices.Contains(two.SourceIDs, sorceryIncarnateSource) {
		t.Fatalf("two options: %+v %v", two, err)
	}
	if three, err := PlanMetamagic(&g.build, sheet, []string{"careful-spell", "heightened-spell", "empowered-spell"}, fireball); err != nil || three.Total != 4 {
		t.Errorf("two options and Empowered: %+v %v", three, err)
	}
	if p, err := PlanMetamagic(&g.build, sheet, []string{"careful-spell", "heightened-spell", "distant-spell"}, fireball); err == nil {
		t.Errorf("three ordinary options planned: %+v", p)
	}
	// Without the active Innate Sorcery the allowance is gone, level 10 or not.
	g, sheet = metamagicSorcerer(t, false, known...)
	if p, err := PlanMetamagic(&g.build, sheet, []string{"careful-spell", "heightened-spell"}, fireball); err == nil {
		t.Errorf("an expired Incarnate allowed two: %+v", p)
	}
}

// Quickened Spell's lock, and the options this protocol does not play.
func TestMetamagicQuickenedLockAndUnplayedOptions(t *testing.T) {
	g, sheet := metamagicSorcerer(t, false, "quickened-spell", "twinned-spell", "transmuted-spell", "extended-spell")
	fireball := MetamagicCast{Spell: circle(t, FireballSpell)}
	plan, err := PlanMetamagic(&g.build, sheet, []string{"quickened-spell"}, fireball)
	if err != nil || !plan.QuickenedLock || plan.Total != 2 {
		t.Fatalf("Quickened: %+v %v", plan, err)
	}
	// Already cast a level 1 or higher spell this turn: no Quickened Spell.
	late := fireball
	late.LeveledSpellThisTurn = true
	if p, err := PlanMetamagic(&g.build, sheet, []string{"quickened-spell"}, late); err == nil {
		t.Errorf("Quickened after a leveled spell: %+v", p)
	}
	// After Quickened Spell: no level 1 or higher spell, with or without an option.
	locked := fireball
	locked.QuickenedThisTurn = true
	if p, err := PlanMetamagic(&g.build, sheet, []string{"extended-spell"}, locked); err == nil {
		t.Errorf("a leveled spell after Quickened: %+v", p)
	}
	// A bonus-action spell can't be made quicker.
	if p, err := PlanMetamagic(&g.build, sheet, []string{"quickened-spell"}, MetamagicCast{Spell: circle(t, MagicWeaponSpell)}); err == nil {
		t.Errorf("Quickened on a Bonus Action spell: %+v", p)
	}
	for _, option := range []string{"twinned-spell", "transmuted-spell"} {
		reason := "not played"
		if option == "transmuted-spell" {
			reason = "Choose two different listed damage types"
		}
		if p, err := PlanMetamagic(&g.build, sheet, []string{option}, fireball); err == nil || !strings.Contains(err.Error(), reason) {
			t.Errorf("%s: %+v %v", option, p, err)
		}
	}
	// Extended Spell needs a duration of a minute or more.
	if p, err := PlanMetamagic(&g.build, sheet, []string{"extended-spell"}, fireball); err == nil {
		t.Errorf("Extended on an instant spell: %+v", p)
	}
	if p, err := PlanMetamagic(&g.build, sheet, []string{"extended-spell"}, MetamagicCast{Spell: circle(t, FogCloudSpell)}); err != nil || p.Total != 1 {
		t.Errorf("Extended on Fog Cloud: %+v %v", p, err)
	}
	// Another class has no Metamagic to plan.
	w := arcaneWizard(t, 5, &WizardSpellbook{Cantrips: []string{FireBoltSpell, RayOfFrostSpell, AcidSplashSpell, ChillTouchSpell}, Book: []string{CharmPersonSpell}, Prepared: []string{CharmPersonSpell}})
	if p, err := PlanMetamagic(&w.build, w.sheet(), []string{"empowered-spell"}, fireball); err == nil {
		t.Errorf("a Wizard planned Metamagic: %+v", p)
	}
}

// Empowered Spell rerolls up to the Charisma modifier of the damage dice and
// keeps the new rolls.
func TestEmpoweredSpellRerollsDamageDice(t *testing.T) {
	g, sheet := metamagicSorcerer(t, false, "distant-spell", "empowered-spell", "careful-spell", "heightened-spell")
	plan, err := PlanMetamagic(&g.build, sheet, []string{"distant-spell", "empowered-spell"}, MetamagicCast{Spell: circle(t, FireballSpell)})
	if err != nil {
		t.Fatal(err)
	}
	rolls := []int{3, 5, 2, 6, 1, 4, 2, 2}
	r, err := EmpowerRolls(sheet, plan, rolls, 6, []int{0, 2, 4}, &waveDice{faces: []int{6, 6, 3}})
	if err != nil || !slices.Equal(r.After, []int{6, 5, 6, 6, 3, 4, 2, 2}) || r.Total != 34 || !slices.Equal(r.Before, rolls) || rolls[0] != 3 {
		t.Fatalf("reroll: %+v %v", r, err)
	}
	// Charisma 16 gives 3 dice: a fourth, a repeat, an index outside the roll,
	// none, and a plan without Empowered Spell are each refused.
	for name, c := range map[string]struct {
		plan    *MetamagicPlan
		indices []int
	}{
		"four dice":  {plan, []int{0, 1, 2, 3}},
		"a repeat":   {plan, []int{1, 1}},
		"outside":    {plan, []int{8}},
		"negative":   {plan, []int{-1}},
		"no dice":    {plan, nil},
		"no option":  {&MetamagicPlan{Charges: []MetamagicCharge{{Option: "distant-spell", Points: 1}}}, []int{0}},
		"no plan":    {nil, []int{0}},
		"empty plan": {&MetamagicPlan{}, []int{0}},
	} {
		if r, err := EmpowerRolls(sheet, c.plan, rolls, 6, c.indices, &waveDice{faces: []int{6}}); err == nil {
			t.Errorf("%s rerolled: %+v", name, r)
		}
	}
	// A low Charisma still rerolls one die.
	low := arcaneCaster(sorcerer(t, 10, 8), FireBoltSpell, FireballSpell)
	low.build.Features.Metamagic = []string{"empowered-spell", "careful-spell", "distant-spell", "heightened-spell"}
	lowSheet := low.sheet()
	lowPlan, err := PlanMetamagic(&low.build, lowSheet, []string{"empowered-spell"}, MetamagicCast{Spell: circle(t, FireballSpell)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := EmpowerRolls(lowSheet, lowPlan, rolls, 6, []int{0, 1}, &waveDice{faces: []int{6}}); err == nil {
		t.Error("two dice with a Charisma modifier of -1")
	}
	if r, err := EmpowerRolls(lowSheet, lowPlan, rolls, 6, []int{1}, &waveDice{faces: []int{1}}); err != nil || r.After[1] != 1 {
		t.Errorf("one die with a low Charisma: %+v %v", r, err)
	}
}

// #1186: every slot Font of Magic created vanishes when a Long Rest completes,
// whether or not it was spent; ordinary slots recover, a Short Rest changes
// nothing and the same event twice removes and restores nothing more.
func TestCreatedSlotsVanishOnACompletedLongRestOnly(t *testing.T) {
	g := arcaneCaster(sorcerer(t, 5, 16), FireballSpell)
	g.build.Features.CreatedSlots = []int{0, 0, 1}
	g.build.Features.SlotsSpent = []int{2, 0, 1}
	sheet := g.sheet()
	if got := resourceMap(sheet); got["created-slot-3"] != "1/1" || got["spell-slot-3"] != "1/2" {
		t.Fatalf("before: %v", got)
	}

	// A Short Rest takes nothing away and restores no ordinary slot.
	b := g.fresh()
	RecoverClassResources(&b, sheet, &RechargeEvent{Event: RestCompleted})
	if !slices.Equal(b.Features.CreatedSlots, []int{0, 0, 1}) || !slices.Equal(b.Features.SlotsSpent, []int{2, 0, 1}) {
		t.Fatalf("Short Rest: %v %v", b.Features.CreatedSlots, b.Features.SlotsSpent)
	}
	// An interrupted rest and an unknown event do the same.
	for _, event := range []string{"", "rest-interrupted", "long-rest-preview"} {
		RecoverClassResources(&b, sheet, &RechargeEvent{Event: event})
		if !slices.Equal(b.Features.CreatedSlots, []int{0, 0, 1}) {
			t.Errorf("event %q removed a created slot", event)
		}
	}

	// A Long Rest removes the unspent created slot, restores the ordinary
	// slots as ordinary recovery and reports the created one apart.
	changes := RecoverClassResources(&b, sheet, &RechargeEvent{Event: LongRestCompleted})
	if b.Features.CreatedSlots != nil || len(b.Features.SlotsSpent) != 0 {
		t.Fatalf("Long Rest: created %v spent %v", b.Features.CreatedSlots, b.Features.SlotsSpent)
	}
	var created, ordinary int
	for _, c := range changes {
		switch c.ID {
		case "created-slot-3":
			created++
			if c.Before != 1 || c.After != 0 {
				t.Errorf("created slot change %+v", c)
			}
		case "spell-slot-1", "spell-slot-3":
			ordinary++
			if c.After <= c.Before {
				t.Errorf("ordinary slot not restored: %+v", c)
			}
		}
	}
	if created != 1 || ordinary != 2 {
		t.Errorf("changes %+v", changes)
	}
	// The same event again changes nothing, and a removed slot never comes back.
	if again := RecoverClassResources(&b, sheet, &RechargeEvent{Event: LongRestCompleted}); len(again) != 0 || b.Features.CreatedSlots != nil {
		t.Errorf("a duplicate Long Rest: %+v", again)
	}

	// A created slot that was spent (a cast used it first) leaves no slot to
	// remove, and the Long Rest restores the ordinary ones only.
	g.build.Features.CreatedSlots = []int{0, 0, 1}
	g.build.Features.SlotsSpent = nil
	spentCast := g.fresh()
	if _, err := BeginCohortCast(&spentCast, g.sheet(), FireballSpell, 3, "cast-created", 100); err != nil || spentCast.Features.CreatedSlots != nil || len(spentCast.Features.SlotsSpent) != 0 {
		t.Fatalf("cast with the created slot: %v %+v", err, spentCast.Features)
	}
	after := RecoverClassResources(&spentCast, g.sheet(), &RechargeEvent{Event: LongRestCompleted})
	if slices.ContainsFunc(after, func(c ResourceChange) bool { return strings.HasPrefix(c.ID, "created-slot") }) {
		t.Errorf("a spent created slot reappeared in the Long Rest: %+v", after)
	}
}
